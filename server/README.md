# 电气无忧 服务端

## AI Agent / MCP 服务

每个管理端用户都有一个永不过期的 UUID v4 接口令牌。管理端用户页面与用户设置可一键复制接口令牌、
带令牌的 MCP 地址或 MCP JSON 配置，也可重新生成令牌；重新生成后旧令牌立即失效。普通业务接口与 MCP
都按令牌所属用户的权限位鉴权：

```text
X-API-Token: <接口令牌>
Authorization: Bearer <接口令牌>
```

MCP 使用 Streamable HTTP，服务地址格式为：

```text
https://<服务域名>/api/v1/mcp/?token=<接口令牌>
```

支持自定义请求头的 MCP 客户端也可以把地址设为不含查询参数的 `/api/v1/mcp/`，并发送
`X-API-Token` 或 `Authorization: Bearer <接口令牌>`。服务端同时支持 URL 参数与请求头鉴权；MCP 链接只携带
`token`，不带 `project_id` 参数；管理端复制的 MCP JSON 配置使用 `headers.X-API-Token`。申购类工具固定使用
默认项目作为项目上下文。

MCP 工具不再转发网页接口，而是来自 `internal/service/agent` 的专用「工具能力」注册表：工具直接调用
业务 service，按当前用户权限位与管理员启停状态过滤，并同时供站内智能体使用。21 个工具（11 个申购工具 + 10 个台账工具）按 AI
任务而不是网页接口设计：

- 工作台与查询：`purchase_get_workbench`（上下文、待办数量与示例）、`purchase_search_plans`（按
  `bucket` 业务阶段查询与游标分页）、`purchase_get_plan`、`purchase_lookup_material_code`、
  `purchase_search_records`、`purchase_get_record`、`purchase_search_templates`。
- 写入：`purchase_create_plan`、`purchase_update_plan`、`purchase_transfer_plans`（支持 `dry_run`
  预检，存在阻塞时整批不执行）、`purchase_update_record`（修改类工具带 `version` 乐观锁）。
- 返回面向模型精简：计划 / 记录带 `workflow_stage`、`blocking_reasons`、`available_actions`，结果带
  `summary` 与 `suggested_next`；错误返回 JSON `{code, message, details, suggested_next}`，歧义给候选、
  版本冲突给当前版本。

MCP 不接受 SQL、数据库表名或任意 URL，也不再提供 `find_api_operations` / `describe_api_operation` /
`call_api_operation`。只读用户不能借助 MCP 执行写操作；MCP 地址本身包含永久令牌，应视为密码保存并仅通过
HTTPS 使用。管理端「智能体能力」三个独立页面可查看工具、提示词模板与智能体目录，并由系统管理员启停（目录本身在代码侧固定，不再允许新建 / 编辑 / 删除或配置资源）。

站内「智能体」页使用代码侧固定智能体（申购助手 / 聊天小伙伴 / 台账查询助手，各自绑定写死的工具范围）与同一套工具流式对话，会话与消息持久化在 `agent_conversation` /
`agent_message`。模型接口只通过环境变量配置（OpenAI 兼容 `/chat/completions`，需支持 tools 与流式输出）：

```text
APP_AGENT_LLM_ENABLED=true
APP_AGENT_LLM_BASE_URL=https://api.deepseek.com/v1
APP_AGENT_LLM_API_KEY=...
APP_AGENT_LLM_MODEL=deepseek-chat
```

未启用模型时站内智能体不可用并提示未配置，能力管理与 MCP 仍可正常使用。

## 图片一致性与悬空文件

上传接口会在 `file_object` 记录提交成功后才返回 201；提交失败时同步回收已写入的磁盘文件。业务关联表只保存 `file_id`，文件名固定为 `<file_id>.png`，前端按 ID 拼接 `/api/v1/files/images/{file_id}`。

- `GET /api/v1/files/images/orphans?older_than_hours=24`：系统管理员查看未引用记录、无记录磁盘文件及磁盘缺失记录。
- `DELETE /api/v1/files/images/orphans?older_than_hours=24`：删除未引用记录和无记录磁盘文件；默认 24 小时保护期，避免误删刚上传但尚未绑定的图片。

