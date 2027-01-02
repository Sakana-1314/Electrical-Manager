# 接口约定

对外 API 的统一规范：模块化路径前缀、多端共用端点、统一登录态令牌、写请求幂等、错误响应结构与状态码规则；全部错误码见 [错误码总表](/api-error-codes)。

## 统一接口规范

### 1. 版本与功能模块前缀

所有业务接口挂在 `/api/v1` 下，并按功能模块划分一级前缀；同一模块的资源只在该前缀下提供，不再散落成平铺资源路径：

| 模块前缀 | 负责内容（示例资源） |
| --- | --- |
| `/api/v1/auth/*` | 登录 / 刷新 / 当前用户 / 密码 / 登录交接码 / 微信登录与注册 / 扫码会话 / 油猴授权会话 |
| `/api/v1/users/*`、`/projects/*`、`/organizations/*`、`/memos/*` | 用户、申购项目、组织架构、备忘录 |
| `/api/v1/system/*` | 系统设置（`/settings/advanced`）、权限目录（`/permissions`）、版本（`/version`）、三方账号、推送渠道与事件目录 |
| `/api/v1/files/*` | 图片上传 / 读取 / 查重 / 附件池管理（`/files/images...`） |
| `/api/v1/agent/*` | 唯一设定（`/profile`）、工具（`/tools`）、提示词模板（`/prompt-templates...`）、会话与流式消息（`/conversations...`）；均要求 `ai:use` 权限位 |
| `/api/v1/warehouse/*` | 二级库物资（`/materials...`）、库存余额/流水（`/inventory/balances`、`/inventory/operations...`）、华星总库存（`/huaxing-inventory...`）、二级库 Lite（`/lite-inventory...`） |
| `/api/v1/procurement/*` | 申购计划（`/plans`）、周期性计划（`/plan-templates`）、申购记录（`/records`）、同步（`/record-sync`）、物料编码（`/material-codes`）、分享链接（`/shares`）、导出任务（`/export-jobs`） |
| `/api/v1/hazards/*` | 隐患台账（`/hazards` 本身即列表/新建）、筛选项/统计、责任单位（`/hazards/units`）、隐患类型（`/hazards/types`） |
| `/api/v1/ledger/*` | 台账记录（`/ledger/items`，支持浏览层级 `parent_id` / `location` 筛选）、台账浏览树（`/ledger/tree`）、标签（`/ledger/tags`）、标签候选（`/ledger/tag-options`） |
| `/api/v1/work/*` | 工作任务（`/work/tasks`）、任务标签（`/work/tags`） |
| `/api/v1/repairs/*` | 报修单、接单 / 完成 / 验收 / 撤销、统计 |
| `/api/v1/dashboard/*` | 工作台聚合（`/dashboard/summary`） |
| `/api/v1/mcp` | MCP Streamable HTTP（JSON-RPC 长协议，不套用 REST 幂等头） |

路径与资源命名约定：资源用复数名词，子资源挂在父资源下（如 `/warehouse/materials/{material_id}/replenishment-policy`），状态流转用 `POST /{id}/{action}`（如 `/repairs/{repair_id}/accept`），批量/导出等非资源操作放在集合路径下的固定子路径（如 `/procurement/plans/batch`、`/procurement/records/export-results`）；列表统一 `page` / `page_size` 分页与 `items` / `page` / `page_size` / `total` 响应。业务查询项目只通过 `?project_id=` 传递（只属于申购模块）。

### 2. 多端统一

- **前端（web）与小程序共用同一套接口与同一份请求/响应结构**：没有 `/api/v1/mini-program/*` 业务命名空间，也不因某一端“用不到某个权限/字段”而另开一套接口。小程序与网页端调用相同模块端点、遵守相同权限位与参数校验；展示所需的本地化（如物资名称的 `name` / `name_id` / `alias`）由客户端按语言选择，服务端返回规范字段。
- **只有登录渠道差异保留在 `auth` 模块下**：微信小程序专属的登录 / 注册流程是 `/api/v1/auth/wechat/login` 与 `/api/v1/auth/registration`；网页扫码登录确认是 `/api/v1/auth/qr-sessions/{session_id}/confirm`；它们属于认证流程而不是第二套业务接口。
- 通用能力只有一条实现：图片上传（`POST /api/v1/files/images`）、物资扫码查询（`GET /api/v1/warehouse/materials/by-uuid/{material_uuid}`）、库存出入库（`/api/v1/warehouse/inventory/inbounds` / `outbounds`）、申购/隐患/台账/工作等列表与详情，均由两端共同使用。

