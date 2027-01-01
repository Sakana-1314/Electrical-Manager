package schema

// AgentBotCommandRead 是微信内可用命令（供界面提示与 /help 共用同一来源）。
type AgentBotCommandRead struct {
	Name        string `json:"name"`
	Usage       string `json:"usage"`
	Description string `json:"description"`
}

// AgentBotBindingRead 是当前用户在一个渠道上的绑定概要；未绑定时 bound=false，其余字段为空。
type AgentBotBindingRead struct {
	Provider       string                `json:"provider"`
	ProviderLabel  string                `json:"provider_label"`
	Bound          bool                  `json:"bound"`
	Status         string                `json:"status"`
	BotID          string                `json:"bot_id"`
	ExternalUserID string                `json:"external_user_id"`
	BoundAt        *AwareTime            `json:"bound_at"`
	LastActiveAt   *AwareTime            `json:"last_active_at"`
	LastError      *string               `json:"last_error"`
	LLMConfigured  bool                  `json:"llm_configured"`
	Commands       []AgentBotCommandRead `json:"commands"`
}

// AgentBotQrSessionRead 是新建的扫码绑定会话；qrcode_image 是可直接放进 <img> 的 data URL。
type AgentBotQrSessionRead struct {
	SessionID   string    `json:"session_id"`
	QrcodeImage string    `json:"qrcode_image"`
	ContentURL  string    `json:"content_url"`
	ExpiresAt   AwareTime `json:"expires_at"`
}

// AgentBotQrStatusRead 是扫码状态轮询结果；confirmed 时携带最新绑定概要，
// 二维码过期 / 配对数字被封锁而自动换码时携带新二维码（qrcode_image / content_url，其余情况为 null）。
type AgentBotQrStatusRead struct {
	SessionID      string               `json:"session_id"`
	Status         string               `json:"status"`
	VerifyRequired bool                 `json:"verify_required"`
	ExpiresAt      AwareTime            `json:"expires_at"`
	QrcodeImage    *string              `json:"qrcode_image"`
	ContentURL     *string              `json:"content_url"`
	Binding        *AgentBotBindingRead `json:"binding"`
}

// AgentBotVerifyCodeRequest 是手机端显示的配对数字。
type AgentBotVerifyCodeRequest struct {
	Code string `json:"code" v:"required,min=4,max=8"`
}
