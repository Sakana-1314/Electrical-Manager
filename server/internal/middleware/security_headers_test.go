package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
)

// withEnvironment 临时切换进程环境（config.S.Environment），测试结束恢复。
func withEnvironment(t *testing.T, env string) {
	t.Helper()
	prev := config.S.Environment
	config.S.Environment = env
	t.Cleanup(func() { config.S.Environment = prev })
}

func securityEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeaders(), RealIP(), RequestContext())
	r.GET("/ping", func(c *gin.Context) { c.String(200, "pong") })
	r.GET("/api/docs", func(c *gin.Context) { c.String(200, "docs") })
	r.GET("/image", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.String(200, "png")
	})
	return r
}

func TestSecurityHeadersOnRegularRoutes(t *testing.T) {
	withEnvironment(t, "development")
	rec := httptest.NewRecorder()
	securityEngine().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	h := rec.Header()
	for name, want := range map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Referrer-Policy":         "strict-origin-when-cross-origin",
		"Cache-Control":           "no-store",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
	} {
		if got := h.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if got := h.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("开发环境不应输出 HSTS：%q", got)
	}
	// 刻意不加 COOP / CORP：会切断 window.opener 与跨域图片。
	for _, name := range []string{"Cross-Origin-Opener-Policy", "Cross-Origin-Resource-Policy"} {
		if got := h.Get(name); got != "" {
			t.Errorf("不应输出 %s：%q", name, got)
		}
	}
}

func TestSecurityHeadersAllowSwaggerUIDocs(t *testing.T) {
	withEnvironment(t, "development")
	rec := httptest.NewRecorder()
	securityEngine().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/docs", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"https://cdn.jsdelivr.net", "https://fastapi.tiangolo.com", "'unsafe-inline'", "data:", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("/api/docs CSP 缺少 %q：%s", want, csp)
		}
	}
	if strings.Contains(csp, "default-src 'none'; frame-ancestors") {
		t.Errorf("/api/docs 不应使用普通接口 CSP：%s", csp)
	}
}

func TestHandlerCacheControlOverridesNoStore(t *testing.T) {
	withEnvironment(t, "development")
	rec := httptest.NewRecorder()
	securityEngine().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/image", nil))
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q，处理函数显式设置的值被覆盖", got)
	}
}

func TestTimingHeadersOnlyInDevelopment(t *testing.T) {
	timingHeaders := []string{"X-Response-Time", "X-DB-Time", "X-Compute-Time", "X-DB-Queries"}

	withEnvironment(t, "production")
	rec := httptest.NewRecorder()
	securityEngine().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("生产环境缺少 X-Request-ID")
	}
	for _, name := range timingHeaders {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("生产环境不应输出 %s：%q", name, got)
		}
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Errorf("生产环境 HSTS = %q", got)
	}
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
		"Cache-Control":          "no-store",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("生产环境 %s = %q, want %q", name, got, want)
		}
	}

	withEnvironment(t, "development")
	rec = httptest.NewRecorder()
	securityEngine().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("开发环境缺少 X-Request-ID")
	}
	for _, name := range timingHeaders {
		if rec.Header().Get(name) == "" {
			t.Errorf("开发环境缺少 %s", name)
		}
	}
}
