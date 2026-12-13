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
	maxAttempts  = 5
)

var retryMinutes = []int{1, 5, 15, 60, 180}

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
	var event model.DomainEvent
	found, err := s.Find(&event,
		"UPDATE domain_event SET status = ?, attempts = attempts + 1, updated_at = ? "+
			"WHERE id = (SELECT id FROM domain_event WHERE status = ? AND next_retry_at <= ? ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) "+
			"RETURNING "+model.ColsDomainEvent,
		StatusProcessing, now, StatusPending, now)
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
	var s *db.Session
	if event.ProjectID != nil {
		s = db.ProjectSession(ctx, *event.ProjectID)
	} else {
		s = db.SystemSession(ctx)
	}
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
	if event.Attempts >= maxAttempts {
		slog.Warn(fmt.Sprintf("domain event failed permanently event_id=%s type=%s attempts=%d error=%v", event.EventID, event.EventType, event.Attempts, cause))
		if _, err := s.Exec("UPDATE domain_event SET status = ?, last_error = ?, updated_at = ? WHERE id = ?", StatusFailed, message, now, event.ID); err != nil {
			return err
		}
		return s.Commit()
	}
	minutes := retryMinutes[min(int(event.Attempts)-1, len(retryMinutes)-1)]
	if _, err := s.Exec("UPDATE domain_event SET status = ?, last_error = ?, next_retry_at = ?, updated_at = ? WHERE id = ?",
		StatusPending, message, now.Add(time.Duration(minutes)*time.Minute), now, event.ID); err != nil {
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

func init() {
	lifecycle.Worker("domain-event-dispatcher", nil, RunWorker)
}
