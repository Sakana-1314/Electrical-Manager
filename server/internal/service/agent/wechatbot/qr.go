package wechatbot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// GetBotQRCode 申请绑定二维码。localTokens 是本地已知的 bot token（最新在前，最多 10 个），
// 用于让服务端判断该机器人是否已经绑定在本客户端（binded_redirect）。本接口不带 base_info 与令牌。
func (c *Client) GetBotQRCode(ctx context.Context, localTokens []string) (*QRCode, error) {
	tokens := make([]string, 0, len(localTokens))
	for _, token := range localTokens {
		if token = strings.TrimSpace(token); token != "" {
			tokens = append(tokens, token)
		}
	}
	query := url.Values{"bot_type": []string{DefaultBotType}}
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/get_bot_qrcode", query, map[string]any{
		"local_token_list": tokens,
	}, requestOpts{timeout: defaultConfigTimeout})
	if err != nil {
		return nil, err
	}
	var out QRCode
	if len(data) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
		}
	}
	if strings.TrimSpace(out.Code) == "" {
		return nil, fmt.Errorf("%w: 二维码为空", ErrInvalidResponse)
	}
	return &out, nil
}

// GetQRCodeStatus 轮询一次扫码状态（长轮询，客户端最多等 35 秒；超时 / 空响应按 wait 处理）。
// verifyCode 是手机端显示的配对数字，提交后由本次轮询带给上游。
// confirmed 时凭证（bot_token / ilink_bot_id / ilink_user_id / baseurl）在响应顶层；
// scaned_but_redirect 时返回 redirect_host，调用方应改用 https://<redirect_host> 继续轮询。
func (c *Client) GetQRCodeStatus(ctx context.Context, code, verifyCode string) (*QRStatus, error) {
	query := url.Values{"qrcode": []string{code}}
	if verifyCode = strings.TrimSpace(verifyCode); verifyCode != "" {
		query.Set("verify_code", verifyCode)
	}
	data, err := c.doJSON(ctx, http.MethodGet, "/ilink/bot/get_qrcode_status", query, nil, requestOpts{timeout: DefaultLongPollTimeout})
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		// 长轮询超时 / 上游无变化时可能返回空 200，按 wait 处理。
		return &QRStatus{Status: QRStatusWait}, nil
	}
	var out struct {
		Status       string       `json:"status"`
		BotToken     string       `json:"bot_token"`
		BotID        string       `json:"ilink_bot_id"`
		UserID       string       `json:"ilink_user_id"`
		BaseURL      string       `json:"baseurl"`
		RedirectHost string       `json:"redirect_host"`
		Credentials  *Credentials `json:"credentials"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
	}
	status := strings.TrimSpace(out.Status)
	if status == "" {
		return &QRStatus{Status: QRStatusWait}, nil
	}
	result := &QRStatus{
		Status:       status,
		BaseURL:      strings.TrimSpace(out.BaseURL),
		RedirectHost: strings.TrimSpace(out.RedirectHost),
	}
	// 凭证优先取顶层字段；个别版本把同样的字段包在 credentials 对象里，做兼容读取。
	if creds := (Credentials{
		BotToken: strings.TrimSpace(out.BotToken),
		BotID:    strings.TrimSpace(out.BotID),
		UserID:   strings.TrimSpace(out.UserID),
	}); creds.BotToken != "" || creds.BotID != "" || creds.UserID != "" {
		result.Credentials = &creds
	} else if out.Credentials != nil {
		compat := *out.Credentials
		compat.BotToken = strings.TrimSpace(compat.BotToken)
		compat.BotID = strings.TrimSpace(compat.BotID)
		compat.UserID = strings.TrimSpace(compat.UserID)
		result.Credentials = &compat
	}
	return result, nil
}
