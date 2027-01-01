package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent/wechatbot"
)

const (
	botBindSessionTTL = 10 * time.Minute
	// botQRPollTimeout 与腾讯客户端一致：二维码状态长轮询单次最多 35 秒，超时按「暂无变化」处理。
	botQRPollTimeout = 35 * time.Second
	// botMaxVerifyAttempts 是配对数字连续输错的上限，达到后换新二维码（与腾讯客户端的 3 次一致）。
	botMaxVerifyAttempts = 3
	// botMaxQRRefreshes 是二维码过期 / 配对数字被封锁时自动换码的次数上限。
	botMaxQRRefreshes = 3
)

var botVerifyCodePattern = regexp.MustCompile(`^[0-9]{4,8}$`)

// BotBindSession 是一次扫码绑定会话（存 Redis，10 分钟过期）。
type BotBindSession struct {
	UserID   int64  `json:"user_id"`
	Provider string `json:"provider"`
	// Code 是当前二维码的标识；过期自动换码后会更新。
	Code       string `json:"code"`
	ContentURL string `json:"content_url"`
	// BaseURL 是申请二维码时的 API 地址，作为机器人接口地址的兜底。
	BaseURL string `json:"base_url"`
	// PollBaseURL 是当前状态轮询地址：IDC 重定向（scaned_but_redirect）后改为 https://<redirect_host>。
	PollBaseURL string `json:"poll_base_url"`
	Status      string `json:"status"`
	// VerifyCode 是待提交的配对数字：随下一次轮询带给上游，提交后清空。
	VerifyCode string `json:"verify_code"`
	// VerifyAttempts 是连续输错配对数字的次数；换码或输入正确后清零。
	VerifyAttempts int `json:"verify_attempts"`
	// RefreshCount 是本会话已自动换码的次数。
	RefreshCount int       `json:"refresh_count"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// BotBindPollResult 是一次扫码状态轮询的结果：会话状态、confirmed 时的绑定记录，
// 以及本次轮询自动换了新二维码时的图片与链接（前端据此刷新二维码）。
type BotBindPollResult struct {
	Session     *BotBindSession
	Binding     *model.AgentBotBinding
	QrcodeImage string
	ContentURL  string
}

func botBindSessionKey(sessionID string) string {
	return redisx.Key("agent-bot", "wechat", "qr", sessionID)
}

func loadBotBindSession(ctx context.Context, sessionID string) (*BotBindSession, error) {
	if !redisx.Ready() {
		return nil, apperr.New("CACHE_UNAVAILABLE", "Redis 服务暂时不可用").WithStatus(503)
	}
	raw, ok, err := redisx.Default.Get(ctx, botBindSessionKey(sessionID))
	if err != nil {
		return nil, apperr.New("CACHE_UNAVAILABLE", "Redis 服务暂时不可用").WithStatus(503)
	}
	if !ok {
		return nil, apperr.New("WECHAT_BOT_BIND_SESSION_EXPIRED", "绑定二维码已过期，请重新获取").WithStatus(400)
	}
	var session BotBindSession
	if err := json.Unmarshal([]byte(raw), &session); err != nil {
		return nil, apperr.New("WECHAT_BOT_BIND_SESSION_EXPIRED", "绑定二维码已过期，请重新获取").WithStatus(400)
	}
	if time.Now().After(session.ExpiresAt) {
		return nil, apperr.New("WECHAT_BOT_BIND_SESSION_EXPIRED", "绑定二维码已过期，请重新获取").WithStatus(400)
	}
	return &session, nil
}

func saveBotBindSession(ctx context.Context, sessionID string, session *BotBindSession) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	ttl := time.Until(session.ExpiresAt)
	if ttl < 30*time.Second {
		ttl = 30 * time.Second
	}
	if err := redisx.Default.Set(ctx, botBindSessionKey(sessionID), string(data), ttl); err != nil {
		return apperr.New("CACHE_UNAVAILABLE", "Redis 服务暂时不可用").WithStatus(503)
	}
	return nil
}

func deleteBotBindSession(ctx context.Context, sessionID string) {
	if !redisx.Ready() {
		return
	}
	_ = redisx.Default.Del(ctx, botBindSessionKey(sessionID))
}

// botQRCode 是向微信申请到的一张二维码及其 PNG data URL。
type botQRCode struct {
	Code       string
	ContentURL string
	Image      string
}

// requestBotQRCode 申请绑定二维码并渲染成 PNG。localTokens 只带当前用户 ACTIVE 绑定的 token：
// 微信据此判断该机器人是否已绑定在本客户端（返回 binded_redirect）；失效绑定的 token 不回传，保证能重新扫码。
func requestBotQRCode(ctx context.Context, userID int64, provider string) (*botQRCode, error) {
	s := db.NewSession(ctx)
	existing, err := FindBotBinding(s, userID, provider)
	s.Close()
	if err != nil {
		return nil, err
	}
	var tokens []string
	if existing != nil && existing.Status == BotStatusActive {
		if token := decryptBotToken(existing); token != "" {
			tokens = append(tokens, token)
		}
	}
	client := wechatbot.New("", config.S.AgentWeChatBotBaseURL, config.S.AgentWeChatBotClientVersion)
	qr, err := client.GetBotQRCode(ctx, tokens)
	if err != nil {
		return nil, mapWeChatBotError(err, "get_bot_qrcode")
	}
	content := strings.TrimSpace(qr.ContentURL)
	if content == "" {
		content = strings.TrimSpace(qr.Code)
	}
	image, err := qrCodeDataURL(content)
	if err != nil {
		return nil, apperr.New("WECHAT_BOT_INVALID_RESPONSE", "绑定二维码生成失败，请稍后重试").WithStatus(502)
	}
	return &botQRCode{Code: strings.TrimSpace(qr.Code), ContentURL: content, Image: image}, nil
}

// CreateBotBindSession 申请二维码并写入 Redis 会话；返回会话、session_id 与二维码 PNG 的 data URL。
func CreateBotBindSession(ctx context.Context, userID int64, provider string) (*BotBindSession, string, string, error) {
	if !redisx.Ready() {
		return nil, "", "", apperr.New("CACHE_UNAVAILABLE", "Redis 服务暂时不可用").WithStatus(503)
	}
	qr, err := requestBotQRCode(ctx, userID, provider)
	if err != nil {
		return nil, "", "", err
	}
	session := &BotBindSession{
		UserID:     userID,
		Provider:   provider,
		Code:       qr.Code,
		ContentURL: qr.ContentURL,
		BaseURL:    wechatbot.ResolveBaseURL(config.S.AgentWeChatBotBaseURL),
		Status:     wechatbot.QRStatusWait,
		ExpiresAt:  time.Now().Add(botBindSessionTTL),
	}
	sessionID := security.UUID4()
	if err := saveBotBindSession(ctx, sessionID, session); err != nil {
		return nil, "", "", err
	}
	return session, sessionID, qr.Image, nil
}

// PollBotBindSession 长轮询一次扫码状态；confirmed / 已绑定（binded_redirect）时带出绑定记录，
// 二维码过期或配对数字被封锁时自动换一张新二维码（最多 3 次）。
func PollBotBindSession(ctx context.Context, userID int64, sessionID string) (*BotBindPollResult, error) {
	session, err := loadBotBindSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session.UserID != userID {
		return nil, apperr.New("WECHAT_BOT_BIND_SESSION_EXPIRED", "绑定二维码已过期，请重新获取").WithStatus(400)
	}
	result := &BotBindPollResult{Session: session}
	pollBase := session.PollBaseURL
	if pollBase == "" {
		pollBase = session.BaseURL
	}
	client := wechatbot.New("", pollBase, config.S.AgentWeChatBotClientVersion)
	statusCtx, cancelStatus := context.WithTimeout(ctx, botQRPollTimeout)
	status, err := client.GetQRCodeStatus(statusCtx, session.Code, session.VerifyCode)
	cancelStatus()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		// 长轮询超时、网络抖动、上游临时错误都按「暂无变化」处理：
		// 扫码状态接口本来就是长轮询，把瞬时失败暴露成 502/503 只会打断绑定流程。
		if !errors.Is(err, context.DeadlineExceeded) {
			slog.Warn("agent wechat bot qr status poll failed, retry as wait", "session_id", sessionID, "error", err)
		}
		session.Status = wechatbot.QRStatusWait
		if saveErr := saveBotBindSession(ctx, sessionID, session); saveErr != nil {
			return nil, saveErr
		}
		return result, nil
	}
	statusText := strings.TrimSpace(status.Status)
	switch {
	case status.NeedVerifyCode():
		// 带着上次提交的配对数字轮询仍要求输入 → 上次输错了：清空让用户重输，连续错 3 次换新二维码。
		if session.VerifyCode != "" {
			session.VerifyAttempts++
			session.VerifyCode = ""
		}
		if session.VerifyAttempts >= botMaxVerifyAttempts {
			return refreshBotBindSession(ctx, sessionID, session, result)
		}
		session.Status = wechatbot.QRStatusNeedVerifyCode
	case statusText == wechatbot.QRStatusScaned:
		// 带着配对数字轮询返回已扫码 → 配对数字被接受。
		session.VerifyCode = ""
		session.VerifyAttempts = 0
		session.Status = wechatbot.QRStatusScaned
	case statusText == wechatbot.QRStatusRedirect:
		// IDC 重定向：后续状态轮询改用跳转主机，机器人接口地址仍以 confirmed 时的 baseurl 为准。
		if host := status.RedirectHost; host != "" {
			session.PollBaseURL = "https://" + host
		}
		session.Status = wechatbot.QRStatusWait
	case statusText == wechatbot.QRStatusBinded:
		// 服务端认为该机器人已经绑定在本客户端：已有 ACTIVE 绑定直接复用，否则让用户重新获取二维码。
		result.Session.Status = wechatbot.QRStatusExpired
		existing, err := botBindingForUser(ctx, userID, session.Provider)
		if err != nil {
			return nil, err
		}
		deleteBotBindSession(ctx, sessionID)
		if existing != nil && existing.Status == BotStatusActive {
			result.Session.Status = wechatbot.QRStatusConfirmed
			result.Binding = existing
		}
		return result, nil
	case statusText == wechatbot.QRStatusConfirmed:
		binding, err := confirmBotBinding(ctx, session, status)
		if err != nil {
			return nil, err
		}
		deleteBotBindSession(ctx, sessionID)
		session.Status = wechatbot.QRStatusConfirmed
		NotifyBotBindingChanged()
		result.Binding = binding
		return result, nil
	case statusText == wechatbot.QRStatusExpired || statusText == wechatbot.QRStatusVerifyCodeBlocked:
		// 二维码过期 / 配对数字输错次数过多被封锁：自动换一张新二维码。
		return refreshBotBindSession(ctx, sessionID, session, result)
	default:
		session.Status = wechatbot.QRStatusWait
	}
	if err := saveBotBindSession(ctx, sessionID, session); err != nil {
		return nil, err
	}
	return result, nil
}

// refreshBotBindSession 换一张新二维码并重置配对数字状态；换码次数用尽时按 expired 结束会话。
func refreshBotBindSession(ctx context.Context, sessionID string, session *BotBindSession, result *BotBindPollResult) (*BotBindPollResult, error) {
	if session.RefreshCount >= botMaxQRRefreshes {
		deleteBotBindSession(ctx, sessionID)
		session.Status = wechatbot.QRStatusExpired
		return result, nil
	}
	qr, err := requestBotQRCode(ctx, session.UserID, session.Provider)
	if err != nil {
		return nil, err
	}
	session.Code = qr.Code
	session.ContentURL = qr.ContentURL
	session.VerifyCode = ""
	session.VerifyAttempts = 0
	session.RefreshCount++
	session.ExpiresAt = time.Now().Add(botBindSessionTTL)
	session.Status = wechatbot.QRStatusWait
	result.QrcodeImage = qr.Image
	result.ContentURL = qr.ContentURL
	if err := saveBotBindSession(ctx, sessionID, session); err != nil {
		return nil, err
	}
	return result, nil
}

// SubmitBotVerifyCode 记录手机端显示的配对数字，供下一次状态轮询带给上游。
func SubmitBotVerifyCode(ctx context.Context, userID int64, sessionID, code string) error {
	code = strings.TrimSpace(code)
	if !botVerifyCodePattern.MatchString(code) {
		return apperr.New("WECHAT_BOT_VERIFY_CODE_INVALID", "配对数字必须是 4-8 位数字").WithStatus(400)
	}
	session, err := loadBotBindSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session.UserID != userID {
		return apperr.New("WECHAT_BOT_BIND_SESSION_EXPIRED", "绑定二维码已过期，请重新获取").WithStatus(400)
	}
	session.VerifyCode = code
	return saveBotBindSession(ctx, sessionID, session)
}

// DeleteBotBindingForUser 解绑当前渠道；返回是否存在过绑定。
func DeleteBotBindingForUser(ctx context.Context, userID int64, provider string) (bool, error) {
	s := db.NewSession(ctx)
	defer s.Close()
	removed, err := DeleteBotBinding(s, userID, provider)
	if err != nil {
		return false, err
	}
	if err := s.Commit(); err != nil {
		return false, err
	}
	if removed {
		NotifyBotBindingChanged()
	}
	return removed, nil
}

func botBindingForUser(ctx context.Context, userID int64, provider string) (*model.AgentBotBinding, error) {
	s := db.NewSession(ctx)
	defer s.Close()
	return FindBotBinding(s, userID, provider)
}

// confirmBotBinding 在扫码确认后写绑定：凭证加密入库，换绑到不同微信账号时清空旧会话映射。
// 机器人接口地址取 confirmed 响应里的 baseurl，缺省沿用配置地址（与腾讯客户端一致，不使用 IDC 跳转主机）。
func confirmBotBinding(ctx context.Context, session *BotBindSession, status *wechatbot.QRStatus) (*model.AgentBotBinding, error) {
	creds := status.Credentials
	if creds == nil || strings.TrimSpace(creds.BotToken) == "" || strings.TrimSpace(creds.BotID) == "" {
		return nil, apperr.New("WECHAT_BOT_INVALID_RESPONSE", "微信 Bot 服务返回的凭证不完整").WithStatus(502)
	}
	s := db.NewSession(ctx)
	defer s.Close()
	existing, err := FindBotBinding(s, session.UserID, session.Provider)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.ExternalUserID != "" && existing.ExternalUserID != creds.UserID {
		if err := DeleteBotChats(s, existing.ID); err != nil {
			return nil, err
		}
	}
	baseURL := strings.TrimSpace(status.BaseURL)
	if baseURL == "" {
		baseURL = wechatbot.ResolveBaseURL(config.S.AgentWeChatBotBaseURL)
	}
	binding, err := SaveBotBinding(s, session.UserID, session.Provider, strings.TrimSpace(creds.BotID), strings.TrimSpace(creds.UserID), baseURL, security.EncryptSecret(creds.BotToken))
	if err != nil {
		return nil, err
	}
	if err := s.Commit(); err != nil {
		return nil, err
	}
	return binding, nil
}

func decryptBotToken(binding *model.AgentBotBinding) string {
	if binding == nil || strings.TrimSpace(binding.TokenEnc) == "" {
		return ""
	}
	if token := security.DecryptSecret(binding.TokenEnc); token != nil {
		return *token
	}
	return ""
}

// qrCodeDataURL 把扫码内容编码成 PNG data URL；已经是 data:image 的内容直接复用。
func qrCodeDataURL(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", fmt.Errorf("二维码内容为空")
	}
	if strings.HasPrefix(content, "data:image/") {
		return content, nil
	}
	png, err := qrcode.Encode(content, qrcode.Medium, 360)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// mapWeChatBotError 把渠道客户端错误归一为业务错误码。
func mapWeChatBotError(err error, action string) error {
	switch {
	case errors.Is(err, wechatbot.ErrSessionExpired):
		return apperr.New("WECHAT_BOT_SESSION_EXPIRED", "微信 Bot 凭证已失效，请重新绑定").WithStatus(409)
	case errors.Is(err, wechatbot.ErrUnavailable):
		return apperr.New("WECHAT_BOT_UNAVAILABLE", "微信 Bot 服务暂时不可用，请稍后重试").WithStatus(503)
	case errors.Is(err, wechatbot.ErrInvalidResponse):
		return apperr.New("WECHAT_BOT_INVALID_RESPONSE", "微信 Bot 服务返回了无法解析的响应").WithStatus(502)
	}
	var apiErr *wechatbot.APIError
	if errors.As(err, &apiErr) {
		return apperr.New("WECHAT_BOT_UPSTREAM_ERROR", "微信 Bot 接口返回错误，请稍后重试").
			WithStatus(502).
			WithDetails(apperr.D{"ret": apiErr.Ret, "action": action})
	}
	return err
}

// SetTestWeChatBotBaseURL 仅供 APP_TEST_HOOKS 的契约测试把客户端指向本地桩服务。
func SetTestWeChatBotBaseURL(raw string) { wechatbot.SetTestBaseURL(raw) }
