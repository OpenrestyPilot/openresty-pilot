package httpapi

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// 系统模式决定一个 server 块怎么渲染拦截动作：
// protect 执行 allow/deny，observe 只求值并标注，maintenance 统一返回维护页。
const (
	listenerModeObserve     = "observe"
	listenerModeProtect     = "protect"
	listenerModeMaintenance = "maintenance"
)

type maintenanceSettings struct {
	RetryAfterSeconds int
	PageHTML          string
	Allowlist         []string
}

func listenerMode(listener orpDocument) string {
	switch strings.ToLower(strings.TrimSpace(toString(listener["mode"]))) {
	case listenerModeObserve:
		return listenerModeObserve
	case listenerModeMaintenance:
		return listenerModeMaintenance
	default:
		return listenerModeProtect
	}
}

func listenerMaintenance(listener orpDocument) (maintenanceSettings, error) {
	settings := maintenanceSettings{RetryAfterSeconds: 60}
	raw, _ := listener["maintenance"].(map[string]any)
	if raw == nil {
		return settings, nil
	}
	if value, ok := raw["retryAfterSec"].(float64); ok && value >= 1 && value <= 86400 {
		settings.RetryAfterSeconds = int(value)
	}
	settings.PageHTML = toString(raw["pageHtml"])
	items, _ := raw["allowlist"].([]any)
	for _, item := range items {
		address := strings.TrimSpace(toString(item))
		if address == "" {
			continue
		}
		if net.ParseIP(address) == nil {
			if _, _, err := net.ParseCIDR(address); err != nil {
				return settings, fmt.Errorf("维护白名单条目 %q 不是有效的 IP 或网段", address)
			}
		}
		settings.Allowlist = append(settings.Allowlist, address)
	}
	return settings, nil
}

// renderListenerPrelude 生成 http 级的 geo 与 map 声明。
// nginx 要求 geo 与 map 必须位于 http 上下文，因此这些内容必须在 server 之前输出。
func renderListenerPrelude(listener orpDocument) (string, error) {
	id, err := resourceNumber(listener["id"])
	if err != nil || id < 1 {
		return "", errors.New("HTTP 监听 ID 无效")
	}
	mode := listenerMode(listener)
	var b strings.Builder
	switch mode {
	case listenerModeMaintenance:
		settings, err := listenerMaintenance(listener)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "  geo $orp_maint_allow_%d {\n    default 0;\n", id)
		for _, address := range settings.Allowlist {
			fmt.Fprintf(&b, "    %s 1;\n", address)
		}
		b.WriteString("  }\n")
		fmt.Fprintf(&b, "  map \"$orp_maint_allow_%d|$uri\" $orp_maint_block_%d {\n    default 1;\n    \"~^1[|]\" 0;\n    \"~^[01][|]/(__orp|health)\" 0;\n  }\n", id, id)
	case listenerModeObserve:
		// 观察模式只求值不拦截：黑名单命中记 1，白名单外的来源也记 1，
		// 两者都只写入响应头，由访问日志留痕。
		policy, _ := listener["ipPolicy"].(map[string]any)
		denies, _ := policy["denyList"].([]any)
		allows, _ := policy["allowList"].([]any)
		enabled := policy != nil && policy["enabled"] == true
		if !enabled || (len(denies) == 0 && len(allows) == 0) {
			return "", nil
		}
		whitelist := len(allows) > 0
		defaultValue := 0
		if whitelist {
			// 白名单语义：默认不在名单内，命中条目则视为通过。
			defaultValue = 1
		}
		fmt.Fprintf(&b, "  geo $orp_observe_%d {\n    default %d;\n", id, defaultValue)
		entries := denies
		flag := 1
		if whitelist {
			entries = allows
			flag = 0
		}
		for _, item := range entries {
			address := strings.TrimSpace(toString(item))
			if address == "" {
				continue
			}
			if net.ParseIP(address) == nil {
				if _, _, err := net.ParseCIDR(address); err != nil {
					return "", fmt.Errorf("IP 策略条目 %q 不是有效的 IP 或网段", address)
				}
			}
			fmt.Fprintf(&b, "    %s %d;\n", address, flag)
		}
		b.WriteString("  }\n")
	}
	if policy, err := listenerGeoPolicy(listener); err != nil {
		return "", err
	} else if policy.Enabled {
		b.WriteString(geoPolicyPrelude(id, policy))
	}
	if entries, err := listenerAPInventory(listener); err != nil {
		return "", err
	} else if len(entries) > 0 {
		b.WriteString(apiInventoryAllowMap(id, entries))
	}
	return b.String(), nil
}

