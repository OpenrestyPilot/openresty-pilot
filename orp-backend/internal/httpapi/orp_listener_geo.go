package httpapi

import (
	"fmt"
	"regexp"
	"strings"
)

// 站点级地理位置策略：按国家/地区放行或拦截。
// 依赖节点 OpenResty 的 geoip2 模块与国家库；未启用 geoip2 的环境不允许开启，
// 避免发布出无法通过 nginx -t 的配置。

const (
	geoIPCountryDB  = "/etc/openresty/geoip/GeoLite2-Country.mmdb"
	maxGeoCountries = 200
)

var geoCountryCode = regexp.MustCompile(`^[A-Z]{2}$`)

type geoPolicy struct {
	Countries []string
	Enabled   bool
	Mode      string
}

func listenerGeoPolicy(listener orpDocument) (geoPolicy, error) {
	policy := geoPolicy{Mode: "deny"}
	raw, _ := listener["geoPolicy"].(map[string]any)
	if raw == nil || raw["enabled"] != true {
		return geoPolicy{}, nil
	}
	policy.Enabled = true
	if mode := strings.ToLower(strings.TrimSpace(toString(raw["mode"]))); mode == "allow" {
		policy.Mode = "allow"
	}
	items, _ := raw["countries"].([]any)
	seen := map[string]bool{}
	for _, item := range items {
		code := strings.ToUpper(strings.TrimSpace(toString(item)))
		if code == "" {
			continue
		}
		if !geoCountryCode.MatchString(code) {
			return policy, fmt.Errorf("地理位置策略里的国家代码 %q 无效：需为两位字母代码，如 CN", code)
		}
		if !seen[code] {
			seen[code] = true
			policy.Countries = append(policy.Countries, code)
		}
	}
	if len(policy.Countries) == 0 {
		return policy, fmt.Errorf("开启地理位置策略后至少要选择一个国家/地区")
	}
	if len(policy.Countries) > maxGeoCountries {
		return policy, fmt.Errorf("地理位置策略最多支持 %d 个国家/地区", maxGeoCountries)
	}
	return policy, nil
}

// geoIP2Declaration 输出 http 级的 geoip2 声明，整份配置只写一次。
func geoIP2Declaration() string {
	return "  geoip2 " + geoIPCountryDB + " {\n    auto_reload 5m;\n    $geoip2_country_code country iso_code;\n  }\n"
}

// needsGeoIP2 判断这份发布内容是否需要 geoip2 模块。
func needsGeoIP2(listeners []orpDocument) bool {
	for _, listener := range listeners {
		if policy, err := listenerGeoPolicy(listener); err == nil && policy.Enabled {
			return true
		}
	}
	return false
}

// geoPolicyPrelude 生成命中表：allow 模式下默认拦截（1），命中名单放行（0）。
func geoPolicyPrelude(listenerID int64, policy geoPolicy) string {
	var b strings.Builder
	defaultValue := 0
	if policy.Mode == "allow" {
		defaultValue = 1
	}
	fmt.Fprintf(&b, "  map $geoip2_country_code $orp_geo_block_%d {\n    default %d;\n", listenerID, defaultValue)
	flag := 1
	if policy.Mode == "allow" {
		flag = 0
	}
	for _, code := range policy.Countries {
		fmt.Fprintf(&b, "    %s %d;\n", code, flag)
	}
	b.WriteString("  }\n")
	return b.String()
}
