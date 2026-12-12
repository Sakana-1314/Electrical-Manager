package qrlogin

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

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

func TestSessionConfirmAndTakeOnce(t *testing.T) {
	_, ctx := newTestRedis(t)
	id, expires, err := Create(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := CanonicalID(id); !ok {
		t.Fatalf("session id is not a uuid: %s", id)
	}
	if !expires.After(time.Now()) {
		t.Fatalf("expires at %v", expires)
	}
	if session, status, err := Poll(ctx, id); err != nil || status != StatusPending || session == nil {
		t.Fatalf("pending poll = %v %v %v", session, status, err)
	}

	if err := Confirm(ctx, id, 7); err != nil {
		t.Fatal(err)
	}
	// 同一账号重复确认是幂等的。
	if err := Confirm(ctx, id, 7); err != nil {
		t.Fatal(err)
	}
	if err := Confirm(ctx, id, 8); err == nil {
		t.Fatal("different user should conflict")
	}

	session, status, err := Take(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if status != StatusConfirmed || session == nil || session.UserID == nil || *session.UserID != 7 {
		t.Fatalf("take = %+v %v", session, status)
	}
	// 拿到登录结果后会话立即删除，第二次轮询只能得到过期。
	if _, status, _ := Take(ctx, id); status != StatusExpired {
		t.Fatalf("second take = %v", status)
	}
}

func TestSessionExpires(t *testing.T) {
	mr, ctx := newTestRedis(t)
	id, _, err := Create(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mr.FastForward(SessionTTL + time.Second)
	if session, status, _ := Poll(ctx, id); status != StatusExpired || session != nil {
		t.Fatalf("expired poll = %v %v", session, status)
	}
	if err := Confirm(ctx, id, 1); err == nil {
		t.Fatal("expired session should not confirm")
	}
}

func TestCanonicalIDAcceptsCompactUUID(t *testing.T) {
	compact := "0198f3a72c0070008000000000000001"
	id, ok := CanonicalID(compact)
	if !ok {
		t.Fatal("compact uuid should parse")
	}
	if id != "0198f3a7-2c00-7000-8000-000000000001" {
		t.Fatalf("canonical = %s", id)
	}
	if Scene(id) != compact {
		t.Fatalf("scene = %s", Scene(id))
	}
}

func TestCodeCache(t *testing.T) {
	_, ctx := newTestRedis(t)
	id, _, err := Create(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := Code(ctx, id); ok {
		t.Fatal("no code yet")
	}
	if ok, err := SetCode(ctx, id, []byte("png")); err != nil || !ok {
		t.Fatalf("set code = %v %v", ok, err)
	}
	if code, ok, err := Code(ctx, id); err != nil || !ok || string(code) != "png" {
		t.Fatalf("code = %q %v %v", code, ok, err)
	}
}

func TestExpiredSessionDoesNotAcceptCode(t *testing.T) {
	mr, ctx := newTestRedis(t)
	id, _, err := Create(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mr.FastForward(SessionTTL + time.Second)
	if ok, err := SetCode(ctx, id, []byte("png")); err != nil || ok {
		t.Fatalf("expired session set code = %v %v", ok, err)
	}
}

func TestCacheUnavailableWithoutRedis(t *testing.T) {
	redisx.Default = nil
	if _, _, err := Create(context.Background()); err == nil {
		t.Fatal("Redis 不可用时应返回错误")
	}
}
