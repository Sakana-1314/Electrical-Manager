package agent

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

const conversationLeaseTTL = 45 * time.Second

// AcquireConversationLease 同一会话一次只允许一轮对话在执行；流式生成可能超过单次 TTL，后台自动续期。
// 返回的 context 在锁丢失时会被取消，避免两轮对话并发写消息序号与历史上下文。
func AcquireConversationLease(ctx context.Context, conversationID int64) (context.Context, func(), error) {
	key := redisx.Key("lock", "agent-conversation", strconv.FormatInt(conversationID, 10))
	lock, err := redisx.Default.Acquire(ctx, key, conversationLeaseTTL)
	if err != nil {
		if errors.Is(err, redisx.ErrLockBusy) {
			return nil, nil, apperr.New("RESOURCE_BUSY", "该会话正在生成回复，请稍后再试").WithStatus(409)
		}
		return nil, nil, apperr.New("CACHE_UNAVAILABLE", "Redis 服务暂时不可用").WithStatus(503)
	}
	leaseCtx, cancel := context.WithCancel(ctx)
	go func() {
		ticker := time.NewTicker(conversationLeaseTTL / 3)
		defer ticker.Stop()
		for {
			select {
			case <-leaseCtx.Done():
				return
			case <-ticker.C:
				if err := lock.Renew(leaseCtx); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	release := func() {
		cancel()
		relCtx, relCancel := context.WithTimeout(context.Background(), time.Second)
		defer relCancel()
		_ = lock.Release(relCtx)
	}
	return leaseCtx, release, nil
}