### 3. 统一登录态令牌

- **所有登录方式签发同一种令牌**：密码登录（`POST /auth/login`）、刷新（`POST /auth/refresh`）、小程序扫码登录（`/auth/qr-sessions*`）、油猴脚本授权会话（`/auth/userscript-sessions*`）、微信小程序登录 / 注册（`/auth/wechat/login`、`/auth/registration`）以及小程序 → 网页版登录交接码兑换（`/auth/handoff-codes/{code}/exchange`），全部返回同一套 `access_token` + `refresh_token` 令牌对与统一的 `UserRead`（`token_type` 固定为 `Bearer`）。
- **JWT 声明**：`sub`（用户 id，注册凭证为 openid）、`token_type`（用途：`access` / `refresh` / `registration`）、`iat`、`exp`、`jti`；`refresh` 另带 `version`（与用户资料版本绑定，改密码 / 改资料后旧刷新令牌立即失效）。访问接口只接受 `access`；刷新只接受 `refresh`；`registration` 仅用于微信注册完成与「注册页读取组织列表」这一受限场景，不能访问业务接口。
- **登录态续期统一走 `POST /auth/refresh`**（请求体 `{ "refresh_token": "…" }`）。网页端与小程序端都保存并刷新同一对令牌；小程序 401 时先走 refresh，失败再回退微信静默登录。权限只看 `app_user.permissions`，令牌不区分客户端。
- **扫码 / 油猴授权会话**：创建与等待（扫码走 SSE、油猴走轮询）匿名，确认需登录；`confirmed` 时也只返回同一套令牌对与用户信息，会话一次性消费。
- **登录交接码（小程序 → 网页版）**：已登录客户端调 `POST /auth/handoff-codes`（需登录）创建 60 秒有效、一次兑换有效的一次性 code；网页打开 `/web-open?code=…` 调 `POST /auth/handoff-codes/{code}/exchange` 换取与密码登录完全一致的完整会话，不再把长期令牌放进 URL。
- **接口令牌（MCP / 脚本）不是登录态令牌**：`/auth/me/api-token` 与用户管理回显的 36 位长期令牌用于 `Authorization: Bearer` / `X-API-Token` / MCP 链接 `?token=`；MCP 的 URL 链接与 JSON 配置分别把令牌放在 `?token=` 与 `X-API-Token` 请求头，两种方式等效；与登录态令牌相互独立。
- 微信注册凭证（`registration_token`）是 10 分钟有效的 `token_type=registration` JWT，只在 `/auth/registration` 与 `/organizations`（注册页读取组织列表）被接受。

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
| 403 | 权限不足 / 人机验证未通过 | `PERMISSION_DENIED`、`FORBIDDEN`、`TURNSTILE_FAILED` |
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

配套接口：`GET /api/v1/files/images/attachments/delete-unreferenced/preview` 先返回会被标记的数量与明细
（`total` / `items`）以及被保护期跳过的数量（`protected_count` / `protect_days`），管理员确认后再调
`POST /api/v1/files/images/attachments/delete-unreferenced`。

## 写接口幂等（`Idempotency-Key`）

**所有非安全方法（`POST` / `PUT` / `PATCH` / `DELETE`）必须带 `Idempotency-Key` 请求头**（1-64 位可见 ASCII 字符，建议 UUID）；缺失返回 400 `IDEMPOTENCY_KEY_REQUIRED`，格式错误返回 400 `IDEMPOTENCY_KEY_INVALID`。唯一例外是 MCP JSON-RPC 传输端点 `/api/v1/mcp`（长协议自行处理语义）与测试钩子；流式消息端点同样必填该头，并把它作为本轮 `turn_id`（见下文“流式响应”）。

服务端在 Redis 里按键去重，键的作用域是
`项目 + 用户 + 方法 + 路径 + 客户端键`，请求指纹包含 `方法 + 路径 + 规范化查询串 + 请求体 SHA-256`
（`multipart/form-data` 先规范化各字段/文件名/内容再哈希，忽略每次重试可能变化的 boundary，因此上传也可安全重放）：

