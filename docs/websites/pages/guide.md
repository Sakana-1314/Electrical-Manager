# 部署指南

## 组成

| 部分 | 目录 | 发布方式 |
| --- | --- | --- |
| 服务端（Go + Gin） | `server/` | 镜像 `electrical-manager:server` |
| 网页端（Vue 3 + nginx） | `web/` | 镜像 `electrical-manager:web` |
| 小程序 | `miniprogram/` | CI 上传微信小程序代码 |
| 数据库结构与种子数据 | `docs/references/database/init.sql` | 手工初始化 |
| 项目站点（本站） | `docs/websites/` | CI 构建后发布到 `gh-pages` 分支 |
| 接口文档 / Mock | `docs/openapi.yaml` | CI 同步到 Apifox |

接口文档与 Mock 由 CI 从 `docs/openapi.yaml` 同步到 Apifox，在线查看见[接口文档](/api)。

## Docker 部署

前提：外部 PostgreSQL 16+（库先建好）与外部网络 `1panel-network`；Redis 7+ 由 compose 内置的 `redis` 服务提供，不需要单独准备。

```bash
git clone https://github.com/Sakana-1314/Electrical-Manager.git
cd Electrical-Manager
cp docs/env/.env.example .env          # 按注释填写
psql -h <host> -U <user> -d <database> -f docs/references/database/init.sql
docker compose pull
docker compose up -d
```

`docker-compose.yml` 使用 `ghcr.io/sakana-1314/electrical-manager:server` 与 `:web` 两个镜像；端口由 `BACKEND_PORT`（默认 8000）和 `FRONTEND_PORT`（默认 8080）控制。

## 环境变量

至少设置 `APP_DATABASE_URL` 与 `APP_JWT_SECRET`，其余按需：

| 变量 | 说明 |
| --- | --- |
| `APP_DATABASE_URL` | 如 `postgresql+asyncpg://user:pass@postgresql:5432/db`（也接受 `postgresql://`），密码需 URL 编码。 |
| `APP_REDIS_URL` | Redis 连接串，compose 默认 `redis://redis:6379/0`；后端启动时 PING 失败会直接退出。 |
| `APP_REDIS_KEY_PREFIX` | 键前缀，默认 `em:`；多个环境共用一个 Redis 时必须区分。 |
| `APP_JWT_SECRET` | 至少 32 位随机字符串，生产环境必须修改。 |
| `APP_ACCESS_TOKEN_MINUTES` | 登录有效期（分钟），默认 480。 |
| `APP_LOGIN_MAX_ATTEMPTS` | 同一客户端 IP 允许的连续登录失败次数，达到后锁定，默认 20（最小 1）。 |
| `APP_LOGIN_LOCK_MINUTES` | 登录失败锁定分钟数，默认 15（最小 1）；锁定期内该 IP 即使密码正确也返回 429。 |
| `APP_TURNSTILE_ENABLED` / `APP_TURNSTILE_SECRET` / `APP_TURNSTILE_HOSTNAMES` | 账号密码登录人机验证（Cloudflare Turnstile）开关、后端密钥与 hostname 白名单（逗号分隔，填网页端域名）；默认关闭，启用时密钥与白名单必填，登录请求须带 `X-Turnstile-Token` 请求头，验证失败返回 403 `TURNSTILE_FAILED` 且不进入失败计数。前端对应 `VITE_TURNSTILE_SITE_KEY`。 |
| `APP_FERNET_KEY` | 可选，加密用户接口令牌的专用密钥；留空则从 `APP_JWT_SECRET` 派生。 |
| `APP_WECHAT_MINI_PROGRAM_APP_ID` | 电气无忧小程序 AppID，多个按相同顺序用英文逗号分隔。 |
| `APP_WECHAT_MINI_PROGRAM_APP_SECRET` | 与上一项一一对应，只能保存在服务端。 |
| `APP_WECHAT_MINI_PROGRAM_CODE_ENV` | 小程序码环境：`trial` / `release`（默认 `release`）；AppID 取上面第一个已配置项。 |
| `APP_WEB_BASE_URL` | 网页端站点地址（如 `https://spare.example.com`）；小程序「进入网页版」先创建一次性登录交接码，再拼 `/web-open?code=…` 由小程序内 `pages/web-open/web-open` 的 `<web-view>` 加载（需将该域名配置为小程序业务域名）；留空时小程序无法进入网页版。 |
| `APP_FEISHU_WEBHOOK_ENABLED` / `APP_FEISHU_WEBHOOK_URL` / `APP_FEISHU_WEBHOOK_SECRET` / `APP_FEISHU_WEBHOOK_EVENTS` | 飞书机器人推送开关、地址、签名密钥与订阅事件（英文逗号分隔：`stock.outbound.created,stock.inbound.created,mini_program.user.bound`）。 |
| `APP_DINGTALK_WEBHOOK_ENABLED` / `APP_DINGTALK_WEBHOOK_URL` / `APP_DINGTALK_WEBHOOK_SECRET` / `APP_DINGTALK_WEBHOOK_EVENTS` | 钉钉机器人推送，字段同飞书。 |
| `APP_AGENT_LLM_ENABLED` / `APP_AGENT_LLM_BASE_URL` / `APP_AGENT_LLM_API_KEY` / `APP_AGENT_LLM_MODEL` | 智能体模型接口（OpenAI 兼容 `/chat/completions`，支持流式与工具调用）；默认关闭，启用时后三项必填。未配置时站内智能体不可用，MCP 工具能力不受影响。 |
| `BACKEND_PORT` / `FRONTEND_PORT` | 宿主机映射端口，默认 8000 / 8080。 |

