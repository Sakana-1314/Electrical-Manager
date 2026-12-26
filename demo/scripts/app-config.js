// 部署期运行时配置：默认留空，回退到构建期注入的 VITE_API_BASE_URLS / VITE_API_BASE_URL，
// 都未配置时走同源 /api/v1（nginx 反代）。
// Cloudflare Workers 部署时由 scripts/deploy-worker.mjs 覆写本文件，指向生产后端；
// 因此同一份构建产物可以直接复用到 Cloudflare Workers 与 :web 镜像，不必为每个目标重复构建。
window.__APP_CONFIG__ = {}
