package wechatbot

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type wireItem struct {
	Type     int `json:"type"`
	TextItem *struct {
		Text string `json:"text"`
	} `json:"text_item"`
	VoiceItem *struct {
		Text string `json:"text"`
	} `json:"voice_item"`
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

// GetUpdates 长轮询一批新消息；cursor 为空表示从头开始。调用方应设置 20~40 秒超时，
// 超时按「没有新消息」处理并保留原 cursor。
func (c *Client) GetUpdates(ctx context.Context, cursor string) (*Updates, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/getupdates", nil, map[string]any{
		"get_updates_buf": cursor,
	}, true, true)
	if err != nil {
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
		ID:           string(raw.MessageID),
		FromUserID:   raw.FromUserID,
		ToUserID:     raw.ToUserID,
		CreateTimeMS: raw.CreateTimeMS,
		MessageType:  raw.MessageType,
		MessageState: raw.MessageState,
		ContextToken: raw.ContextToken,
	}
	var texts []string
	for _, item := range raw.ItemList {
		switch item.Type {
		case 0, 11, 12:
			// 空占位与工具调用项：智能体中继忽略。
		case 1:
			if item.TextItem != nil {
				texts = append(texts, item.TextItem.Text)
			}
		case 3:
			if item.VoiceItem != nil && strings.TrimSpace(item.VoiceItem.Text) != "" {
				msg.VoiceText = item.VoiceItem.Text
			} else {
				msg.HasUnsupported = true
			}
		default:
			msg.HasUnsupported = true
		}
	}
	msg.Text = strings.Join(texts, "\n")
	return msg
}

// SendText 发送一条纯文本消息；contextToken 必须是该用户最近一条入站消息的 context_token，
// 返回上游分配的 message_id（十进制字符串）。同一 item_list 只能有一个文本项。
func (c *Client) SendText(ctx context.Context, toUserID, contextToken, text string) (string, error) {
	var clientID [16]byte
	_, _ = rand.Read(clientID[:])
	clientID[6] = (clientID[6] & 0x0f) | 0x40
	clientID[8] = (clientID[8] & 0x3f) | 0x80
	id := fmt.Sprintf("%x-%x-%x-%x-%x", clientID[0:4], clientID[4:6], clientID[6:8], clientID[8:10], clientID[10:16])
	body := map[string]any{
		"msg": map[string]any{
			"from_user_id":  "",
			"to_user_id":    toUserID,
			"client_id":     id,
			"message_type":  2,
			"message_state": 2,
			"context_token": contextToken,
			"item_list": []any{map[string]any{
				"type":      1,
				"text_item": map[string]any{"text": text},
			}},
		},
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/sendmessage", nil, body, true, true)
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

// SendTyping 展示 / 取消「正在输入」；失败不影响回复，调用方可忽略错误。
func (c *Client) SendTyping(ctx context.Context, userID, contextToken string, typing bool) error {
	config, err := c.getTypingTicket(ctx, userID, contextToken)
	if err != nil {
		return err
	}
	if config == "" {
		return nil
	}
	status := 2
	if typing {
		status = 1
	}
	_, err = c.doJSON(ctx, http.MethodPost, "/ilink/bot/sendtyping", nil, map[string]any{
		"ilink_user_id": userID,
		"typing_ticket": config,
		"status":        status,
	}, true, true)
	return err
}

func (c *Client) getTypingTicket(ctx context.Context, userID, contextToken string) (string, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/getconfig", nil, map[string]any{
		"ilink_user_id": userID,
		"context_token": contextToken,
	}, true, true)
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

// NotifyStart / NotifyStop 通知上游客户端开始 / 结束轮询，失败不影响业务。
func (c *Client) NotifyStart(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/msg/notifystart", nil, nil, true, true)
	return err
}

// NotifyStop 通知上游客户端停止轮询。
func (c *Client) NotifyStop(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/ilink/bot/msg/notifystop", nil, nil, true, true)
	return err
}