| 情况 | 行为 |
| --- | --- |
| 首次提交 | 先占位（处理中 2 分钟），照常执行，事务提交后保存响应（保留 24 小时，响应体用 Fernet 加密后再落 Redis） |
| 重试同一次提交 | 已完成 → 直接重放原状态码、`Content-Type` 与响应体，并带 `Idempotent-Replay: true` |
| 首次仍在处理 | 409 `REQUEST_IN_PROGRESS`，`Retry-After: 1`；客户端提示稍后重试，不自动重放 |
| 同 key 不同请求目标 / 查询串 / 请求体 | 409 `IDEMPOTENCY_KEY_REUSED`，避免把上一次结果错误地当成这一次 |
| 处理失败 / 回滚 / 非 2xx | 删除占位，修正后可用同一个键重试 |

参与范围与例外：登录、刷新、微信登录/注册、扫码会话、用户管理、图片上传（multipart）等写请求全部参与幂等；响应体加密存储，因此登录令牌 / 接口令牌不会以明文落在 Redis。Redis 不可用时 **fail-open**（照常执行，只记日志），`/health` 会返回 503 `CACHE_UNAVAILABLE`。请求体超过 32 MB 时不去重（照常处理，避免把大请求读进内存）；响应体超过 512 KB 不缓存（删除占位，不重放）。
库存流水与隐患另有请求体 `client_request_id`（可选业务幂等键）+ 数据库唯一键的并发兜底，与 HTTP 层 `Idempotency-Key` 可同时使用。

客户端行为：`web/src/api/client.ts` 给每个写请求（含 `/auth/refresh`）自动生成幂等键（自动重试与 401 刷新重试复用同一个键）；表单用 `useSubmitKey()` 在一次「打开 → 保存成功」周期内复用同一个键，用户手动重试也会命中同一次提交。小程序 `utils/request.js` 对 `wx.request` 与 `uploadImage` 写请求同样生成并跨重试复用；油猴脚本的写请求也带同一个头。

新增写接口时：不要依赖「每次请求都一定执行一次」（可能被重放），副作用要么可重复执行，要么放在事务内；上传类接口同样参与幂等，但客户端不要用幂等键重传超大文件。

## 智能体流式对话（WebSocket）

内置智能体的发消息走 `GET /api/v1/agent/ws`（HTTP Upgrade 为 WebSocket）：

- 协议为 UTF-8 文本 JSON 帧；URL 不携带登录令牌。智能体本身不按项目隔离；可选查询参数 `project_id` 仅作为申购类工具上下文（客户端静默带入申购模块当前项目），缺省、非法或停用时回退默认项目，仍无可用项目则连接保持但需项目的工具返回 `PROJECT_REQUIRED`。
- 连接后 5 秒内首帧必须发送 `{"type":"auth","token":"<access_token>"}`；鉴权通过并校验 `ai:use` 权限位（缺失返回 `PERMISSION_DENIED` 后关闭），再解析工具项目上下文并返回 `{"type":"ready","protocol":1,"project_id":1}`（`project_id` 为实际使用的项目，无可用项目时省略）。鉴权 / 令牌过期等连接级错误以 `{"type":"error","code","message"}` 通知并关闭连接。
- 每个 `turn.start` 前重新检查令牌是否过期；过期返回 `error`（`INVALID_TOKEN`）并关闭，客户端刷新令牌后重连。

**客户端 → 服务端**

| 帧 | 字段 | 说明 |
| --- | --- | --- |
| `auth` | `token` | 首帧认证，支持统一 access JWT 与接口令牌 |
| `turn.start` | `turn_id`、`conversation_id`、`content` | 发起一轮对话；`turn_id` 为 1-64 位可见 ASCII 幂等键，`content` 去空白后 1-8000 字 |
| `turn.cancel` | `turn_id` | 取消当前回合（匹配活动回合；非活动回合为空操作） |
| `ping` | `ts` | 应用层心跳，每 20 秒发送 |

**服务端 → 客户端**

