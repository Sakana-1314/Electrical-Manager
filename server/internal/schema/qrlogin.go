package schema

import "github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"

// ---------------- 网页端小程序扫码登录 ----------------

// QrLoginSessionRead 新建扫码会话的响应（会话只在 Redis 中短暂存在）。
type QrLoginSessionRead struct {
	SessionID string        `json:"session_id"`
	ExpiresAt jtype.UTCTime `json:"expires_at"`
}

// QrLoginResultRead 扫码登录 SSE 事件结果（confirmed 事件的 data）：confirmed 带一次性登录凭据；
// expired 只带状态。
type QrLoginResultRead struct {
	Status       string    `json:"status"`
	AccessToken  *string   `json:"access_token"`
	RefreshToken *string   `json:"refresh_token"`
	TokenType    string    `json:"token_type,omitempty"`
	User         *UserRead `json:"user"`
}

// QrLoginConfirmRead 小程序确认结果。
type QrLoginConfirmRead struct {
	Status string `json:"status"`
}

// QrLoginSchemeRead 移动端网页登录用的小程序 URL Scheme。
type QrLoginSchemeRead struct {
	URLScheme string `json:"url_scheme"`
}
