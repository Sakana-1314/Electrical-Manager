# AGENTS.md — 面向 AI 编程智能体的项目约定

本文档约束在 `Electrical-Manager`（电气无忧）仓库内工作的 AI 编程智能体。
与 `README.md`（面向人类开发者）互补，此处聚焦「如何改代码、如何提交、如何上线」。

> `CLAUDE.md` 只有一行 `@AGENTS.md`，用 Claude Code 的导入语法把本文件共享给它（Windows 上不依赖符号链接）；
> 智能体约定**只写在本文件**，改约定不要往 `CLAUDE.md` 里加内容。

## 项目概况

- 项目名称：**电气无忧**（英文标识 `Electrical-Manager`）。面向华星镍业检修维护部电气自动化车间，覆盖二级库库存、申购计划、请购与到货、采购跟踪、精简库存、图片附件、表格导入导出、链接分享、用户权限、AI 搜索/MCP 与备忘录；不涉及物资价格和成本核算。
- 前端（网页端）：Vue 3 + TypeScript + Vite + Naive UI + Pinia，位于 `web/`。
- 后端（服务端）：Go + Gin + pgx（PostgreSQL），位于 `server/`（代码结构见 `server/README.md`）。
- 小程序：微信小程序，位于 `miniprogram/`。
- 项目站点：VitePress，位于 `docs/websites/`，由 CI 构建后发布到 `gh-pages` 分支（GitHub Pages）。
- 前后端契约统一维护在 `docs/openapi.yaml`，前端类型由它生成（`src/api/generated.raw.ts`、`src/api/generated.ts`），**禁止手改生成文件**。
- 数据库只维护 `docs/references/database/init.sql`（结构与种子数据唯一来源，**不提交迁移脚本**，见下文「数据库结构约定」），env 模板位于 `docs/env/`。
- 部署：Docker Compose 使用 `ghcr.io/sakana-1314/electrical-manager:server` 与 `:web` 两个镜像，由 CI 在合并后推送到 GitHub Container Registry；`web/.dockerignore` 与 `server/.dockerignore` 各自对应其构建上下文。**PR 合并后前端由 CI 自动构建并部署，允许前端先于后端上线**（见「标准开发与发布工作流」第 7 步）。后端依赖 Redis（compose 内置 `redis` 服务，AOF 持久化），启动时连不上直接退出。
- 默认工作目录：仓库根目录。

## 必读先做

动手改代码前，先阅读并遵守：

- `docs/openapi.yaml` — 接口契约；改后端接口时同步契约，并用 `npm run generate:api`（在 `web/` 目录）重新生成前端类型。
- `docs/websites/pages/ui-design-guidelines.md` — UI 组件与样式约定。
- `docs/websites/pages/api-conventions.md`（接口约定：错误响应与状态码规则）、`docs/websites/pages/api-error-codes.md`（全部错误码总表，改错误码必须同步，由 `server` 目录下 `go test ./...` 的文档一致性测试校验）。
- `.github/workflows/` — CI 流水线（PR 测试：契约一致性校验 / 前端单测 / 后端接口测试 / 端到端模拟 / 小程序检查；合并后构建与部署：`deploy.yml` 统一构建镜像、Cloudflare Workers 与项目站点，`upload-miniprogram.yml`、`apifox.yml` 各自发布）。

## 项目站点（必须遵守）

- 站点源码在 `docs/websites/`：`pages/` 是内容（VitePress `srcDir`），`.vitepress/config.ts` 是配置，`package.json` 管理依赖。
- 已发布的文档（部署指南、接口约定、系统设计：数据模型 / 状态机 / 数据流 / 架构设计 / UI 设计）都在 `pages/` 下，**不要再放回 `docs/` 根目录**；`docs/` 根只保留 `openapi.yaml`、`env/`、`references/` 与 `websites/`。
- `base` 必须与仓库路径一致（`/Electrical-Manager/`）；**仓库改名后要同步改** `.vitepress/config.ts` 的 `base` 与 README／AGENTS 里的站点地址。
- 站点地址统一写作 `https://Sakana-1314.github.io/Electrical-Manager/`（大小写按账号名书写；域名解析本身不区分大小写，但文档里保持一致更易读）。
- 发布由 `.github/workflows/deploy.yml` 在 `main` 变更时自动完成：构建 `docs/websites` 与演示产物后推送到 `gh-pages` 分支，由 GitHub Pages 发布；不要手工提交构建产物。
- 本地预览：`cd docs/websites && npm install && npm run dev`；提交前跑一次 `npm run build` 确认能构建。
- **长页面必须拆成二级 tab**：用站点自带的 `<Tabs>` / `<TabsContent>` 组件（见 `.vitepress/theme/components/`），
  不要把一个主题写成几百行的滚动长文。tab 列表写在 `<Tabs :tabs="[{ id, title }, …]">` 上，面板用同名 id：

  ```md
  <Tabs :tabs="[{ id: 'a', title: '标题 A' }, { id: 'b', title: '标题 B' }]">
  <TabsContent id="a">
  …markdown…
  </TabsContent>
  <TabsContent id="b">
  …markdown…
  </TabsContent>
  </Tabs>
  ```

  这些是站内 Vue 组件，**在 GitHub 上浏览 markdown 时会显示成标签文本**，因此 README 与其它给 GitHub 看的
  文档不要用它们（README 只用普通 markdown 表格）。