| 帧 | 字段 | 说明 |
| --- | --- | --- |
| `ready` | `protocol`、`project_id` | 鉴权与项目校验完成 |
| `turn.started` | `turn_id`、`conversation_id` | 回合已受理（含幂等重放） |
| `turn.event` | `turn_id`、`conversation_id`、`event`、`data` | `event` 为 `delta`（`{text}`）、`tool`（调用轨迹）、`error`（`{code,message}`）、`done`（`{conversation_id,message_id,status}`） |
| `turn.rejected` | `turn_id`、`code`、`message`、`details?` | 回合开始前校验失败（项目、会话、权限、模型未配置、冲突等），连接保持 |
| `error` | `code`、`message` | 连接级错误（鉴权 / 令牌过期 / 协议），随后关闭 |
| `pong` | `ts` | 心跳响应 |

行为约定：

| 阶段 | 行为 |
| --- | --- |
| 并发 | 单连接同一时间只运行一个回合，第二个 `turn.start` 返回 `turn.rejected` + `RESOURCE_BUSY`；跨连接仍由会话级 Redis 租约保护，并发轮次返回 `RESOURCE_BUSY` |
| 幂等 / 重放 | `turn_id` 取代 `Idempotency-Key`：同一 `turn_id` 已完成 / 已失败时重放已保存事件（最终轨迹、单条 `delta`、可选 `error` 与 `done`），处理中返回 `REQUEST_IN_PROGRESS` / `RESOURCE_BUSY` |
| 取消 / 断连 | `turn.cancel`、连接断开或页面关闭都会取消生成并落库 `INTERRUPTED`；连接仍可写时推送 `error`（`AGENT_INTERRUPTED`）+ `done`（`INTERRUPTED`），已断开时只落库。被接受的回合最终都会收到 `done` |
| 心跳 / 断连 | 客户端每 20 秒 `ping`，服务端 60 秒无帧关闭连接；应用层心跳保持代理连接并检测死链 |
| 认证方式 | 浏览器、微信小程序与原生客户端统一使用首帧 `auth`；`Origin` 存在的浏览器握手按项目 CORS 白名单校验，无 `Origin` 的小程序 / 原生客户端放行 |

## 智能体 Bot 扫码状态（长轮询 GET）

`GET /api/v1/agent/wechat-bot/qr-sessions/{session_id}` 是绑定微信 ClawBot 的状态轮询接口：

- 服务端代持一次微信 `get_qrcode_status` 长轮询，**最多等待约 35 秒**后返回（上游无变化时返回 `status=wait`），客户端收到响应后应立即再次请求，直到 `confirmed` / `expired`。
- 返回 `need_verifycode`（`verify_required=true`）时，先 `POST .../qr-sessions/{session_id}/verify` 提交手机微信上显示的 4-8 位配对数字，再继续轮询；配对数字连续输错 3 次时服务端自动换码。
- 二维码过期或配对数字被微信封锁（`verify_code_blocked`）时，服务端自动换一张新二维码（最多 3 次）：响应 `status=wait` 且 `qrcode_image` / `content_url` 携带新码，客户端应替换图片继续轮询；换码次数用尽才返回 `expired`，其余情况这两个字段为 `null`。
- 上游 `scaned_but_redirect`（IDC 重定向）由服务端透明处理：后续轮询改用跳转主机，对客户端仍表现为 `status=wait`。
- 会话存 Redis（10 分钟，自动换码会续期）；不存在、过期或不属于当前用户返回 400 `WECHAT_BOT_BIND_SESSION_EXPIRED`。上游长轮询超时、网络抖动或临时错误统一按 `status=wait` 返回、不中断绑定；仅绑定会话本身不可用（Redis）返回 503 `CACHE_UNAVAILABLE`。
- GET 不参与幂等；创建会话 / 提交配对数字 / 解绑是写接口，照常携带 `Idempotency-Key`。

## 流式响应（SSE）

扫码登录等待接口 `GET /api/v1/auth/qr-sessions/{session_id}/events` 走 `web.HStream`（匿名）：

