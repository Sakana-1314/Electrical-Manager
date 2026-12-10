package system

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// registerTestHooks 仅在 APP_TEST_HOOKS=1 时注册测试钩子（契约测试用）：
//
//	POST /__test__/auth/reset-login-limit → {"ok": true}
//
// 登录失败锁定保存在服务进程内存里，契约测试需要用例之间相互隔离；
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
}
