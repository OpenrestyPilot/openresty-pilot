package httpapi

import (
	"strings"
	"testing"
)

func TestJoinMountPrefix(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		path   string
		want   string
	}{
		{name: "根前缀保持原路径", prefix: "/", path: "/v1/orders", want: "/v1/orders"},
		{name: "空前缀保持原路径", prefix: "", path: "/v1/orders", want: "/v1/orders"},
		{name: "前缀加路径", prefix: "/api", path: "/v1/orders", want: "/api/v1/orders"},
		{name: "前缀加根路径", prefix: "/api", path: "/", want: "/api"},
		{name: "路径缺前导斜杠时补齐", prefix: "/api", path: "v1", want: "/api/v1"},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := joinMountPrefix(item.prefix, item.path); got != item.want {
				t.Fatalf("拼接结果不符：期望 %q，实际 %q", item.want, got)
			}
		})
	}
}

func TestRouteCoversEntry(t *testing.T) {
	cases := []struct {
		name      string
		routePath string
		entryPath string
		matchType string
		want      bool
	}{
		{name: "根路由覆盖全部", routePath: "/", entryPath: "/v9/orders", matchType: "PREFIX", want: true},
		{name: "前缀覆盖子路径", routePath: "/v1", entryPath: "/v1/orders", matchType: "PREFIX", want: true},
		{name: "同路径覆盖", routePath: "/v1", entryPath: "/v1", matchType: "PREFIX", want: true},
		{name: "不同分支不覆盖", routePath: "/v1", entryPath: "/v2", matchType: "PREFIX", want: false},
		{name: "前缀相同但非同段不覆盖", routePath: "/v1", entryPath: "/v10", matchType: "PREFIX", want: false},
		{name: "精确匹配只覆盖同路径", routePath: "/v1", entryPath: "/v1/orders", matchType: "EXACT", want: false},
		{name: "精确匹配同路径", routePath: "/v1", entryPath: "/v1", matchType: "EXACT", want: true},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := routeCoversEntry(item.routePath, item.entryPath, item.matchType); got != item.want {
				t.Fatalf("覆盖判定不符：期望 %v，实际 %v", item.want, got)
			}
		})
	}
}

func TestNormalizeAPIPath(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "正常路径", input: "/v1/orders", want: "/v1/orders"},
		{name: "去掉尾斜杠", input: "/v1/orders/", want: "/v1/orders"},
		{name: "根路径", input: "/", want: "/"},
		{name: "缺前导斜杠", input: "v1/orders", wantErr: true},
		{name: "含占位符花括号", input: "/v1/{id}", wantErr: true},
		{name: "含分号", input: "/v1;a", wantErr: true},
		{name: "空路径", input: "  ", wantErr: true},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			got, err := normalizeAPIPath(item.input)
			if item.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("未预期报错: %v", err)
			}
			if got != item.want {
				t.Fatalf("规范化结果不符：期望 %q，实际 %q", item.want, got)
			}
		})
	}
}

func TestValidateSystemAPIInput(t *testing.T) {
	enabled := true
	input := systemAPIInput{SystemID: 3, Method: " get ", Path: "/v1/orders/", MatchType: "", Summary: " 下单 ", Enabled: &enabled}
	if err := validateSystemAPIInput(&input); err != nil {
		t.Fatalf("未预期报错: %v", err)
	}
	if input.Method != "GET" || input.Path != "/v1/orders" || input.MatchType != "PREFIX" || input.Summary != "下单" {
		t.Fatalf("归一结果不符: %+v", input)
	}
	if err := validateSystemAPIInput(&systemAPIInput{SystemID: 3, Method: "TRACE", Path: "/x", Summary: "x"}); err == nil {
		t.Fatal("非法 HTTP 方法应当被拒绝")
	}
	if err := validateSystemAPIInput(&systemAPIInput{SystemID: 3, Method: "GET", Path: "/x", Summary: "  "}); err == nil {
		t.Fatal("缺少说明应当被拒绝")
	}
	if err := validateSystemAPIInput(&systemAPIInput{SystemID: 0, Method: "GET", Path: "/x", Summary: "x"}); err == nil {
		t.Fatal("缺少系统应当被拒绝")
	}
	if err := validateSystemAPIInput(&systemAPIInput{SystemID: 3, Method: "GET", Path: "/x", MatchType: "REGEX", Summary: "x"}); err == nil {
		t.Fatal("非法匹配方式应当被拒绝")
	}
}

func TestRenderReleaseAppliesMountPrefix(t *testing.T) {
	resources := map[string][]orpDocument{
		"http-listeners": {{
			"id":          int64(12),
			"domain":      "release.local",
			"port":        float64(18082),
			"mountPrefix": "/api",
			"routes": []any{
				map[string]any{"path": "/v1", "type": "direct", "returnCode": float64(200), "returnBody": "ok"},
			},
		}},
	}
	release, err := renderRelease(2, "00000000-0000-4000-8000-000000000002", resources, map[string]any{})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(release.Config, "location /api/v1") {
		t.Fatalf("挂载前缀未参与拼接，实际配置：\n%s", release.Config)
	}
}
