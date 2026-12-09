package httpapi

import (
	"strings"
	"testing"
)

func renderSingleListener(t *testing.T, listener orpDocument) orpRelease {
	t.Helper()
	release, err := renderRelease(2, "00000000-0000-4000-8000-000000000003", map[string][]orpDocument{
		"http-listeners": {listener},
	}, map[string]any{})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	return release
}

func TestRenderMaintenanceMode(t *testing.T) {
	release := renderSingleListener(t, orpDocument{
		"id":     int64(12),
		"domain": "release.local",
		"port":   float64(18082),
		"mode":   "maintenance",
		"maintenance": map[string]any{
			"retryAfterSec": float64(30),
			"pageHtml":      "<html>维护</html>",
			"allowlist":     []any{"192.0.2.10", "198.51.100.0/24"},
		},
		"routes": []any{map[string]any{"path": "/v1", "type": "direct", "returnCode": float64(200), "returnBody": "ok"}},
	})
	if !strings.Contains(release.Config, "geo $orp_maint_allow_12") {
		t.Fatalf("缺少维护白名单 geo 声明：\n%s", release.Config)
	}
	if !strings.Contains(release.Config, "if ($orp_maint_block_12 = 1) { return 503; }") {
		t.Fatalf("业务路由缺少维护拦截：\n%s", release.Config)
	}
	if !strings.Contains(release.Config, "error_page 503 /__orp_maintenance_12") {
		t.Fatalf("缺少维护页映射：\n%s", release.Config)
	}
	if !strings.Contains(release.Config, "add_header Retry-After 30 always") {
		t.Fatalf("缺少 Retry-After：\n%s", release.Config)
	}
	if release.Files["maintenance-12.html"] != "<html>维护</html>" {
		t.Fatalf("维护页未进入候选包: %v", release.Files)
	}
}

func TestRenderObserveModeSkipsDeny(t *testing.T) {
	release := renderSingleListener(t, orpDocument{
		"id":     int64(13),
		"domain": "release.local",
		"port":   float64(18083),
		"mode":   "observe",
		"ipPolicy": map[string]any{
			"enabled":  true,
			"priority": "deny-first",
			"denyList": []any{"192.0.2.10"},
		},
		"routes": []any{map[string]any{"path": "/", "type": "direct", "returnCode": float64(200), "returnBody": "ok"}},
	})
	if strings.Contains(release.Config, "deny 192.0.2.10;") {
		t.Fatalf("观察模式不应输出拦截指令：\n%s", release.Config)
	}
	if !strings.Contains(release.Config, "X-ORP-Would-Block $orp_observe_13") {
		t.Fatalf("观察模式应标注命中来源：\n%s", release.Config)
	}
	if !strings.Contains(release.Config, "geo $orp_observe_13") {
		t.Fatalf("观察模式应有求值用的 geo 声明：\n%s", release.Config)
	}
}

func TestRenderPortAggregatesDomainlessSystems(t *testing.T) {
	release, err := renderRelease(2, "00000000-0000-4000-8000-000000000004", map[string][]orpDocument{
		"http-listeners": {
			{
				"id": int64(21), "port": float64(8080), "mountPrefix": "/api",
				"routes": []any{map[string]any{"path": "/v1", "type": "direct", "returnCode": float64(200), "returnBody": "a"}},
			},
			{
				"id": int64(22), "port": float64(8080), "mountPrefix": "/admin",
				"routes": []any{map[string]any{"path": "/", "type": "direct", "returnCode": float64(200), "returnBody": "b"}},
			},
		},
	}, map[string]any{})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Count(release.Config, "listen 8080") != 1 {
		t.Fatalf("同端口应只生成一个 server 块：\n%s", release.Config)
	}
	if !strings.Contains(release.Config, "listen 8080 default_server;") {
		t.Fatalf("聚合结果缺少 default_server：\n%s", release.Config)
	}
	if !strings.Contains(release.Config, "location /api/v1") || !strings.Contains(release.Config, "location /admin") {
		t.Fatalf("两个系统的路由未进入同一个 server：\n%s", release.Config)
	}
}

func TestRenderPortRejectsDomainlessMaintenance(t *testing.T) {
	_, err := renderRelease(2, "00000000-0000-4000-8000-000000000005", map[string][]orpDocument{
		"http-listeners": {
			{"id": int64(23), "port": float64(8081), "mountPrefix": "/api", "mode": "maintenance"},
		},
	}, map[string]any{})
	if err == nil {
		t.Fatal("同端口无域名系统使用维护模式时应报错，而不是静默降级")
	}
}