// writeMaintenanceBlock 输出维护页与 Retry-After，业务路由另由 guard 统一拦截。
func writeMaintenanceBlock(b *strings.Builder, listener orpDocument, releaseID string, files map[string]string) error {
	id, err := resourceNumber(listener["id"])
	if err != nil || id < 1 {
		return errors.New("HTTP 监听 ID 无效")
	}
	settings, err := listenerMaintenance(listener)
	if err != nil {
		return err
	}
	page := settings.PageHTML
	if strings.TrimSpace(page) == "" {
		page = builtinMaintenancePage
	}
	page = renderMaintenancePage(page, listener, settings)
	files[fmt.Sprintf("maintenance-%d.html", id)] = page
	uri := fmt.Sprintf("/__orp_maintenance_%d", id)
	b.WriteString("    error_page 503 " + uri + ";\n")
	b.WriteString("    location = " + uri + " {\n      internal;\n      root /etc/openresty/generated/candidates/" + releaseID + ";\n")
	fmt.Fprintf(b, "      try_files /maintenance-%d.html =503;\n", id)
	fmt.Fprintf(b, "      add_header Retry-After %d always;\n", settings.RetryAfterSeconds)
	b.WriteString("      default_type text/html;\n    }\n")
	return nil
}

func maintenanceGuard(listener orpDocument) string {
	id, err := resourceNumber(listener["id"])
	if err != nil || id < 1 {
		return ""
	}
	return fmt.Sprintf("      if ($orp_maint_block_%d = 1) { return 503; }\n", id)
}

// renderDefaultServer 把同一端口上的无域名系统聚合成一个缺省 server。
// 只支持路由与 TLS：成员系统若启用了 IP 策略、维护模式或自定义错误页，
// 直接报错而不是静默降级，避免产出与配置语义不符的 server 块。
func renderDefaultServer(b *strings.Builder, members []orpDocument, releaseID string, certificates []orpDocument, files map[string]string, portOffset int) error {
	if len(members) == 0 {
		return nil
	}
	first := members[0]
	port, err := resourcePort(first["port"])
	if err != nil {
		return err
	}
	port, err = offsetReleasePort(port, portOffset)
	if err != nil {
		return err
	}
	tlsEnabled, certID := false, int64(0)
	for _, member := range members {
		mode := listenerMode(member)
		if mode == listenerModeMaintenance {
			return errors.New("同一端口的无域名系统暂不支持维护模式，请为该系统配置域名")
		}
		policy, _ := member["ipPolicy"].(map[string]any)
		if policy != nil && policy["enabled"] == true {
			return errors.New("同一端口的无域名系统暂不支持 IP 策略，请为该系统配置域名")
		}
		if raw, ok := member["errorPages"].(map[string]any); ok && len(raw) > 0 {
			return errors.New("同一端口的无域名系统暂不支持自定义错误页，请为该系统配置域名")
		}
		if member["tlsCertId"] != nil {
			tlsEnabled = true
			id, err := resourceNumber(member["tlsCertId"])
			if err != nil {
				return err
			}
			certID = id
		}
	}
	b.WriteString("  server {\n    listen " + port)
	if tlsEnabled {
		b.WriteString(" default_server ssl")
	} else {
		b.WriteString(" default_server")
	}
	b.WriteString(";\n    server_name _;\n")
	if tlsEnabled {
		written := false
		for _, cert := range certificates {
			id, err := resourceNumber(cert["id"])
			if err != nil || id != certID {
				continue
			}
			privateKey, err := orpOpen(toString(cert["privateKey"]))
			if err != nil {
				return err
			}
			files[fmt.Sprintf("cert-%d.pem", certID)] = toString(cert["certificate"])
			files[fmt.Sprintf("key-%d.pem", certID)] = privateKey
			b.WriteString(fmt.Sprintf("    ssl_certificate /etc/openresty/generated/candidates/%s/cert-%d.pem;\n", releaseID, certID))
			b.WriteString(fmt.Sprintf("    ssl_certificate_key /etc/openresty/generated/candidates/%s/key-%d.pem;\n", releaseID, certID))
			written = true
			break
		}
		if !written {
			return errors.New("缺省 server 引用的 TLS 证书不存在")
		}
	}
	for _, member := range members {
		id, err := resourceNumber(member["id"])
		if err != nil || id < 1 {
			return errors.New("HTTP 监听 ID 无效")
		}
		prefix := strings.TrimSpace(toString(member["mountPrefix"]))
		if prefix == "" {
			prefix = "/"
		}
		routes, _ := member["routes"].([]any)
		for _, value := range routes {
			route, _ := value.(map[string]any)
			if prefix != "/" {
				if match := toString(route["matchType"]); match != "" && match != "prefix" && match != "=" {
					return errors.New("挂载前缀不为根时，正则匹配的路由无法拼接前缀")
				}
				route = withMountPrefix(route, prefix)
			}
			if err := renderLocation(b, route, id, ""); err != nil {
				return err
			}
		}
	}
	b.WriteString("  }\n")
	return nil
}

const builtinMaintenancePage = "<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\"><title>维护中</title></head><body><h1>系统维护中</h1><p>请稍后重试。</p></body></html>"
