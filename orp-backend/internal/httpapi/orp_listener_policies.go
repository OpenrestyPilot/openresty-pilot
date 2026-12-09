package httpapi

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// 站点级（server 级）策略：限流默认值与 API 名单。
// 路由级配置仍然可用，语义是"覆盖站点默认值"，保证存量站点行为不变。

const (
	maxAPInventoryEntries = 500
	maxAPInventoryPathLen = 512
)

var apiInventoryPathPattern = regexp.MustCompile(`^/[A-Za-z0-9._~/%*:@+-]*$`)

var apiInventoryMethods = map[string]bool{
	"ANY": true, "GET": true, "HEAD": true, "POST": true,
	"PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true,
}

// listenerRateLimit 读取站点默认限流；引用档位时以档位为准，未启用时返回 0。
func listenerRateLimit(listener orpDocument, profiles []orpDocument) (ratePerSecond, burst int64, nodelay bool, err error) {
	raw, _ := listener["rateLimit"].(map[string]any)
	if raw == nil || raw["enabled"] != true {
		return 0, 0, false, nil
	}
	if profileID, idErr := resourceNumber(raw["profileId"]); idErr == nil && profileID > 0 {
		for _, profile := range profiles {
			if id, _ := resourceNumber(profile["id"]); id != profileID {
				continue
			}
			ratePerSecond, err = rateLimitValue(profile["ratePerSecond"], 1, 100000)
			if err != nil {
				return 0, 0, false, errors.New("限流档位的每秒请求数无效")
			}
			burst, err = rateLimitValue(profile["burst"], 0, 1000000)
			if err != nil {
				return 0, 0, false, errors.New("限流档位的突发请求数无效")
			}
			return ratePerSecond, burst, profile["nodelay"] == true, nil
		}
		return 0, 0, false, errors.New("站点引用的限流档位不存在")
	}
	ratePerSecond, err = rateLimitValue(raw["ratePerSecond"], 1, 100000)
	if err != nil {
		return 0, 0, false, errors.New("站点限流 ratePerSecond 必须是 1 到 100000 的整数")
	}
	burst, err = rateLimitValue(raw["burst"], 0, 1000000)
	if err != nil {
		return 0, 0, false, errors.New("站点限流 burst 必须是 0 到 1000000 的整数")
	}
	return ratePerSecond, burst, raw["nodelay"] == true, nil
}

type apiInventoryEntry struct {
	Method    string
	Path      string
	MatchType string
}

// listenerAPInventory 读取站点 API 名单；未启用时返回 nil。
func listenerAPInventory(listener orpDocument) ([]apiInventoryEntry, error) {
	raw, _ := listener["apiInventory"].(map[string]any)
	if raw == nil || raw["enabled"] != true {
		return nil, nil
	}
	items, _ := raw["entries"].([]any)
	if len(items) == 0 {
		return nil, errors.New("开启 API 名单后至少要登记一条接口")
	}
	if len(items) > maxAPInventoryEntries {
		return nil, fmt.Errorf("API 名单最多 %d 条", maxAPInventoryEntries)
	}
	entries := make([]apiInventoryEntry, 0, len(items))
	seen := map[string]bool{}
	for _, value := range items {
		item, ok := value.(map[string]any)
		if !ok {
			return nil, errors.New("API 名单条目格式无效")
		}
		method := strings.ToUpper(strings.TrimSpace(toString(item["method"])))
		if method == "" {
			method = "ANY"
		}
		if !apiInventoryMethods[method] {
			return nil, fmt.Errorf("API 名单条目 %q 的请求方法不支持", toString(item["path"]))
		}
		path := strings.TrimSpace(toString(item["path"]))
		if !apiInventoryPathPattern.MatchString(path) || len(path) > maxAPInventoryPathLen {
			return nil, fmt.Errorf("API 名单路径 %q 无效：需以 / 开头且只包含路径字符", path)
		}
		matchType := strings.ToUpper(strings.TrimSpace(toString(item["matchType"])))
		if matchType == "" {
			matchType = "PREFIX"
		}
		if matchType != "EXACT" && matchType != "PREFIX" {
			return nil, errors.New("API 名单匹配方式只支持 EXACT 或 PREFIX")
		}
		key := method + "|" + path + "|" + matchType
		if seen[key] {
			return nil, fmt.Errorf("API 名单条目 %s %s 重复", method, path)
		}
		seen[key] = true
		entries = append(entries, apiInventoryEntry{Method: method, Path: path, MatchType: matchType})
	}
	return entries, nil
}

// validateListenerPolicies 校验站点级限流与 API 名单配置。
func validateListenerPolicies(listener orpDocument) error {
	// 引用限流档位时数值由档位提供，存在性在 orpValidate 里查库校验；
	// 只有自定义数值才在这里校验范围。
	if raw, ok := listener["rateLimit"].(map[string]any); ok && raw["enabled"] == true {
		if profileID, idErr := resourceNumber(raw["profileId"]); idErr != nil || profileID == 0 {
			if _, _, _, err := listenerRateLimit(listener, nil); err != nil {
				return err
			}
		}
	}
	entries, err := listenerAPInventory(listener)
	if err != nil {
		return err
	}
	if entries != nil {
		routes, _ := listener["routes"].([]any)
		if len(routes) == 0 {
			return errors.New("开启 API 名单后站点至少要有一条路由，否则所有请求都会被拒绝")
		}
	}
	return nil
}

// siteRateLimitDirective 生成 server 块内的默认限流指令；未启用时返回空串。
func siteRateLimitDirective(listener orpDocument, listenerID int64, profiles []orpDocument) (string, error) {
	ratePerSecond, burst, nodelay, err := listenerRateLimit(listener, profiles)
	if err != nil || ratePerSecond == 0 {
		return "", err
	}
	line := fmt.Sprintf("      limit_req zone=orp_site_rate_%d", listenerID)
	if burst > 0 {
		line += fmt.Sprintf(" burst=%d", burst)
	}
	if nodelay {
		line += " nodelay"
	}
	return line + ";\n", nil
}

// apiInventoryAllowMap 生成 http 级的名单匹配表：
// 命中名单记 1，未命中记 0；平台内部路径始终放行。
func apiInventoryAllowMap(listenerID int64, entries []apiInventoryEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  map \"$request_method:$uri\" $orp_api_allow_%d {\n    default 0;\n", listenerID)
	b.WriteString("    \"~^[A-Z]+:/(__orp|health)(/|$)\" 1;\n")
	methodPrefix := ""
	for _, entry := range entries {
		if entry.Method != "ANY" {
			methodPrefix = entry.Method
		}
		quoted := regexp.QuoteMeta(entry.Path)
		var pattern string
		if entry.Method == "ANY" {
			if entry.MatchType == "EXACT" {
				pattern = fmt.Sprintf("~^[A-Z]+:%s$", quoted)
			} else {
				pattern = fmt.Sprintf("~^[A-Z]+:%s(/|$)", quoted)
			}
		} else {
			if entry.MatchType == "EXACT" {
				pattern = fmt.Sprintf("%s:%s", methodPrefix, entry.Path)
			} else {
				pattern = fmt.Sprintf("~^%s:%s(/|$)", methodPrefix, quoted)
			}
		}
		fmt.Fprintf(&b, "    %q 1;\n", pattern)
	}
	b.WriteString("  }\n")
	return b.String()
}
