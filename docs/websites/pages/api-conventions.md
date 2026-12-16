# 接口约定

对外 API 的错误响应结构与状态码使用规则；全部错误码见 [错误码总表](/api-error-codes)。

## 核心约定：禁止 HTTP 404

**对外 API 不使用 HTTP 404**：资源不存在与路径错误必须区分，前者是正常业务分支，后者是调用方路径写错。

| 场景 | HTTP | code | 实现 |
| --- | --- | --- | --- |
| 按 ID / UUID 查询的资源不存在（物资、用户、流水、图片等） | 400 | `NOT_FOUND` | `apperr.NotFound(resource)` / `apperr.New("NOT_FOUND", …)`；客户端按响应体 `code` 判断，不依赖状态码 |
| 请求打到不存在的 API 路径 | 400 | `ROUTE_NOT_FOUND` | `server/internal/app` 的 Gin `NoRoute` 处理器直接返回 400，message 为「接口路径不存在」，框架默认的 404 不会出现 |
| 路径存在但方法不匹配 | 405 | `HTTP_ERROR` | Gin `NoMethod` 处理器返回，message 为 `Method Not Allowed` |
| 前端路由级「页面不存在」 | — | — | `web/src/views/NotFoundView.vue`，浏览器端 UI 展示，不涉及 HTTP 状态码 |

```json
{ "code": "NOT_FOUND", "message": "二级库物资不存在", "details": {}, "request_id": "…" }
```

## 错误响应体结构

| 字段 | 说明 |
| --- | --- |
| `code` | 业务错误码，全局唯一（完整清单见 [错误码总表](/api-error-codes)） |
| `message` | 人类可读的中文提示 |
| `details` | 可选的结构化详情（校验错误、版本号、状态机上下文等） |
| `request_id` | 请求追踪 ID，与应用日志关联 |

```json
{
  "code": "VERSION_CONFLICT",
  "message": "数据已被其他用户修改，请刷新后重试",
  "details": {"expected": 3, "actual": 5},
  "request_id": "…"
}
```

### 422 校验错误体

请求参数（路径 / 查询 / 请求头 / 请求体）校验失败统一返回 422 `VALIDATION_ERROR`，message 为「请求参数校验失败」。
同一请求里的全部字段错误合并成一次响应，放在 `details.errors` 数组里，每项是与 Pydantic 兼容的结构：

| 字段 | 说明 |
| --- | --- |
| `type` | 错误类型，如 `missing`、`int_parsing`、`string_too_long`、`greater_than_equal`、`literal_error`、`value_error` |
| `loc` | 出错位置，首元素是参数来源（`path` / `query` / `header` / `body`），其后是字段名或数组下标 |
| `msg` | 英文错误说明 |
| `input` | 原始输入值 |
| `ctx` | 可选，校验规则的上下文（如长度上限 `max_length`） |

数据库输入类错误（SQLSTATE 22）兜底为 422 时无法定位具体字段，`details.errors` 返回空数组。

```json
{
  "code": "VALIDATION_ERROR",
  "message": "请求参数校验失败",
  "details": {
    "errors": [
      {"type": "greater_than_equal", "loc": ["query", "page"], "msg": "Input should be greater than or equal to 1", "input": "0", "ctx": {"ge": 1}}
    ]
  },
  "request_id": "…"
}
```

## 状态码使用总表

| HTTP 状态码 | 用途 | 典型 code |
| --- | --- | --- |
| 200 / 201 / 204 | 成功 | 创建 201、无内容 204 |
| 400 | 请求无法满足 | 业务校验失败、`NOT_FOUND`、`ROUTE_NOT_FOUND`、多数上游封装错误 |
| 401 | 未认证或凭证无效 | `INVALID_TOKEN`、`UNAUTHORIZED`、`INVALID_CREDENTIALS` |
| 403 | 权限不足 | `PERMISSION_DENIED`、`FORBIDDEN` |
| 409 | 版本冲突 / 数据约束冲突 / 状态机不允许 | `VERSION_CONFLICT`、`DATA_CONFLICT`、`INVALID_STATUS_TRANSITION` |
| 413 | 请求体过大 | `IMAGE_TOO_LARGE` |
| 422 | 请求参数校验失败 | `VALIDATION_ERROR` |
| 429 | 登录失败次数过多（按客户端 IP 临时锁定，响应头 `Retry-After` 为剩余秒数） | `TOO_MANY_LOGIN_ATTEMPTS` |
| 500 | 服务内部错误 | `INTERNAL_SERVER_ERROR`、`DATABASE_ERROR`、`DATABASE_QUERY_ERROR` |
| 502 / 503 | 上游不可用 / 服务不可用 | `WECHAT_ACCESS_TOKEN_FAILED`、`WECHAT_AUTH_UNAVAILABLE`、`DATABASE_UNAVAILABLE`、`AGENT_NOT_CONFIGURED` |

