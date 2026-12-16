package system

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/qrlogin"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

func setupQRRedis(t *testing.T) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	redisx.Default = redisx.New(rdb, "test:")
	t.Cleanup(func() { redisx.Default = nil })
}

func newQREventsServer(t *testing.T) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := web.NewRouter(engine.Group("/api/v1"))
	router.Stream("GET", "/qr-sessions/{session_id}/events", qrSessionEvents)
	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)
	return srv
}

func TestQrSessionEventsSendsConnectedAndHeartbeat(t *testing.T) {
	setupQRRedis(t)
	previous := qrlogin.HeartbeatInterval
	qrlogin.HeartbeatInterval = 20 * time.Millisecond
	t.Cleanup(func() { qrlogin.HeartbeatInterval = previous })

	id, _, err := qrlogin.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	srv := newQREventsServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, srv.URL+"/api/v1/qr-sessions/"+id+"/events", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("content-type = %q", got)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-cache, no-transform" {
		t.Fatalf("cache-control = %q", got)
	}
	if got := resp.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("x-accel-buffering = %q", got)
	}

	lines := make(chan string, 32)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	waitForLine := func(want string) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("stream closed before %q", want)
				}
				if line == want {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %q", want)
			}
		}
	}
	waitForLine(": connected")
	waitForLine(": heartbeat")
	// 取消请求模拟浏览器断开：SSE 处理函数应随请求上下文结束，不泄漏等待循环。
	cancel()
}

func TestQrSessionEventsUnknownSessionEmitsExpired(t *testing.T) {
	setupQRRedis(t)
	srv := newQREventsServer(t)
	resp, err := http.Get(
		srv.URL + "/api/v1/qr-sessions/0198f3a7-2c00-7000-8000-000000000001/events",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var event, data string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event:") {
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		}
		if strings.HasPrefix(line, "data:") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	if event != "expired" {
		t.Fatalf("event = %q, data = %q", event, data)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(data), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["status"] != "expired" {
		t.Fatalf("payload = %v", payload)
	}
}

func TestQrSessionEventsCacheUnavailableReturnsJSONBeforeStream(t *testing.T) {
	previous := redisx.Default
	redisx.Default = nil
	t.Cleanup(func() { redisx.Default = previous })
	srv := newQREventsServer(t)
	resp, err := http.Get(
		srv.URL + "/api/v1/qr-sessions/0198f3a7-2c00-7000-8000-000000000001/events",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("content-type = %q", got)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["code"] != "CACHE_UNAVAILABLE" {
		t.Fatalf("payload = %v", payload)
	}
}

func TestQrSessionEventsRejectsInvalidSessionID(t *testing.T) {
	setupQRRedis(t)
	srv := newQREventsServer(t)
	resp, err := http.Get(srv.URL + "/api/v1/qr-sessions/short/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}
