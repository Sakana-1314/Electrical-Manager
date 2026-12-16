package handoff

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

func newTestRedis(t *testing.T) (*miniredis.Miniredis, context.Context) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	redisx.Default = redisx.New(rdb, "test:")
	t.Cleanup(func() { redisx.Default = nil })
	return mr, context.Background()
}

func TestCreateAndExchangeOnce(t *testing.T) {
	_, ctx := newTestRedis(t)
	code, expires, err := Create(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	if !expires.After(time.Now()) {
		t.Fatalf("expires = %v", expires)
	}
	userID, err := Exchange(ctx, code)
	if err != nil || userID != 42 {
		t.Fatalf("exchange = %d %v", userID, err)
	}
	// 一次性：第二次兑换失败并返回明确的业务错误。
	if _, err := Exchange(ctx, code); err == nil {
		t.Fatal("second exchange should fail")
	} else {
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != "INVALID_HANDOFF_CODE" {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestExchangeInvalidAndExpired(t *testing.T) {
	mr, ctx := newTestRedis(t)
	if _, err := Exchange(ctx, "not-a-code"); err == nil {
		t.Fatal("invalid code should fail")
	}
	code, _, err := Create(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	mr.FastForward(CodeTTL + time.Second)
	if _, err := Exchange(ctx, code); err == nil {
		t.Fatal("expired code should fail")
	}
}
