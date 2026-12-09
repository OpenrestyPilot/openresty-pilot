package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 令牌签名密钥必须来自可持久化的环境变量，而不是每个进程随机生成，
// 否则控制面重启后已签发的令牌会立即失效、多实例之间也无法互认。
func TestDeriveSigningKeyFollowsEnvironment(t *testing.T) {
	const keyA = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	const keyB = "ffeeddccbbaa99887766554433221100ffeeddccbbaa99887766554433221100"

	t.Setenv("ORP_TOKEN_KEY", keyA)
	first := deriveSigningKey("access-token")
	if len(first) != sha256.Size {
		t.Fatalf("派生密钥长度应为 %d，实际 %d", sha256.Size, len(first))
	}
	if again := deriveSigningKey("access-token"); !hmac.Equal(first, again) {
		t.Fatal("相同环境变量下派生结果应稳定")
	}
	if other := deriveSigningKey("captcha-ticket"); hmac.Equal(first, other) {
		t.Fatal("不同标签应派生出不同密钥")
	}

	t.Setenv("ORP_TOKEN_KEY", keyB)
	if chained := deriveSigningKey("access-token"); hmac.Equal(first, chained) {
		t.Fatal("更换 ORP_TOKEN_KEY 后派生密钥应随之变化")
	}

	// 未设置 ORP_TOKEN_KEY 时按 ORP_DATA_KEY 派生，保证默认部署也有持久化密钥。
	t.Setenv("ORP_TOKEN_KEY", "")
	t.Setenv("ORP_DATA_KEY", keyA)
	fromDataKey := deriveSigningKey("access-token")
	if !hmac.Equal(fromDataKey, first) {
		t.Fatal("以相同材料派生的密钥应一致")
	}
}

func TestLocalTokenRoundTrip(t *testing.T) {
	t.Setenv("ORP_TOKEN_KEY", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")

	token := localToken("alice")
	if got := usernameFromToken("Bearer " + token); got != "alice" {
		t.Fatalf("应解析出 alice，实际 %q", got)
	}
	if got := usernameFromToken("Bearer " + token + "x"); got != "" {
		t.Fatalf("签名被篡改时不应通过，实际 %q", got)
	}
	if got := usernameFromToken(""); got != "" {
		t.Fatalf("缺少 Authorization 头时不应通过，实际 %q", got)
	}

	// 过期令牌（有效期在签名内，由签名保护）必须被拒绝。
	expiredPayload := base64.RawURLEncoding.EncodeToString([]byte("alice:" + strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10)))
	mac := hmac.New(sha256.New, tokenSigningKey())
	mac.Write([]byte(expiredPayload))
	expired := expiredPayload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if got := usernameFromToken("Bearer " + expired); got != "" {
		t.Fatalf("过期令牌不应通过，实际 %q", got)
	}
}

func TestLoginGuardBackoff(t *testing.T) {
	guard := newLoginGuard()
	current := time.Now()
	guard.now = func() time.Time { return current }

	key := loginAttemptKey("Alice", "10.0.0.1")
	if _, blocked := guard.blockedFor(key); blocked {
		t.Fatal("初次尝试不应被拦截")
	}
	for i := 0; i < loginFailureThreshold; i++ {
		guard.recordFailure(key)
	}
	wait, blocked := guard.blockedFor(key)
	if !blocked || wait <= 0 {
		t.Fatalf("达到阈值后应处于退避期，实际 blocked=%v wait=%v", blocked, wait)
	}

	// 继续失败应变长，但不超过上限。
	guard.recordFailure(key)
	escalated, _ := guard.blockedFor(key)
	if escalated <= wait {
		t.Fatalf("继续失败应延长退避：首次 %v，之后 %v", wait, escalated)
	}
	if escalated > loginFailureMaxDelay+time.Second {
		t.Fatalf("退避时长不应超过上限 %v，实际 %v", loginFailureMaxDelay, escalated)
	}

	// 退避期结束后可再次尝试；登录成功后计数清零。
	current = current.Add(loginFailureMaxDelay + time.Second)
	if _, blocked := guard.blockedFor(key); blocked {
		t.Fatal("退避期结束后不应继续拦截")
	}
	guard.recordSuccess(key)
	if failures := guard.failures(key); failures != 0 {
		t.Fatalf("登录成功后失败计数应清零，实际 %d", failures)
	}

	// 失败计数必须在退避上限之后失效：否则「失败达阈值」这类判定会变成永久封禁，
	// 用户即使输入正确口令也无法自助恢复。
	for i := 0; i < loginFailureThreshold+1; i++ {
		guard.recordFailure(key)
	}
	if guard.failures(key) == 0 {
		t.Fatal("刚失败后应记录失败次数")
	}
	current = current.Add(loginFailureMaxDelay + time.Second)
	if failures := guard.failures(key); failures != 0 {
		t.Fatalf("超过退避上限后失败计数应视为过期，实际 %d", failures)
	}
}

func TestCaptchaTicketIsSignedAndSingleUse(t *testing.T) {
	t.Setenv("ORP_TOKEN_KEY", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")

	guard := newLoginGuard()
	current := time.Now()
	guard.now = func() time.Time { return current }

	ticket, ttl, err := guard.issueCaptchaTicket("10.0.0.1")
	if err != nil {
		t.Fatalf("签发票据失败：%v", err)
	}
	if ttl != captchaTicketTTL {
		t.Fatalf("票据有效期应为 %v，实际 %v", captchaTicketTTL, ttl)
	}

	if !guard.consumeCaptchaTicket(ticket, "10.0.0.1") {
		t.Fatal("首次使用有效票据应通过")
	}
	if guard.consumeCaptchaTicket(ticket, "10.0.0.1") {
		t.Fatal("同一票据不应被重复使用")
	}
	if guard.consumeCaptchaTicket(ticket+"x", "10.0.0.1") {
		t.Fatal("签名被篡改的票据不应通过")
	}

	other, _, err := guard.issueCaptchaTicket("10.0.0.1")
	if err != nil {
		t.Fatalf("签发票据失败：%v", err)
	}
	if guard.consumeCaptchaTicket(other, "10.0.0.2") {
		t.Fatal("票据与客户端 IP 绑定，换 IP 不应通过")
	}

	expiring, _, err := guard.issueCaptchaTicket("10.0.0.3")
	if err != nil {
		t.Fatalf("签发票据失败：%v", err)
	}
	current = current.Add(captchaTicketTTL + time.Second)
	if guard.consumeCaptchaTicket(expiring, "10.0.0.3") {
		t.Fatal("过期票据不应通过")
	}
}

func TestParseCaptchaTicketRejectsMalformedInput(t *testing.T) {
	t.Setenv("ORP_TOKEN_KEY", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	for _, input := range []string{"", "plain", "a.b.c", "only-one-part", strings.Repeat("x", 64)} {
		if _, _, ok := parseCaptchaTicket(input); ok {
			t.Fatalf("畸形票据不应解析成功：%q", input)
		}
	}
}
