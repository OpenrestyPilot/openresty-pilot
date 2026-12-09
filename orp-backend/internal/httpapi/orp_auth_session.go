package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"sync"
)

// 令牌与验证码的签名密钥都取自可持久化的环境变量，按以下优先级解析：
//
//  1. ORP_TOKEN_KEY：64 位十六进制，显式配置，便于独立轮换；
//  2. ORP_DATA_KEY：控制面启动时已强制要求的 64 位十六进制数据密钥，按其派生；
//  3. 兜底：由固定标签派生，仅用于未设置环境变量的单元测试。
//
// 旧实现每个进程随机生成密钥，导致控制面重启后所有令牌立即失效、多实例之间
// 互不承认对方签发的令牌。改为从持久化密钥派生后，重启与横向扩展都不再影响已
// 签发的令牌；轮换 ORP_DATA_KEY 或 ORP_TOKEN_KEY 会按预期让会话整体失效。
var (
	signingKeyOnce  sync.Once
	signingKeyValue []byte
	captchaKeyOnce  sync.Once
	captchaKeyValue []byte
)

func deriveSigningKey(label string) []byte {
	seed := strings.TrimSpace(os.Getenv("ORP_TOKEN_KEY"))
	if seed == "" {
		seed = strings.TrimSpace(os.Getenv("ORP_DATA_KEY"))
	}
	if raw, err := hex.DecodeString(seed); err == nil && len(raw) > 0 {
		mac := hmac.New(sha256.New, raw)
		mac.Write([]byte("orp-local-token/" + label))
		return mac.Sum(nil)
	}
	sum := sha256.Sum256([]byte("orp-local-token/" + label))
	return sum[:]
}

func tokenSigningKey() []byte {
	signingKeyOnce.Do(func() { signingKeyValue = deriveSigningKey("access-token") })
	return signingKeyValue
}

func captchaSigningKey() []byte {
	captchaKeyOnce.Do(func() { captchaKeyValue = deriveSigningKey("captcha-ticket") })
	return captchaKeyValue
}

// authenticatedUsername 校验令牌签名与有效期，并确认对应会话仍然有效
// （未被登出或踢出、未过期）。所有需要以用户身份授权的入口都应经过它，
// 而不是直接调用 usernameFromToken，避免吊销后仍可继续访问。
func (s *Server) authenticatedUsername(r *http.Request) string {
	username := usernameFromToken(r.Header.Get("Authorization"))
	if username == "" {
		return ""
	}
	if !s.validateSession(r) {
		return ""
	}
	return username
}