`HTTP_ERROR` 只用于方法不匹配（405），状态码由 `NoMethod` 处理器直接指定，因此不出现在默认状态码映射里。

## 代码实现位置

| 职责 | 位置 |
| --- | --- |
| 错误码 → 默认状态码映射 | `server/internal/apperr`（`defaultStatusByCode`，`apperr.New` 据此推断状态码） |
| 错误到响应体的统一映射 | `server/internal/web`（`WriteError`：业务错误、校验错误、数据库错误与未知错误） |
| 未匹配路径 / 方法 | `server/internal/app`（Gin `NoRoute` → `ROUTE_NOT_FOUND`、`NoMethod` → `HTTP_ERROR`） |
| 校验错误（422） | `server/internal/web`（`Params` 收集参数错误，`ValidationError` → `VALIDATION_ERROR`） |
| 文档一致性测试 | `server` 目录下 `go test ./...` |

## 新增错误码

1. 在 `server/internal/apperr` 的 `defaultStatusByCode` 登记默认状态码（若所有调用点都用 `WithStatus` 显式指定可跳过）。
2. 在 [错误码总表](/api-error-codes) 对应分类补一行：code、HTTP 状态码、含义、来源包。
3. 跑 `cd server && go test ./...`。

## 更新接口的可选字段语义

更新（PATCH）里「整体替换」的字段（`image_ids`、`before_image_ids` / `after_image_ids` 等）必须区分
「没传」和「传空」，否则脚本 / 客户端只改一个字段就会顺手清掉附件：

| 请求里的写法 | 服务端行为 |
| --- | --- |
| 字段省略，或显式传 `null` | **不改动**该字段对应的图片 |
| 显式传 `[]` | 清空图片 |
| 显式传 id 列表 | 按列表整体替换（列表顺序即 `sort_order`） |

实现约定：更新用的请求结构体里这些字段写成指针切片 `*[]string`（省略与 `null` 都解码为 `nil`），服务层只在
`data.ImageIDs != nil` 时才替换；只有「新建」的结构体才用普通切片并预填空列表。
网页端表单每次都显式带上图片列表，所以这条差异只影响直接调用接口的脚本 / 客户端。

## 附件（图片）删除的三道闸

图片的业务链路是「上传到全局附件池 → 业务表按 `file_id` 引用」，因此删除要过三道闸，任何一道都不能替代另外两道：

| 闸 | 位置 | 规则 |
| --- | --- | --- |
| ① 引用门禁 | `file.SoftDeleteImage` / `file.SoftDeleteUnreferenced`（`server/internal/service/file`） | 被引用次数 > 0 的附件不允许删除；批量标记只挑「零引用」的行 |
| ② 新人保护期 | `file.SoftDeleteUnreferenced` | 上传未满 `AttachmentUnreferencedMinAgeDays`（7）天、且从未被引用的附件本轮不标记，避免「刚上传、还没挂到业务上」的图片被整批扫走；跳过数量在回执的 `skipped_recent_count` 里回报 |
| ③ 保留期 + 复查 | `file.PurgeDeletedAttachments`（由附件清理后台任务调用） | 软删除后保留 7 个完整自然日，到期后的第一个凌晨 2 点**逐张复查引用**：有新引用就撤销删除，仍无引用才物理清除 |

配套接口：`GET /files/images/attachments/delete-unreferenced/preview` 先返回会被标记的数量与明细
（`total` / `items`）以及被保护期跳过的数量（`protected_count` / `protect_days`），管理员确认后再调
`POST /files/images/attachments/delete-unreferenced`。