- **图用 Mermaid 写**（```` ```mermaid ```` 代码块）：站点已接入 `vitepress-plugin-mermaid`
  （见 `.vitepress/config.ts` 的 `withMermaid`），状态机用 `stateDiagram-v2`、调用链用 `sequenceDiagram`、
  表关系用 `erDiagram`；不要贴图片，图片会随代码变化而过期。
- 文档页面之间互相引用用站点绝对路径（如 `/dev-data-model`、`/api-error-codes`），不要用相对路径 `../`；
  VitePress 构建会检查死链，写错会在 CI 里失败。
- 站点文档不要写项目演进史或「以后会覆盖什么业务」，只描述当前实现与当前功能。
- **演示站的深链刷新靠站点 404 页回退**：GitHub Pages 只回站点根目录的 `404.html`（子目录内的
  `404.html` 不生效，已实测），所以回传脚本由 `docs/websites/scripts/inject_demo_fallback.py`
  注入到站点 404 产物；演示入口的还原脚本在 `web/index.html`，只在带
  `data-demo-base` 标记的演示产物里生效（业务构建直接 return）。演示后端直连 Apifox Mock
  （`web/.env.demo` 的 `VITE_API_BASE_URLS`），**不使用 service worker 转发**；改这条链路时两边要一起改。

## 验证命令（提交前必须通过）

在 `web/` 目录执行：

```bash
npx vue-tsc -b            # TypeScript 类型检查
npx eslint <改动的文件>    # 或 cd web && npm run lint（全量）
npm run test              # vitest 单测（如有涉及组件）
npm run build             # 类型检查 + 生产构建
```

后端在 `server/` 目录：`gofmt -l .`（应无输出）、`go vet ./...`、`go test ./...`、`tools/run_contract_tests.sh`（黑盒契约测试，需本机 PostgreSQL 与 Redis；脚本默认用 `redis://127.0.0.1:6379/1`，可用 `APP_REDIS_URL` 覆盖）。
注意 CI 含「校验 openapi / generated.ts 未漂移」：`docs/openapi.yaml` 是手工维护的接口契约，改接口时先改契约、`make sync-openapi` 同步后端内嵌副本（`server/internal/openapi/openapi.yaml`），再在 `web/` 重新生成前端类型并提交，否则 CI 失败；后端路由必须与契约逐一对应（`server/internal/app` 的路由一致性测试）。

## 代码与提交规范

- **提交信息**：中文 + Conventional Commits 前缀（`feat` / `fix` / `style` / `chore` / `ci` / `docs` / `refactor` / `test`），一行简洁标题 + 空行 + 详细说明（可选列点）。
- **分功能点提交**：一个逻辑改动（一个功能/一个修复）对应一个 commit；不要把无关改动混进同一 commit。
- **分支命名**：`<type>/<kebab-case-描述>`，如 `fix/export-total-display`、`feat/share-link-columns`。
- **public/ 资源要用 `publicUrl()` 拼 base**：Vite 只重写 `index.html` 里的绝对路径，代码里写死的
  `'/logo.png'` 不会自动加 base，子路径部署（演示站 `/Electrical-Manager/demo/`）会 404。
  需要引用 `web/public/` 下的资源时用 `web/src/config/env.ts` 的 `publicUrl('xxx.png')`。
- **模板 vs JS 中 ref 的差异**：`<script setup>` 里从 composable 解构出的 `ref` 只在模板中自动解包；在 computed / 普通 JS / 模板字符串中必须写 `.value`（否则显示 `[object Object]`）。

## 数据库结构约定（必须遵守）