| 阶段 | 行为 |
| --- | --- |
| 建立流之前 | 校验路径参数（失败返回 422 JSON）；Redis 不可用或订阅失败返回 503 `CACHE_UNAVAILABLE` JSON |
| 流式响应 | 返回 `200` + `text/event-stream`，立即写 `: connected` 注释；等待期间每 15 秒发 `: heartbeat` 注释心跳，响应头带 `Cache-Control: no-cache, no-transform` 与 `X-Accel-Buffering: no` 防 CDN / 反向代理超时与缓冲。事件：`confirmed`（`{status, access_token, refresh_token, token_type, user}`，一次性凭据并关闭连接）、`expired`（`{status}`，二维码已过期、已消费或会话不存在，随后关闭连接） |
| 断连 / 重连 | 客户端断线后自动重连（会话状态仍在 Redis，确认结果只能消费一次）；流开始后异常只关闭连接，不返回 JSON 错误 |

## 项目上下文（`project_id` 查询参数）

只有**申购计划与申购记录**按项目归属：项目是这两类列表 / 筛选的普通查询条件（默认全部项目）。
物料编码库、物料价格、周期计划模板（生成计划除外）、分享链接、导入导出任务、图片关联与仓库 / 隐患 / 台账 / 工作管理都是全局数据。
项目只由查询参数传递，请求头不参与项目解析。`project_id` 为数字时限定该项目（必须存在且启用）；缺省、空或 `all` 时跨全部项目。
写操作中必须归属项目的动作（创建申购计划、周期模板生成计划、转入 / 创建申购记录、批量更新指定项目）缺少有效项目时返回 400 `PROJECT_REQUIRED`。

| 场景 | 行为 |
| --- | --- |
| 申购计划 / 记录查询（`/procurement/plans`、`/procurement/records` 列表 / 详情 / 筛选选项 / 按 id 操作） | `?project_id=` 可选：数字只返回该项目（不存在 / 停用 → 400 `PROJECT_NOT_FOUND` / `PROJECT_DISABLED`），缺省或 `all` 跨全部项目 |
| 必须归属项目的申购写操作（创建申购计划、`POST /procurement/plan-templates/{id}/generate`、转入 / 批量转入记录、批量更新指定项目） | 需带存在且启用的 `?project_id=`；缺失 → 400 `PROJECT_REQUIRED` |
| 记录同步（`/procurement/record-sync/*`） | `?project_id=` 可选：数字限定该项目；缺省或 `all` 时按申购单号 / 追溯号跨全部项目匹配并回写 |
| 全局业务接口（物料编码库、物料价格、周期计划模板 CRUD、分享链接管理、导出任务查询、库存、华星、二级库 Lite、隐患、台账、工作、工作台） | 不读取项目参数，带了也不改变行为 |
| 全局接口（登录、项目列表、管理端用户、系统设置、图片读取） | 不需要项目上下文 |
| 匿名分享页 `GET /procurement/shares/{token}` | 不带项目参数，系统上下文按分享行的 `item_ids` 读取数据 |
| 匿名导出下载 `GET /procurement/export-jobs/files/{file_uuid}` | 不带项目参数（uuid 不可猜解） |
| 小程序 | 与网页端共用统一接口：申购计划 / 记录列表筛选面板显式传 `project_id`（默认 `all`）；其余申购请求未显式指定时由请求层带当前项目，全局接口不注入该参数 |
| MCP | 连接链接只携带 `?token=`，不带 `project_id` 参数；全部申购工具固定使用默认项目的项目上下文，`purchase_get_workbench` 回显当前用户、项目与项目来源 |
| 内置智能体 | 会话、消息与 WebSocket 连接都不按项目隔离；可选 `?project_id=` 仅作为连接内申购类工具的项目上下文（静默使用申购模块当前项目，缺省 / 无效 / 停用回退默认项目） |
| 后台任务（导入 / 导出 / 清理、事件投递） | 任务表与事件表是全局表，不保存 `project_id`；后台 goroutine 用 `db.SystemSession` 系统上下文执行 |

## 前端如何消费

- 前端不按 HTTP 状态码分支，统一读响应体 `code`：`web/src/api/client.ts` 的响应拦截器把错误体转成 `AppError`（含 `code` / `message` / `details` / `request_id`）。
- 业务分支判断写 `error.code === 'NOT_FOUND'`，而不是 `status === 404`。
- Apifox Mock 的错误响应示例取自 `server/scripts/openapi_examples.py` 的 `ApiError`（code 与 message 成对出现，不会是「code 与文案打架」的假数据）。
