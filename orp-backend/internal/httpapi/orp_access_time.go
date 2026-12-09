package httpapi

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// 站点的访问时间限制：days 为 1(周一)~7(周日)，start/end 为 HH:MM。
// 未写 days 表示每天都生效。
type accessWindow struct {
	Days  []int
	Start string
	End   string
}

// validClock 校验 HH:MM。
func validClock(value string) bool {
	if len(value) != 5 || value[2] != ':' {
		return false
	}
	hour, err := strconv.Atoi(value[0:2])
	if err != nil || hour < 0 || hour > 23 {
		return false
	}
	minute, err := strconv.Atoi(value[3:5])
	if err != nil || minute < 0 || minute > 59 {
		return false
	}
	return true
}

func clockMinutes(value string) int {
	hour, _ := strconv.Atoi(value[0:2])
	minute, _ := strconv.Atoi(value[3:5])
	return hour*60 + minute
}

// listenerAccessWindows 解析并校验站点的访问时间配置。
func listenerAccessWindows(listener orpDocument) ([]accessWindow, error) {
	raw, _ := listener["accessWindows"].([]any)
	windows := make([]accessWindow, 0, len(raw))
	for _, value := range raw {
		entry, ok := value.(map[string]any)
		if !ok {
			return nil, errors.New("访问时间配置格式无效")
		}
		start := strings.TrimSpace(toString(entry["start"]))
		end := strings.TrimSpace(toString(entry["end"]))
		if !validClock(start) || !validClock(end) {
			return nil, errors.New("访问时间必须使用 HH:MM 格式")
		}
		if clockMinutes(start) >= clockMinutes(end) {
			return nil, errors.New("访问时间的结束时间必须晚于开始时间")
		}
		window := accessWindow{Start: start, End: end}
		if days, ok := entry["days"].([]any); ok && len(days) > 0 {
			seen := map[int]bool{}
			for _, dayValue := range days {
				day, err := resourceNumber(dayValue)
				if err != nil || day < 1 || day > 7 {
					return nil, errors.New("访问时间的星期取值必须是 1~7")
				}
				if !seen[int(day)] {
					seen[int(day)] = true
					window.Days = append(window.Days, int(day))
				}
			}
			sort.Ints(window.Days)
		}
		windows = append(windows, window)
	}
	return windows, nil
}

// listenerHasRestriction 判断站点是否至少启用了一种限制：IP 名单 / API 名单 / 访问时间。
func listenerHasRestriction(listener orpDocument) (bool, error) {
	if policy, ok := listener["ipPolicy"].(map[string]any); ok && policy["enabled"] == true {
		allows, _ := policy["allowList"].([]any)
		denies, _ := policy["denyList"].([]any)
		if len(allows) > 0 || len(denies) > 0 {
			return true, nil
		}
	}
	if entries, err := listenerAPInventory(listener); err == nil && len(entries) > 0 {
		return true, nil
	}
	if policy, err := listenerGeoPolicy(listener); err == nil && policy.Enabled {
		return true, nil
	}
	if listener["strictInventory"] == true {
		routes, _ := listener["routes"].([]any)
		for _, value := range routes {
			route, ok := value.(map[string]any)
			if !ok {
				continue
			}
			if id, err := resourceNumber(route["inventoryId"]); err == nil && id > 0 {
				return true, nil
			}
		}
	}
	windows, err := listenerAccessWindows(listener)
	if err != nil {
		return false, err
	}
	if len(windows) > 0 {
		return true, nil
	}
	return false, nil
}

// validateListenerMode 落实模式语义：
// 拦截模式必须至少启用一种限制；另两种模式不做强制。
func validateListenerMode(listener orpDocument) error {
	if err := validateMaintenanceSettings(listener); err != nil {
		return err
	}
	if listenerMode(listener) != listenerModeProtect {
		if _, err := listenerAccessWindows(listener); err != nil {
			return err
		}
		return nil
	}
	hasRestriction, err := listenerHasRestriction(listener)
	if err != nil {
		return err
	}
	if !hasRestriction {
		return errors.New("拦截模式至少要配一项判断条件：IP 名单、API 名单（严格名额）、地理位置或访问时段")
	}
	return nil
}

