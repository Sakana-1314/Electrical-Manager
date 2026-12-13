package schema

import "github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"

// PushChannelRead 管理端自定义推送渠道（凭证解密回显）。
type PushChannelRead struct {
	ID         int64         `json:"id"`
	Name       string        `json:"name"`
	Platform   string        `json:"platform"`
	WebhookURL string        `json:"webhook_url"`
	Secret     string        `json:"secret"`
	Enabled    bool          `json:"enabled"`
	Events     []string      `json:"events"`
	CreatedAt  jtype.UTCTime `json:"created_at"`
	UpdatedAt  jtype.UTCTime `json:"updated_at"`
	Version    int64         `json:"version"`
}

// PushChannelCreate 新建渠道：URL / Secret 必填 URL，Secret 可空。
type PushChannelCreate struct {
	Name       string   `json:"name" v:"min=1,max=128"`
	Platform   string   `json:"platform" v:"oneof=FEISHU DINGTALK"`
	WebhookURL string   `json:"webhook_url" v:"min=1,max=2048"`
	Secret     *string  `json:"secret" v:"max=512"`
	Enabled    *bool    `json:"enabled"`
	Events     []string `json:"events"`
}

// PushChannelUpdate 编辑渠道：字段可选，version 走请求体乐观锁。
type PushChannelUpdate struct {
	Name       *string   `json:"name" v:"max=128"`
	Platform   *string   `json:"platform" v:"oneof=FEISHU DINGTALK"`
	WebhookURL *string   `json:"webhook_url" v:"max=2048"`
	Secret     *string   `json:"secret" v:"max=512"`
	Enabled    *bool     `json:"enabled"`
	Events     *[]string `json:"events"`
	Version    int64     `json:"version"`
}

// PushEventRead 事件目录项（管理端勾选列表）。
type PushEventRead struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Module      string `json:"module"`
	Description string `json:"description"`
}

// PushEventsRead 事件目录。
type PushEventsRead struct {
	Events []PushEventRead `json:"events"`
}

// PushChannelTestRead 测试发送结果。
type PushChannelTestRead struct {
	StatusCode      int    `json:"status_code"`
	ResponseExcerpt string `json:"response_excerpt"`
}
