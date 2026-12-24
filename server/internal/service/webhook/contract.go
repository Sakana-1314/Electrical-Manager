// Package webhook 对应原 services/webhook_service.py：飞书 / 钉钉机器人推送。
//
// 渠道地址、签名密钥与订阅事件由服务端环境变量提供（APP_FEISHU_WEBHOOK_* / APP_DINGTALK_WEBHOOK_*），
// 管理端不再保存 Webhook 配置。业务事件在请求事务内写入 webhook_delivery（EnqueueEvent），
// 由常驻投递任务异步认领并发送，失败按 1/5/15/60/180 分钟退避重试，最多 5 次重试（共 6 次尝试）。
package webhook

import (
	"encoding/json"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"time"
)

// Platforms 按枚举定义顺序列出平台。
var Platforms = []string{domain.WebhookFeishu, domain.WebhookDingTalk}

// platformConfig 返回平台对应的环境变量配置；未知平台返回 nil。
func platformConfig(platform string) *config.WebhookConfig {
	switch platform {
	case domain.WebhookFeishu:
		return &config.S.FeishuWebhook
	case domain.WebhookDingTalk:
		return &config.S.DingTalkWebhook
	}
	return nil
}

// EnqueueEvent 对应 enqueue_event(session, event_type, data)：eventType 为事件值（如 "stock.outbound.created"）。
// 为每个已启用且订阅了该事件的环境变量渠道写一条待投递记录；载荷 data 会补上事件所属项目。
func EnqueueEvent(s *db.Session, eventType string, data map[string]any) error {
	return EnqueueEventWithID(s, security.UUID4(), eventType, data)
}

// EnqueueEventWithID 与 EnqueueEvent 相同，但事件 id 由调用方指定（领域事件 dispatcher 用
// domain_event.event_id 保证重复投递时 (event_id, platform) 唯一约束能兜住）。
func EnqueueEventWithID(s *db.Session, eventID, eventType string, data map[string]any) error {
	merged := make(map[string]any, len(data)+2)
	for k, v := range data {
		merged[k] = v
	}
	extra, err := projectPayloadFields(s)
	if err != nil {
		return err
	}
	for k, v := range extra {
		merged[k] = v
	}
	now := common.UTCNow()
	occurredAt := now.Format("2006-01-02T15:04:05") + "Z"
	for _, platform := range Platforms {
		cfg := platformConfig(platform)
		if cfg == nil || !cfg.Enabled || !containsString(cfg.Events, eventType) {
			continue
		}
		payload, err := jtype.ToJSON(eventPayload{EventID: eventID, EventType: eventType, OccurredAt: occurredAt, Data: merged})
		if err != nil {
			return err
		}
		if _, err := s.Exec(
			"INSERT INTO webhook_delivery (event_id, event_type, platform, payload, status, attempts, next_retry_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			eventID, domain.WebhookEventType.ToDB(eventType), domain.WebhookPlatform.ToDB(platform), payload, domain.DeliveryPending, 0, now, now, now,
		); err != nil {
			if db.IsDuplicate(err) {
				continue
			}
			return err
		}
	}
	return enqueuePushChannels(s, eventID, eventType, merged, now)
}

// enqueuePushChannels 为管理端自定义渠道写待投递记录；渠道按 events 过滤。
// 同一领域事件重复投递时靠 (event_id, platform, channel_id) 唯一索引幂等。
func enqueuePushChannels(s *db.Session, eventID, eventType string, data map[string]any, now time.Time) error {
	var channels []model.PushChannel
	if err := s.Select(&channels, "SELECT "+model.ColsPushChannel+" FROM push_channel WHERE enabled = TRUE ORDER BY id"); err != nil {
		return err
	}
	occurredAt := now.Format("2006-01-02T15:04:05") + "Z"
	for _, ch := range channels {
		var events []string
		if err := json.Unmarshal(ch.Events, &events); err != nil {
			continue
		}
		if !containsString(events, eventType) {
			continue
		}
		payload, err := jtype.ToJSON(eventPayload{EventID: eventID, EventType: eventType, OccurredAt: occurredAt, Data: data})
		if err != nil {
			return err
		}
		channelID := ch.ID
		if _, err := s.Exec(
			"INSERT INTO webhook_delivery (event_id, event_type, platform, channel_id, payload, status, attempts, next_retry_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			eventID, domain.WebhookEventType.ToDB(eventType), ch.Platform, channelID, payload, domain.DeliveryPending, 0, now, now, now,
		); err != nil {
			if db.IsDuplicate(err) {
				continue
			}
			return err
		}
	}
	return nil
}

// SendTest 用渠道凭证发送一条测试消息（管理端「测试发送」）。
func SendTest(platform, webhookURL, secret string) (int, string, error) {
	payload := map[string]any{
		"event_id":    security.UUID4(),
		"event_type":  "webhook.test",
		"occurred_at": common.UTCNow().Format("2006-01-02T15:04:05") + "Z",
		"data":        map[string]any{"message": "这是一条来自电气无忧的测试推送"},
	}
	return send(platform, webhookURL, secret, payload)
}

type eventPayload struct {
	EventID    string         `json:"event_id"`
	EventType  string         `json:"event_type"`
	OccurredAt string         `json:"occurred_at"`
	Data       map[string]any `json:"data"`
}

// projectPayloadFields 事件载荷里的项目标识：只有申购上下文才带项目；
// 仓库 / 隐患 / 台账 / 工作等全局事件不带项目，也不退回默认项目。
func projectPayloadFields(s *db.Session) (map[string]any, error) {
	pid := s.ProjectIDOrZero()
	if pid <= 0 {
		return map[string]any{}, nil
	}
	var name string
	ok, err := s.Find(&name, "SELECT name FROM project WHERE id = ?", pid)
	if err != nil {
		return nil, err
	}
	if ok && name != "" {
		return map[string]any{"project_id": pid, "project_name": name}, nil
	}
	return map[string]any{}, nil
}

func containsString(items []string, s string) bool {
	for _, it := range items {
		if it == s {
			return true
		}
	}
	return false
}