// renderAccessWindowGuard 把访问时间渲染成 access 阶段守卫。
// 拦截模式直接 403；观察模式只标记，不拒绝。
func renderAccessWindowGuard(b *strings.Builder, listener orpDocument, mode string) error {
	windows, err := listenerAccessWindows(listener)
	if err != nil {
		return err
	}
	if len(windows) == 0 {
		return nil
	}
	id, err := resourceNumber(listener["id"])
	if err != nil || id < 1 {
		return errors.New("HTTP 监听 ID 无效")
	}
	entries := make([]string, 0, len(windows))
	for _, window := range windows {
		days := window.Days
		if len(days) == 0 {
			days = []int{1, 2, 3, 4, 5, 6, 7}
		}
		parts := make([]string, 0, len(days))
		for _, day := range days {
			parts = append(parts, strconv.Itoa(day))
		}
		entries = append(entries, fmt.Sprintf("{{%s}, %d, %d}", strings.Join(parts, ","), clockMinutes(window.Start), clockMinutes(window.End)))
	}
	fmt.Fprintf(b, "    set $orp_window_block_%d 0;\n", id)
	b.WriteString("    access_by_lua_block {\n")
	b.WriteString("      local weekday = tonumber(os.date(\"%w\"))\n")
	b.WriteString("      weekday = weekday == 0 and 7 or weekday\n")
	b.WriteString("      local now = os.date(\"*t\")\n")
	b.WriteString("      local minute = now.hour * 60 + now.min\n")
	b.WriteString("      local windows = {" + strings.Join(entries, ", ") + "}\n")
	b.WriteString("      local allowed = false\n")
	b.WriteString("      for _, window in ipairs(windows) do\n")
	b.WriteString("        for _, day in ipairs(window[1]) do\n")
	b.WriteString("          if day == weekday and minute >= window[2] and minute < window[3] then allowed = true end\n")
	b.WriteString("        end\n")
	b.WriteString("      end\n")
	b.WriteString("      if not allowed then\n")
	fmt.Fprintf(b, "        ngx.var.orp_window_block_%d = \"1\"\n", id)
	if mode == listenerModeProtect {
		b.WriteString("        return ngx.exit(403)\n")
	}
	b.WriteString("      end\n")
	b.WriteString("    }\n")
	if mode == listenerModeObserve {
		fmt.Fprintf(b, "    add_header X-ORP-Would-Block-Window $orp_window_block_%d always;\n", id)
	}
	return nil
}

// maxMaintenancePageBytes 限制自定义维护页体积，避免发布物料异常膨胀。
const maxMaintenancePageBytes = 1 << 20

// validateMaintenanceSettings 校验维护页内容大小、Retry-After 范围和放行名单。
func validateMaintenanceSettings(listener orpDocument) error {
	raw, _ := listener["maintenance"].(map[string]any)
	if raw == nil {
		return nil
	}
	if page := toString(raw["pageHtml"]); len(page) > maxMaintenancePageBytes {
		return errors.New("维护页 HTML 不能超过 1 MB")
	}
	if value, exists := raw["retryAfterSec"]; exists && value != nil {
		seconds, err := resourceNumber(value)
		if err != nil || seconds < 1 || seconds > 86400 {
			return errors.New("维护页 Retry-After 必须在 1~86400 秒之间")
		}
	}
	if _, err := listenerMaintenance(listener); err != nil {
		return err
	}
	return nil
}

// renderMaintenancePage 把占位符替换成站点信息，支持 {{siteName}}/{{domain}}/{{port}}/{{retryAfterSec}}。
func renderMaintenancePage(page string, listener orpDocument, settings maintenanceSettings) string {
	name := strings.TrimSpace(toString(listener["name"]))
	if name == "" {
		name = toString(listener["domain"])
	}
	replacer := strings.NewReplacer(
		"{{siteName}}", name,
		"{{domain}}", toString(listener["domain"]),
		"{{port}}", fmt.Sprint(documentInt64(listener, "port")),
		"{{retryAfterSec}}", fmt.Sprint(settings.RetryAfterSeconds),
	)
	return replacer.Replace(page)
}
