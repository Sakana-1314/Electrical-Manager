package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

type sample struct {
	Name string `json:"name"`
	IDs  []int  `json:"ids"`
}

func newTestRedis(t *testing.T) (*miniredis.Miniredis, context.Context) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	redisx.Default = redisx.New(rdb, "test:")
	t.Cleanup(func() { redisx.Default = nil })
	return mr, context.Background()
}

func TestGetOrLoadCachesAndBumpInvalidates(t *testing.T) {
	_, ctx := newTestRedis(t)
	scope := Scope("hazard", "options", "1")
	calls := 0
	load := func(context.Context) (sample, error) {
		calls++
		return sample{Name: "v1", IDs: []int{1, 2}}, nil
	}

	first, err := GetOrLoad(ctx, scope, time.Minute, load)
	if err != nil || first.Name != "v1" || calls != 1 {
		t.Fatalf("first = %+v err=%v calls=%d", first, err, calls)
	}
	second, err := GetOrLoad(ctx, scope, time.Minute, load)
	if err != nil || second.Name != "v1" || calls != 1 {
		t.Fatalf("second = %+v err=%v calls=%d（应命中缓存）", second, err, calls)
	}

	if err := Bump(ctx, scope); err != nil {
		t.Fatal(err)
	}
	load = func(context.Context) (sample, error) {
		calls++
		return sample{Name: "v2"}, nil
	}
	third, err := GetOrLoad(ctx, scope, time.Minute, load)
	if err != nil || third.Name != "v2" || calls != 2 {
		t.Fatalf("third = %+v err=%v calls=%d（版本递增后应回源）", third, err, calls)
	}
}

func TestGetOrLoadExpires(t *testing.T) {
	mr, ctx := newTestRedis(t)
	scope := Scope("work", "tags", "1")
	calls := 0
	load := func(context.Context) (sample, error) {
		calls++
		return sample{Name: "v1"}, nil
	}
	if _, err := GetOrLoad(ctx, scope, time.Minute, load); err != nil {
		t.Fatal(err)
	}
	mr.FastForward(2 * time.Minute)
	if _, err := GetOrLoad(ctx, scope, time.Minute, load); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d（TTL 到期后应回源）", calls)
	}
}

func TestVersionedScopesShareBump(t *testing.T) {
	_, ctx := newTestRedis(t)
	version := Scope("purchase", "options", "1")
	firstCalls, secondCalls := 0, 0
	loadFirst := func(context.Context) (sample, error) {
		firstCalls++
		return sample{Name: "a"}, nil
	}
	loadSecond := func(context.Context) (sample, error) {
		secondCalls++
		return sample{Name: "b"}, nil
	}
	if _, err := GetOrLoadVersioned(ctx, Scope(version, "filter-a"), version, time.Minute, loadFirst); err != nil {
		t.Fatal(err)
	}
	if _, err := GetOrLoadVersioned(ctx, Scope(version, "filter-b"), version, time.Minute, loadSecond); err != nil {
		t.Fatal(err)
	}
	if err := Bump(ctx, version); err != nil {
		t.Fatal(err)
	}
	if _, err := GetOrLoadVersioned(ctx, Scope(version, "filter-a"), version, time.Minute, loadFirst); err != nil {
		t.Fatal(err)
	}
	if _, err := GetOrLoadVersioned(ctx, Scope(version, "filter-b"), version, time.Minute, loadSecond); err != nil {
		t.Fatal(err)
	}
	if firstCalls != 2 || secondCalls != 2 {
		t.Fatalf("first=%d second=%d（同一版本递增应让所有变体失效）", firstCalls, secondCalls)
	}
}

func TestGetOrLoadDoesNotCacheErrors(t *testing.T) {
	_, ctx := newTestRedis(t)
	scope := Scope("ledger", "tags", "1")
	calls := 0
	load := func(context.Context) (sample, error) {
		calls++
		if calls == 1 {
			return sample{}, errors.New("boom")
		}
		return sample{Name: "ok"}, nil
	}
	if _, err := GetOrLoad(ctx, scope, time.Minute, load); err == nil {
		t.Fatal("loader 错误应透传")
	}
	out, err := GetOrLoad(ctx, scope, time.Minute, load)
	if err != nil || out.Name != "ok" || calls != 2 {
		t.Fatalf("out=%+v err=%v calls=%d", out, err, calls)
	}
}

func TestGetOrLoadFailsOpenWithoutRedis(t *testing.T) {
	redisx.Default = nil
	out, err := GetOrLoad(context.Background(), Scope("x"), time.Minute, func(context.Context) (sample, error) {
		return sample{Name: "direct"}, nil
	})
	if err != nil || out.Name != "direct" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if err := Bump(context.Background(), Scope("x")); err != nil {
		t.Fatalf("Redis 不可用时 Bump 不应报错：%v", err)
	}
}

func TestBumpAfterCommitAppliedOnlyOnCommit(t *testing.T) {
	_, ctx := newTestRedis(t)
	scope := Scope("purchase", "options", "9")
	calls := 0
	load := func(context.Context) (sample, error) {
		calls++
		return sample{Name: "v1"}, nil
	}
	if _, err := GetOrLoad(ctx, scope, time.Minute, load); err != nil {
		t.Fatal(err)
	}

	rolledBack := db.ProjectSession(ctx, 9)
	BumpAfterCommit(rolledBack, scope)
	rolledBack.Rollback()
	if _, err := GetOrLoad(ctx, scope, time.Minute, load); err != nil || calls != 1 {
		t.Fatalf("回滚不应递增版本: err=%v calls=%d", err, calls)
	}

	committed := db.ProjectSession(ctx, 9)
	BumpAfterCommit(committed, scope)
	if err := committed.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := GetOrLoad(ctx, scope, time.Minute, load); err != nil || calls != 2 {
		t.Fatalf("提交后应递增版本并回源: err=%v calls=%d", err, calls)
	}
}
