package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

// 专家接管：由专家视图直接维护站点的 server 级指令，并把站点标记为"已接管"。
// 标准视图保存时会原样带回这些指令，不会覆盖专家写的配置。

const (
	maxExpertDirectives    = 50
	maxExpertDirectiveSize = 2000
)

func (s *Server) orpListenerExpertUpdate(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.orpIdentity(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		orpFailure(w, 400, "站点 ID 无效")
		return
	}
	body, ok := orpBody(w, r)
	if !ok {
		return
	}
	items, _ := body["directives"].([]any)
	if len(items) > maxExpertDirectives {
		orpFailure(w, 400, "站点指令最多 50 条")
		return
	}
	directives := make([]any, 0, len(items))
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		if item == nil {
			orpFailure(w, 400, "指令格式无效")
			return
		}
		name := toString(item["name"])
		if !nginxName.MatchString(name) {
			orpFailure(w, 400, "指令名只能以字母或下划线开头，可含数字与连字符")
			return
		}
		value, err := safeNginxDirective(toString(item["value"]))
		if err != nil || len(value) > maxExpertDirectiveSize {
			orpFailure(w, 400, "指令值含有不允许的字符或过长")
			return
		}
		directives = append(directives, map[string]any{"name": name, "value": value})
	}

	roles, err := s.accountRoles(r, actor)
	if err != nil {
		orpFailure(w, 500, "读取权限失败")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		orpFailure(w, 500, "无法创建事务")
		return
	}
	defer tx.Rollback()
	var previous []byte
	if err := tx.QueryRowContext(r.Context(), "SELECT document FROM orp_resource WHERE kind='http-listeners' AND id=? FOR UPDATE", id).Scan(&previous); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			orpFailure(w, 404, "站点不存在")
		} else {
			orpFailure(w, 500, "读取站点失败")
		}
		return
	}
	var document orpDocument
	if err := json.Unmarshal(previous, &document); err != nil {
		orpFailure(w, 500, "站点数据损坏")
		return
	}
	centerID, _ := resourceNumber(document["centerId"])
	if !accountHasCenterPermission(roles, "orp:config:write", strconv.FormatInt(centerID, 10)) {
		orpFailure(w, 403, "当前角色无权修改该站点")
		return
	}
	document["directives"] = directives
	managed := document["expertManaged"] == true
	if value, exists := body["expertManaged"]; exists {
		managed = value == true
	}
	document["expertManaged"] = managed
	if err := s.orpValidate(r.Context(), "http-listeners", id, document); err != nil {
		orpFailure(w, 409, err.Error())
		return
	}
	updated, _ := json.Marshal(document)
	if _, err := tx.ExecContext(r.Context(), "UPDATE orp_resource SET document=? WHERE kind='http-listeners' AND id=?", updated, id); err != nil {
		orpFailure(w, 500, "保存站点指令失败")
		return
	}
	if err := orpAudit(r.Context(), tx, actor, "update", "http-listeners", id, previous, updated, orpClientIP(r)); err != nil {
		orpFailure(w, 500, "记录审计失败")
		return
	}
	if err := tx.Commit(); err != nil {
		orpFailure(w, 500, "提交站点指令失败")
		return
	}
	orpReply(w, 200, orpPresented("http-listeners", id, document))
}