图片集合发生变化（新增 / 移除）时会写一条 `IMAGES_CHANGED` 业务事件（`business_event_log`），
`before_data` / `after_data` 里带上变更前后的 `image_ids` 与增删明细：图片从业务记录上被摘掉不会
留下别的痕迹（附件池与磁盘文件都还在，只是不再被引用），所以变更必须自己留痕。

## 写接口幂等（`Idempotency-Key`）

除 `GET / HEAD / OPTIONS` 外的请求都可以带 `Idempotency-Key: <字符串>`（最长 256）。
服务端在 Redis 里按键去重，键的作用域是
`项目 + 用户 + 方法 + 路径 + 客户端键`，并记录请求体 SHA-256：

| 情况 | 行为 |
| --- | --- |
| 首次提交 | 先占位（处理中 2 分钟），照常执行，事务提交后保存响应（保留 60 分钟） |
| 重试同一次提交 | 已完成 → 直接重放原状态码、`Content-Type` 与响应体，并带 `Idempotent-Replay: true` |
| 首次仍在处理 | 409 `REQUEST_IN_PROGRESS`，`Retry-After: 1`；客户端提示稍后重试，不自动重放 |
| 同 key 不同请求体 | 409 `IDEMPOTENCY_KEY_REUSED`，避免把上一次结果错误地当成这一次 |
| 处理失败 / 回滚 / 非 2xx | 删除占位，修正后可用同一个键重试 |

不参与幂等：登录 / 刷新 / 扫码等 `/auth/*` 路径、用户管理 `/users*`（响应会回显长期接口令牌）、MCP `/mcp/`（JSON-RPC 长协议，不按 HTTP 写接口处理）、流式接口 `POST /api/v1/agent-conversations/{conversation_id}/messages`（见下文「流式响应」）、`multipart/form-data` 上传、文件响应。
Redis 不可用时 **fail-open**（照常执行，只记日志），`/health` 会返回 503 `CACHE_UNAVAILABLE`。
库存流水与小程序隐患另有请求体 `client_request_id` + 数据库唯一键的业务幂等键，两者可同时使用。

客户端行为：`web/src/api/client.ts` 给每个写请求自动生成幂等键（自动重试复用同一份 config，
键不变）；表单用 `useSubmitKey()` 在一次「打开 → 保存成功」周期内复用同一个键，用户手动重试
也会命中同一次提交（例如二级库物资「先建档、再保存安全库存」两步失败后重试不会重复建档）。
小程序 `utils/request.js` 同样为写请求生成并跨重试复用。

新增写接口时：不要依赖「每次请求都一定执行」（可能被重放），副作用要么可重复执行，要么放在
事务内；上传类接口只能保证单次执行，不能靠幂等键重传大文件。

## 流式响应（SSE）

内置智能体的发消息接口 `POST /api/v1/agent-conversations/{conversation_id}/messages`（必须带
`?project_id=` 作为申购类工具的项目上下文）走 `web.HStream`：

| 阶段 | 行为 |
| --- | --- |
| 建立流之前 | 依赖（登录 / 项目）先执行，失败返回普通 JSON 错误；参数校验、会话归属、权限、工具可用性、冲突等也在开始流之前完成，错误按常规 JSON + 状态码返回（如缺失项目 400 `PROJECT_REQUIRED`、他人会话 400 `NOT_FOUND`、权限不足 403、同消息处理中 409 `REQUEST_IN_PROGRESS`、模型未配置 503 `AGENT_NOT_CONFIGURED`） |
| 流式响应 | 校验通过后返回 `200` + `text/event-stream`；事件为 `event: <名称>\ndata: <JSON>`，依次可能为 `delta`（`{text}` 文本增量）、`tool`（工具调用轨迹，`status` 为 `running` / `done` / `error`）、`error`（`{code, message}` 生成失败）、`done`（`{conversation_id, message_id, status}`，`status` 为 `COMPLETE` / `FAILED` / `INTERRUPTED`） |
| 幂等 | 不使用通用 `Idempotency-Key`；请求体 `client_message_id` 作为本轮 `turn_id`：同键已完成 / 已失败时重放已保存事件，同一键仍在生成中返回 409 `REQUEST_IN_PROGRESS` |
| 断连 / 停止 | 客户端断开请求会取消生成并落库 `INTERRUPTED`；流开始后的错误只能以 SSE `error` 事件返回 |