登录失败锁定按客户端 IP 计数，不会因为别人尝试登录而封住某个账号；代价是同一 NAT / 代理出口下的用户共享计数，默认阈值取 20 次以降低误伤，可用 `APP_LOGIN_MAX_ATTEMPTS` / `APP_LOGIN_LOCK_MINUTES` 调整。IP 优先取 Cloudflare 的 `CF-Connecting-IP`，缺失时再用 EdgeOne 的 `EO-Connecting-IP`，源站应只接受对应 CDN 的回源（或启用 Authenticated Origin Pulls），避免有人直连源站伪造该头绕过限速。建议同时在 Cloudflare / EdgeOne 对 `/api/v1/auth/login` 配置 IP 速率限制（例如每分钟 30 次），缓解随机用户名喷洒带来的 CPU / 内存压力。

模板见 `docs/env/.env.example`（Compose 部署）与 `docs/env/backend.env.example`、`docs/env/frontend.env.example`（独立部署后端 / 前端时使用）；完整清单（含日志、跨域、限流等）见[架构设计](/dev-architecture)。

## 运行形态

| 组件 | 端口 | 说明 |
| --- | --- | --- |
| 后端 | 8000 | `/health`（DB + Redis 探测）、`/api/docs`（Swagger）、`/api/v1/openapi.json`、`/api/v1/*`、`/api/v1/mcp` |
| 前端 | 容器 80，宿主默认 8080 | Nginx 托管静态资源并代理 `/api` 到后端 |
| Redis | 仅 `1panel-network` 内 | 扫码会话、登录失败锁定、幂等去重与热点缓存；AOF 持久化到 `redis-data` 卷，不映射主机端口 |
| 数据库 | 外部 PostgreSQL 16+ | 由部署方用 `docs/references/database/init.sql` 初始化；容器不自动执行脚本 |
| 持久化 | `uploads`、`preview-cache`、`logs`、`redis-data` 命名卷 | 图片、缩略图、导入/导出文件、日志与 Redis AOF |

## 数据库