- **只保留 `docs/references/database/init.sql`**：它是数据库结构与种子数据的唯一来源，Go 测试会校验它与 `server/internal/model/models_gen.go` 一致（表、列、NULL 约束）。改表结构必须同时改 `init.sql` 与 Go 模型，否则测试失败。
- **禁止再往仓库提交任何增量迁移脚本**：包括 `migrations/` 目录、`upgrade-*.sql`、按日期命名的 `*.sql`，以及任何"已有库升级步骤"脚本。历史迁移脚本已全部删除，今后**不要再新增**，也不要恢复已删除的文件。
- **需要帮部署方升级已有库时**：在 PR 描述、issue 或对话里给出一次性 SQL 文本，或让部署方自行按各自流程改库；仓库只维护 init.sql。
- **不在仓库文档里罗列升级脚本清单**：README 只说明「新库用 init.sql 初始化 + 已有库由部署方自行改库」，不逐条列迁移历史。

## 接口令牌 / 密钥的回显约定（必须遵守）

> 原则：**凭证可以加密（或哈希）入库，但界面必须每次都回显已保存的值，避免每次重新生成 / 重置。**

- **存储**：接口令牌、API Key 等敏感凭证不得明文落库，须加密（如 Fernet 对称加密，参考 `server/internal/security` 的 `EncryptSecret` / `DecryptSecret` 与 `server/internal/service/aisearch`，密文存 `*_encrypted` 字段）或哈希后存储；需要界面回显的凭证必须**加密**（可逆）入库，哈希仅用于纯认证查找。
- **回显**：读取接口必须解密回显明文凭证，前端每次进入页面都能看到已保存的值（如用户接口令牌读取时 `api_token` 字段始终回显，用户无需每次重新生成）。**禁止**让界面出现「库中只存哈希，请重新生成后再复制」之类需要用户每次重新生成 / 输入的提示。
- **用户接口令牌**：`app_user` 表双列存储——`api_token_hash`（SHA-256，认证快速查找）+ `api_token_enc`（Fernet 密文，可逆回显）；生成时同时写入两列，`/users` 读取与 PATCH 及 `/auth/me/api-token` 每次解密回显（见 `server/internal/service/dictionary` 的 `echoAPIToken`）。
- **涉及此类存储 / 回显改动时**：同步更新 `docs/openapi.yaml` 契约并重新生成前端类型（在 `web/` 目录执行 `npm run generate:api`），在 PR 描述中说明加解密与回显方案。

## 申购项目隔离约定（必须遵守）

项目只属于**申购计划**（`purchase_material`）与**申购记录**（`purchase_request` / `purchase_request_line`），同时也是这两类列表的普通筛选项（默认全部项目）。
物料编码库、物料价格、周期计划模板及其图片、图片关联表、分享链接、Excel 导入导出任务、领域事件，以及仓库、华星总库存、二级库 Lite、隐患、台账、工作管理都是全局数据。
实现集中在 `server/internal/db`（会话上的项目上下文）与 `server/internal/auth`（`OptionalProject` / `RequireProject` 依赖）：查询参数 `?project_id=` 为数字时进入该项目上下文，缺省、空或 `all` 时进入系统上下文（跨全部项目）。项目只认查询参数 `?project_id=`。改代码时遵守以下约定：

