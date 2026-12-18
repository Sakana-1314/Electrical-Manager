package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
)

func TestValidateWSTurnID(t *testing.T) {
	got, err := validateWSTurnID(" turn-1 ")
	if err != nil || got != "turn-1" {
		t.Fatalf("valid turn id rejected: %q %v", got, err)
	}
	if _, err := validateWSTurnID("  "); wsErrCode(err) != "IDEMPOTENCY_KEY_REQUIRED" {
		t.Fatalf("blank turn id should be required: %v", err)
	}
	if _, err := validateWSTurnID("bad key"); wsErrCode(err) != "IDEMPOTENCY_KEY_INVALID" {
		t.Fatalf("invalid turn id should be invalid: %v", err)
	}
}

func TestWSOriginAllowed(t *testing.T) {
	old := config.S.CORSOrigins
	config.S.CORSOrigins = []string{"https://app.example.com", ".example.org"}
	defer func() { config.S.CORSOrigins = old }()

	req := func(origin string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ws", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	if !wsOriginAllowed(req("")) {
		t.Fatal("missing Origin (miniprogram/native) should be allowed")
	}
	if !wsOriginAllowed(req("https://app.example.com")) || !wsOriginAllowed(req("https://sub.example.org")) {
		t.Fatal("configured origins should be allowed")
	}
	if wsOriginAllowed(req("https://evil.example.net")) {
		t.Fatal("unknown origin should be rejected")
	}
}

func TestServeWSRejectsDisallowedOrigin(t *testing.T) {
	old := config.S.CORSOrigins
	config.S.CORSOrigins = []string{"https://app.example.com"}
	defer func() { config.S.CORSOrigins = old }()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/agent/ws", serveWS)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/agent/ws?project_id=1", nil)
	req.Header.Set("Origin", "https://evil.example.net")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["code"] != "FORBIDDEN" {
		t.Fatalf("unexpected error body: %s %v", rec.Body.String(), err)
	}
}

func wsErrCode(err error) string {
	code, _ := wsErrorCode(err)
	return code
}
