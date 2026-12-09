package httpapi

import (
	"strings"
	"testing"
)

func renderModeConfig(t *testing.T, mode string) string {
	t.Helper()
	listener := orpDocument{
		"id":           float64(7),
		"domain":       "mode.local",
		"port":         float64(8080),
		"mode":         mode,
		"mountPrefix":  "/",
		"routes":       []any{},
		"accessWindows": []any{map[string]any{"days": []any{float64(1), float64(2)}, "start": "09:00", "end": "18:00"}},
	}
	var b strings.Builder
	files := map[string]string{}
	if err := renderHTTPServer(&b, listener, "release-test", nil, map[string]string{}, files, nil, 0); err != nil {
		t.Fatalf("render %s: %v", mode, err)
	}
	return b.String()
}

func TestSiteModeRender(t *testing.T) {
	protect := renderModeConfig(t, "protect")
	if !strings.Contains(protect, "access_by_lua_block") || !strings.Contains(protect, "ngx.exit(403)") {
		t.Fatalf("protect 缺少时段守卫: %s", protect)
	}
	observe := renderModeConfig(t, "observe")
	if strings.Contains(observe, "ngx.exit(403)") || !strings.Contains(observe, "X-ORP-Would-Block-Window") {
		t.Fatalf("observe 不应阻断且要标记: %s", observe)
	}
	maintenance := renderModeConfig(t, "maintenance")
	if !strings.Contains(maintenance, "error_page 503") {
		t.Fatalf("maintenance 缺少维护页: %s", maintenance)
	}
}