- **只有申购计划 / 申购记录表带 `project_id`** 并登记到 `server/internal/model` 的 `ProjectScopedTables`（当前为 3 张表，同时改 `init.sql` 与 Go 模型，Go 测试能过），否则删除项目前的数据统计会漏掉该表。新增表默认全局；确属按项目维护的申购数据才带 `project_id` 并登记，仓库 / 隐患 / 台账 / 工作 / 分享 / 任务 / 事件表**不要**带。
- **路由依赖按语义声明**：允许跨项目查询 / 按 id 操作 / 筛选的申购分组挂 `auth.OptionalProject`；必须指定项目的动作（创建申购计划、周期模板生成计划、批量更新单独项目、转入申购记录、记录同步等）使用 `auth.RequireProject` 或由 service 取 `s.ProjectID()`，缺失时返回 400 `PROJECT_REQUIRED`。编码库、价格、周期模板 CRUD、分享链接、导出任务查询与仓库 / 隐患 / 台账 / 工作路由**不要**挂项目依赖。
- **项目域表的 SQL**：用 `s.ScopeFilter` / `common.Where.Scope` 或记录自身的 `project_id` 限定项目；项目 id 一律取 `s.ProjectID()`（未设定上下文时返回 `PROJECT_REQUIRED`，fail-closed），INSERT 写入记录所属项目；跨项目查询 / 按 id 反查 / 匿名读取在系统上下文（`s.System()` / `db.SystemSession`）里执行。
- **后台任务与匿名入口统一使用系统上下文**：导入 / 导出后台任务、domain event dispatcher、匿名分享、匿名导出下载、清理任务、附件引用统计都用 `db.SystemSession(ctx)` / `s.System()`；分享链接、图片关联、导入导出任务、`domain_event` 都不再保存 `project_id`。
- **带 `project_id` 的唯一键只出现在项目域表**（如 `purchase_request_line` 的 `(project_id, source_plan_id)`）；全局表唯一键不按项目拆分。
- **全局表与全局业务**（`project`、`app_user`、`third_party_account`、`system_setting`、`file_object`、`memo`、`webhook_delivery`、`domain_event`、`agent_bot_binding`、`agent_bot_chat`、`material_code_library`、`material_price`、`purchase_plan_template`、`purchase_plan_template_image`、`purchase_material_image`、`purchase_request_line_image`、`share_link`、`excel_import_job`、`excel_export_job`，以及全部仓库 / 隐患 / 台账 / 工作表）不带 `project_id`、不按项目过滤，也不读取 `project_id` 查询参数。
- **老库升级**：仓库不提交迁移脚本；已有库的升级 SQL 放在 PR 描述或对话里（`outputs/` 下的脚本不入库），新库直接用 `init.sql`。

## 事件驱动约定（必须遵守）

跨模块沟通有三种方式，按一致性要求选择：

- **同事务强一致**：调用归属模块的 service 门面（同一 `*db.Session`，共享事务），例如申购读取编码库。
- **异步副作用 / 通知**：业务事务内 `events.Publish(s, eventType, data)` 写 `domain_event` outbox；
  后台 dispatcher 认领后投递给订阅者（环境变量 Webhook、管理端自定义推送）。事件目录在 `server/internal/domain/events.go`，
  新增事件必须同时登记目录并更新 `docs/websites/pages/dev-architecture.md` 的事件小节。
- **对外客户端**：仍走 HTTP API；**禁止**模块间在进程内互发 HTTP。

约束：`Publish` 与业务写同一事务，事务回滚时事件不落库；订阅者必须幂等（`webhook_delivery` 以 `(event_id, platform)` 唯一兜底）；
事件载荷只放接收方需要的业务字段，不放令牌、密钥等敏感信息。事件失败按 1/5/15/60/180 分钟退避，最多 5 次，状态留在 `domain_event`。

管理端自定义推送渠道存 `push_channel`：WebHook URL / 加签密钥用 `security.EncryptSecret` 加密入库，读取接口每次解密回显明文（列表 / 编辑 / 测试都可见）；`webhook_delivery.channel_id` 区分数据库渠道与环境变量渠道，删除渠道级联删除其未完成投递。

## 接口复用约定（必须遵守）

- **多端接口统一**：网页端与小程序共用同一套 `/api/v1/...` 业务接口与 schema；不设 `/api/v1/mini-program/*` 业务命名空间，也不因某一端“用不到某个权限 / 字段”而定制独立接口。展示所需的本地化与字段裁剪在客户端完成；只有登录渠道差异（微信登录 / 注册、扫码确认）保留在 `/api/v1/auth/*` 下。
- **管理端接口是同一业务能力的唯一实现入口**：两端都复用现有模块端点与 `internal/service` 查询，不得为同一业务复制一套 SQL / 服务逻辑。
- **新增端点前先查重**：先检索现有接口与 `docs/openapi.yaml`；能通过现有接口增加可选参数 / 字段满足的，不新增端点。确需新增时在 PR 描述中说明为什么不能复用。
- **按功能模块划分路径前缀**：认证 `/auth`、系统 `/system`、文件 `/files`、智能体 `/agent`、仓库 `/warehouse`、申购 `/procurement`、隐患 `/hazards`、台账 `/ledger`、工作 `/work`、检修 `/repairs`、用户/项目/组织/备忘录 `/users` `/projects` `/organizations` `/memos`；新接口按所属模块前缀归位，资源用复数名词，不新增扁平顶层资源。

## 统一登录态令牌约定（必须遵守）

