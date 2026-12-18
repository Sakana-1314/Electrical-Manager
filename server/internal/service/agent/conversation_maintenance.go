package agent

import (
	"context"
	"log/slog"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/lifecycle"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

const (
	conversationArchiveAfter    = 3 * 24 * time.Hour
	conversationDeleteAfter     = 7 * 24 * time.Hour
	conversationMaintenanceHour = 1
)

func init() {
	lifecycle.Worker("agent-conversation-maintenance", nil, RunConversationMaintenanceWorker)
}

// SecondsUntilConversationMaintenance 距下一个凌晨 1 点（北京时间）的时长，纯函数便于单测。
func SecondsUntilConversationMaintenance(now time.Time) time.Duration {
	return common.SecondsUntilLocalHour(now, conversationMaintenanceHour)
}

// RunConversationMaintenanceOnce 执行一次自动归档与过期归档会话清理，使用系统上下文。
func RunConversationMaintenanceOnce(ctx context.Context) (archived, deleted int64, err error) {
	return RunConversationMaintenanceAt(ctx, common.UTCNow())
}

// RunConversationMaintenanceAt 以指定时刻为基准执行维护：
//   - 未归档且最后消息时间超过 3 天的会话标记归档；
//   - 归档时间超过 7 天的会话删除（消息级联删除）。
//
// 两步在同一事务内完成，重复执行幂等。
func RunConversationMaintenanceAt(ctx context.Context, now time.Time) (archived, deleted int64, err error) {
	s := db.SystemSession(ctx)
	defer s.Close()

	archiveCutoff := now.Add(-conversationArchiveAfter)
	res, err := s.Exec(
		"UPDATE agent_conversation SET archived_at = ? WHERE archived_at IS NULL AND updated_at < ?",
		now, archiveCutoff,
	)
	if err != nil {
		return 0, 0, err
	}
	archived, _ = res.RowsAffected()

	deleteCutoff := now.Add(-conversationDeleteAfter)
	res, err = s.Exec(
		"DELETE FROM agent_conversation WHERE archived_at IS NOT NULL AND archived_at < ?",
		deleteCutoff,
	)
	if err != nil {
		return 0, 0, err
	}
	deleted, _ = res.RowsAffected()

	if err := s.Commit(); err != nil {
		return 0, 0, err
	}
	return archived, deleted, nil
}

// RunConversationMaintenanceWorker 常驻任务：每天凌晨 1 点执行自动归档与过期会话清理。
func RunConversationMaintenanceWorker(ctx context.Context) {
	for {
		timer := time.NewTimer(SecondsUntilConversationMaintenance(time.Now().In(common.Shanghai)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		archived, deleted, err := RunConversationMaintenanceOnce(ctx)
		if err != nil {
			slog.Error("agent conversation maintenance failed", "error", err)
			continue
		}
		slog.Info("agent conversation maintenance finished", "archived", archived, "deleted", deleted)
	}
}
