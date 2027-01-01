package wechatbot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type wireRefMessage struct {
	Title       string    `json:"title"`
	MessageItem *wireItem `json:"message_item"`
}

type wireItem struct {
	Type     int        `json:"type"`
	MsgID    flexString `json:"msg_id"`
	TextItem *struct {
		Text string `json:"text"`
	} `json:"text_item"`
	RefMsg    *wireRefMessage `json:"ref_msg"`
	ImageItem *struct{}       `json:"image_item"`
	VoiceItem *struct {
		Text string `json:"text"`
	} `json:"voice_item"`
	FileItem *struct {
		FileName string `json:"file_name"`
	} `json:"file_item"`
	VideoItem *struct{} `json:"video_item"`
}

type wireMessage struct {
	Seq          int64      `json:"seq"`
	MessageID    flexString `json:"message_id"`
	FromUserID   string     `json:"from_user_id"`
	ToUserID     string     `json:"to_user_id"`
	CreateTimeMS int64      `json:"create_time_ms"`
	MessageType  int        `json:"message_type"`
	MessageState int        `json:"message_state"`
	ContextToken string     `json:"context_token"`
	ItemList     []wireItem `json:"item_list"`
}

// GetUpdates 长轮询一批新消息；cursor 为空表示从头开始，timeout 为本次长轮询的客户端超时
// （通常用上一次响应里的 LongPoll，缺省 35 秒）。客户端超时是长轮询的正常退出：返回空批次且不算错误；
// 只有调用方取消 ctx、网络故障或上游返回错误时才返回 error。
func (c *Client) GetUpdates(ctx context.Context, cursor string, timeout time.Duration) (*Updates, error) {
	if timeout <= 0 {
		timeout = DefaultLongPollTimeout
	}
	if timeout > MaxLongPollTimeout {
		timeout = MaxLongPollTimeout
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/getupdates", nil, map[string]any{
		"get_updates_buf": cursor,
	}, requestOpts{authorized: true, includeInfo: true, timeout: timeout})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			// 客户端长轮询超时（调用方 ctx 仍然有效）：正常退出，按空批次处理。
			return &Updates{Messages: []Message{}}, nil
		}
		return nil, err
	}
	var out struct {
		Msgs                 []wireMessage `json:"msgs"`
		Cursor               string        `json:"get_updates_buf"`
		LongPollingTimeoutMS int           `json:"longpolling_timeout_ms"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
		}
	}
	result := &Updates{Messages: make([]Message, 0, len(out.Msgs)), Cursor: out.Cursor}
	if out.LongPollingTimeoutMS > 0 {
		result.LongPoll = time.Duration(out.LongPollingTimeoutMS) * time.Millisecond
	}
	for _, raw := range out.Msgs {
		result.Messages = append(result.Messages, convertMessage(raw))
	}
	return result, nil
}

func convertMessage(raw wireMessage) Message {
	msg := Message{
		Seq:          raw.Seq,
		ID:           messageId(raw),
		FromUserID:   raw.FromUserID,
		ToUserID:     raw.ToUserID,
		CreateTimeMS: raw.CreateTimeMS,
		MessageType:  raw.MessageType,
		MessageState: raw.MessageState,
		ContextToken: raw.ContextToken,
	}
	textSeen := false
	for _, item := range raw.ItemList {
		switch item.Type {
		case 0:
			// 空占位项。
		case ItemTypeText:
			if item.TextItem == nil {
				continue
			}
			if !textSeen {
				// 与腾讯客户端一致：只取第一个文本项，命令解析与模型输入都以它为准。
				msg.Text = item.TextItem.Text
				textSeen = true
				if item.RefMsg != nil {
					msg.Quoted = inlineQuote(item.RefMsg)
				}
			}
		case ItemTypeVoice:
			switch {
			case item.VoiceItem != nil && strings.TrimSpace(item.VoiceItem.Text) != "":
				msg.VoiceText = item.VoiceItem.Text
			case msg.MediaKind == "":
				msg.MediaKind = "voice"
			}
		case ItemTypeImage:
			if msg.MediaKind == "" {
				msg.MediaKind = "image"
			}
		case ItemTypeFile:
			if msg.MediaKind == "" {
				msg.MediaKind = "file"
			}
			if item.FileItem != nil && msg.FileName == "" {
				msg.FileName = item.FileItem.FileName
			}
		case ItemTypeVideo:
			if msg.MediaKind == "" {
				msg.MediaKind = "video"
			}
		}
	}
	return msg
}

// messageId 取消息 id：顶层 message_id 缺省时退回第一个带 msg_id 的消息项（与腾讯客户端一致）。
func messageId(raw wireMessage) string {
	if raw.MessageID != "" {
		return string(raw.MessageID)
	}
	for _, item := range raw.ItemList {
		if item.MsgID != "" {
			return string(item.MsgID)
		}
	}
	return ""
}

// inlineQuote 把引用消息折成一行摘要：标题与被引用正文用 " | " 连接。
func inlineQuote(ref *wireRefMessage) string {
	var parts []string
	if title := strings.TrimSpace(ref.Title); title != "" {
		parts = append(parts, title)
	}
	if ref.MessageItem != nil {
		if body := itemBody(*ref.MessageItem); body != "" {
			parts = append(parts, body)
		}
	}
	return strings.Join(parts, " | ")
}

// itemBody 返回一个消息项的可读正文：文字取文本，媒体用占位符（与腾讯客户端一致）。
func itemBody(item wireItem) string {
	switch item.Type {
	case ItemTypeText:
		if item.TextItem != nil {
			return item.TextItem.Text
		}
	case ItemTypeImage:
		return "[图片]"
	case ItemTypeVoice:
		if item.VoiceItem != nil && item.VoiceItem.Text != "" {
			return item.VoiceItem.Text
		}
		return "[语音]"
	case ItemTypeFile:
		return "[文件]"
	case ItemTypeVideo:
		return "[视频]"
	}
	return ""
}

// SendText 发送一条纯文本消息；contextToken 必须是该用户最近一条入站消息的 context_token，
// 缺失时拒绝发送（上游无法关联会话）。返回上游分配的 message_id（十进制字符串）。
func (c *Client) SendText(ctx context.Context, toUserID, contextToken, text string) (string, error) {
	if strings.TrimSpace(contextToken) == "" {
		return "", ErrContextTokenRequired
	}
	body := map[string]any{
		"msg": map[string]any{
			"from_user_id":  "",
			"to_user_id":    toUserID,
			"client_id":     newClientID(),
			"message_type":  MessageTypeBot,
			"message_state": 2,
			"context_token": contextToken,
			"item_list": []any{map[string]any{
				"type":      ItemTypeText,
				"text_item": map[string]any{"text": text},
			}},
		},
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/sendmessage", nil, body, requestOpts{authorized: true, includeInfo: true, timeout: defaultSendTimeout})
	if err != nil {
		return "", err
	}
	var out struct {
		MessageID flexString `json:"message_id"`
	}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &out)
	}
	return string(out.MessageID), nil
}

// GetTypingTicket 读取用户的 typing_ticket（sendtyping 必带）；拿不到时返回空串，调用方跳过 typing。
func (c *Client) GetTypingTicket(ctx context.Context, userID, contextToken string) (string, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/getconfig", nil, map[string]any{
		"ilink_user_id": userID,
		"context_token": contextToken,
	}, requestOpts{authorized: true, includeInfo: true, timeout: defaultConfigTimeout})
	if err != nil {
		return "", err
	}
	var out struct {
		TypingTicket string `json:"typing_ticket"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			return "", fmt.Errorf("%w: %v", ErrInvalidResponse, err)
		}
	}
	return out.TypingTicket, nil
}

// SendTyping 展示 / 取消「正在输入」；ticket 来自 GetTypingTicket。失败不影响回复，调用方可忽略错误。
func (c *Client) SendTyping(ctx context.Context, userID, ticket string, typing bool) error {
	if strings.TrimSpace(ticket) == "" {
		return nil
	}
	status := 2
	if typing {
		status = 1
	}
	_, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/sendtyping", nil, map[string]any{
		"ilink_user_id": userID,
		"typing_ticket": ticket,
		"status":        status,
	}, requestOpts{authorized: true, includeInfo: true, timeout: defaultConfigTimeout})
	return err
}

// NotifyStart 通知上游客户端开始轮询，失败不影响业务。
func (c *Client) NotifyStart(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/msg/notifystart", nil, nil, requestOpts{authorized: true, includeInfo: true, timeout: defaultConfigTimeout})
	return err
}

// NotifyStop 通知上游客户端停止轮询。
func (c *Client) NotifyStop(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/msg/notifystop", nil, nil, requestOpts{authorized: true, includeInfo: true, timeout: defaultConfigTimeout})
	return err
}
