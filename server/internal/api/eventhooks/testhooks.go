// Package eventhooks 提供仅测试环境可用的领域事件 dispatcher 手动触发端点。
package eventhooks

import (
	"context"
	"os"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/events"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// Register 注册测试钩子：POST /__test__/events/dispatch → {"count": n}
func Register(r *web.Router) {
	if os.Getenv("APP_TEST_HOOKS") != "1" {
		return
	}
	g := r.Group("/__test__/events")
	g.POST("/dispatch", func(c *web.Ctx) error {
		count := 0
		for count < 200 {
			processed, err := events.ProcessOnce(context.Background())
			if err != nil {
				return err
			}
			if !processed {
				break
			}
			count++
		}
		return c.OK(map[string]any{"count": count})
	})
}
