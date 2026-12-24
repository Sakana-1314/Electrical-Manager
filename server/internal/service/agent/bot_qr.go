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

const botBindSessionTTL = 10 * time.Minute

var botVerifyCodePattern = regexp.MustCompile(`^[0-9]{4,8}$`)

// BotBindSession 是一次扫码绑定会话（存 Redis，10 分钟过期）。
type BotBindSession struct {
	UserID     int64     `json:"user_id"`
	Provider   string    `json:"provider"`
	Code       string    `json:"code"`
	ContentURL string    `json:"content_url"`
	BaseURL    string    `json:"base_url"`
	Status     string    `json:"status"`
	VerifyCode string    `json:"verify_code"`
	ExpiresAt  time.Time `json:"expires_at"`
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

// CreateBotBindSession 申请二维码并写入 Redis 会话；返回会话、session_id 与二维码 PNG 的 data URL。
func CreateBotBindSession(ctx context.Context, userID int64, provider string) (*BotBindSession, string, string, error) {
	if !redisx.Ready() {
		return nil, "", "", apperr.New("CACHE_UNAVAILABLE", "Redis 服务暂时不可用").WithStatus(503)
	}
	s := db.NewSession(ctx)
	existing, err := FindBotBinding(s, userID, provider)
	s.Close()
	if err != nil {
		return nil, "", "", err
	}
	var tokens []string
	if existing != nil {
		if token := decryptBotToken(existing); token != "" {
			tokens = append(tokens, token)
		}
	}
	client := wechatbot.New("", config.S.AgentWeChatBotBaseURL, config.S.AgentWeChatBotClientVersion)
	qr, err := client.GetBotQRCode(ctx, tokens)
	if err != nil {
		return nil, "", "", mapWeChatBotError(err, "get_bot_qrcode")
	}
	content := strings.TrimSpace(qr.ContentURL)
	if content == "" {
		content = strings.TrimSpace(qr.Code)
	}
	image, err := qrCodeDataURL(content)
	if err != nil {
		return nil, "", "", apperr.New("WECHAT_BOT_INVALID_RESPONSE", "绑定二维码生成失败，请稍后重试").WithStatus(502)
	}
	session := &BotBindSession{
		UserID:     userID,
		Provider:   provider,
		Code:       strings.TrimSpace(qr.Code),
		ContentURL: content,
		Status:     wechatbot.QRStatusWait,
		ExpiresAt:  time.Now().Add(botBindSessionTTL),
	}
	sessionID := security.UUID4()
	if err := saveBotBindSession(ctx, sessionID, session); err != nil {
		return nil, "", "", err
	}
	return session, sessionID, image, nil
}

// PollBotBindSession 长轮询一次扫码状态；confirmed 时创建 / 更新绑定并返回绑定记录。
func PollBotBindSession(ctx context.Context, userID int64, sessionID string) (*BotBindSession, *model.AgentBotBinding, error) {
	session, err := loadBotBindSession(ctx, sessionID)
	if err != nil {
		return nil, nil, err
	}
	if session.UserID != userID {
		return nil, nil, apperr.New("WECHAT_BOT_BIND_SESSION_EXPIRED", "绑定二维码已过期，请重新获取").WithStatus(400)
	}
	client := wechatbot.New("", session.BaseURL, config.S.AgentWeChatBotClientVersion)
	// 与腾讯客户端一致：长轮询单次最多 35 秒；超时按「暂无变化」继续。
	statusCtx, cancelStatus := context.WithTimeout(ctx, 35*time.Second)
	status, err := client.GetQRCodeStatus(statusCtx, session.Code, session.VerifyCode)
	cancelStatus()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, nil, err
		}
		// 长轮询超时、网络抖动、上游临时错误都按「暂无变化」处理：
		// 扫码状态接口本来就是长轮询，把瞬时失败暴露成 502/503 只会打断绑定流程。
		if !errors.Is(err, context.DeadlineExceeded) {
			slog.Warn("agent wechat bot qr status poll failed, retry as wait", "session_id", sessionID, "error", err)
		}
		session.Status = wechatbot.QRStatusWait
		if saveErr := saveBotBindSession(ctx, sessionID, session); saveErr != nil {
			return nil, nil, saveErr
		}
		return session, nil, nil
	}
	statusText := strings.TrimSpace(status.Status)
	switch {
	case status.NeedVerifyCode():
		// 手机端要求输入配对数字；之前提交过的数字不正确时清空，等用户重新输入。
		session.Status = "need_verifycode"
		session.VerifyCode = ""
	case statusText == wechatbot.QRStatusScaned:
		session.Status = wechatbot.QRStatusScaned
		session.VerifyCode = ""
	case statusText == wechatbot.QRStatusRedirect:
		if base := strings.TrimSpace(status.BaseURL); base != "" {
			session.BaseURL = base
		}
		session.Status = wechatbot.QRStatusWait
	case statusText == wechatbot.QRStatusBinded:
		// 服务端认为该机器人已经绑定在本客户端：已有绑定直接复用。
		deleteBotBindSession(ctx, sessionID)
		session.Status = wechatbot.QRStatusExpired
		if existing, err := botBindingForUser(ctx, userID, session.Provider); err != nil {
			return nil, nil, err
		} else if existing != nil && existing.Status == BotStatusActive {
			session.Status = wechatbot.QRStatusConfirmed
			return session, existing, nil
		}
		return session, nil, nil
	case statusText == wechatbot.QRStatusConfirmed:
		binding, err := confirmBotBinding(ctx, session, status)
		if err != nil {
			return nil, nil, err
		}
		deleteBotBindSession(ctx, sessionID)
		session.Status = wechatbot.QRStatusConfirmed
		NotifyBotBindingChanged()
		return session, binding, nil
	case statusText == wechatbot.QRStatusExpired:
		deleteBotBindSession(ctx, sessionID)
		session.Status = wechatbot.QRStatusExpired
		return session, nil, nil
	default:
		session.Status = wechatbot.QRStatusWait
	}
	if err := saveBotBindSession(ctx, sessionID, session); err != nil {
		return nil, nil, err
	}
	return session, nil, nil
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
func confirmBotBinding(ctx context.Context, session *BotBindSession, status *wechatbot.QRStatus) (*model.AgentBotBinding, error) {
	creds := status.Credentials
	if creds == nil || strings.TrimSpace(creds.BotToken) == "" || strings.TrimSpace(creds.UserID) == "" {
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
		baseURL = strings.TrimSpace(session.BaseURL)
	}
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
