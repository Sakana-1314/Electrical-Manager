package webopen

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

// 票据是一次性的：兑换后立即失效，重复兑换必须失败。
func TestTicketIsSingleUse(t *testing.T) {
	_, ctx := newTestRedis(t)
	token, expires, err := Create(ctx, 7, 3, "/warehouse/stock")
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || !expires.After(time.Now()) {
		t.Fatalf("票据非法：%q %v", token, expires)
	}
	ticket, ok, err := Take(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || ticket.UserID != 7 || ticket.ProjectID != 3 || ticket.Path != "/warehouse/stock" {
		t.Fatalf("首次兑换应返回票据内容，实际 %#v %v", ticket, ok)
	}
	if _, ok, _ := Take(ctx, token); ok {
		t.Fatal("票据兑换后必须失效")
	}
}

// 过期票据不可兑换。
func TestExpiredTicketIsRejected(t *testing.T) {
	mr, ctx := newTestRedis(t)
	token, _, err := Create(ctx, 1, 1, "/")
	if err != nil {
		t.Fatal(err)
	}
	mr.FastForward(TicketTTL + time.Second)
	if _, ok, _ := Take(ctx, token); ok {
		t.Fatal("过期票据不应可兑换")
	}
}

func TestUnknownTicket(t *testing.T) {
	_, ctx := newTestRedis(t)
	if _, ok, err := Take(ctx, "missing"); err != nil || ok {
		t.Fatalf("未知票据 = %v %v", ok, err)
	}
	if _, ok, err := Take(ctx, ""); err != nil || ok {
		t.Fatalf("空票据 = %v %v", ok, err)
	}
}
