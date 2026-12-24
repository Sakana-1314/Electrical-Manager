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
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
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
	if store.completeArg == nil || store.completeArg.Status != 201 || !store.completeArg.Encrypted {
		t.Fatalf("complete = %+v", store.completeArg)
	}
	if dec := security.DecryptSecret(string(store.completeArg.Body)); dec == nil || !strings.Contains(*dec, `"id":5`) {
		t.Fatalf("stored body must be encrypted JSON: %v", dec)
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

func TestIdempotencyAbortsOnHandlerPanic(t *testing.T) {
	store := &fakeIdempotencyStore{state: idempotency.StateNew}
	engine := newIdempotentEngine(store, func(c *Ctx) error {
		panic("boom")
	})
	rec := postDemo(engine, `{}`, map[string]string{"Idempotency-Key": "k1"})
	if rec.Code != 500 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if store.abortCalls != 1 || store.completeArg != nil {
		t.Fatalf("panic 后应释放幂等占位：abort=%d complete=%+v", store.abortCalls, store.completeArg)
	}
}

func TestIdempotencyRequiresKeyAndCoversMultipart(t *testing.T) {
	store := &fakeIdempotencyStore{state: idempotency.StateNew}
	engine := newIdempotentEngine(store, func(c *Ctx) error { return c.NoContent() })
	rec := postDemo(engine, `{}`, nil)
	if rec.Code != 400 {
		t.Fatalf("无 Idempotency-Key 应返回 400，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "IDEMPOTENCY_KEY_REQUIRED") {
		t.Fatalf("missing key body = %s", rec.Body.String())
	}
	if store.beginCalls != 0 {
		t.Fatalf("无 Idempotency-Key 时不应调用 Begin：%d", store.beginCalls)
	}

	invalid := postDemo(engine, `{}`, map[string]string{"Idempotency-Key": "bad key"})
	if invalid.Code != 400 || !strings.Contains(invalid.Body.String(), "IDEMPOTENCY_KEY_INVALID") {
		t.Fatalf("invalid key = %d %s", invalid.Code, invalid.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo", strings.NewReader("--x--"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	req.Header.Set("Idempotency-Key", "k1")
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if store.beginCalls != 1 {
		t.Fatalf("multipart 写请求也必须参与幂等：begin=%d", store.beginCalls)
	}
}

func TestCanonicalMultipartFingerprintIgnoresBoundary(t *testing.T) {
	bodyA := "--aaa\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.png\"\r\nContent-Type: image/png\r\n\r\nPNGDATA\r\n--aaa--\r\n"
	bodyB := "--bbb\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.png\"\r\nContent-Type: image/png\r\n\r\nPNGDATA\r\n--bbb--\r\n"
	a, okA := canonicalMultipartBody("multipart/form-data; boundary=aaa", []byte(bodyA))
	b, okB := canonicalMultipartBody("multipart/form-data; boundary=bbb", []byte(bodyB))
	if !okA || !okB || string(a) != string(b) {
		t.Fatalf("same multipart content with different boundaries must hash equally (%v %v)", okA, okB)
	}
	bodyC := "--aaa\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.png\"\r\nContent-Type: image/png\r\n\r\nOTHER\r\n--aaa--\r\n"
	c, okC := canonicalMultipartBody("multipart/form-data; boundary=aaa", []byte(bodyC))
	if !okC || string(a) == string(c) {
		t.Fatal("different file content must change the fingerprint")
	}
}

func TestIdempotencyExemptsTestHooksAndMCP(t *testing.T) {
	store := &fakeIdempotencyStore{state: idempotency.StateNew}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetIdempotencyStore(store)
	r.POST("/__test__/hook", H(func(c *Ctx) error { return c.OK(map[string]any{"ok": true}) }))
	r.POST("/api/v1/mcp/", H(func(c *Ctx) error { return c.OK(map[string]any{"ok": true}) }))
	for _, path := range []string{"/__test__/hook", "/api/v1/mcp/"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s should be exempt, got %d %s", path, rec.Code, rec.Body.String())
		}
	}
	if store.beginCalls != 0 {
		t.Fatalf("exempt paths must not call Begin: %d", store.beginCalls)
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
