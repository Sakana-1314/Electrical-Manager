package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/lifecycle"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/webhook"
)

const (
	pollInterval = 2 * time.Second
	// maxAttempts 是总尝试次数：首次投递 + 5 次重试，对应 1/5/15/60/180 分钟五档退避。
	maxAttempts = 6
	// processingLease 是 PROCESSING 记录的租约：认领后进程崩溃时，超过该时长可被其他 worker 重新认领。
	processingLease = 5 * time.Minute
	// RetentionDays 是终态事件（DONE / FAILED）的保留天数。
	RetentionDays = 30
)

var retryMinutes = []int{1, 5, 15, 60, 180}

// retryDelay 返回当前已尝试 attempts 次后再次投递前的等待时间；超过总尝试次数返回 ok=false。
func retryDelay(attempts int64) (time.Duration, bool) {
	if attempts >= maxAttempts {
		return 0, false
	}
	index := int(attempts - 1)
	if index < 0 {
		index = 0
	}
	if index >= len(retryMinutes) {
		index = len(retryMinutes) - 1
	}
	return time.Duration(retryMinutes[index]) * time.Minute, true
}

// RunWorker 常驻 dispatcher：有事件就连续处理，空闲时每 2 秒轮询。
func RunWorker(ctx context.Context) {
	for ctx.Err() == nil {
		processed, err := ProcessOnce(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error(fmt.Sprintf("domain event dispatcher failed error=%v", err))
			processed = false
		}
		if processed {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollInterval):
		}
	}
}

// ProcessOnce 认领并投递一条待处理事件，返回是否认领到记录。
func ProcessOnce(ctx context.Context) (bool, error) {
	event, err := claim(ctx)
	if err != nil || event == nil {
		return false, err
	}
	if err := deliver(ctx, event); err != nil {
		return true, finishFailed(ctx, event, err)
	}
	return true, finishDone(ctx, event.ID)
}

func claim(ctx context.Context) (*model.DomainEvent, error) {
	s := db.SystemSession(ctx)
	defer s.Close()
	now := common.UTCNow()
	staleAt := now.Add(-processingLease)
	var event model.DomainEvent
	// 可认领：到期的 PENDING，或超过租约仍未完成的 PROCESSING（进程崩溃/重启后恢复）。
	found, err := s.Find(&event,
		"UPDATE domain_event SET status = ?, attempts = attempts + 1, updated_at = ? "+
			"WHERE id = (SELECT id FROM domain_event WHERE ((status = ? AND next_retry_at <= ?) OR (status = ? AND updated_at <= ?)) ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) "+
			"RETURNING "+model.ColsDomainEvent,
		StatusProcessing, now, StatusPending, now, StatusProcessing, staleAt)
	if err != nil || !found {
		return nil, err
	}
	if err := s.Commit(); err != nil {
		return nil, err
	}
	return &event, nil
}

func deliver(ctx context.Context, event *model.DomainEvent) error {
	var data map[string]any
	if len(event.Payload) > 0 {
		if err := json.Unmarshal(event.Payload, &data); err != nil {
			return err
		}
	}
	s := db.SystemSession(ctx)
	defer s.Close()
	if err := webhook.EnqueueEventWithID(s, event.EventID, event.EventType, data); err != nil {
		return err
	}
	return s.Commit()
}

func finishDone(ctx context.Context, id int64) error {
	s := db.SystemSession(ctx)
	defer s.Close()
	now := common.UTCNow()
	if _, err := s.Exec("UPDATE domain_event SET status = ?, last_error = NULL, updated_at = ? WHERE id = ?", StatusDone, now, id); err != nil {
		return err
	}
	return s.Commit()
}

func finishFailed(ctx context.Context, event *model.DomainEvent, cause error) error {
	s := db.SystemSession(ctx)
	defer s.Close()
	now := common.UTCNow()
	message := common.TruncateRunes(cause.Error(), 1000)
	delay, retryable := retryDelay(event.Attempts)
	if !retryable {
		slog.Warn(fmt.Sprintf("domain event failed permanently event_id=%s type=%s attempts=%d error=%v", event.EventID, event.EventType, event.Attempts, cause))
		if _, err := s.Exec("UPDATE domain_event SET status = ?, last_error = ?, updated_at = ? WHERE id = ?", StatusFailed, message, now, event.ID); err != nil {
			return err
		}
		return s.Commit()
	}
	if _, err := s.Exec("UPDATE domain_event SET status = ?, last_error = ?, next_retry_at = ?, updated_at = ? WHERE id = ?",
		StatusPending, message, now.Add(delay), now, event.ID); err != nil {
		return err
	}
	return s.Commit()
}

// RetryPendingNow 测试 / 运维入口：把待重试时间提前到当前时间。
func RetryPendingNow(ctx context.Context) error {
	s := db.SystemSession(ctx)
	defer s.Close()
	if _, err := s.Exec("UPDATE domain_event SET next_retry_at = ? WHERE status = ?", common.UTCNow(), StatusPending); err != nil {
		return err
	}
	return s.Commit()
}

// CleanupFinishedEvents 删除超过保留期的终态事件（DONE / FAILED），避免 outbox 表无限增长。
func CleanupFinishedEvents(ctx context.Context, retentionDays int) (int64, error) {
	s := db.SystemSession(ctx)
	defer s.Close()
	cutoff := common.UTCNow().AddDate(0, 0, -retentionDays)
	res, err := s.Exec("DELETE FROM domain_event WHERE status IN (?, ?) AND updated_at < ?", StatusDone, StatusFailed, cutoff)
	if err != nil {
		return 0, err
	}
	purged, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := s.Commit(); err != nil {
		return 0, err
	}
	return purged, nil
}

// RunCleanupWorker 启动后清理一次，之后每 24 小时清理一次终态事件。
func RunCleanupWorker(ctx context.Context) {
	for {
		func() {
			defer func() {
				if r := recover(); r != nil {
					slog.Error(fmt.Sprintf("domain event cleanup worker crashed: %v", r))
				}
			}()
			purged, err := CleanupFinishedEvents(ctx, RetentionDays)
			if err != nil {
				slog.Error(fmt.Sprintf("domain event cleanup failed error=%v", err))
				return
			}
			if purged > 0 {
				slog.Info(fmt.Sprintf("purged %d expired domain events", purged))
			}
		}()
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func init() {
	lifecycle.Worker("domain-event-dispatcher", nil, RunWorker)
	lifecycle.Worker("domain-event-cleanup-worker", nil, RunCleanupWorker)
}
