package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

func leaseRedis(t *testing.T) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	redisx.Default = redisx.New(rdb, "t:")
	t.Cleanup(func() { redisx.Default = nil })
}

func leaseErrorCode(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestConversationLeaseSerializesAndReleases(t *testing.T) {
	leaseRedis(t)
	ctx := context.Background()
	_, release, err := AcquireConversationLease(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := AcquireConversationLease(ctx, 7); leaseErrorCode(err) != "RESOURCE_BUSY" {
		t.Fatalf("err = %v, want RESOURCE_BUSY", err)
	}
	release()
	if _, release2, err := AcquireConversationLease(ctx, 7); err != nil {
		t.Fatalf("release 后应可重新获取: %v", err)
	} else {
		release2()
	}
}

func TestConversationLeaseFailsClosedWithoutRedis(t *testing.T) {
	redisx.Default = nil
	if _, _, err := AcquireConversationLease(context.Background(), 7); leaseErrorCode(err) != "CACHE_UNAVAILABLE" {
		t.Fatalf("err = %v, want CACHE_UNAVAILABLE", err)
	}
}
