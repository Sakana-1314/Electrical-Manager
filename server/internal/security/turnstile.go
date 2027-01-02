package security

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// TurnstileSiteverifyURL 是 Cloudflare Turnstile 的服务端校验地址。
	TurnstileSiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	// TurnstileAction 是登录表单 widget 使用的固定 action，siteverify 时必须匹配。
	TurnstileAction = "login"
	// TurnstileHeader 是登录请求携带人机令牌的请求头。
	TurnstileHeader = "X-Turnstile-Token"
	// turnstileTokenMaxLen 是 Turnstile 令牌长度上限（Cloudflare 文档要求不超过 2048）。
	turnstileTokenMaxLen = 2048
	// turnstileResponseMaxBytes 限制 siteverify 响应体读取大小，避免上游异常响应撑爆内存。
	turnstileResponseMaxBytes = 64 << 10
)

var (
	turnstileClient = &http.Client{Timeout: 10 * time.Second}
	turnstileMu     sync.RWMutex
	// turnstileTestURL 仅供契约测试把 siteverify 指向本地桩服务（空串恢复官方地址）。
	turnstileTestURL string
)

type turnstileSiteverifyResponse struct {
	Success bool   `json:"success"`
	Action  string `json:"action"`
	// Hostname 是解决 challenge 的页面域名（Turnstile 校验结果）。
	Hostname string `json:"hostname"`
}

// SetTestTurnstileURL 仅供 APP_TEST_HOOKS 测试钩子使用：把 siteverify 改投到本地桩服务；传空串恢复。
func SetTestTurnstileURL(raw string) {
	turnstileMu.Lock()
	turnstileTestURL = strings.TrimRight(strings.TrimSpace(raw), "/")
	turnstileMu.Unlock()
}

func turnstileSiteverifyURL() string {
	turnstileMu.RLock()
	override := turnstileTestURL
	turnstileMu.RUnlock()
	if override != "" {
		return override
	}
	return TurnstileSiteverifyURL
}

// TurnstileConfig 是校验一次人机令牌所需的配置：密钥 + 期望的 action + 允许的 hostname。
type TurnstileConfig struct {
	Secret        string
	Action        string
	Hostnames     []string
	ClientIP      string
	SiteverifyURL string
}

// VerifyTurnstile 调用 Cloudflare siteverify 校验人机令牌：
// 必须 success=true、action 匹配并且 hostname 在允许列表内；令牌为空或超长直接判失败。
// 返回的错误只用于日志 / 调试，对外统一为 TURNSTILE_FAILED，不暴露 Cloudflare 的细节。
func VerifyTurnstile(ctx context.Context, token string, cfg TurnstileConfig) error {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > turnstileTokenMaxLen {
		return fmt.Errorf("turnstile token missing or too long")
	}
	if strings.TrimSpace(cfg.Secret) == "" {
		return fmt.Errorf("turnstile secret not configured")
	}
	action := cfg.Action
	if action == "" {
		action = TurnstileAction
	}
	endpoint := cfg.SiteverifyURL
	if endpoint == "" {
		endpoint = turnstileSiteverifyURL()
	}
	form := url.Values{}
	form.Set("secret", cfg.Secret)
	form.Set("response", token)
	if ip := strings.TrimSpace(cfg.ClientIP); ip != "" && net.ParseIP(ip) != nil {
		form.Set("remoteip", ip)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := turnstileClient.Do(req)
	if err != nil {
		return fmt.Errorf("turnstile siteverify request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("turnstile siteverify returned HTTP %d", resp.StatusCode)
	}
	var result turnstileSiteverifyResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, turnstileResponseMaxBytes)).Decode(&result); err != nil {
		return fmt.Errorf("turnstile siteverify invalid response: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("turnstile verification rejected")
	}
	if result.Action != action {
		return fmt.Errorf("turnstile action mismatch: got %q want %q", result.Action, action)
	}
	if !turnstileHostnameAllowed(result.Hostname, cfg.Hostnames) {
		return fmt.Errorf("turnstile hostname not allowed: %q", result.Hostname)
	}
	return nil
}

func turnstileHostnameAllowed(got string, allowed []string) bool {
	got = strings.ToLower(strings.TrimSpace(got))
	if got == "" {
		return false
	}
	for _, item := range allowed {
		if strings.ToLower(strings.TrimSpace(item)) == got {
			return true
		}
	}
	return false
}
