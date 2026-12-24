package wechatbot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// GetBotQRCode 申请绑定二维码。localTokens 是本地已知的 bot token（最新在前，最多 10 个），
// 用于让服务端判断是否已经绑定（binded_redirect）。
func (c *Client) GetBotQRCode(ctx context.Context, localTokens []string) (*QRCode, error) {
	tokens := make([]string, 0, len(localTokens))
	for _, token := range localTokens {
		if token = strings.TrimSpace(token); token != "" {
			tokens = append(tokens, token)
		}
	}
	query := url.Values{"bot_type": []string{"3"}}
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/get_bot_qrcode", query, map[string]any{
		"local_token_list": tokens,
	}, false, false)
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

// GetQRCodeStatus 轮询扫码状态（长轮询，建议调用方设置 20 秒左右超时）。
func (c *Client) GetQRCodeStatus(ctx context.Context, code, verifyCode string) (*QRStatus, error) {
	query := url.Values{"qrcode": []string{code}}
	if verifyCode = strings.TrimSpace(verifyCode); verifyCode != "" {
		query.Set("verify_code", verifyCode)
	}
	data, err := c.doJSON(ctx, http.MethodGet, "/ilink/bot/get_qrcode_status", query, nil, false, true)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		// 长轮询超时 / 上游无变化时可能返回空 200，按 wait 处理。
		return &QRStatus{Status: QRStatusWait}, nil
	}
	var out struct {
		Status      string       `json:"status"`
		Credentials *Credentials `json:"credentials"`
		BaseURL     string       `json:"baseurl"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
		}
	}
	status := strings.TrimSpace(out.Status)
	if status == "" {
		return &QRStatus{Status: QRStatusWait}, nil
	}
	return &QRStatus{Status: status, Credentials: out.Credentials, BaseURL: strings.TrimSpace(out.BaseURL)}, nil
}
