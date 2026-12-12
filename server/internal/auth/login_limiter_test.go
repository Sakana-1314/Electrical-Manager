package auth

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

func newTestLimiter(t *testing.T) (*miniredis.Miniredis, *LoginAttemptLimiter) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	redisx.Default = redisx.New(rdb, "test:")
	t.Cleanup(func() { redisx.Default = nil })
	return mr, LoginLimiter
}

func TestLoginLimiterLocksAfterMaxFailures(t *testing.T) {
	_, limiter := newTestLimiter(t)
	ctx := context.Background()
	const max = 3
	lock := 15 * time.Minute
	for i := 1; i <= max; i++ {
		if locked := limiter.RecordFailure(ctx, "203.0.113.10", max, lock); locked != (i == max) {
			t.Fatalf("第 %d 次失败 locked = %v", i, locked)
		}
	}
	if retryAfter, locked := limiter.Check(ctx, "203.0.113.10", max, lock); !locked || retryAfter <= 0 {
		t.Fatalf("Check = %v,%v，应处于锁定中", retryAfter, locked)
	}
}

func TestLoginLimiterResetsOnSuccess(t *testing.T) {
	_, limiter := newTestLimiter(t)
	ctx := context.Background()
	const max = 2
	lock := time.Minute
	limiter.RecordFailure(ctx, "203.0.113.11", max, lock)
	limiter.Reset(ctx, "203.0.113.11")
	if _, locked := limiter.Check(ctx, "203.0.113.11", max, lock); locked {
		t.Fatal("成功登录后不应仍被锁定")
	}
	if locked := limiter.RecordFailure(ctx, "203.0.113.11", max, lock); locked {
		t.Fatal("清零后重新计数，第一次失败不应进入锁定")
	}
}

func TestLoginLimiterIsPerClientIP(t *testing.T) {
	_, limiter := newTestLimiter(t)
	ctx := context.Background()
	const max = 2
	lock := time.Minute
	limiter.RecordFailure(ctx, "203.0.113.10", max, lock)
	limiter.RecordFailure(ctx, "203.0.113.10", max, lock)
	if _, locked := limiter.Check(ctx, "203.0.113.11", max, lock); locked {
		t.Fatal("其它 IP 不应被连带锁定")
	}
}

func TestLoginLimiterExpires(t *testing.T) {
	mr, limiter := newTestLimiter(t)
	ctx := context.Background()
	const max = 2
	lock := time.Minute
	limiter.RecordFailure(ctx, "203.0.113.12", max, lock)
	limiter.RecordFailure(ctx, "203.0.113.12", max, lock)
	if _, locked := limiter.Check(ctx, "203.0.113.12", max, lock); !locked {
		t.Fatal("达到上限后应锁定")
	}
	mr.FastForward(lock + time.Second)
	if _, locked := limiter.Check(ctx, "203.0.113.12", max, lock); locked {
		t.Fatal("锁定到期后应自动解除")
	}
}

func TestLoginLimiterIgnoresInvalidArguments(t *testing.T) {
	_, limiter := newTestLimiter(t)
	ctx := context.Background()
	if locked := limiter.RecordFailure(ctx, "", 3, time.Minute); locked {
		t.Fatal("空 key 不应记录")
	}
	if locked := limiter.RecordFailure(ctx, "ip", 0, time.Minute); locked {
		t.Fatal("max<=0 不应记录")
	}
	if retryAfter, locked := limiter.Check(ctx, "ip", 3, 0); locked || retryAfter != 0 {
		t.Fatal("lock<=0 不应检查")
	}
}

func TestLoginLimiterFailsOpenWithoutRedis(t *testing.T) {
	redisx.Default = nil
	if _, locked := LoginLimiter.Check(context.Background(), "ip", 3, time.Minute); locked {
		t.Fatal("Redis 未初始化时应 fail-open")
	}
	if locked := LoginLimiter.RecordFailure(context.Background(), "ip", 3, time.Minute); locked {
		t.Fatal("Redis 未初始化时不应进入锁定")
	}
}