- 所有登录方式（密码、扫码、油猴授权会话、微信小程序登录 / 注册、小程序→网页版登录交接码兑换、刷新）都签发同一套 `access_token` + `refresh_token` 令牌对（JWT `token_type` 为 `access` / `refresh`，响应 `token_type: "Bearer"`），并共用 `POST /api/v1/auth/refresh` 续期；权限只看 `app_user.permissions`，令牌不区分客户端。
- 微信注册凭证使用 `token_type=registration` 的短时 JWT（`security.CreateRegistrationToken`），只允许访问 `/auth/registration` 与 `/organizations`（`auth.CurrentUserOrRegistration`），不能访问业务接口。
- 小程序「进入网页版」使用一次性登录交接码（`POST /auth/handoff-codes` 创建，`POST /auth/handoff-codes/{code}/exchange` 兑换完整 `LoginResponse`），不得把长期令牌放进 URL。
- 36 位接口令牌（`api_token_hash` + `api_token_enc`）是 MCP / 脚本长期凭证，不是登录态令牌；回显与加密入库规则见下方「接口令牌 / 密钥的回显约定」。

## 写接口幂等约定（必须遵守）

- **写请求必须可安全重放**：所有 `POST` / `PUT` / `PATCH` / `DELETE` 必须带 `Idempotency-Key`（1-64 位可见 ASCII，缺失 400 `IDEMPOTENCY_KEY_REQUIRED`、格式错误 400 `IDEMPOTENCY_KEY_INVALID`）。服务端在 `web.H` 用 Redis 去重，键作用域为「项目 + 用户 + 方法 + 路径 + 客户端键」，请求指纹包含方法 + 路径 + 规范化查询串 + 请求体 SHA-256（multipart 规范化后忽略 boundary）；已完成重放原响应（响应体 Fernet 加密后存 Redis 24 小时，重放带 `Idempotent-Replay: true`），处理中 409 `REQUEST_IN_PROGRESS`，同键不同目标 / 查询串 / 请求体 409 `IDEMPOTENCY_KEY_REUSED`，失败 / 回滚删除占位。
- **参与与例外**：登录 / 刷新 / 微信登录与注册、用户管理、图片上传（multipart）等写请求全部参与；仅 `/api/v1/mcp`（JSON-RPC 长协议）与 `/__test__/*` 钩子例外，GET/HEAD/OPTIONS 不参与。请求体 >32MB 不做幂等（fail-open），响应体 >512KB 不存；Redis 故障 fail-open。
- **新增写接口时**：不要依赖「一次请求只执行一次」；同一事务内的副作用必须可重复执行，事务外副作用走 `AfterCommit` / 事务内 outbox；不要用幂等键重传大文件。
- **客户端幂等键**：`web/src/api/client.ts` 自动给写请求生成键；表单用 `useSubmitKey()` 在一次「打开 → 保存成功」周期内复用；小程序 `utils/request.js` 同样跨重试复用。
- **业务幂等键仍保留**：库存流水 / 小程序隐患的请求体 `client_request_id` + 数据库唯一约束继续作为最后防线，并发撞键时回滚保存点后回查既有记录，不要向客户端抛 `DATA_CONFLICT`。

## MCP 与智能体工具能力约定（必须遵守）

工具能力与内置智能体集中在 `server/internal/service/agent`，MCP（`server/internal/api/mcp`）只做 Streamable HTTP 传输、鉴权与项目解析：