数据库结构以 `../docs/references/database/init.sql` 为准，业务服务不会在运行时修改数据库结构。
仓库只保留 init.sql，不保存增量迁移脚本；已有数据库的结构调整由部署方自行完成（先备份，再参照
init.sql 改库）。

Go 1.26 + Gin + pgx（database/sql + sqlx）+ PostgreSQL 16+ + Redis 7+，实现细节见 [架构设计](../docs/websites/pages/dev-architecture.md)。

## 目录结构

| 路径 | 说明 |
| --- | --- |
| `cmd/server` | 入口：读配置、连 Redis（失败退出）、初始化日志与连接池、执行启动清理、启动后台任务与 HTTP 服务；`server healthcheck` 供容器健康检查 |
| `internal/api/<模块>` | 路由与处理函数（依赖顺序、参数校验、响应） |
| `internal/service/<模块>` | 业务逻辑与 SQL |
| `internal/schema` | 请求 / 响应结构体（与接口契约字段、格式逐一对应） |
| `internal/model` | 表结构体（与 init.sql 一致） |
| `internal/web` | Gin 之上的薄封装：依赖链、参数校验（422 错误体）、提交事务后再写响应、统一错误体 |
| `internal/db` | 请求级事务会话、项目隔离上下文、SQL 方言转换、语句耗时统计、错误分类 |
| `internal/auth` | 管理端 / 小程序鉴权、权限位与项目依赖；登录失败限流（Redis） |
| `internal/redisx` | Redis 连接与键前缀、分布式锁、固定窗口计数 |
| `internal/openapi` | 内嵌的接口契约副本（`docs/openapi.yaml`），供 `/api/v1/openapi.json`、`/api/docs` 与 MCP 使用 |
| `templates` | Excel 导出模板（运行时目录由 `APP_TEMPLATE_DIR` 指定） |
| `tests` | 黑盒契约测试（pytest 通过 HTTP 调用运行中的服务，直连同一 PostgreSQL 校验落库结果） |

## 安全响应头与缓存

每个 HTTP 响应都带以下安全头（HSTS 仅在 `APP_ENVIRONMENT=production` 时输出；由 `internal/middleware` 的 `SecurityHeaders` 在中间件链最外层统一设置，
未匹配路由与 panic 兜底的响应同样适用）：

| 响应头 | 值 |
| --- | --- |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `DENY` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Content-Security-Policy` | 普通接口 `default-src 'none'; frame-ancestors 'none'`；`/api/docs` 单独放行 Swagger UI 依赖的 jsDelivr CDN、favicon 站点与内联脚本 / 样式 |
| `Cache-Control` | 默认 `no-store`；图片、小程序码等需要长缓存的接口在自身响应里覆盖 |
| `Strict-Transport-Security` | 仅 `APP_ENVIRONMENT=production`：`max-age=31536000; includeSubDomains` |

## 接口性能响应头

非生产环境（`APP_ENVIRONMENT` 不是 `production`）的每个 HTTP 响应额外带有服务端耗时分项
（均在服务端计量，不含网络传输时间），可用于判断接口慢在数据库、慢在应用计算，还是慢在网络链路；
生产环境不输出这些头，避免向客户端泄露内部执行细节（`X-Request-ID` 始终输出）：

| 响应头 | 含义 |
| --- | --- |
| `X-Response-Time` | 服务端处理总耗时（毫秒），从收到请求到生成响应 |
| `X-DB-Time` | 其中数据库语句执行耗时合计（毫秒） |
| `X-Compute-Time` | 其中应用计算耗时（毫秒）= 总耗时 - 数据库耗时，含参数校验、权限、编码、序列化等 |
| `X-DB-Queries` | 本次请求执行的 SQL 条数，便于识别 N+1 |
| `X-Request-ID` | 本次请求标识，与访问日志中的 `request_id` 一致（请求头传入时沿用；所有环境都输出） |

示例：`X-Response-Time: 63.44` + `X-DB-Time: 0.79` + `X-Compute-Time: 62.65` 表示耗时几乎
全在应用计算（密码哈希等）；`X-DB-Time` 接近 `X-Response-Time` 则说明瓶颈在数据库。

数据库耗时由请求级会话（`internal/db`）在每条语句执行时按请求累计，后台任务（定时清理、Webhook 投递等）的 SQL
不计入任何请求。访问日志同样记录 `db=… query` 与 `compute=…` 分项。跨域部署时
`Access-Control-Expose-Headers` 暴露 `Content-Disposition`、`X-Request-ID` 与 `Retry-After`（登录限流等
429 响应的重试等待秒数）。

## 跨域配置

后端通过 CORS 中间件（`internal/middleware`）处理跨域，优先从 `Referer` 解析前端站点，缺失或无效时回退到 `Origin`，并为预检和正常响应补齐 CORS Header。本项目不使用 HTTP 404 状态码：资源不存在返回 `400 + NOT_FOUND`，未匹配路径返回 `400 + ROUTE_NOT_FOUND`，详见 [接口约定](../docs/websites/pages/api-conventions.md)。跨域完整说明见 [部署指南](../docs/websites/pages/guide.md#前后端分离部署)。

## 本地启动

要求 Go 1.26+、PostgreSQL 16+ 和 Redis 7+：

```bash
cp ../docs/env/backend.env.example .env
psql -h <数据库地址> -U <用户名> -d <数据库名> -f ../docs/references/database/init.sql
docker run --rm -d -p 6379:6379 --name em-redis redis:7-alpine   # 本地 Redis
go run ./cmd/server
```

`APP_DATABASE_URL` 沿用 `postgresql+asyncpg://user:pass@host:5432/db` 写法（也接受 `postgresql://`）。
`APP_REDIS_URL` 默认 `redis://127.0.0.1:6379/0`，启动时 PING 失败会直接退出。
空数据库初始化通过 `../docs/references/database/init.sql` 完成；`/health` 同时检查数据库与 Redis。
不提供远程任意 SQL 接口。接口文档位于 `http://localhost:8000/api/docs`。初始账号为 `admin`、
`warehouse`、`purchase`、`readonly`，初始密码均为 `123456`，首次登录后请修改。

