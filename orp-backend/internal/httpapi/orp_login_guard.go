package httpapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 登录防护：失败计数退避 + 服务端签发的单次验证码票据。
//
// 旧实现把「是否通过滑块验证」当成请求体里的布尔字段，客户端可以直接提交
// true 绕过；同时登录接口完全没有失败计数，可以无限次尝试口令。这里把两个
// 缺口都补上：
//
//   - 失败按「用户名 + 客户端 IP」计数，达到阈值后指数退避，返回 429 与
//     剩余等待秒数；
//   - 开启验证码或失败次数达到阈值后，必须提交由控制面签发、绑定客户端 IP、
//     两分钟内有效且只能使用一次的 captchaTicket。
//
// 计数器与票据都在进程内存中维护，适用于单实例控制面；多实例部署需要把这两
// 部分换成 Redis 或数据库存储，否则退避与单次性只在单个实例内成立。

const (
	loginFailureThreshold = 3
	loginFailureBaseDelay = 30 * time.Second
	loginFailureMaxDelay  = 5 * time.Minute
	captchaTicketTTL      = 2 * time.Minute
)

type loginAttempt struct {
	failures     int
	blockedUntil time.Time
	lastFailure  time.Time
}

type loginGuard struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt
	issued   map[string]captchaTicket
	now      func() time.Time
}

type captchaTicket struct {
	clientIP string
	expiry   time.Time
	used     bool
}

var authLoginGuard = newLoginGuard()

func newLoginGuard() *loginGuard {
	return &loginGuard{
		attempts: map[string]*loginAttempt{},
		issued:   map[string]captchaTicket{},
		now:      time.Now,
	}
}

func loginAttemptKey(username, clientIP string) string {
	return strings.ToLower(strings.TrimSpace(username)) + "|" + strings.TrimSpace(clientIP)
}

// blockedFor 返回该键还需要等待多久才能再次尝试；未处于退避期时返回 false。
func (g *loginGuard) blockedFor(key string) (time.Duration, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	attempt, ok := g.attempts[key]
	if !ok {
		return 0, false
	}
	now := g.now()
	if attempt.blockedUntil.After(now) {
		return attempt.blockedUntil.Sub(now), true
	}
	return 0, false
}

func (g *loginGuard) recordFailure(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	attempt, ok := g.attempts[key]
	if !ok {
		attempt = &loginAttempt{}
		g.attempts[key] = attempt
	}
	// 距上次失败超过退避上限后重新开始计数，避免历史失败长期累积。
	if !attempt.lastFailure.IsZero() && now.Sub(attempt.lastFailure) > loginFailureMaxDelay {
		attempt.failures = 0
	}
	attempt.failures++
	attempt.lastFailure = now
	if attempt.failures >= loginFailureThreshold {
		delay := loginFailureBaseDelay
		for i := loginFailureThreshold; i < attempt.failures; i++ {
			delay *= 2
			if delay >= loginFailureMaxDelay {
				delay = loginFailureMaxDelay
				break
			}
		}
		attempt.blockedUntil = now.Add(delay)
	}
}

func (g *loginGuard) recordSuccess(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.attempts, key)
}

// failures 返回当前仍有效的失败次数；距上次失败超过退避上限后计为过期，
// 避免历史失败长期累积成永久封禁。
func (g *loginGuard) failures(key string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	attempt, ok := g.attempts[key]
	if !ok {
		return 0
	}
	if !attempt.lastFailure.IsZero() && g.now().Sub(attempt.lastFailure) > loginFailureMaxDelay {
		return 0
	}
	return attempt.failures
}

func (g *loginGuard) issueCaptchaTicket(clientIP string) (string, time.Duration, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.purgeExpiredLocked()
	idBytes := make([]byte, 18)
	if _, err := rand.Read(idBytes); err != nil {
		return "", 0, err
	}
	id := base64.RawURLEncoding.EncodeToString(idBytes)
	expiry := g.now().Add(captchaTicketTTL)
	g.issued[id] = captchaTicket{clientIP: clientIP, expiry: expiry}
	return signCaptchaTicket(id, clientIP, expiry), captchaTicketTTL, nil
}

// consumeCaptchaTicket 校验票据签名、有效期、绑定 IP 与单次性，成功后立即作废。
func (g *loginGuard) consumeCaptchaTicket(ticket, clientIP string) bool {
	id, expiry, ok := parseCaptchaTicket(ticket)
	if !ok || g.now().After(expiry) {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.purgeExpiredLocked()
	issued, found := g.issued[id]
	if !found || issued.used || issued.clientIP != clientIP {
		return false
	}
	issued.used = true
	g.issued[id] = issued
	return true
}

func (g *loginGuard) purgeExpiredLocked() {
	now := g.now()
	for id, issued := range g.issued {
		if issued.expiry.Before(now) {
			delete(g.issued, id)
		}
	}
}

func signCaptchaTicket(id, clientIP string, expiry time.Time) string {
	payload := "captcha:" + id + ":" + strconv.FormatInt(expiry.Unix(), 10) + ":" + clientIP
	mac := hmac.New(sha256.New, captchaSigningKey())
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func parseCaptchaTicket(ticket string) (string, time.Time, bool) {
	parts := strings.Split(strings.TrimSpace(ticket), ".")
	if len(parts) != 2 {
		return "", time.Time{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", time.Time{}, false
	}
	provided, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", time.Time{}, false
	}
	mac := hmac.New(sha256.New, captchaSigningKey())
	mac.Write(raw)
	if !hmac.Equal(mac.Sum(nil), provided) {
		return "", time.Time{}, false
	}
	fields := strings.SplitN(string(raw), ":", 4)
	if len(fields) != 4 || fields[0] != "captcha" {
		return "", time.Time{}, false
	}
	expiryUnix, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return "", time.Time{}, false
	}
	return fields[1], time.Unix(expiryUnix, 0), true
}

// captchaChallenge 为登录页签发一次性验证码票据；前端在滑块校验通过后取票，
// 登录时随 captchaTicket 一起提交。
func (s *Server) captchaChallenge(w http.ResponseWriter, r *http.Request) {
	clientIP := orpClientIP(r)
	ticket, ttl, err := authLoginGuard.issueCaptchaTicket(clientIP)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "签发验证码失败")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeAuthData(w, http.StatusOK, map[string]any{
		"ticket":           ticket,
		"expiresInSeconds": int(ttl / time.Second),
	})
}