- **专用工具能力，不复用网页接口**：工具直接调用业务 service（同一 `*db.Session` 短事务提交），不使用 OpenAPI 目录、不按 `operationId` 转发、不提供 `find_api_operations` / `describe_api_operation` / `call_api_operation`，也不在 `internal/api` 里写 SQL。新增能力按业务流程设计独立的输入 / 输出，不要按网页接口参数机械镜像。
- **注册表是唯一来源**：每个工具在 `registry.go` 注册，声明名称、中文标题、模块、说明、权限键、是否依赖项目、只读 / 破坏性标记、输入 / 输出 JSON Schema 与 handler；同一份清单同时供 MCP 与内置智能体使用。执行统一走 `agent.ExecuteTool`：校验权限 → 校验启停 → 设置项目上下文 → 调用 service → 提交事务；写工具同时复制网页端默认值、归档限制与缓存失效等业务规则。
- **权限与启停**：工具按声明的权限键对调用者的现有业务权限位校验（MCP 令牌用户与站内登录用户一致）；工具启停存 `system_setting` 的 `agent_tool_settings`，仅系统管理员可通过 `PATCH /api/v1/agent/tools/{tool_name}` 修改并带版本校验。停用的工具在 MCP `tools/list`、智能体工具集中隐藏，直接调用返回 `TOOL_DISABLED`。
- **项目上下文**：智能体会话与消息不按项目隔离；MCP 连接固定使用默认项目（链接只携带 `token`，不带也不读取 `project_id` 参数）；站内 WebSocket 连接只在客户端带入申购模块当前项目时使用它，缺省 / 无效 / 停用回退默认项目。依赖项目的工具从 `Caller.ProjectID` 取项目，全局工具忽略项目；项目仅作为申购计划 / 记录列表的筛选条件。
- **工具清单（21 个，面向业务任务而非网页接口）**：11 个申购工具（`purchase_get_workbench`、`purchase_search_plans`、`purchase_get_plan`、`purchase_lookup_material_code`、`purchase_create_plan`、`purchase_update_plan`、`purchase_transfer_plans`、`purchase_search_records`、`purchase_get_record`、`purchase_update_record`、`purchase_search_templates`）与 10 个台账工具（`ledger_get_workbench`、`ledger_search_tags`、`ledger_search_items`、`ledger_get_item`、`ledger_create_item`、`ledger_update_item`、`ledger_create_tag`、`ledger_add_item_image`、`ledger_remove_item_image`、`ledger_reorder_item_images`）；后续模块按同一模式增量注册，不恢复网页接口转发。
- **提示词模板**：模板清单在代码侧固定（`builtinPromptTemplates`），名称、标题、说明、正文、参数与权限键不可在管理端修改；管理员只能通过 `PATCH /api/v1/agent/prompt-templates/{prompt_name}` 带版本号启停（配置存 `system_setting` 的 `agent_prompt_template_settings`，未列出即启用），`GET /api/v1/agent/prompt-templates` 查看；不提供新建 / 修改 / 删除 / render 接口，也不再有「资源」功能和 MCP `resources/*`。模板只做 `{{参数名}}` 文本替换，通过 MCP `prompts/list` / `prompts/get` 暴露；停用、无权限或不存在的模板不得出现在列表或返回正文。
- **AI 友好约定**：工具按用户意图命名与输入（阶段 `bucket`、业务引用、游标分页，不照搬网页筛选）；返回精简视图、阶段 / 阻塞原因 / 可执行动作 / `suggested_next`；工具输入 / 输出不使用数据库内部 id（不返回也不接收 `id` / `line_id` / `plan_ids` 等），每条计划 / 记录返回 `service/agent` 签发的限时签名引用 `ref`（载荷含类型 / id / 项目 / 过期时间，从 `APP_JWT_SECRET` 派生密钥做 HMAC-SHA256 签名，有效期 30 分钟），详情 / 修改 / 转入时原样传回 `ref` / `refs`（篡改或跨类型 / 跨项目返回 `REF_INVALID`，过期返回 `REF_EXPIRED`，重新查询获取新 `ref`），写入仍用 `version` 乐观锁；`query` 模糊查找多条匹配时返回带 `ref` 的候选；错误返回 `{code, message, details, suggested_next}`，歧义给候选、版本冲突给当前版本、批量转入先 `dry_run` 预检；修改前取最新 `version`。
- **多智能体配置（代码侧固定）**：智能体定义写死在 `server/internal/service/agent/profiles.go` 的 `builtinProfiles`：「申购助手」（id 1，绑定申购模块工具）、「聊天小伙伴」（id 2，无工具）与「台账查询助手」（id 3，只绑定台账只读工具）；名称、说明、系统提示词、可用工具范围（`ToolModules` / `ReadOnlyTools`）都不可在管理端修改，用户只能选择使用。管理端只通过 `PATCH /api/v1/agent/agents/{agent_id}` 提交 `{enabled, version}` 启停（配置存 `system_setting` 的 `agent_profile_settings`，未列出即启用），不再提供新建 / 修改 / 删除接口，不再有 `agent_profile` 表。已停用或未配置提示词的智能体不可用于对话（`AGENT_UNAVAILABLE`）。会话通过 `agent_profile_id` 保存代码侧固定 id（无外键，为空或指向已不存在的智能体时回退默认可用智能体），`agent_id` 仅作历史兼容占位。站内对话按会话智能体的 `ToolModules` / `ReadOnlyTools`、当前用户权限与全局工具启停过滤后提供给模型（`VisibleToolsForProfile`）；关闭工具的智能体不提供任何工具且不要求账号存在可见工具；有工具智能体过滤后为空返回 403。模型接口只用环境变量 `APP_AGENT_LLM_ENABLED` / `APP_AGENT_LLM_BASE_URL` / `APP_AGENT_LLM_API_KEY` / `APP_AGENT_LLM_MODEL`，不在管理端落库。
- **微信 Bot（ClawBot）绑定与消息中继**：当前只接腾讯 iLink Bot API（`APP_AGENT_WECHAT_BOT_BASE_URL` / `_CLIENT_VERSION`）。用户在网页端「智能体」页自助扫码绑定自己的微信（`agent_bot_binding` 每个用户每个渠道一条，`token_enc` 用 `security.EncryptSecret` 加密且接口不回显；`agent_bot_chat` 记录「绑定 + 微信会话 → `agent_conversation`」映射），只接受绑定者本人微信的消息。协议细节以 `@tencent-weixin/openclaw-weixin` / `wong2/weixin-agent-sdk` 的实现为准（`confirmed` 凭证在扫码状态响应顶层、`getupdates` 按上游 `longpolling_timeout_ms` 长轮询且客户端超时按空批次、回复先去掉 `<think>` 思考过程（`SplitThinkContent`，与网页端折叠同一规则）再折成纯文本），改协议前先对照参考实现，不要凭猜测写响应形状。后台任务 `agent-wechat-bot` 为每个 `ACTIVE` 绑定轮询 `getupdates`，用 Redis 锁 `lock:agent-bot-binding:<id>` 保证多实例只轮询一次，游标落库续传；中继按绑定用户权限、默认项目跑与网页端相同的 `PrepareTurn` / `RunTurn`，`turn_id=wechat-<binding_id>-<message_id>` 幂等；`/help`、`/status`、`/clear`（`/new`）、`/agent [序号|名称]` 由服务端直接回复、不进入模型；`ret=-14` 标记绑定 `EXPIRED` 等待重新扫码。接口在 `/api/v1/agent/wechat-bot*`，细节见 `docs/websites/pages/dev-architecture.md`。
- **流式对话（WebSocket）**：`GET /api/v1/agent/ws`（可选 `?project_id=` 作为申购工具上下文，缺省回退默认项目）升级为 WebSocket（`server/internal/api/agent/ws.go`），连接后首帧 `auth` 携带统一令牌（URL 不携带令牌），随后发送 `turn.start`（`turn_id` / `conversation_id` / `content`）；服务端以 `turn.started`、`turn.event`（`event` 为 `delta` / `tool` / `error` / `done`）、`turn.rejected`、`error` 帧返回。模型调用与工具调用不得持有长事务，每次工具执行使用独立短事务；单连接同时只运行一个回合，跨连接仍由会话租约保护。`turn_id` 即幂等键（1-64 位 ASCII）：处理中返回 `REQUEST_IN_PROGRESS` / `RESOURCE_BUSY`，完成后重放已保存事件；`turn.cancel` 或断连取消生成并落库 `INTERRUPTED`，被接受回合最终发出 `done`。协议细节见 `docs/websites/pages/api-conventions.md`。
- **文档同步**：改工具清单、启停语义或 MCP 小节时必须同步更新 `docs/websites/pages/dev-architecture.md` 的 MCP 小节，`internal/api/mcp/docs_test.go` 会校验工具清单与文档一致。

