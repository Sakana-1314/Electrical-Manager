package system

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// registerTestHooks 仅在 APP_TEST_HOOKS=1 时注册测试钩子（契约测试用）：
//
//	POST /__test__/auth/reset-login-limit → {"ok": true}
//	POST /__test__/auth/turnstile         → {"ok": true}（运行时覆盖 Turnstile 配置 / 上游地址）
//	POST /__test__/cache/reset            → {"ok": true}
//
// 登录失败锁定保存在 Redis，缓存值也跨用例存在；契约测试每个用例前清空，
// 避免用例之间的脏数据互相影响。
// 路径相对 /api/v1 回到站点根（与 api/settings 的 Webhook 钩子同一写法），
// 不进入 docs/openapi.yaml，routes_test 会跳过 /__test__ 前缀。
func registerTestHooks(r *web.Router) {
	if os.Getenv("APP_TEST_HOOKS") != "1" {
		return
	}
	r.Raw().POST("/../../__test__/auth/reset-login-limit", func(g *gin.Context) {
		auth.LoginLimiter.ResetAll()
		g.JSON(http.StatusOK, gin.H{"ok": true})
	})
	r.Raw().POST("/../../__test__/auth/turnstile", func(g *gin.Context) {
		var body struct {
			Enabled   *bool    `json:"enabled"`
			Secret    string   `json:"secret"`
			Hostnames []string `json:"hostnames"`
			BaseURL   string   `json:"base_url"`
		}
		if err := json.NewDecoder(g.Request.Body).Decode(&body); err != nil {
			g.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if body.Enabled != nil && !*body.Enabled {
			config.S.Turnstile.Enabled = false
		} else {
			config.S.Turnstile.Enabled = true
			config.S.Turnstile.Secret = body.Secret
			config.S.Turnstile.Hostnames = append([]string{}, body.Hostnames...)
		}
		security.SetTestTurnstileURL(body.BaseURL)
		g.JSON(http.StatusOK, gin.H{"ok": true})
	})
	r.Raw().POST("/../../__test__/cache/reset", func(g *gin.Context) {
		if redisx.Ready() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = redisx.Default.DeleteByPattern(ctx, redisx.Key("cache", "*"))
		}
		g.JSON(http.StatusOK, gin.H{"ok": true})
	})
}
