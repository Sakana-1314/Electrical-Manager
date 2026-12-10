package middleware

import (
	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
)

const (
	// apiContentSecurityPolicy 用于普通接口：不加载任何外部资源、禁止被 iframe 嵌套。
	apiContentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'"
	// docsContentSecurityPolicy 单独放行 Swagger UI：脚本 / 样式来自 jsDelivr（含内联脚本与样式），
	// 图标来自 fastapi.tiangolo.com，Swagger 自带 data: 图片，页面同源读取 openapi.json。
	docsContentSecurityPolicy = "default-src 'none'; " +
		"script-src 'unsafe-inline' https://cdn.jsdelivr.net; " +
		"style-src 'unsafe-inline' https://cdn.jsdelivr.net; " +
		"img-src 'self' data: https://fastapi.tiangolo.com; " +
		"font-src 'self' data: https://cdn.jsdelivr.net; " +
		"connect-src 'self'; frame-ancestors 'none'"
)

// SecurityHeaders 为所有响应补安全响应头，并默认禁止缓存（在 c.Next() 之前设置，处理函数可用同名头覆盖，
// 如图片 / 小程序码的长缓存）。它注册在中间件链最外层，因此 NoRoute / NoMethod / Recovery 的响应同样带上这些头。
//
// 刻意不设置 Cross-Origin-Opener-Policy / Cross-Origin-Resource-Policy：前者会切断油猴脚本等
// 打开窗口对 window.opener 的访问，后者会阻止跨域页面直接加载图片。
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if config.S.Environment == "production" {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if c.Request.URL.Path == "/api/docs" {
			h.Set("Content-Security-Policy", docsContentSecurityPolicy)
		} else {
			h.Set("Content-Security-Policy", apiContentSecurityPolicy)
		}
		h.Set("Cache-Control", "no-store")
		c.Next()
	}
}
