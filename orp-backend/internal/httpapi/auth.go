package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type loginRequest struct {
	Username      string `json:"username"`
	Password      string `json:"password"`
	OtpCode       string `json:"otpCode"`
	CaptchaTicket string `json:"captchaTicket"`
}

type localUserInfo struct {
	Avatar   string   `json:"avatar"`
	RealName string   `json:"realName"`
	Roles    []string `json:"roles"`
	UserID   string   `json:"userId"`
	Username string   `json:"username"`
	Desc     string   `json:"desc"`
	HomePath string   `json:"homePath"`
	Token    string   `json:"token"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || strings.TrimSpace(request.Username) == "" || request.Password == "" {
		writeAuthError(w, http.StatusBadRequest, "用户名和密码不能为空")
		return
	}
	clientIP := orpClientIP(r)
	attemptKey := loginAttemptKey(request.Username, clientIP)
	if wait, blocked := authLoginGuard.blockedFor(attemptKey); blocked {
		retryAfter := int(wait/time.Second) + 1
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"code":              http.StatusTooManyRequests,
			"data":              nil,
			"message":           fmt.Sprintf("登录尝试过于频繁，请在 %d 秒后重试", retryAfter),
			"retryAfterSeconds": retryAfter,
		})
		return
	}
	// 仅在部署开启了验证码时要求服务端签发的一次性票据；验证码关闭时前端不会渲染
	// 滑块、也就无法取票，此时靠下面的失败退避防护。票据替代了原来客户端可直接
	// 伪造的布尔字段。
	if s.loginCaptchaEnabled() {
		if request.CaptchaTicket == "" || !authLoginGuard.consumeCaptchaTicket(request.CaptchaTicket, clientIP) {
			writeAuthError(w, http.StatusBadRequest, "请先完成滑块验证")
			return
		}
	}

	var hash, status string
	var otpEnabled bool
	var otpSecret sql.NullString
	err := s.db.QueryRowContext(r.Context(), "SELECT password_hash,status,otp_enabled,otp_secret FROM orp_account WHERE username=?", request.Username).Scan(&hash, &status, &otpEnabled, &otpSecret)
	if err != nil || status != "enabled" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(request.Password)) != nil {
		authLoginGuard.recordFailure(attemptKey)
		writeAuthError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if otpEnabled {
		if request.OtpCode == "" {
			writeJSON(w, 401, map[string]any{"code": "OTP_REQUIRED", "error": "OTP_REQUIRED", "message": "请输入动态口令"})
			return
		}
		secret, err := orpOpen(otpSecret.String)
		if err != nil || !verifyTOTP(secret, request.OtpCode, time.Now()) {
			authLoginGuard.recordFailure(attemptKey)
			writeAuthError(w, 401, "动态口令错误")
			return
		}
	}
	var previousLogin sql.NullTime
	var previousLoginIP sql.NullString
	_ = s.db.QueryRowContext(r.Context(), "SELECT last_login_at,last_login_ip FROM orp_account WHERE username=?", request.Username).Scan(&previousLogin, &previousLoginIP)
	_, _ = s.db.ExecContext(r.Context(), "UPDATE orp_account SET last_login_at=NOW(6),last_login_ip=? WHERE username=?", clientIP, request.Username)
	var previousLoginAt any
	var previousLoginIPValue any
	if previousLogin.Valid {
		previousLoginAt = previousLogin.Time.Format("2006-01-02 15:04:05")
	}
	if previousLoginIP.Valid && previousLoginIP.String != "" {
		previousLoginIPValue = previousLoginIP.String
	}
	token := localToken(request.Username)
	_, _ = s.db.ExecContext(r.Context(), "INSERT INTO orp_user_session(token_hash,username,client_ip,expires_at) VALUES(?,?,?,NOW(6)+INTERVAL 8 HOUR)", sessionTokenHash(token), request.Username, clientIP)
	authLoginGuard.recordSuccess(attemptKey)
	writeAuthData(w, http.StatusOK, map[string]any{"accessToken": token, "previousLoginAt": previousLoginAt, "previousLoginIP": previousLoginIPValue})
}

// loginConfig exposes login-page settings. Credentials are only returned when
// an operator explicitly enables local-demo prefill; this endpoint is public.
func (s *Server) loginConfig(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	username := strings.TrimSpace(os.Getenv("ORP_ADMIN_USERNAME"))
	if username == "" {
		username = "admin"
	}
	config := map[string]any{
		"username":       username,
		"captchaEnabled": s.loginCaptchaEnabled(),
	}
	if loginPrefillCredentialsEnabled() {
		config["password"] = os.Getenv("ORP_ADMIN_PASSWORD")
	}
	writeAuthData(w, http.StatusOK, config)
}

func loginPrefillCredentialsEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ORP_LOGIN_PREFILL_CREDENTIALS"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func loginCaptchaEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ORP_CAPTCHA_ENABLED"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func (s *Server) loginCaptchaEnabled() bool {
	if s.runtimeSettings != nil {
		return strings.EqualFold(strings.TrimSpace(s.runtimeValue("security.captcha_enabled")), "true") || strings.TrimSpace(s.runtimeValue("security.captcha_enabled")) == "1"
	}
	return loginCaptchaEnabled()
}

func (s *Server) refreshToken(w http.ResponseWriter, r *http.Request) {
	username := s.authenticatedUsername(r)
	if username == "" {
		writeAuthError(w, http.StatusUnauthorized, "登录状态已失效")
		return
	}
	if _, err := s.accountRoles(r, username); err != nil {
		writeAuthError(w, http.StatusUnauthorized, "用户不存在或已禁用")
		return
	}
	// refreshTokenApi 使用未注册标准 code/data 拦截器的 baseRequestClient，
	// 因此保持其约定的响应结构。
	writeJSON(w, http.StatusOK, map[string]any{"data": localToken(username), "status": 200})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if usernameFromToken(r.Header.Get("Authorization")) != "" {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		_, _ = s.db.ExecContext(r.Context(), "UPDATE orp_user_session SET revoked_at=NOW(6) WHERE token_hash=?", sessionTokenHash(token))
	}
	writeAuthData(w, http.StatusOK, nil)
}

func sessionTokenHash(token string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}

func (s *Server) userSessionHeartbeat(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	username := s.authenticatedUsername(r)
	if username == "" {
		orpFailure(w, http.StatusUnauthorized, "登录会话已失效")
		return
	}
	if _, err := s.db.ExecContext(r.Context(), "UPDATE orp_user_session SET last_seen_at=NOW(6),expires_at=NOW(6)+INTERVAL 8 HOUR WHERE token_hash=? AND username=? AND revoked_at IS NULL", sessionTokenHash(token), username); err != nil {
		orpFailure(w, 500, "更新在线状态失败")
		return
	}
	orpReply(w, 200, map[string]any{"ok": true})
}

func (s *Server) rbacOnlineUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireSuper(w, r) {
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `SELECT s.token_hash,s.username,a.real_name,s.client_ip,s.created_at,s.last_seen_at
		FROM orp_user_session s JOIN orp_account a ON a.username=s.username
		WHERE s.revoked_at IS NULL AND s.expires_at>NOW(6) AND s.last_seen_at>=NOW(6)-INTERVAL 2 MINUTE
		ORDER BY s.last_seen_at DESC`)
	if err != nil {
		orpFailure(w, 500, "读取在线用户失败")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var hash, username, realName, ip string
		var created, seen time.Time
		if err := rows.Scan(&hash, &username, &realName, &ip, &created, &seen); err != nil {
			orpFailure(w, 500, "读取在线用户失败")
			return
		}
		items = append(items, map[string]any{"sessionId": hash, "username": username, "realName": realName, "ip": ip, "createdAt": created.Format("2006-01-02 15:04:05"), "lastSeenAt": seen.Format("2006-01-02 15:04:05")})
	}
	if err := rows.Err(); err != nil {
		orpFailure(w, 500, "读取在线用户失败")
		return
	}
	orpReply(w, 200, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) validateSession(r *http.Request) bool {
	// 大盘快照在进程内用合成令牌调用内部处理器，没有对应的会话行；
	// 这类请求由 dashboardSnapshotContextKey 标记，直接视为已通过会话校验。
	if r.Context().Value(dashboardSnapshotContextKey{}) != nil {
		return true
	}
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if token == "" {
		return false
	}
	query := "SELECT COUNT(*) FROM orp_user_session WHERE token_hash=? AND revoked_at IS NULL AND expires_at>NOW(6)"
	var active int
	err := s.db.QueryRowContext(r.Context(), query, sessionTokenHash(token)).Scan(&active)
	if err != nil {
		// 数据库瞬时不可用（本机曾出现 MySQL 被 OOM 杀掉后恢复）不应等价于
		// 「会话已失效」，否则一次抖动就会把在线用户全部踢回登录页。
		time.Sleep(50 * time.Millisecond)
		err = s.db.QueryRowContext(r.Context(), query, sessionTokenHash(token)).Scan(&active)
	}
	// 同一秒内重复登录会签出完全相同的令牌并产生多行会话，命中任意一行即视为有效。
	return err == nil && active >= 1
}

func (s *Server) rbacOnlineUserKick(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.orpIdentity(w, r)
	if !ok {
		return
	}
	if !accountHasPermissionForSystem(s, w, r, actor) {
		return
	}
	hash := strings.TrimSpace(r.PathValue("sessionId"))
	if len(hash) != 64 {
		orpFailure(w, 400, "会话标识无效")
		return
	}
	result, err := s.db.ExecContext(r.Context(), "UPDATE orp_user_session SET revoked_at=NOW(6) WHERE token_hash=? AND revoked_at IS NULL", hash)
	if err != nil {
		orpFailure(w, 500, "踢出在线用户失败")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		orpFailure(w, 404, "在线会话不存在或已退出")
		return
	}
	orpReply(w, 200, map[string]any{"ok": true})
}

func (s *Server) accessCodes(w http.ResponseWriter, r *http.Request) {
	username := s.authenticatedUsername(r)
	if username == "" {
		writeAuthError(w, http.StatusUnauthorized, "登录状态已失效")
		return
	}
	roles, err := s.accountRoles(r, username)
	if err != nil {
		writeAuthError(w, 500, "读取权限失败")
		return
	}
	permissionSet := map[string]bool{}
	for _, role := range roles {
		for _, permission := range role.Permissions {
			permissionSet[permission] = true
		}
	}
	permissions := make([]string, 0, len(permissionSet))
	for permission := range permissionSet {
		permissions = append(permissions, permission)
	}
	sort.Strings(permissions)
	writeAuthData(w, http.StatusOK, permissions)
}

func (s *Server) userInfo(w http.ResponseWriter, r *http.Request) {
	username := s.authenticatedUsername(r)
	if username == "" {
		writeAuthError(w, http.StatusUnauthorized, "登录状态已失效")
		return
	}
	var id int64
	var realName, status string
	if err := s.db.QueryRowContext(r.Context(), "SELECT id,real_name,status FROM orp_account WHERE username=?", username).Scan(&id, &realName, &status); err != nil || status != "enabled" {
		writeAuthError(w, http.StatusUnauthorized, "用户不存在或已禁用")
		return
	}
	accountRoles, err := s.accountRoles(r, username)
	if err != nil {
		writeAuthError(w, 500, "读取角色失败")
		return
	}
	roleCodes := []string{}
	for _, role := range accountRoles {
		roleCodes = append(roleCodes, role.Code)
	}
	writeAuthData(w, http.StatusOK, localUserInfo{
		Avatar:   "",
		RealName: realName,
		Roles:    roleCodes,
		UserID:   strconv.FormatInt(id, 10),
		Username: username,
		Desc:     "本地控制面用户",
		HomePath: "/dashboard",
		Token:    localToken(username),
	})
}

func writeAuthData(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, map[string]any{"code": 0, "data": data, "message": "ok"})
}

func writeAuthError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"code": status, "data": nil, "message": message})
}

func localToken(username string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(username + ":" + strconv.FormatInt(time.Now().Add(8*time.Hour).Unix(), 10)))
	mac := hmac.New(sha256.New, tokenSigningKey())
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func usernameFromToken(header string) string {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return ""
	}
	mac := hmac.New(sha256.New, tokenSigningKey())
	mac.Write([]byte(parts[0]))
	provided, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(mac.Sum(nil), provided) {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return ""
	}
	claims := strings.SplitN(string(payload), ":", 2)
	if len(claims) != 2 || strings.TrimSpace(claims[0]) == "" {
		return ""
	}
	expiry, err := strconv.ParseInt(claims[1], 10, 64)
	if err != nil || time.Now().Unix() >= expiry {
		return ""
	}
	// 吊销由 orp_user_session 会话表判定（见 authenticatedUsername），这里只负责
	// 校验签名与有效期，保持为纯函数。
	return claims[0]
}

type accountRole struct {
	Code        string
	Permissions []string
	CenterIDs   []string
}

func normalizePermissionKeys(keys []string) []string {
	result := make([]string, 0, len(keys))
	seen := map[string]bool{}
	for _, key := range keys {
		if key == "orp:write" {
			key = "orp:config:write"
		}
		if !seen[key] {
			seen[key] = true
			result = append(result, key)
		}
	}
	return result
}

func (s *Server) accountRoles(r *http.Request, username string) ([]accountRole, error) {
	var roleIDsJSON []byte
	if err := s.db.QueryRowContext(r.Context(), "SELECT role_ids FROM orp_account WHERE username=? AND status='enabled'", username).Scan(&roleIDsJSON); err != nil {
		return nil, err
	}
	var ids []int64
	if err := json.Unmarshal(roleIDsJSON, &ids); err != nil {
		return nil, err
	}
	result := []accountRole{}
	for _, id := range ids {
		var code string
		var raw, centerIDsRaw []byte
		err := s.db.QueryRowContext(r.Context(), "SELECT code,permission_keys,center_ids FROM orp_role WHERE id=? AND status='enabled'", id).Scan(&code, &raw, &centerIDsRaw)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		var permissions []string
		if err := json.Unmarshal(raw, &permissions); err != nil {
			return nil, err
		}
		permissions = normalizePermissionKeys(permissions)
		var centerIDs []string
		if err := json.Unmarshal(centerIDsRaw, &centerIDs); err != nil {
			return nil, err
		}
		result = append(result, accountRole{Code: code, Permissions: permissions, CenterIDs: centerIDs})
	}
	return result, nil
}
