package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/idempotency"
)

type fakeIdempotencyStore struct {
	state       idempotency.State
	stored      *idempotency.StoredResponse
	beginCalls  int
	completeArg *idempotency.StoredResponse
	completeKey string
	abortCalls  int
	beginErr    error
}

func (f *fakeIdempotencyStore) Begin(context.Context, string, string) (idempotency.State, *idempotency.StoredResponse, error) {
	f.beginCalls++
	return f.state, f.stored, f.beginErr
}

func (f *fakeIdempotencyStore) Complete(_ context.Context, key, _ string, resp idempotency.StoredResponse) error {
	f.completeKey = key
	f.completeArg = &resp
	return nil
}

func (f *fakeIdempotencyStore) Abort(context.Context, string, string) error {
	f.abortCalls++
	return nil
}

func newIdempotentEngine(store IdempotencyStore, handler HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetIdempotencyStore(store)
	r.POST("/api/v1/demo", H(handler))
	return r
}

func postDemo(engine *gin.Engine, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestIdempotencyReplaysStoredResponse(t *testing.T) {
	store := &fakeIdempotencyStore{
		state: idempotency.StateDone,
		stored: &idempotency.StoredResponse{
			Status: 201, ContentType: "application/json", Body: []byte(`{"id":9}`),
		},
	}
	called := false
	engine := newIdempotentEngine(store, func(c *Ctx) error {
		called = true
		return c.Created(map[string]any{"id": 1})
	})
	rec := postDemo(engine, `{"name":"x"}`, map[string]string{"Idempotency-Key": "k1"})
	if called {
		t.Fatal("重放时不应执行处理函数")
	}
	if rec.Code != 201 || rec.Body.String() != `{"id":9}` {
		t.Fatalf("replay = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get(IdempotentReplayHeader) != "true" {
		t.Fatal("缺少 Idempotent-Replay 响应头")
	}
}

func TestIdempotencyProcessingAndReused(t *testing.T) {
	called := false
	store := &fakeIdempotencyStore{state: idempotency.StateProcessing}
	engine := newIdempotentEngine(store, func(c *Ctx) error { called = true; return c.OK(nil) })
	rec := postDemo(engine, `{}`, map[string]string{"Idempotency-Key": "k1"})
	if rec.Code != 409 || called {
		t.Fatalf("processing = %d called=%v", rec.Code, called)
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["code"] != "REQUEST_IN_PROGRESS" || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("processing body = %v header=%q", body, rec.Header().Get("Retry-After"))
	}

	store.state = idempotency.StateKeyReused
	rec = postDemo(engine, `{}`, map[string]string{"Idempotency-Key": "k1"})
	if rec.Code != 409 {
		t.Fatalf("reused = %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["code"] != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("reused body = %v", body)
	}
}

func TestIdempotencyCompletesAfterCommit(t *testing.T) {
	store := &fakeIdempotencyStore{state: idempotency.StateNew}
	engine := newIdempotentEngine(store, func(c *Ctx) error {
		return c.Created(map[string]any{"id": 5})
	})
	rec := postDemo(engine, `{"name":"x"}`, map[string]string{"Idempotency-Key": "k1"})
	if rec.Code != 201 {
		t.Fatalf("status = %d", rec.Code)
	}
	if store.completeArg == nil || store.completeArg.Status != 201 || !strings.Contains(string(store.completeArg.Body), `"id":5`) {
		t.Fatalf("complete = %+v", store.completeArg)
	}
	if store.abortCalls != 0 {
		t.Fatalf("abort calls = %d", store.abortCalls)
	}
}

func TestIdempotencyAbortsOnError(t *testing.T) {
	store := &fakeIdempotencyStore{state: idempotency.StateNew}
	engine := newIdempotentEngine(store, func(c *Ctx) error {
		return apperr.New("VALIDATION_ERROR", "bad")
	})
	rec := postDemo(engine, `{}`, map[string]string{"Idempotency-Key": "k1"})
	if rec.Code != 422 {
		t.Fatalf("status = %d", rec.Code)
	}
	if store.abortCalls != 1 || store.completeArg != nil {
		t.Fatalf("abort=%d complete=%+v", store.abortCalls, store.completeArg)
	}
}

func TestIdempotencySkippedWithoutKeyOrForMultipart(t *testing.T) {
	store := &fakeIdempotencyStore{state: idempotency.StateNew}
	engine := newIdempotentEngine(store, func(c *Ctx) error { return c.NoContent() })
	postDemo(engine, `{}`, nil)
	if store.beginCalls != 0 {
		t.Fatalf("无 Idempotency-Key 时不应调用 Begin：%d", store.beginCalls)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo", strings.NewReader("--x--"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	req.Header.Set("Idempotency-Key", "k1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if store.beginCalls != 0 {
		t.Fatalf("multipart 不应调用 Begin：%d", store.beginCalls)
	}
}

func TestIdempotencyFailsOpenWhenRedisErrors(t *testing.T) {
	store := &fakeIdempotencyStore{state: idempotency.StateNew, beginErr: context.DeadlineExceeded}
	engine := newIdempotentEngine(store, func(c *Ctx) error { return c.OK(map[string]any{"ok": true}) })
	rec := postDemo(engine, `{}`, map[string]string{"Idempotency-Key": "k1"})
	if rec.Code != 200 {
		t.Fatalf("Redis 故障时应 fail-open，实际 %d", rec.Code)
	}
	if store.completeArg != nil {
		t.Fatal("Begin 失败时不应 Complete")
	}
}
