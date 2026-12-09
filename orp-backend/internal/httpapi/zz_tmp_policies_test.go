package httpapi

import (
	"strings"
	"testing"
)

func TestSiteRateLimitRendersDefaultAndRouteOverride(t *testing.T) {
	resources := map[string][]orpDocument{
		"http-listeners": {{
			"id": int64(7), "domain": "rate.local", "port": float64(8080),
			"rateLimit": map[string]any{"enabled": true, "ratePerSecond": float64(10), "burst": float64(20)},
			"routes": []any{
				map[string]any{"id": float64(1), "path": "/plain", "type": "direct", "returnCode": float64(200)},
				map[string]any{"id": float64(2), "path": "/own", "type": "direct", "returnCode": float64(200), "rateLimitEnabled": true, "ratePerSecond": float64(50), "rateLimitBurst": float64(5)},
			},
		}},
	}
	release, err := renderRelease(2, "00000000-0000-4000-8000-000000000010", resources, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(release.Config, "limit_req_zone $binary_remote_addr zone=orp_site_rate_7:10m rate=10r/s;") {
		t.Fatalf("缺少站点级限流 zone:\n%s", release.Config)
	}
	plain := section(release.Config, "location /plain", "}")
	if !strings.Contains(plain, "limit_req zone=orp_site_rate_7 burst=20;") {
		t.Fatalf("普通路径应继承站点默认限流:\n%s", plain)
	}
	own := section(release.Config, "location /own", "}")
	if strings.Contains(own, "orp_site_rate_7") {
		t.Fatalf("路径自带限流时不应再叠加站点默认:\n%s", own)
	}
	if !strings.Contains(own, "limit_req zone=orp_rate_7_2") {
		t.Fatalf("路径自带限流未生效:\n%s", own)
	}
}

func TestAPIInventoryEnforcesAndObserves(t *testing.T) {
	base := map[string]any{
		"id": int64(9), "domain": "api.local", "port": float64(8080),
		"routes":         []any{map[string]any{"id": float64(1), "path": "/", "type": "direct", "returnCode": float64(200)}},
		"apiInventory":   map[string]any{"enabled": true, "entries": []any{map[string]any{"method": "GET", "path": "/orders", "matchType": "PREFIX"}}},
	}
	listener := orpDocument{}
	for k, v := range base {
		listener[k] = v
	}
	listener["mode"] = "protect"
	release, err := renderRelease(2, "00000000-0000-4000-8000-000000000011", map[string][]orpDocument{"http-listeners": {listener}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`map "$request_method:$uri" $orp_api_allow_9 {`,
		`"~^GET:/orders(/|$)" 1;`,
		"if ($orp_api_allow_9 = 0) { return 403; }",
	} {
		if !strings.Contains(release.Config, want) {
			t.Fatalf("缺少 %q:\n%s", want, release.Config)
		}
	}
	if strings.Contains(release.Config, "X-ORP-API-Allow") {
		t.Fatal("拦截模式不应输出观察头")
	}
	listener["mode"] = "observe"
	release, err = renderRelease(2, "00000000-0000-4000-8000-000000000012", map[string][]orpDocument{"http-listeners": {listener}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(release.Config, "add_header X-ORP-API-Allow $orp_api_allow_9 always;") {
		t.Fatalf("观察模式应只加响应头:\n%s", release.Config)
	}
	if strings.Contains(release.Config, "return 403;") {
		t.Fatal("观察模式不应拒绝请求")
	}
}

func TestValidateListenerPolicies(t *testing.T) {
	cases := []struct {
		name string
		doc  orpDocument
	}{
		{"空名单", orpDocument{"apiInventory": map[string]any{"enabled": true, "entries": []any{}}}},
		{"非法路径", orpDocument{"apiInventory": map[string]any{"enabled": true, "entries": []any{map[string]any{"path": "orders"}}}}},
		{"非法方法", orpDocument{"apiInventory": map[string]any{"enabled": true, "entries": []any{map[string]any{"method": "TRACE", "path": "/x"}}}}},
		{"重复条目", orpDocument{"apiInventory": map[string]any{"enabled": true, "entries": []any{map[string]any{"method": "GET", "path": "/x"}, map[string]any{"method": "GET", "path": "/x"}}}}},
		{"限流非法", orpDocument{"rateLimit": map[string]any{"enabled": true, "ratePerSecond": float64(0)}}},
	}
	for _, c := range cases {
		if err := validateListenerPolicies(c.doc); err == nil {
			t.Fatalf("%s 应被拒绝", c.name)
		}
	}
	ok := orpDocument{
		"routes":       []any{map[string]any{"id": float64(1), "path": "/"}},
		"rateLimit":    map[string]any{"enabled": true, "ratePerSecond": float64(10), "burst": float64(5)},
		"apiInventory": map[string]any{"enabled": true, "entries": []any{map[string]any{"method": "GET", "path": "/orders", "matchType": "EXACT"}}},
	}
	if err := validateListenerPolicies(ok); err != nil {
		t.Fatalf("合法配置应通过: %v", err)
	}
	if has, err := listenerHasRestriction(ok); err != nil || !has {
		t.Fatalf("API 名单应被视为一种限制: has=%v err=%v", has, err)
	}
}

// section 取出以 start 开头、以 end 结尾的最小片段，用于局部断言。
func section(text, start, end string) string {
	i := strings.Index(text, start)
	if i < 0 {
		return ""
	}
	rest := text[i:]
	j := strings.Index(rest, end)
	if j < 0 {
		return rest
	}
	return rest[:j+len(end)]
}