## 验证与契约

```bash
gofmt -l .                    # 应无输出
go vet ./...
go test ./...                 # 单元测试 + 契约 / 文档一致性校验
go test ./internal/archtest   # 模块边界：API 层零 SQL、service 只访问本模块拥有的表
tools/run_contract_tests.sh   # 黑盒契约测试：重建本地 PostgreSQL 测试库、启动服务、运行 tests/
```

黑盒契约测试需要 `pip install -r tests/requirements.txt`、本机 PostgreSQL（默认 `postgres@127.0.0.1:5432`，
可用 `PGHOST` / `PGPORT` / `PGUSER` / `PGPASSWORD` 覆盖）和本机 Redis（默认 `redis://127.0.0.1:6379/1`，
可用 `APP_REDIS_URL` 覆盖）。

接口契约以 `../docs/openapi.yaml` 为唯一来源（手工维护）：改接口时先改契约，再执行 `make sync-openapi`
同步内嵌副本；`go test ./internal/app` 会校验契约里的每个操作都有路由、且没有契约外的业务路由。
`python scripts/openapi_examples.py` 可为契约补齐示例。

生产部署前必须修改 `APP_JWT_SECRET`。扫码出库小程序还需要配置
`APP_WECHAT_MINI_PROGRAM_APP_ID` 和 `APP_WECHAT_MINI_PROGRAM_APP_SECRET`。多个小程序分别按
相同顺序用英文逗号分隔，例如 `wx-app-1,wx-app-2` 和 `secret-1,secret-2`，两边数量必须一致，
并可继续追加。AppSecret 只能保存在后端。
图片位于 `server/data/uploads/`，应与 PostgreSQL 使用相同备份周期。

运行日志默认写入 `server/data/logs/spare-parts-api.log`。日志每天轮转，历史文件按
`YYYY-MM` 目录归档并保留 90 天；可通过 `APP_LOG_DIR` 和 `APP_LOG_BACKUP_COUNT` 调整。
控制台默认输出 ANSI 颜色，设置 `NO_COLOR=1` 可关闭。请求日志与登录 IP 限速依次采用
`CF-Connecting-IP`、`EO-Connecting-IP`、`X-Real-IP`、`X-Forwarded-For` 中的有效 IP；部署时应由可信反向代理覆盖这些请求头，且不要把后端端口直接暴露给公网。
