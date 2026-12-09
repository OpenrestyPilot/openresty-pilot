package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 系统的 API 名单：按方法加路径登记系统对外承诺的接口。
// 名单是台账，路由规则通过 inventoryId 引用条目；名单本身不决定转发。
const systemAPIAuditKind = "system-apis"

var systemAPIAllowedMethods = map[string]bool{
	"ANY": true, "GET": true, "HEAD": true, "POST": true,
	"PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true,
}

type systemAPIInput struct {
	SystemID  int64  `json:"systemId"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	MatchType string `json:"matchType"`
	Summary   string `json:"summary"`
	BizGroup  string `json:"bizGroup"`
	Enabled   *bool  `json:"enabled"`
}

type systemAPIRow struct {
	ID        int64
	CenterID  int64
	SystemID  int64
	Method    string
	Path      string
	MatchType string
	Summary   string
	BizGroup  string
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type systemAPIView struct {
	ID         int64   `json:"id"`
	CenterID   int64   `json:"centerId"`
	SystemID   int64   `json:"systemId"`
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	MatchType  string  `json:"matchType"`
	Summary    string  `json:"summary"`
	BizGroup   string  `json:"bizGroup"`
	Enabled    bool    `json:"enabled"`
	Referenced bool    `json:"referenced"`
	RouteIDs   []int64 `json:"routeIds"`
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
}

func (s *Server) orpSystemAPIsList(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.orpIdentity(w, r)
	if !ok {
		return
	}
	systemID, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("systemId")), 10, 64)
	if err != nil || systemID < 1 {
		orpFailure(w, 400, "systemId 必须是有效的系统 ID")
		return
	}
	if !s.orpSystemAccessible(w, r, actor, systemID) {
		return
	}
	entries, err := s.orpLoadSystemAPIs(r.Context(), systemID)
	if err != nil {
		orpFailure(w, 500, "读取 API 名单失败")
		return
	}
	routes, err := s.orpListenerRoutes(r.Context(), systemID)
	if err != nil {
		orpFailure(w, 500, "读取系统路由失败")
		return
	}
	references := map[int64][]int64{}
	for _, route := range routes {
		id, ok := route["inventoryId"].(float64)
		if !ok || id <= 0 {
			continue
		}
		routeID, _ := route["id"].(float64)
		references[int64(id)] = append(references[int64(id)], int64(routeID))
	}
	views := make([]systemAPIView, 0, len(entries))
	for _, entry := range entries {
		routeIDs := references[entry.ID]
		if routeIDs == nil {
			routeIDs = []int64{}
		}
		views = append(views, systemAPIView{
			ID: entry.ID, CenterID: entry.CenterID, SystemID: entry.SystemID,
			Method: entry.Method, Path: entry.Path, MatchType: entry.MatchType,
			Summary: entry.Summary, BizGroup: entry.BizGroup, Enabled: entry.Enabled,
			Referenced: len(routeIDs) > 0, RouteIDs: routeIDs,
			CreatedAt: entry.CreatedAt.Format("2006-01-02 15:04:05"),
			UpdatedAt: entry.UpdatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	orpReply(w, 200, views)
}

func (s *Server) orpSystemAPICreate(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.orpIdentity(w, r)
	if !ok {
		return
	}
	var input systemAPIInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		orpFailure(w, 400, "请求内容不是有效的 JSON 对象")
		return
	}
	if err := validateSystemAPIInput(&input); err != nil {
		orpFailure(w, 400, err.Error())
		return
	}
	centerID, ok := s.orpSystemCenter(w, r, actor, input.SystemID)
	if !ok {
		return
	}
	id, err := s.orpWriteSystemAPI(r, actor, 0, centerID, input)
	if err != nil {
		orpFailure(w, systemAPIFailureStatus(err), err.Error())
		return
	}
	orpReply(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) orpSystemAPIUpdate(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.orpIdentity(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		orpFailure(w, 400, "无效的名单条目 ID")
		return
	}
	var input systemAPIInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		orpFailure(w, 400, "请求内容不是有效的 JSON 对象")
		return
	}
	existing, err := s.orpSystemAPI(r.Context(), id)
	if err != nil {
		orpFailure(w, 404, "名单条目不存在")
		return
	}
	if input.SystemID == 0 {
		input.SystemID = existing.SystemID
	}
	if input.SystemID != existing.SystemID {
		orpFailure(w, 400, "名单条目不能变更所属系统")
		return
	}
	if err := validateSystemAPIInput(&input); err != nil {
		orpFailure(w, 400, err.Error())
		return
	}
	centerID, ok := s.orpSystemCenter(w, r, actor, input.SystemID)
	if !ok {
		return
	}
	if centerID != existing.CenterID {
		orpFailure(w, 409, "名单条目所属中心与系统不一致")
		return
	}
	if _, err := s.orpWriteSystemAPI(r, actor, id, centerID, input); err != nil {
		orpFailure(w, systemAPIFailureStatus(err), err.Error())
		return
	}
	orpReply(w, 200, map[string]any{"ok": true})
}

func (s *Server) orpSystemAPIDelete(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.orpIdentity(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		orpFailure(w, 400, "无效的名单条目 ID")
		return
	}
	existing, err := s.orpSystemAPI(r.Context(), id)
	if err != nil {
		orpFailure(w, 404, "名单条目不存在")
		return
	}
	if !s.orpSystemAccessible(w, r, actor, existing.SystemID) {
		return
	}
	referenced, err := s.orpSystemAPIReferenced(r.Context(), existing.SystemID, id)
	if err != nil {
		orpFailure(w, 500, "读取路由引用失败")
		return
	}
	if referenced {
		orpFailure(w, 409, "该名单条目已被路由规则引用，请先解除引用")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		orpFailure(w, 500, "无法创建事务")
		return
	}
	defer tx.Rollback()
	before, _ := json.Marshal(existing)
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM orp_system_api WHERE id=?", id); err != nil {
		orpFailure(w, 500, "删除名单条目失败")
		return
	}
	if err := orpAudit(r.Context(), tx, actor, "delete", systemAPIAuditKind, id, before, nil, orpClientIP(r)); err != nil {
		orpFailure(w, 500, "记录审计失败")
		return
	}
	if err := tx.Commit(); err != nil {
		orpFailure(w, 500, "提交删除失败")
		return
	}
	orpReply(w, 200, map[string]any{"ok": true})
}

func (s *Server) orpWriteSystemAPI(r *http.Request, actor string, id, centerID int64, input systemAPIInput) (int64, error) {
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	bizGroup := sql.NullString{String: strings.TrimSpace(input.BizGroup), Valid: strings.TrimSpace(input.BizGroup) != ""}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return 0, systemAPIWriteFailure{status: http.StatusInternalServerError, message: "无法创建事务"}
	}
	defer tx.Rollback()
	var before []byte
	action := "update"
	if id > 0 {
		existing, err := s.orpSystemAPI(r.Context(), id)
		if err != nil {
			return 0, systemAPIWriteFailure{status: http.StatusNotFound, message: "名单条目不存在"}
		}
		before, _ = json.Marshal(existing)
		result, err := tx.ExecContext(r.Context(), `UPDATE orp_system_api SET http_method=?,path=?,match_type=?,summary=?,biz_group=?,enabled=? WHERE id=? AND system_id=?`,
			input.Method, input.Path, input.MatchType, input.Summary, bizGroup, enabled, id, input.SystemID)
		if err != nil {
			return 0, systemAPIWriteError(err)
		}
		if affected, err := result.RowsAffected(); err == nil && affected == 0 {
			return 0, systemAPIWriteFailure{status: http.StatusNotFound, message: "名单条目不存在或不属于该系统"}
		}
	} else {
		action = "create"
		result, err := tx.ExecContext(r.Context(), `INSERT INTO orp_system_api(center_id,system_id,http_method,path,match_type,summary,biz_group,enabled) VALUES(?,?,?,?,?,?,?,?)`,
			centerID, input.SystemID, input.Method, input.Path, input.MatchType, input.Summary, bizGroup, enabled)
		if err != nil {
			return 0, systemAPIWriteError(err)
		}
		if id, err = result.LastInsertId(); err != nil {
			return 0, systemAPIWriteFailure{status: http.StatusInternalServerError, message: "获取名单条目 ID 失败"}
		}
	}
	// 审计里的 after 直接由入参构造：事务未提交时另开连接读不到新值。
	after, _ := json.Marshal(map[string]any{
		"id": id, "centerId": centerID, "systemId": input.SystemID,
		"method": input.Method, "path": input.Path, "matchType": input.MatchType,
		"summary": input.Summary, "bizGroup": bizGroup.String, "enabled": enabled,
	})
	if err := orpAudit(r.Context(), tx, actor, action, systemAPIAuditKind, id, before, after, orpClientIP(r)); err != nil {
		return 0, systemAPIWriteFailure{status: http.StatusInternalServerError, message: "记录审计失败"}
	}
	if err := tx.Commit(); err != nil {
		return 0, systemAPIWriteFailure{status: http.StatusInternalServerError, message: "提交名单条目失败"}
	}
	return id, nil
}

// systemAPIWriteFailure 携带 HTTP 状态码，让处理器区分冲突与真正的写入故障。
type systemAPIWriteFailure struct {
	status  int
	message string
}

func (e systemAPIWriteFailure) Error() string { return e.message }

func systemAPIWriteError(err error) error {
	if strings.Contains(err.Error(), "uk_orp_system_api_entry") || strings.Contains(err.Error(), "Duplicate entry") {
		return systemAPIWriteFailure{status: http.StatusConflict, message: "该系统的同名方法与路径已在名单中"}
	}
	return systemAPIWriteFailure{status: http.StatusInternalServerError, message: "保存名单条目失败"}
}

func systemAPIFailureStatus(err error) int {
	var failure systemAPIWriteFailure
	if errors.As(err, &failure) {
		return failure.status
	}
	return http.StatusConflict
}

func validateSystemAPIInput(input *systemAPIInput) error {
	if input.SystemID < 1 {
		return errors.New("必须指定名单条目所属系统")
	}
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = "ANY"
	}
	if !systemAPIAllowedMethods[method] {
		return errors.New("名单条目的 HTTP 方法无效")
	}
	input.Method = method
	path, err := normalizeAPIPath(input.Path)
	if err != nil {
		return err
	}
	input.Path = path
	switch strings.ToUpper(strings.TrimSpace(input.MatchType)) {
	case "", "PREFIX":
		input.MatchType = "PREFIX"
	case "EXACT":
		input.MatchType = "EXACT"
	default:
		return errors.New("名单条目的匹配方式只能是 PREFIX 或 EXACT")
	}
	input.Summary = strings.TrimSpace(input.Summary)
	if input.Summary == "" {
		return errors.New("名单条目需要填写说明")
	}
	return nil
}

// normalizeAPIPath 校验名单路径：以斜杠开头、只含安全字符，不使用尾斜杠。
func normalizeAPIPath(raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", errors.New("名单路径不能为空")
	}
	if !strings.HasPrefix(path, "/") {
		return "", errors.New("名单路径必须以斜杠开头")
	}
	if !safePathCharacters(path) {
		return "", errors.New("名单路径包含不允许的字符")
	}
	for len(path) > 1 && strings.HasSuffix(path, "/") {
		path = path[:len(path)-1]
	}
	return path, nil
}

// routeCoversEntry 判断路由路径是否覆盖名单条目，两者都是相对系统挂载前缀的。
func routeCoversEntry(routePath, entryPath, matchType string) bool {
	if routePath == "" || routePath == "/" {
		return true
	}
	if matchType == "EXACT" {
		return entryPath == routePath
	}
	if entryPath == routePath {
		return true
	}
	return strings.HasPrefix(entryPath, routePath+"/")
}

func (s *Server) orpLoadSystemAPIs(ctx context.Context, systemID int64) ([]systemAPIRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,center_id,system_id,http_method,path,match_type,summary,biz_group,enabled,created_at,updated_at
		FROM orp_system_api WHERE system_id=? ORDER BY path, http_method`, systemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []systemAPIRow{}
	for rows.Next() {
		var entry systemAPIRow
		var bizGroup sql.NullString
		if err := rows.Scan(&entry.ID, &entry.CenterID, &entry.SystemID, &entry.Method, &entry.Path, &entry.MatchType,
			&entry.Summary, &bizGroup, &entry.Enabled, &entry.CreatedAt, &entry.UpdatedAt); err != nil {
			return nil, err
		}
		entry.BizGroup = bizGroup.String
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Server) orpSystemAPI(ctx context.Context, id int64) (systemAPIRow, error) {
	var entry systemAPIRow
	var bizGroup sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id,center_id,system_id,http_method,path,match_type,summary,biz_group,enabled,created_at,updated_at
		FROM orp_system_api WHERE id=?`, id).Scan(&entry.ID, &entry.CenterID, &entry.SystemID, &entry.Method, &entry.Path,
		&entry.MatchType, &entry.Summary, &bizGroup, &entry.Enabled, &entry.CreatedAt, &entry.UpdatedAt)
	if err != nil {
		return systemAPIRow{}, err
	}
	entry.BizGroup = bizGroup.String
	return entry, nil
}

// orpListenerRoutes 读取系统文档里的路由数组，用于判断名单条目是否被引用。
func (s *Server) orpListenerRoutes(ctx context.Context, systemID int64) ([]map[string]any, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx, "SELECT document FROM orp_resource WHERE kind='http-listeners' AND id=?", systemID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("系统不存在")
	}
	if err != nil {
		return nil, err
	}
	var document orpDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	list, _ := document["routes"].([]any)
	routes := make([]map[string]any, 0, len(list))
	for _, value := range list {
		if route, ok := value.(map[string]any); ok {
			routes = append(routes, route)
		}
	}
	return routes, nil
}

func (s *Server) orpSystemAPIReferenced(ctx context.Context, systemID, entryID int64) (bool, error) {
	routes, err := s.orpListenerRoutes(ctx, systemID)
	if err != nil {
		return false, err
	}
	for _, route := range routes {
		if id, ok := route["inventoryId"].(float64); ok && int64(id) == entryID {
			return true, nil
		}
	}
	return false, nil
}

// orpSystemCenter 解析系统所属中心并校验当前账号的中心范围。
func (s *Server) orpSystemCenter(w http.ResponseWriter, r *http.Request, actor string, systemID int64) (int64, bool) {
	var raw []byte
	err := s.db.QueryRowContext(r.Context(), "SELECT document FROM orp_resource WHERE kind='http-listeners' AND id=?", systemID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		orpFailure(w, 404, "系统不存在")
		return 0, false
	}
	if err != nil {
		orpFailure(w, 500, "读取系统失败")
		return 0, false
	}
	var document orpDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		orpFailure(w, 500, "系统文档格式无效")
		return 0, false
	}
	centerID, ok := document["centerId"].(float64)
	if !ok {
		orpFailure(w, 409, "系统缺少所属中心")
		return 0, false
	}
	roles, err := s.accountRoles(r, actor)
	if err != nil {
		orpFailure(w, 500, "读取权限失败")
		return 0, false
	}
	permission := requiredORPPermission(r)
	if !accountHasCenterPermission(roles, permission, strconv.FormatInt(int64(centerID), 10)) {
		orpFailure(w, 403, "当前角色无权访问该中心")
		return 0, false
	}
	return int64(centerID), true
}

func (s *Server) orpSystemAccessible(w http.ResponseWriter, r *http.Request, actor string, systemID int64) bool {
	_, ok := s.orpSystemCenter(w, r, actor, systemID)
	return ok
}
