package common

import (
	"context"
	"errors"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

// AcquireRequiredLock 获取关键写路径的 Redis 互斥锁（fail-closed），并在事务提交或回滚后释放。
// 锁被占用返回 409 RESOURCE_BUSY，Redis 不可用返回 503 CACHE_UNAVAILABLE；调用方仍须用数据库行锁/唯一约束兜底。
func AcquireRequiredLock(s *db.Session, key string, ttl time.Duration) (*redisx.Lock, error) {
	lock, err := redisx.Default.Acquire(s.Ctx(), key, ttl)
	if err != nil {
		if errors.Is(err, redisx.ErrLockBusy) {
			return nil, apperr.New("RESOURCE_BUSY", "操作正在进行中，请稍后重试").WithStatus(409)
		}
		return nil, apperr.New("CACHE_UNAVAILABLE", "Redis 服务暂时不可用").WithStatus(503)
	}
	release := func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(s.Ctx()), time.Second)
		defer cancel()
		_ = lock.Release(ctx)
	}
	s.AfterCommit(release)
	s.AfterRollback(release)
	return lock, nil
}
