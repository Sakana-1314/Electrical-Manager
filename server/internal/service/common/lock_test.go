package common

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

func testRedis(t *testing.T) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	redisx.Default = redisx.New(rdb, "t:")
	t.Cleanup(func() { redisx.Default = nil })
}

func errorCode(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestAcquireRequiredLockFailsClosedWithoutRedis(t *testing.T) {
	redisx.Default = nil
	s := db.NewSession(context.Background())
	defer s.Close()
	if _, err := AcquireRequiredLock(s, redisx.Key("lock", "x"), time.Second); errorCode(err) != "CACHE_UNAVAILABLE" {
		t.Fatalf("err = %v, want CACHE_UNAVAILABLE", err)
	}
}

func TestAcquireRequiredLockBusyAndReleaseOnRollback(t *testing.T) {
	testRedis(t)
	ctx := context.Background()
	key := redisx.Key("lock", "busy")
	holder, err := redisx.Default.Acquire(ctx, key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	s := db.NewSession(ctx)
	if _, err := AcquireRequiredLock(s, key, time.Minute); errorCode(err) != "RESOURCE_BUSY" {
		t.Fatalf("err = %v, want RESOURCE_BUSY", err)
	}
	if err := holder.Release(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireRequiredLock(s, key, time.Minute); err != nil {
		t.Fatalf("AcquireRequiredLock: %v", err)
	}
	s.Rollback()

	next, err := redisx.Default.Acquire(ctx, key, time.Minute)
	if err != nil {
		t.Fatalf("回滚后应释放锁: %v", err)
	}
	_ = next.Release(ctx)
}