| 事项 | 说明 |
| --- | --- |
| 结构与种子数据 | `docs/references/database/init.sql` 是唯一来源，用于新库初始化；Go 测试校验它与 `server/internal/model/models_gen.go` 一致（表、列、NULL 约束），改表结构必须同时改两边。 |
| 初始账号 | `admin`、`warehouse`、`purchase`、`hazard`、`ledger`、`work`、`readonly`，初始密码均为 `123456`，首次登录后请修改。 |
| 已有库升级 | 仓库不保存增量迁移脚本：先备份，再参照 `init.sql` 与现有库结构的差异，按各自流程改库。 |

表结构说明见[数据模型](/dev-data-model)。

## 前后端分离部署

前端用 Vite 构建，后端地址默认在**构建阶段**注入并写进静态产物（Cloudflare Workers 发布时还会覆写 `dist/scripts/app-config.js` 作为部署期运行时配置）；部署后改服务器环境变量不生效，必须重新构建或更新运行时配置。图片直接走当前后端线路的 `/api/v1/files/images`。

### 构建变量

| 变量 | 必填 | 示例 | 说明 |
| --- | --- | --- | --- |
| `VITE_API_BASE_URLS` | 否 | `https://api.example.com` 或 `https://api-a.example.com,https://api-b.example.com` | 后端线路，英文逗号分隔，缺省 `/api/v1`；只填域名会自动补 `/api/v1`，也可填完整 API 根地址；配置多条时首次进入并发探测并选延迟更低的一条，见[双后端线路](#双后端线路) |
| `VITE_API_BASE_URL` | 否 | `https://api.example.com` | 单后端地址（兼容旧构建配置），未设置 `VITE_API_BASE_URLS` 时生效 |
| `VITE_API_PROXY` | 否 | `http://localhost:8000` | 仅 `npm run dev` 的本地代理 |
| `VITE_BASE_PATH` | 否 | `/Electrical-Manager/demo/` | 部署到子路径时用，默认 `/` |
| `VITE_TURNSTILE_SITE_KEY` | 否 | `0x4AAAAAAHNXMxF3r2lc7k38`（当前生产 widget） | 账号密码登录的 Cloudflare Turnstile 公开 site key（非机密）；留空不启用登录人机验证，启用时后端必须同时设置 `APP_TURNSTILE_ENABLED=true` |
| `VITE_TURNSTILE_SCRIPT_URL` | 否 | `https://challenges.cloudflare-cn.com/turnstile/v0/api.js?render=explicit` | 可选，覆盖 Turnstile 脚本地址（中国大陆站点使用 `challenges.cloudflare-cn.com`，默认官方 `challenges.cloudflare.com`） |

所有 `VITE_*` 都会暴露给浏览器，禁止放密钥、Token。地址末尾可带斜杠，构建会自动清理。

### 构建

| 平台 | 命令 |
| --- | --- |
| Linux | `cd web && npm ci && VITE_API_BASE_URLS=https://api.example.com npm run build` |
| PowerShell | `Set-Location web; npm ci; $env:VITE_API_BASE_URLS='https://api.example.com'; npm run build` |

产物在 `web/dist/`，CD 阶段把它发布到静态站点、对象存储或 CDN 即可。

### 双后端线路

`VITE_API_BASE_URLS` 用英文逗号配置多条后端地址后，网页首次进入会并发请求每条线路的 `GET /api/v1/system/version`，选耗时最低的一条；结果存在浏览器 `sessionStorage`，同一标签页刷新不重复探测。请求遇到连接失败、超时或网关 `502 / 503 / 504` 时自动切到下一条并记入会话，后续请求都走新线路；左下角用户菜单的「线路」子菜单也可手动切换（切换后整页刷新）。只配置一条地址时不发探测请求。

| 项 | 要求 |
| --- | --- |
| 数据一致性 | 多条线路应指向同一套数据库（主备入口 / 同库多域名），否则切换后看到的数据会不同 |
| 跨域 | 每条线路都要在后端 `APP_CORS_ORIGINS` 放行前端站点；探测与业务请求走同一套 CORS 规则 |
| 探测口径 | 只比较 `/version` 首包延迟，不做数据库健康检查；某条线路数据库不可用不会被判为「线路不可用」 |
| 切换范围 | 网络类错误与网关不可用会切；业务 `5xx`、`401`、用户主动取消不切 |

### 环境划分

| 环境 | `VITE_API_BASE_URLS` |
| --- | --- |
| 测试 | `https://api-test.example.com` |
| 生产 | `https://api.example.com` |

每套环境单独出产物，避免同一个静态包跨环境复用。

### 后端跨域

后端用 CORS 中间件（`server/internal/middleware` 的 `CORS`）：优先按 `Referer` 解析前端站点，缺失或无效时回退 `Origin`，并为预检与正常响应（含结构化错误响应）补齐 CORS Header。

```text
Referer: https://spares.example.com/login?redirect=/
Origin: https://spares.example.com
Access-Control-Allow-Origin: https://spares.example.com
Vary: Origin, Referer
```

| 项 | 内容 |
| --- | --- |
| 响应头 | 暴露 `Content-Disposition`、`X-Request-ID` 与 `Retry-After`（登录限速 429 等场景让前端能读到等待秒数） |
| 错误体 | 不使用 HTTP 404，错误统一为结构化业务错误体，见[接口约定](/api-conventions) |

| 配置 | 默认 | 说明 |
| --- | --- | --- |
| `APP_CORS_ALLOW_CREDENTIALS` | `true` | 是否允许携带凭证 |
| `APP_CORS_MAX_AGE` | `86400` | 预检结果缓存秒数 |

正常部署时 `Referer` 所属站点应与浏览器 `Origin` 相同；浏览器不发送 `Referer` 时自动回退 `Origin`。

### 安全响应头与 CSP

静态站与后端接口分开部署，响应头由各自一层下发，不要只配其中一边：

| 层 | 下发位置 | 响应头 |
| --- | --- | --- |
| 静态站（Docker / nginx） | `web/security-headers.conf`、`web/csp.conf`，由 `web/nginx.conf` 各 location include | 基础安全头 + SPA CSP |
| 静态站（Cloudflare Workers） | `web/cloudflare/_headers`（部署时复制为 `dist/_headers`，由 Workers Static Assets 下发） | 基础安全头 + SPA CSP |
| 静态站（EdgeOne Pages） | `web/edgeone.json` 的 `/*` 规则 | 基础安全头 + SPA CSP |
| 后端接口 | `server/internal/middleware` 的安全头中间件 | 基础安全头 + 接口 CSP + `Cache-Control: no-store` |

基础安全头（静态站与 API 都带，错误响应也带）：

```text
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: strict-origin-when-cross-origin
Strict-Transport-Security: max-age=31536000; includeSubDomains
```

静态站的 CSP（`web/csp.conf`、`web/cloudflare/_headers` 与 `web/edgeone.json` 的 `/*` 规则保持一致）：

```text
default-src 'self'; script-src 'self' https://res.wx.qq.com https://challenges.cloudflare.com; style-src 'self' 'unsafe-inline';
img-src 'self' data: blob: https:; font-src 'self' data:; connect-src 'self' https: wss:;
frame-src 'self' https://challenges.cloudflare.com; frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'self'
```

| 指令 | 取值理由 |
| --- | --- |
| `script-src 'self' https://res.wx.qq.com https://challenges.cloudflare.com` | 入口页没有内联脚本：主题预置与演示深链回退已外置到 `web/public/scripts/boot-theme.js`、`demo-deeplink.js`，由同源 `<script src>` 阻塞加载；同时禁止内联脚本与 `eval`。`res.wx.qq.com` 用于 `index.html` 以 `async` 引入微信官方 JS-SDK（`jweixin-1.6.0.js`）：通过 `wx.miniProgram.getEnv` 检测是否运行在小程序 web-view 内（据此切换「退出网页版」入口），退出时调用 `wx.miniProgram.reLaunch` 返回小程序首页；非微信浏览器不会触发 `getEnv` 回调。`challenges.cloudflare.com` 用于账号密码登录页按需加载 Turnstile 脚本（`api.js?render=explicit`）；若 `VITE_TURNSTILE_SCRIPT_URL` 换成 `challenges.cloudflare-cn.com`，需同步把该域名加入 `script-src` 与 `frame-src` |
| `frame-src 'self' https://challenges.cloudflare.com` | Turnstile 挑战控件在 iframe 中渲染；`frame-ancestors 'none'` 仍禁止本页被嵌入 |
| `style-src 'self' 'unsafe-inline'` | Naive UI / css-render 在运行时插入 `<style>`，且没有 nonce；这是当前唯一保留的 `unsafe-inline` |
| `img-src 'self' data: blob: https:` | 图片预览使用 data/blob，后端附件可能来自另一个域名的 https |
| `connect-src 'self' https: wss:` | 接口可部署在独立域名（`VITE_API_BASE_URLS`），需要跨域 https 请求；智能体流式对话使用 `wss://` WebSocket |
| `frame-ancestors 'none'` | 与 `X-Frame-Options: DENY` 双重禁止页面被 iframe 嵌入 |

智能体 WebSocket（`GET /api/v1/agent/ws`）需要反向代理 / CDN 支持 HTTP Upgrade 并透传 `Upgrade`、`Connection` 头：仓库内 `web/nginx.conf` 的 `/api/` 已配置 Upgrade 转发与 600 秒读写超时，Vite 开发代理已开启 `ws: true`；若在前面再加 Cloudflare / EdgeOne 或自建 nginx，需确认 WebSocket 已开启且不会缓冲或提前切断长连接（客户端每 20 秒发送 `ping` 心跳）。微信小程序需在小程序后台把后端域名加入 **socket 合法域名**。

接口侧的 CSP 与静态站不同：普通 API 响应是 `default-src 'none'; frame-ancestors 'none'`，并把 `Cache-Control` 默认设为 `no-store`；`/api/docs`（Swagger UI）单独放宽，允许 `cdn.jsdelivr.net`、`fastapi.tiangolo.com` 与内联样式/脚本。因此 `web/nginx.conf` 的 `/api/` 反代只继承基础安全头，不套静态站的 SPA CSP。

**`style-src 'unsafe-inline'` 的残留风险**：攻击者若能把内容注入页面，虽然无法执行脚本，但可以插入 `<style>` / `style=` 做界面伪装、隐藏提示或覆盖点击区域。后续给 Naive UI 的运行时样式加 nonce，或改成构建期样式后，应把该指令收紧为 `'self'`。

**`Referrer-Policy` 与 CORS 的关系**：后端 CORS 优先按 `Referer` 解析前端站点（见上一节），所以这里用 `strict-origin-when-cross-origin` 而不是 `no-referrer`——同源请求保留完整路径便于排障，跨域请求仍发送源（scheme + host + port），CORS 在浏览器不发 `Referer` 时还能回退 `Origin`。若把策略设成 `no-referrer`，跨域请求只剩 `Origin`，旧 WebView / 微信内嵌场景的兼容性会变差。

部署后检查：

```bash
curl -I https://spares.example.com/                  # HTML：no-cache + 基础头 + CSP
curl -I https://spares.example.com/yangrucheng-assets/xxx.js  # 长缓存 immutable + 安全头
curl -I https://api.example.com/api/v1/system/version       # API：基础头 + default-src 'none'
```

若站点前面还有一层反向代理或 CDN，注意 nginx 的 `add_header` 不会自动穿透到带自己 `add_header` 的 location，新增响应头时每个 location 都要 include；CDN 也不要把这些头覆盖或删除。

### Cloudflare Workers

| 项 | 值 |
| --- | --- |
| 部署配置 | `web/wrangler.jsonc`（Workers Static Assets，`assets.directory = ./dist`，`not_found_handling = single-page-application`；SPA 深链回退到 `index.html`）；`main = ./cloudflare/worker.mjs` 只处理 `/*/tSwWPSAZlo.txt`，把任意目录下的校验文件请求回写到根目录的 `web/public/tSwWPSAZlo.txt`，其余请求仍由静态资源直接返回 |
| 访问域名 | 自定义域名 `electrical.yangrucheng.top`（`routes` 中 `custom_domain: true`，部署时自动绑定到 Worker `electrical-manager`） |
| 后端地址 | 部署时由 `web/scripts/deploy-worker.mjs` 写入 `dist/scripts/app-config.js` 的运行时配置 `window.__APP_CONFIG__.apiBaseUrls`，默认 `https://electrical.797966.xyz`；可用 `VITE_API_BASE_URLS`（或兼容旧变量 `VITE_API_BASE_URL`）覆盖。不写运行时配置时回退构建期变量或同源 `/api/v1`（`:web` 镜像走 nginx 反代，与 Workers 复用同一份 `dist`） |
| Turnstile | 公开 site key 由仓库变量 `TURNSTILE_SITE_KEY` 传给构建与 Workers 运行时配置（`VITE_TURNSTILE_SITE_KEY`），同一份 `dist` 用于 `:web` 镜像；`VITE_TURNSTILE_SCRIPT_URL` 可在需要中国大陆脚本域名时覆盖 |
| 构建与发布 | `cd web && npm run build:worker` 构建并准备 `dist`（含运行时配置与 `dist/_headers`）；`npm run deploy:worker` 构建后通过 `npx --yes wrangler@latest deploy` 发布（需要 Node.js 22+，CI 使用最新 LTS Node 26；另需 `CLOUDFLARE_API_TOKEN` 与 `CLOUDFLARE_ACCOUNT_ID`）；CI 用 `node scripts/deploy-worker.mjs --deploy-only` 复用已构建产物直接部署 |
| CI 自动发布 | `.github/workflows/deploy.yml`（Node 26）：PR 阶段只跑测试；push 到 `main` 或手动触发时构建一次业务网页端产物，分发给 Cloudflare Workers 与 `:web` 镜像，并构建发布站点（仓库 Secret `CLOUDFLARE_API_TOKEN`、仓库变量 `CLOUDFLARE_ACCOUNT_ID`） |
| 安全响应头与缓存 | `web/cloudflare/_headers` 复制为 `dist/_headers` 后由 Workers 下发：`/*` → 基础安全头 + SPA CSP + `Cache-Control: no-cache`；`/yangrucheng-assets/*` → `public, max-age=31536000, immutable`；`/*.png`、`/*.jpg` → `public, max-age=1209600`（14 天） |

`_headers` 的规则按路径 UTF-8 字节序匹配，`/*` 会先于 `/yangrucheng-assets/*` 与 `/*.png` 生效，因此长缓存规则里用 `! Cache-Control` 先移除全局的 `no-cache`，再写入自己的 `Cache-Control`。部署后应检查响应头与深链回退：

```bash
curl -I https://electrical.yangrucheng.top/dashboard                 # 200 + no-cache + CSP + 基础头
curl -I https://electrical.yangrucheng.top/yangrucheng-assets/x.js   # immutable 长缓存 + 安全头（无 no-cache）
curl -I https://electrical.yangrucheng.top/logo.png                  # 14 天缓存 + 安全头
curl -s https://electrical.yangrucheng.top/share/tSwWPSAZlo.txt       # 任意目录校验文件回写到根目录文件
```

### EdgeOne Pages

| 项 | 值 |
| --- | --- |
| 部署配置 | `web/edgeone.json`（EdgeOne 项目根目录为 `web/`） |
| 构建命令 | `npm run build` 经 `web/scripts/build.mjs` 在 POSIX 构建机上先尽量提升 `nofile`，再执行 `vue-tsc -b && vite build`（即 `build:ci`）。EdgeOne 构建容器的 nofile 软限制较低，直接构建可能报 `EMFILE: too many open files`；若平台仍失败，把构建命令改成 `sh -c 'ulimit -n 65535; npm run build'`。 |
| 构建产物 | `dist/`（JS/CSS 在 `dist/yangrucheng-assets/`，文件名带内容 hash） |
| 校验文件回写 | `rewrites` 把 `/*/tSwWPSAZlo.txt` 回写到根目录的 `/tSwWPSAZlo.txt`（与 Cloudflare Workers 一致），任意目录下的校验文件请求都返回 `web/public/tSwWPSAZlo.txt` |
| 安全响应头 | `/*` 规则下发基础安全头与 SPA CSP（与 nginx 的 `security-headers.conf` / `csp.conf` 一致） |
| 缓存规则 | `/*` → `Cache-Control: no-cache`（入口 HTML 与深链每次协商）；`/yangrucheng-assets/*` → `public, max-age=31536000, immutable`；`/*.png`、`/*.jpg` → `public, max-age=1209600`（14 天） |

图片（`logo.png`、`qrcode.png`）在 `dist/` 根目录，因此 png/jpg 规则用全站后缀匹配而非限定在 `yangrucheng-assets/` 内；`edgeone.json` 的 `source` 是 URL 通配符（以 `/` 开头、最多一个 `*`）。

`/*` 的 `no-cache` 是兜底：除带 hash 的构建资源外，入口 HTML、`/scripts/` 下的引导脚本和演示深链都走协商缓存，发版后不会继续用 14 天前的旧入口。更具体的 `/yangrucheng-assets/*` 与 `/*.png`、`/*.jpg` 规则负责长缓存。

EdgeOne 对多条同时命中的 `headers` 规则的优先级没有写在文档里。部署后必须用 `curl -I` 分别检查：

```bash
curl -I https://electrical.example.com/dashboard                 # no-cache + CSP + 基础头
curl -I https://electrical.example.com/yangrucheng-assets/x.js   # immutable 长缓存
curl -I https://electrical.example.com/logo.png                  # 14 天缓存
curl -s https://electrical.example.com/share/tSwWPSAZlo.txt       # 任意目录校验文件回写到根目录文件
```

若发现全局 `no-cache` 覆盖了 `/yangrucheng-assets/*` 的长缓存（表现为资源也返回 `no-cache`），说明该平台按「先匹配」而非「更具体优先」处理规则：把资源规则移到 `/*` 之前，或在 EdgeOne 控制台改用具名缓存规则。

### TLS 最低版本

TLS 1.0 / 1.1 与 SHA-1 套件属于 Cloudflare / EdgeOne 控制台配置，不是代码问题，部署时必须确认：

| 项 | 要求 |
| --- | --- |
| 最低版本 | Cloudflare 与 EdgeOne 均把 Minimum TLS Version 设为 **TLS 1.2**，关闭 1.0 / 1.1 |
| 最高版本 | 开启 TLS 1.3（两端支持时优先协商 1.3） |
| 证书与套件 | 不使用 SHA-1 签名套件；证书链完整、域名与站点一致 |
| 复核 | `testssl.sh --protocols --cipher-per-proto https://你的域名`，确认输出里没有 TLS 1.0 / 1.1 与 SHA-1 |

HSTS 只有在 HTTPS 正常后才生效；首次开启前确认全站（含 API 与图片域名）都能用 HTTPS 访问，避免把用户锁在无法访问的域名上。

## 文档站点

本站由 `docs/websites/` 下的 VitePress 工程构建：CI 在 `main` 变更时构建并推送到 `gh-pages` 分支，由 GitHub Pages 发布。

```bash
cd docs/websites
npm install
npm run dev        # 本地预览
npm run build      # 产物在 .vitepress/dist
```