## 业务模块与数据所有权（必须遵守）

- **每张表只有一个归属模块**：模块划分与表所有权见 `docs/websites/pages/dev-architecture.md` 的「业务模块与数据所有权」；`server/internal/archtest` 的 `tableOwner` 是代码侧同一份清单。
- **写入口唯一**：表的 INSERT / UPDATE / DELETE 只能出现在归属模块的 service；其它模块通过该模块的 service 门面（同一 `*db.Session`，共享事务）读写，禁止跨模块拼 SQL。
- **API 层零 SQL**：`internal/api/**` 只做参数校验、调用 service、组装响应；`internal/archtest` 会扫描并失败。
- **共享表**：`file_object`、`project`、`app_user` 可以跨模块读，写入仍回归属模块；`miniprogram` / `dashboard` 作为读模型 / 适配层可以跨模块读，但必须登记在 `allowedForeign` 与文档里，且不能写。
- **新增表 / 新越界**：新增表同时改 `init.sql`、Go 模型、`archtest/tableOwner` 与文档；确需临时越界时在 `allowedForeign` 登记原因，清理后删除条目。
- **验证**：`cd server && go test ./internal/archtest`（`go test ./...` 已包含）。

## 后端（Go）编码约定

- 分层：`internal/api/<模块>`（路由、依赖、参数）→ `internal/service/<模块>`（业务与 SQL）→ `internal/schema`（请求/响应结构体）/ `internal/model`（表结构体）。service 之间单向依赖，不得循环导入。
- 处理函数用 `web.Router` 注册，依赖（`auth.RequireProject`、`auth.CurrentUser`、`auth.SystemAdmin` 等）按需列出、先于参数校验执行；路径 / 查询 / 请求头 / 请求体统一经 `c.Params()` 校验，所有错误合并为一次 422 `VALIDATION_ERROR`。
- 处理函数返回后框架先提交事务再写响应（返回 2xx 时写库已可见），出错回滚；不要在处理函数里手动提交，提交后才做的事用 `c.DB.AfterCommit`。
- 业务 SQL 写 `?` 占位符（会话层自动转换为 PostgreSQL 的 `$n`），布尔列绑定 Go bool，不写数据库方言特有函数；列表接口避免 N+1（主表一次查询 + 每个关系一次 `IN` 查询）。
- 业务错误用 `apperr.New(code, msg)`（状态码按错误码表推断，可 `WithStatus` / `WithDetails`）；新增错误码必须同步 `api-error-codes.md`。
- 响应时间格式：`jtype.UTCTime`（带 `+00:00`）/ `jtype.Date`；数量与金额用 `jtype.Decimal`（规范化字符串输出）。
- 数据库枚举列存枚举**名称**、接口输出**值**，名称与值不同的枚举用 `domain.<Enum>.ToDB` / `FromDB` 转换。

