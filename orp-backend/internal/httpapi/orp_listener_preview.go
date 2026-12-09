package httpapi

import (
	"net/http"
	"strconv"
	"strings"
)

// orpListenerPreview 只读预览平台为某个站点生成的 nginx 片段。
// 标准视图改表单，专家视图看的是同一份配置渲染后的结果，用于核对与排查。
func (s *Server) orpListenerPreview(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requirePermission(w, r, "orp:read")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		orpFailure(w, 400, "站点 ID 无效")
		return
	}
	listeners, err := s.orpLoad(r.Context(), "http-listeners")
	if err != nil {
		orpFailure(w, 500, "读取站点失败")
		return
	}
	var listener orpDocument
	for _, item := range listeners {
		if value, _ := resourceNumber(item["id"]); value == id {
			listener = item
			break
		}
	}
	if listener == nil {
		orpFailure(w, 404, "站点不存在")
		return
	}
	roles, err := s.accountRoles(r, actor)
	if err != nil {
		orpFailure(w, 500, "读取权限失败")
		return
	}
	centerID, _ := resourceNumber(listener["centerId"])
	if !accountHasCenterPermission(roles, "orp:read", strconv.FormatInt(centerID, 10)) {
		orpFailure(w, 403, "无权查看该站点所属中心")
		return
	}
	certificates, err := s.orpLoad(r.Context(), "certificates")
	if err != nil {
		orpFailure(w, 500, "读取证书失败")
		return
	}
	profiles, err := s.orpLoad(r.Context(), "rate-profiles")
	if err != nil {
		orpFailure(w, 500, "读取限流档位失败")
		return
	}
	prelude, err := renderListenerPrelude(listener)
	if err != nil {
		orpFailure(w, 409, err.Error())
		return
	}
	var server strings.Builder
	files := map[string]string{}
	if err := renderHTTPServer(&server, listener, "00000000-0000-4000-8000-000000000000", certificates, map[string]string{}, files, profiles, 0); err != nil {
		orpFailure(w, 409, err.Error())
		return
	}
	routes, _ := listener["routes"].([]any)
	block := server.String()
	orpReply(w, 200, map[string]any{
		"config":      prelude + block,
		"directives":  listener["directives"],
		"domain":      toString(listener["domain"]),
		"files":       sortedReleaseFiles(files),
		"httpPrelude": prelude,
		"mode":        listenerMode(listener),
		"routeCount":  len(routes),
		"serverBlock": block,
	})
}