扫码登录等待接口 `GET /api/v1/auth/qr-sessions/{session_id}/events` 同样走 `web.HStream`（匿名）：

| 阶段 | 行为 |
| --- | --- |
| 建立流之前 | 校验路径参数（失败返回 422 JSON）；Redis 不可用或订阅失败返回 503 `CACHE_UNAVAILABLE` JSON |
| 流式响应 | 返回 `200` + `text/event-stream`，立即写 `: connected` 注释；等待期间每 15 秒发 `: heartbeat` 注释心跳，响应头带 `Cache-Control: no-cache, no-transform` 与 `X-Accel-Buffering: no` 防 CDN / 反向代理超时与缓冲。事件：`confirmed`（`{status, access_token, refresh_token, token_type, user}`，一次性凭据并关闭连接）、`expired`（`{status}`，二维码已过期、已消费或会话不存在，随后关闭连接） |
| 断连 / 重连 | 客户端断线后自动重连（会话状态仍在 Redis，确认结果只能消费一次）；流开始后异常只关闭连接，不返回 JSON 错误 |

## 项目上下文（`project_id` 查询参数）

只有**申购管理**按项目隔离：申购计划、申购记录、物料编码库、价格、分享链接、导入导出任务必须带
`?project_id=<项目 id>`；仓库、华星总库存、二级库 Lite、隐患、台账、工作管理是全局数据，不读取该参数。
项目只由查询参数传递，请求头不参与项目解析。

| 场景 | 行为 |
| --- | --- |
| 申购接口（`/purchase-materials`、`/purchase-plan-templates`、`/purchase-records`、`/material-code-library`、`/shares` 管理端点、`/excel-export-jobs/{id}`） | 必须带 `?project_id=`；缺失 → 400 `PROJECT_REQUIRED`；项目不存在 / 已停用 → 400 `PROJECT_NOT_FOUND` / `PROJECT_DISABLED` |
| 全局业务接口（库存、华星、二级库 Lite、隐患、台账、工作、工作台） | 不读取项目参数，带了也不改变行为 |
| 全局接口（登录、项目列表、管理端用户、系统设置、图片读取） | 不需要项目上下文 |
| 匿名分享页 `GET /shares/{token}` | 不带项目参数，服务端按分享记录所属项目读取数据 |
| 匿名导出下载 `GET /excel-export-jobs/files/{file_uuid}` | 不带项目参数（uuid 不可猜解；查任务行取下载名时按全项目处理） |
| 小程序 | 申购接口自动带 `?project_id=` 切换项目，缺省时落默认项目；仓库 / 隐患 / 台账等全局接口忽略该参数 |
| MCP | 连接链接 `?project_id=` 决定项目（合法且启用的项目优先，缺省或无效时用默认项目）；全部申购工具使用该项目的项目上下文，`purchase_get_workbench` 回显当前用户、项目与项目来源 |
| 内置智能体 | 会话与消息按用户全局保存、不需要项目参数；`POST /agent-conversations/{conversation_id}/messages` 必须带 `?project_id=`，作为本轮申购类工具的项目上下文 |
| 后台任务（导入 / 导出 / 清理） | 任务行仍记录项目用于归属；华星 / 二级库 Lite 的全局导入任务落在默认项目下，仅用于任务记录与并发去重 |

## 前端如何消费

- 前端不按 HTTP 状态码分支，统一读响应体 `code`：`web/src/api/client.ts` 的响应拦截器把错误体转成 `AppError`（含 `code` / `message` / `details` / `request_id`）。
- 业务分支判断写 `error.code === 'NOT_FOUND'`，而不是 `status === 404`。
- Apifox Mock 的错误响应示例取自 `server/scripts/openapi_examples.py` 的 `ApiError`（code 与 message 成对出现，不会是「code 与文案打架」的假数据）。