## 标准开发与发布工作流（必须遵守）

> 目标：每个功能点独立成 PR，合并后不留残余分支。所有操作在仓库根目录执行。

### 1. 从最新 main 开功能分支

```bash
git checkout main && git pull
git checkout -b <type>/<描述>
```

### 2. 分功能点提交

```bash
git add <本次功能点涉及的文件>
git commit -m "type: 中文标题"
```

确认 `git status` 干净、无本功能点之外的改动。

### 3. 推送并创建 PR

```bash
git push -u origin <分支名>
gh pr create --title "type: 中文标题" --body "<问题/原因/改动/验证>"
```

PR 标题与 commit 标题一致（squash 后作为最终 commit 标题）。

### 4. 检查通过后才合并

- 本地验证通过（见「验证命令」）。
- `gh pr checks <编号> --watch` 等 CI 全部通过（含契约一致性校验、前端单测、后端接口测试、端到端模拟、小程序检查）。
- 自查 `gh pr diff <编号>` 确认改动只涉及本功能点。
- 通过后合并：本仓库只允许 squash：

```bash
gh pr merge <编号> --squash --delete-branch
```

`--delete-branch` 会同时删除本地和远端的功能分支。

### 5. 回到 main 并同步

```bash
git checkout main && git pull
```

### 6. 清理多余分支

- 合并后功能分支已由 `--delete-branch` 删除。
- 定期清理远端孤立/已关闭 PR 的分支：

```bash
git fetch --prune
gh pr list --state all   # 找出 CLOSED 且未合并的分支
git push origin --delete <多余分支名>
git branch -D <多余分支名>  # 如需删除本地对应分支
```

### 7. 合并后的前端自动发布

- `main` 上的前端改动在 PR 合并后由 CI **自动构建并部署**，不需要手工发布；合并前端 PR 等同于一次生产发布，合并前就要按可上线标准检查。
- **允许前端先行部署**：前端发布不等待后端镜像与数据库变更上线，因此前端必须兼容当前线上旧后端。新增接口字段按可选处理，缺少字段 / 端点时使用默认值或降级，不得让页面因旧后端报错。
- 后端可以晚于前端上线；契约仍需先更新，但前端不能假设新字段已经存在。
- 必须前后端同时上线才能工作的改动（如不可降级的接口语义变更），要在 PR 描述中写明发布顺序并先与维护者确认，不能依赖「前端会自动等后端」。
- 前端线上问题优先单独回滚前端，不必连带回滚后端。

## 注意事项

- 不直接提交到 `main`：所有改动经功能分支 + PR 合并（squash）。
- 不修改 CI / 契约生成文件以外的受保护文件；生成文件（`generated.*`、`openapi.yaml` 派生内容）通过脚本再生成，不手改。
- PR 描述遵循「问题 / 原因 / 改动 / 验证」结构，便于 review 与回溯。
- 涉及接口或 Excel 模板变更时，同步更新 `docs/openapi.yaml` 与对应模板，并在 PR 描述中说明。
