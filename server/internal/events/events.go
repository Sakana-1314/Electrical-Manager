// Package events 是领域事件 outbox：业务事务内写 domain_event，后台 dispatcher 异步投递。
//
// 约定：
//   - 同步强一致走 service 门面；异步副作用 / 通知走事件；对外客户端仍走 HTTP API。
//   - Publish 与业务写在同一事务里，事务提交前事件不可见；dispatcher 用 SKIP LOCKED 认领。
//   - 订阅者必须幂等：webhook_delivery 以 (event_id, platform) 唯一约束兜底。
package events

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

const (
	StatusPending    = "PENDING"
	StatusProcessing = "PROCESSING"
	StatusDone       = "DONE"
	StatusFailed     = "FAILED"
)

// Publish 在业务事务内写一条领域事件。
// eventType 取 domain.Event*；aggregateType / aggregateID 标识来源业务对象；data 为事件载荷。
func Publish(s *db.Session, eventType, aggregateType string, aggregateID int64, data map[string]any) error {
	payload, err := jtype.ToJSON(data)
	if err != nil {
		return err
	}
	var projectID *int64
	if pid := s.ProjectIDOrZero(); pid > 0 {
		projectID = &pid
	}
	now := common.UTCNow()
	_, err = s.Insert(
		"INSERT INTO domain_event (event_id, event_type, aggregate_type, aggregate_id, project_id, payload, status, attempts, next_retry_at, occurred_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		security.UUID4(), eventType, aggregateType, aggregateID, projectID, payload, StatusPending, 0, now, now, now, now,
	)
	return err
}

// IsCatalogEvent 判断事件值是否在目录里（生产端只允许发布目录内事件）。
func IsCatalogEvent(eventType string) bool {
	_, ok := domain.EventDefinitionByKey(eventType)
	return ok
}
