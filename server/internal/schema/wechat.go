package schema

import "github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"

// ---------------- 微信小程序登录 / 注册（统一登录态令牌） ----------------

// WechatLoginRequest 微信小程序登录请求（app_id 省略时用第一个已配置的小程序）。
type WechatLoginRequest struct {
	Code  string  `json:"code" v:"required,min=1,max=256"`
	AppID *string `json:"app_id" v:"min=1,max=64"`
}

// WechatLoginResponse 微信登录 / 补充个人信息的响应。
//
// 已绑定时签发与密码登录相同的 access + refresh 令牌对（access_token / refresh_token / user）；
// 未绑定时只返回 registration_token（registration 用途的 JWT）与 requires_profile=true。
type WechatLoginResponse struct {
	AccessToken       *string   `json:"access_token"`
	RefreshToken      *string   `json:"refresh_token"`
	RegistrationToken *string   `json:"registration_token"`
	TokenType         string    `json:"token_type"`
	User              *UserRead `json:"user"`
	RequiresProfile   bool      `json:"requires_profile"`
	// WebBaseURL 是网页端站点地址（APP_WEB_BASE_URL）：小程序打开网页版入口用。
	WebBaseURL string `json:"web_base_url"`
}

// RegistrationRequest 首次绑定时补充的个人信息：所属组织来自组织架构，未指定时落默认组织。
type RegistrationRequest struct {
	DisplayName    string `json:"display_name" v:"required,min=1,max=64"`
	OrganizationID *int64 `json:"organization_id" v:"gt=0"`
}

// HandoffCodeRead 登录交接码（小程序 → 网页版一次性兑换会话）。
type HandoffCodeRead struct {
	Code      string        `json:"code"`
	ExpiresAt jtype.UTCTime `json:"expires_at"`
}
