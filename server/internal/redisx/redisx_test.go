package redisx

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

func newTestClient(t *testing.T) (*miniredis.Miniredis, *Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	Default = New(rdb, "t:")
	t.Cleanup(func() { Default = nil })
	return mr, Default
}

func TestOpenPingsAndSetsDefault(t *testing.T) {
	mr := miniredis.RunT(t)
	client, err := Open(context.Background(), "redis://"+mr.Addr()+"/0", "t:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		Default = nil
	})
	if !Ready() {
		t.Fatal("Open 后 Ready() 应为 true")
	}
	if got := Key("qr", "sess", "abc"); got != "t:qr:sess:abc" {
		t.Fatalf("Key = %q", got)
	}
}

func TestOpenRejectsUnreachableServer(t *testing.T) {
	// 关掉 miniredis 后再连，模拟启动时 Redis 不可用。
	mr := miniredis.RunT(t)
	addr := mr.Addr()
	mr.Close()
	if _, err := Open(context.Background(), "redis://"+addr+"/0", "t:"); err == nil {
		t.Fatal("Redis 不可用时 Open 应返回错误")
	}
}

func TestGetSetGetDel(t *testing.T) {
	_, c := newTestClient(t)
	ctx := context.Background()
	if err := c.Set(ctx, "k", "v", time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if v, ok, err := c.Get(ctx, "k"); err != nil || !ok || v != "v" {
		t.Fatalf("Get = %q,%v,%v", v, ok, err)
	}
	v, ok, err := c.GetDel(ctx, "k")
	if err != nil || !ok || v != "v" {
		t.Fatalf("GetDel = %q,%v,%v", v, ok, err)
	}
	if _, ok, _ := c.Get(ctx, "k"); ok {
		t.Fatal("GetDel 后键应不存在")
	}
}

func TestIncrWithTTL(t *testing.T) {
	mr, c := newTestClient(t)
	ctx := context.Background()
	for i := int64(1); i <= 3; i++ {
		count, ttl, err := c.IncrWithTTL(ctx, Key("n"), 30*time.Second)
		if err != nil {
			t.Fatalf("IncrWithTTL: %v", err)
		}
		if count != i {
			t.Fatalf("count = %d, want %d", count, i)
		}
		if ttl <= 0 {
			t.Fatalf("ttl = %v", ttl)
		}
	}
	mr.FastForward(31 * time.Second)
	if _, ok, _ := c.Get(ctx, Key("n")); ok {
		t.Fatal("TTL 到期后键应消失")
	}
}

func TestLockExclusiveAndTokenRelease(t *testing.T) {
	mr, c := newTestClient(t)
	ctx := context.Background()
	key := Key("lock", "demo")
	lock, ok, err := c.TryLock(ctx, key, 10*time.Second)
	if err != nil || !ok {
		t.Fatalf("TryLock = %v,%v", ok, err)
	}
	if _, ok, _ := c.TryLock(ctx, key, 10*time.Second); ok {
		t.Fatal("同一把锁不应被重复获取")
	}
	// 换一个持有者令牌也不能删别人的锁。
	if err := c.Set(ctx, key, "other", 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := lock.Release(ctx); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if v, ok, _ := c.Get(ctx, key); !ok || v != "other" {
		t.Fatal("令牌不匹配时不应删除锁")
	}
	// 原持有者的锁已失效，但键还在（被 other 占用）。
	mr.FastForward(11 * time.Second)
	if ok, err := c.WithLock(ctx, key, 10*time.Second, func(context.Context) error { return nil }); err != nil || !ok {
		t.Fatalf("锁过期后应可重新获取: %v,%v", ok, err)
	}
}

func TestAcquireBusyAndRenew(t *testing.T) {
	mr, c := newTestClient(t)
	ctx := context.Background()
	key := Key("lock", "lease")
	lock, err := c.Acquire(ctx, key, 10*time.Second)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if _, err := c.Acquire(ctx, key, 10*time.Second); !errors.Is(err, ErrLockBusy) {
		t.Fatalf("重复获取应返回 ErrLockBusy，得到 %v", err)
	}
	mr.FastForward(8 * time.Second)
	if err := lock.Renew(ctx); err != nil {
		t.Fatalf("Renew: %v", err)
	}
	mr.FastForward(5 * time.Second)
	if ok, err := c.Exists(ctx, key); err != nil || !ok {
		t.Fatalf("续期后锁应仍然存在: %v,%v", ok, err)
	}
	mr.FastForward(6 * time.Second)
	if err := lock.Renew(ctx); !errors.Is(err, ErrLockLost) {
		t.Fatalf("锁过期后续期应返回 ErrLockLost，得到 %v", err)
	}
	if err := lock.Release(ctx); err != nil {
		t.Fatalf("Release: %v", err)
	}
}

func TestAcquireWithoutRedis(t *testing.T) {
	var c *Client
	if _, err := c.Acquire(context.Background(), "k", time.Second); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("应返回 ErrUnavailable，得到 %v", err)
	}
	var lock *Lock
	if err := lock.Renew(context.Background()); !errors.Is(err, ErrLockLost) {
		t.Fatalf("空锁续期应返回 ErrLockLost，得到 %v", err)
	}
}

func TestDeleteByPattern(t *testing.T) {
	_, c := newTestClient(t)
	ctx := context.Background()
	if err := c.Set(ctx, Key("a", "1"), "x", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := c.Set(ctx, Key("a", "2"), "x", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := c.Set(ctx, Key("b", "1"), "x", time.Minute); err != nil {
		t.Fatal(err)
	}
	n, err := c.DeleteByPattern(ctx, Key("a", "*"))
	if err != nil || n != 2 {
		t.Fatalf("DeleteByPattern = %d,%v", n, err)
	}
	if ok, _ := c.Exists(ctx, Key("b", "1")); !ok {
		t.Fatal("不应删除其它前缀的键")
	}
}
