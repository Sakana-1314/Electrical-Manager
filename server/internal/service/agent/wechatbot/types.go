package wechatbot

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

// flexString 兼容上游把 uint64 主键写成 JSON 数字或字符串（还可能是 "v1:..."），
// 统一保留十进制字符串，避免 float64 精度丢失与 int64 溢出。
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		*f = ""
		return nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	*f = flexString(raw)
	return nil
}

// QRCode 是扫码登录二维码（ContentURL 需由客户端编码成二维码图片）。
type QRCode struct {
	Code       string `json:"qrcode"`
	ContentURL string `json:"qrcode_img_content"`
}

// Credentials 是扫码确认后返回的机器人凭证。
type Credentials struct {
	BotToken string `json:"bot_token"`
	BotID    string `json:"ilink_bot_id"`
	UserID   string `json:"ilink_user_id"`
}

// QRStatus 是二维码扫描状态；Status 取值 wait / scaned / confirmed / expired 等，
// 其中包含 need_verifycode 的状态表示需要在手机上输入配对数字。
type QRStatus struct {
	Status      string
	Credentials *Credentials
	BaseURL     string
}

// NeedVerifyCode 表示需要用户输入手机上的配对数字。
func (s *QRStatus) NeedVerifyCode() bool {
	return strings.Contains(s.Status, "need_verifycode")
}

// Message 是一条入站微信消息（只保留中继需要的字段）。
type Message struct {
	Seq          int64
	ID           string
	FromUserID   string
	ToUserID     string
	CreateTimeMS int64
	MessageType  int
	MessageState int
	ContextToken string
	// Text 是全部 text_item 拼接后的正文。
	Text string
	// VoiceText 是语音消息的转写文本（可能为空）。
	VoiceText string
	// HasUnsupported 表示含图片 / 文件 / 视频等当前无法处理的项。
	HasUnsupported bool
}

// TextContent 返回可送入智能体的文本：优先文字，其次语音转写。
func (m Message) TextContent() (string, bool) {
	if strings.TrimSpace(m.Text) != "" {
		return m.Text, true
	}
	if strings.TrimSpace(m.VoiceText) != "" {
		return m.VoiceText, true
	}
	return "", false
}

// Updates 是一次 getupdates 的结果。
type Updates struct {
	Messages []Message
	Cursor   string
	LongPoll time.Duration
}

// MessageTypeUser / MessageTypeBot 是上游的 message_type 取值。
const (
	MessageTypeUser = 1
	MessageTypeBot  = 2
)

// 二维码状态常量（上游还可能出现带后缀的状态，用 QRStatus.NeedVerifyCode 判断配对数字）。
const (
	QRStatusWait      = "wait"
	QRStatusScaned    = "scaned"
	QRStatusConfirmed = "confirmed"
	QRStatusExpired   = "expired"
	QRStatusRedirect  = "scaned_but_redirect"
	QRStatusBinded    = "binded_redirect"
)
