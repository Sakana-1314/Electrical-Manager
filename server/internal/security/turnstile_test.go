package security

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTurnstileStub(t *testing.T, handler func(form map[string]string) (int, map[string]any)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			t.Fatalf("content-type = %q", ct)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		status, body := handler(form)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestVerifyTurnstileAcceptsValidToken(t *testing.T) {
	var seen map[string]string
	srv := newTurnstileStub(t, func(form map[string]string) (int, map[string]any) {
		seen = form
		return 200, map[string]any{
			"success":  true,
			"action":   "login",
			"hostname": "electrical.yangrucheng.top",
		}
	})
	err := VerifyTurnstile(context.Background(), "token-1", TurnstileConfig{
		Secret:        "secret-1",
		Action:        "login",
		Hostnames:     []string{"electrical.yangrucheng.top"},
		ClientIP:      "203.0.113.5",
		SiteverifyURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("应校验通过：%v", err)
	}
	if seen["secret"] != "secret-1" || seen["response"] != "token-1" || seen["remoteip"] != "203.0.113.5" {
		t.Fatalf("siteverify 表单 = %v", seen)
	}
}

func TestVerifyTurnstileRejectsActionResultHostname(t *testing.T) {
	cases := []struct {
		name string
		body map[string]any
	}{
		{"success=false", map[string]any{"success": false, "error-codes": []string{"invalid-input-response"}}},
		{"action 不匹配", map[string]any{"success": true, "action": "other", "hostname": "electrical.yangrucheng.top"}},
		{"hostname 不在白名单", map[string]any{"success": true, "action": "login", "hostname": "evil.example.com"}},
		{"hostname 为空", map[string]any{"success": true, "action": "login"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTurnstileStub(t, func(map[string]string) (int, map[string]any) { return 200, tc.body })
			err := VerifyTurnstile(context.Background(), "token", TurnstileConfig{
				Secret:        "secret",
				Hostnames:     []string{"electrical.yangrucheng.top"},
				SiteverifyURL: srv.URL,
			})
			if err == nil {
				t.Fatal("应拒绝")
			}
		})
	}
}

func TestVerifyTurnstileRejectsMissingTokenAndUpstreamErrors(t *testing.T) {
	for _, token := range []string{"", "   ", strings.Repeat("a", 2049)} {
		if err := VerifyTurnstile(context.Background(), token, TurnstileConfig{
			Secret:    "secret",
			Hostnames: []string{"electrical.yangrucheng.top"},
		}); err == nil {
			t.Fatalf("token %q 应被拒绝", token)
		}
	}
	srv := newTurnstileStub(t, func(map[string]string) (int, map[string]any) { return 500, map[string]any{} })
	if err := VerifyTurnstile(context.Background(), "token", TurnstileConfig{
		Secret:        "secret",
		Hostnames:     []string{"electrical.yangrucheng.top"},
		SiteverifyURL: srv.URL,
	}); err == nil {
		t.Fatal("上游 500 应失败")
	}
	if err := VerifyTurnstile(context.Background(), "token", TurnstileConfig{
		Hostnames: []string{"electrical.yangrucheng.top"},
	}); err == nil {
		t.Fatal("空 secret 应失败")
	}
}

func TestSetTestTurnstileURLOverridesEndpoint(t *testing.T) {
	SetTestTurnstileURL("http://127.0.0.1:1234/")
	t.Cleanup(func() { SetTestTurnstileURL("") })
	if got := turnstileSiteverifyURL(); got != "http://127.0.0.1:1234" {
		t.Fatalf("siteverify url = %q", got)
	}
}
