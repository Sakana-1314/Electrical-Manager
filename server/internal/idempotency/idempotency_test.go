package idempotency

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

func newTestStore(t *testing.T) (*miniredis.Miniredis, *Store) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	client := redisx.New(rdb, "test:")
	redisx.Default = client
	t.Cleanup(func() { redisx.Default = nil })
	return mr, New(client)
}

func TestBeginCompleteAndReplay(t *testing.T) {
	_, store := newTestStore(t)
	ctx := context.Background()
	key := Key(1, 2, "POST", "/api/v1/hazards", "submit-1")
	hash := RequestHash("POST", "/api/v1/hazards", "", []byte(`{"a":1}`))

	state, stored, err := store.Begin(ctx, key, hash)
	if err != nil || state != StateNew || stored != nil {
		t.Fatalf("begin = %v,%v,%v", state, stored, err)
	}
	// 占位期间同一请求再次到达 → processing。
	if state, _, _ := store.Begin(ctx, key, hash); state != StateProcessing {
		t.Fatalf("second begin = %v", state)
	}
	// 同 key 不同请求体 → reused。
	if state, _, _ := store.Begin(ctx, key, RequestHash("POST", "/api/v1/hazards", "", []byte(`{"a":2}`))); state != StateKeyReused {
		t.Fatalf("different body = %v", state)
	}

	resp := StoredResponse{Status: 201, ContentType: "application/json", Body: []byte(`{"id":7}`)}
	if err := store.Complete(ctx, key, hash, resp); err != nil {
		t.Fatal(err)
	}
	state, stored, err = store.Begin(ctx, key, hash)
	if err != nil || state != StateDone || stored == nil {
		t.Fatalf("replay begin = %v,%v,%v", state, stored, err)
	}
	if stored.Status != 201 || string(stored.Body) != `{"id":7}` || stored.ContentType != "application/json" {
		t.Fatalf("stored = %+v", stored)
	}
	// 已完成但请求体变了 → reused。
	if state, _, _ := store.Begin(ctx, key, RequestHash("POST", "/api/v1/hazards", "", []byte(`{"a":3}`))); state != StateKeyReused {
		t.Fatalf("done different body = %v", state)
	}
}

func TestAbortAllowsRetry(t *testing.T) {
	_, store := newTestStore(t)
	ctx := context.Background()
	key := Key(1, 2, "POST", "/x", "k")
	hash := RequestHash("POST", "/x", "", nil)
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("begin = %v", state)
	}
	if err := store.Abort(ctx, key, hash); err != nil {
		t.Fatal(err)
	}
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("after abort = %v", state)
	}
}

func TestCompleteDoesNotOverwriteOtherHolder(t *testing.T) {
	mr, store := newTestStore(t)
	ctx := context.Background()
	key := Key(1, 2, "POST", "/x", "k")
	hash := RequestHash("POST", "/x", "", nil)
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("begin = %v", state)
	}
	// 占位过期后由另一个请求接管；旧请求的 Complete 不能覆盖它。
	mr.FastForward(DefaultProcessingTTL + time.Second)
	otherHash := RequestHash("POST", "/x", "", []byte(`{"other":true}`))
	if state, _, _ := store.Begin(ctx, key, otherHash); state != StateNew {
		t.Fatalf("take over = %v", state)
	}
	if err := store.Complete(ctx, key, hash, StoredResponse{Status: 200}); err != nil {
		t.Fatal(err)
	}
	if state, _, _ := store.Begin(ctx, key, otherHash); state != StateProcessing {
		t.Fatalf("other holder should still be processing, got %v", state)
	}
}

func TestProcessingExpires(t *testing.T) {
	mr, store := newTestStore(t)
	ctx := context.Background()
	key := Key(1, 2, "POST", "/x", "k")
	hash := RequestHash("POST", "/x", "", nil)
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("begin = %v", state)
	}
	mr.FastForward(DefaultProcessingTTL + time.Second)
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("after ttl = %v", state)
	}
}

func TestCompleteRejectsLargeBody(t *testing.T) {
	_, store := newTestStore(t)
	ctx := context.Background()
	key := Key(1, 2, "POST", "/x", "k")
	hash := RequestHash("POST", "/x", "", nil)
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("begin = %v", state)
	}
	body := make([]byte, DefaultMaxBodyBytes+1)
	if err := store.Complete(ctx, key, hash, StoredResponse{Status: 200, Body: body}); err != ErrBodyTooLarge {
		t.Fatalf("err = %v", err)
	}
	// 超限时占位已删除，允许重试。
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("after too large = %v", state)
	}
}

func TestCorruptRecordIsDeleted(t *testing.T) {
	mr, store := newTestStore(t)
	ctx := context.Background()
	key := Key(1, 2, "POST", "/x", "k")
	hash := RequestHash("POST", "/x", "", nil)
	if err := mr.Set(key, "d:{broken-json"); err != nil {
		t.Fatal(err)
	}
	state, stored, err := store.Begin(ctx, key, hash)
	if err != nil || state != StateNew || stored != nil {
		t.Fatalf("corrupt begin = %v,%v,%v", state, stored, err)
	}
	if mr.Exists(key) {
		t.Fatal("损坏的 d: 记录应被删除")
	}
	// 删除后可正常重新占用并完成。
	if state, _, _ := store.Begin(ctx, key, hash); state != StateNew {
		t.Fatalf("after corrupt cleanup = %v", state)
	}
	if err := store.Complete(ctx, key, hash, StoredResponse{Status: 200}); err != nil {
		t.Fatal(err)
	}
	if state, _, _ := store.Begin(ctx, key, hash); state != StateDone {
		t.Fatalf("after complete = %v", state)
	}
}

func TestUnavailableWithoutClient(t *testing.T) {
	store := New(nil)
	if _, _, err := store.Begin(context.Background(), "k", "h"); err == nil {
		t.Fatal("nil client should return error")
	}
}

func TestRequestHashIncludesQuery(t *testing.T) {
	if RequestHash("POST", "/api/v1/x", "a=1", nil) == RequestHash("POST", "/api/v1/x", "a=2", nil) {
		t.Fatal("query string must be part of the request fingerprint")
	}
	if RequestHash("POST", "/api/v1/x", "a=1&b=2", nil) == RequestHash("POST", "/api/v1/x", "", nil) {
		t.Fatal("empty query and non-empty query must differ")
	}
}

func TestKeyIsScopedAndStable(t *testing.T) {
	base := Key(1, 2, "post", "/api/v1/a", "same")
	if base != Key(1, 2, "POST", "/api/v1/a", "same") {
		t.Fatal("method case should not change key")
	}
	if base == Key(2, 2, "POST", "/api/v1/a", "same") || base == Key(1, 3, "POST", "/api/v1/a", "same") || base == Key(1, 2, "POST", "/api/v1/b", "same") {
		t.Fatal("key must be scoped by project/user/path")
	}
	if base == Key(1, 2, "POST", "/api/v1/a", "other") {
		t.Fatal("client key should change the key")
	}
}
