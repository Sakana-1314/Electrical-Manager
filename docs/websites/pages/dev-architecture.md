# 架构设计

三端与外部依赖的关系：

```mermaid
flowchart LR
    Web["网页端<br/>Vue 3 + Naive UI"] --> API["服务端<br/>Go + Gin"]
    MP["微信小程序"] --> API
    Agent["MCP 客户端 / AI Agent"] --> API
    API --> DB[("PostgreSQL 16+")]
    API --> WeChat["微信接口<br/>登录 / 小程序码"]
    API --> Ext["外部物资平台<br/>采购进度"]
    API --> Hook["飞书 / 钉钉<br/>Webhook"]
    API --> LLM["OpenAI 兼容模型接口<br/>智能体（仅环境变量配置）"]
```

## 技术栈与版本

| 部分 | 技术 | 版本约束 |
| --- | --- | --- |
| 服务端语言与框架 | Go + Gin + pgx（经 `database/sql` 驱动，查询用 sqlx）；单个静态二进制（构建镜像 `golang:1.26-alpine`，运行镜像 `alpine:3.22`） | Go `1.26`；Gin `v1.12.0`；pgx `v5.11.0`；sqlx `v1.4.0`（`server/go.mod`、`server/Dockerfile`） |
| 服务端依赖与数据库 | 配置读 `APP_` 前缀环境变量 + `server/.env`（`internal/config`）；golang-jwt（JWT）+ `golang.org/x/crypto/argon2`（argon2id 密码哈希）；fernet-go（凭证加密）；excelize（xlsx 读写与导出渲染）+ mscfb（`.xls` 复合文档解析）；`golang.org/x/image` + gen2brain/webp（图片解码与预览）；shopspring/decimal（数量与金额）；google/uuid；yaml.v3（内嵌接口契约）；go-redis（会话 / 限流 / 幂等 / 缓存）；Redis 7+；PostgreSQL 16+ | golang-jwt `v5.3.1`；`golang.org/x/crypto v0.58.0`；fernet-go `v0.0.0-20240119011108-303da6aec611`；excelize `v2.11.0`、mscfb `v1.0.9`；`golang.org/x/image v0.47.0`、webp `v0.6.4`；decimal `v1.6.0`；uuid `v1.6.0`；yaml.v3 `v3.0.1`；go-redis `v9.24.1`；Redis 7+；PostgreSQL 16+（`server/go.mod`） |
| 网页端 | Vue、Vue Router、Pinia、Naive UI、Axios、VueUse、markdown-it | `^3.5.17`、`^4.5.1`、`^3.0.3`、`^2.42.0`、`^1.10.0`、`^13.5.0`、`^15.1.0` |
| 网页端构建与测试 | Vite、TypeScript、vue-tsc；Vitest、Vue Test Utils、jsdom；openapi-typescript（契约生成） | Vite `^7.0.4`、TypeScript `~5.8.3`、vue-tsc `^3.0.3`；Vitest `^3.2.4`、Vue Test Utils `^2.4.6`、jsdom `^26.1.0`；openapi-typescript `^7.8.0`（`web/package.json`） |
| 小程序与站点 | 微信小程序原生（WXML/WXSS/JS）+ tdesign-miniprogram、miniprogram-ci；VitePress 站点（`srcDir: pages`、`base: /Electrical-Manager/`） | tdesign `^1.15.3`、miniprogram-ci `2.1.31`；VitePress `^1.6.4`（`miniprogram/package.json`、`docs/websites/package.json`、`docs/websites/.vitepress/config.ts`） |
| 部署 | Docker Compose；镜像 `ghcr.io/sakana-1314/electrical-manager:server` / `:web`；replica `nginx:1.27-alpine`（`docker-compose.yml`、`web/Dockerfile`） | — |

## 仓库目录结构

```text
Electrical-Manager/
├── AGENTS.md / CLAUDE.md / README.md / docker-compose.yml（backend:8000 + frontend:80→8080，外部 1panel-network）
├── docs/   openapi.yaml（契约唯一来源，手工维护）、env/、references/database/init.sql（结构唯一来源）、websites/（VitePress）
├── server/ Dockerfile（多阶段 Go 构建）、go.mod、Makefile、cmd/server/（入口）、internal/（见「后端目录结构」）、templates/（Excel 布局 JSON）、
│           data/（uploads/imports/exports、logs/）、scripts/（openapi_examples.py、e2e_simulation.py）、tools/run_contract_tests.sh、tests/（黑盒契约测试）
├── web/    Dockerfile（node:22-alpine → nginx:1.27-alpine）、nginx.conf、vite.config.ts、vitest.config.ts、src/（api、router、stores、views、components、composables…）
└── miniprogram/  app.json（主包 9 页 + 8 个分包）、pages/、packages/（分包）、components/、utils/、scripts/（check.js / test-pages.js / upload.js）
```

<Tabs :tabs="[
  { id: 'frontend', title: '前端' },
  { id: 'backend', title: '后端' },
  { id: 'miniprogram', title: '小程序' }
]">

<TabsContent id="frontend">

`web/` 是 Vue 3 + TypeScript + Vite 单页应用：UI 用 Naive UI，状态用 Pinia，HTTP 用 axios，接口类型由 `docs/openapi.yaml` 生成。
## 技术栈与命令
| 类别 | 依赖 | 版本（`web/package.json`） |
| --- | --- | --- |
| 框架与运行时 | `vue`、`vue-router`、`pinia`、`naive-ui`、`axios`、`@vueuse/core`、`@vicons/ionicons5`、`vue3-tree-org`、`markdown-it` | `^3.5.17`、`^4.5.1`、`^3.0.3`、`^2.42.0`、`^1.10.0`、`^13.5.0`、`^0.13.0`、`^4.2.2`、`^15.1.0` |
| 构建与类型 | `vite`、`@vitejs/plugin-vue`、`unplugin-vue-components`、`typescript`、`vue-tsc` | `^7.0.4`、`^6.0.0`、`^28.8.0`、`~5.8.3`、`^3.0.3` |
| 测试与契约 | `vitest`、`jsdom`、`@vue/test-utils`、`openapi-typescript` | `^3.2.4`、`^26.1.0`、`^2.4.6`、`^7.8.0` |

| 命令 | 作用 |
| --- | --- |
| `npm run dev` | 启动 Vite 开发服务器（端口 5173，见 `web/vite.config.ts`） |
| `npm run build` | `vue-tsc -b && vite build`（先类型检查再构建） |
| `npm run preview` | 预览构建产物 |
| `npm run test` / `npm run test:watch` | `vitest run` / 监听模式单测 |
| `npm run lint` / `npm run format` | `eslint . --max-warnings 0` / `prettier --write .` |
| `npm run generate:api` | `openapi-typescript ../docs/openapi.yaml -o src/api/generated.raw.ts` |
测试文件为 `*.spec.ts`，共 91 个；`web/vitest.config.ts` 中 `setupFiles: ['./src/test/setup.ts']`（仅 `afterEach(() => vi.restoreAllMocks())`）。PR 上由 `.github/workflows/web-test.yml` 在 `web/**` 变更时跑 `npm run test`。

> **`NODE_ENV` 必须是 `test`**：Vue 的 `package.json` exports 在 `require` 条件下按 `NODE_ENV` 选构建产物，`production` 会解析到 `vue.cjs.prod.js`，而 prod 构建**移除了 devtools hook**——`@vue/test-utils` 的 `wrapper.emitted()` 正是靠这个 hook 捕获自定义事件。外部若是 `NODE_ENV=production`（CI / 生产 shell / Docker），所有断 `emit` 的用例都会静默失败、看起来像代码 bug。`vitest.config.ts` 已在加载 Vue 前强制改回 `test`，因此本地与 CI 结果一致；改动该文件时不要去掉这行。

## 前端目录结构
```text
web/src/
├── App.vue                 根组件：n-config-provider（中文 locale + 按外观解析的 theme/theme-overrides）包 4 个 provider + router-view + ContextMenuHost（应用内右键菜单）
├── main.ts                 启动引导：createApp + 应用外观 + 加载 settings store → mount
├── theme.ts / styles.css   Naive UI 全局主题覆盖（明/暗两套调色板）；全局样式与 CSS 变量（--color-*、--radius-*），深色档见 [data-theme='dark']
├── env.d.ts                ImportMetaEnv 声明 + __BUILD_TIME__
├── index.html              含两段入口脚本：首屏预置界面外观（读 theme.mode → html[data-theme] + color-scheme）、演示站深链回退
├── api/client.ts           axios 实例、拦截器、AppError
├── layouts/AppLayout.vue   业务布局：顶部标签栏（即导航条）+ 侧边菜单/移动端抽屉 + 左下角用户菜单
├── layouts/adminMenu.ts     管理端侧栏菜单：用户 / 三方账号 / 项目 / 智能体能力（工具 / 提示词模板 / 智能体）/ 推送 / 高级设置 / 附件 / 分享 / 关于（纯逻辑）
├── layouts/AppTabs.vue     顶部标签栏：等宽标签切换 / 关闭 / 中键关闭，非标签页补不可关闭的当前页签
├── layouts/UserMenu.vue    左下角用户菜单（外观 / 线路 / 系统切换 / 用户设置 / 退出登录，小程序 web-view 内为退出网页版），桌面侧栏与移动端抽屉共用
├── layouts/accountMenu.ts  用户菜单退出入口：普通浏览器「退出登录」/ 小程序 web-view「退出网页版」（纯逻辑，有单测）
├── layouts/consoleSwitchMenu.ts 用户菜单的系统切换入口：业务端「管理控制台」/ 管理端「返回业务系统」（纯逻辑，有单测）
├── layouts/appearanceMenu.ts 用户菜单「外观」二级菜单与档位判定（纯逻辑，有单测）
├── layouts/tableModeMenu.ts 用户菜单「表格」二级菜单与模式判定（纯逻辑，有单测）
├── layouts/backendMenu.ts  用户菜单「线路」二级菜单：多后端地址切换、线路显示名与 key 解析（纯逻辑，有单测）
├── layouts/mainMenu.ts     侧边菜单一级项拼装：按权限位过滤（智能体分组按 ai:use 显示）（纯逻辑，有单测）
├── layouts/menuAccordion.ts 侧边菜单手风琴：最多展开一个分组，进入页面时自动展开当前页所在组（纯逻辑，有单测）
├── router/index.ts         路由表 + beforeEach 守卫
├── test/setup.ts           vitest setup
├── 其余目录与文件分见下文清单：api/（模块表）、components/、composables/、config/、constants/、
│   stores/、types/、utils/、views/
└── 页面文件清单见「路由表」的组件文件列
```
`web/components.d.ts` 由 `unplugin-vue-components` 生成（Naive UI 组件自动按需引入），同样不应手改。



### 路由表
来源 `web/src/router/index.ts`；`meta.permission` 是唯一的页面权限门禁键（对应后端权限位），**没有 `meta.roles`**。除标注「公开」外都要求已登录。
`meta.title` 是页面短名（详情页也用短名），`meta.parent` 是浏览器标题里的上级标题
（二级条目用菜单分组名，详情页/操作页用所属列表页或入口标题，顶级条目不设该字段）。

| 路径 | name | 组件文件 | 鉴权 | 职责 |
| --- | --- | --- | --- | --- |
| `/login` | `login` | `views/LoginView.vue` | 无（公开 `meta.public`） | 登录页：左侧深色科技风品牌面板（网格 / 极光 / 能力点 / `LoginTerminal` AI 终端），右侧表单卡片；默认「小程序扫码」页签通过 SSE 长连接（服务端 15 秒心跳）等待结果，另一个页签保留账号密码登录；配置 `VITE_TURNSTILE_SITE_KEY` 后登录页进入即预加载 Turnstile 脚本，密码页签挂载 `TurnstileField`（显式渲染 `action=login`，未验证通过前登录按钮禁用并显示「请先完成人机验证」，通过后恢复；提交时把令牌写入 `X-Turnstile-Token` 请求头，提交结束 `reset()` 换新令牌；未配置时不渲染、不附带请求头，兼容旧后端）；扫码会话成功后在原页写入登录态并支持 `?redirect=` 回跳 |
| `/web-open` | `web-open` | `views/WebOpenView.vue` | 无（公开 `meta.public`） | 小程序「进入网页版」：读取 `?code=`（一次性登录交接码），调 `POST /auth/handoff-codes/{code}/exchange` 换取完整会话（access + refresh + user）并写入本地，按 `?project_id=` 应用当前项目并在跳转前拉取项目列表写回本地（缺省时回退默认项目，避免申购写操作报 `PROJECT_REQUIRED`），然后跳落地路由；code 读取后立即从地址栏清除；无效时给出「用账号密码登录」兜底；小程序 web-view 环境由 `main.ts` 通过微信 JS-SDK 的 `wx.miniProgram.getEnv` 检测（`utils/miniProgramWebview.ts`），据此在左下角用户菜单显示「退出网页版」 |
| `/` | — | `layouts/AppLayout.vue` | 需登录 | 布局壳：顶部标签栏（`layouts/AppTabs.vue`，也是导航条本身）+ 侧边菜单 + 左下角用户菜单（移动端抽屉） |
| `/dashboard` | `dashboard` | `views/dashboard/DashboardView.vue` | 需登录 | 工作台：按模块（二级库 / 二级库 Lite / 申购 / 隐患 / 台账）分组的可点击指标卡（`inventoryApi.summary` + `hazardApi.stats`，模块卡片跟随读权限位，标准 / 二级库 Lite 可同时出现；台账卡片显示台账总数 / 父台账 / 叶子台账 / 标签数）、按写权限出现的快捷操作、低库存提醒与最近出入库两栏；各块独立请求、独立失败 |
| `/memos` | `memos` | `views/MemosView.vue` | 需登录 | 备忘录：左侧列表 + 单编辑区，保存才提交、IndexedDB 草稿、字号偏好（浏览器本地，CSS 变量作用于编辑区） |
| `/agents` | `agents` | `views/agent/AgentsView.vue`（`keepAlive`） | `ai:use` | 智能体对话：左侧「智能体」列表选择可用智能体（名称 / 说明）与会话列表（最近 / 归档切换，手动归档与恢复、新建 / 删除、`?conversation=` 深链回填，历史会话自动切回所属智能体），右侧为当前智能体对话；「智能体」标题行右侧是微信 ClawBot 绑定入口（未绑定显示「绑定」、已绑定显示「已绑定」，打开 `views/agent/WeChatBotDialog.vue` 扫码 / 配对数字 / 解绑；旧后端无该接口时整块入口隐藏）；支持流式回答与 Markdown 渲染（含图片富文本，工具返回的后端图片地址按当前后端线路解析）、工具调用进度与 `<think>` 思考过程（流式生成时自动展开最后一条回复的思考过程，回答完成 / 中断 / 失败后自动收起；其它消息默认折叠、点击展开；多个 `<think>` 直到 `</think>` 之间的内容全部折叠）、停止生成；工具调用失败只显示失败状态，不保存 / 返回 / 展示原始报错信息（错误详情只回传给模型自行修正参数并重试）；已归档会话只读，需先恢复才能继续发送；界面不渲染说明/提示文案与提示词模板（模板只提供给 MCP prompts）；智能体不按项目区分，页面不显示/不切换项目 |
| `/agent-capabilities` | — | 按 `?tab=` 重定向到三个管理端独立页面 | `system:admin`（目标路由） | 旧业务端能力页入口兼容跳转 |
| `/agent-tools` | — | 重定向到 `/admin/agent-tools` | `system:admin`（目标路由） | 旧能力页别名兼容跳转 |
| `/warehouse/materials` | `stock-materials` | `views/warehouse/StockMaterialsView.vue` | 需登录 | 物资档案列表；行点击/编辑/新建都打开 `StockMaterialFormModal`（详情、档案与安全库存策略、出库小程序码、删除） |
| `/warehouse/inbound` | `inbound` | `views/warehouse/OperationEditorView.vue`（`props: { operationType: 'INBOUND' }`） | `warehouse:write` | 入库登记（行编辑与校验） |
| `/warehouse/outbound` | `outbound` | `views/warehouse/OperationEditorView.vue`（`props: { operationType: 'OUTBOUND' }`） | `warehouse:write` | 出库登记（行编辑与校验） |
| `/warehouse/stock` | `stock` | `views/warehouse/StockView.vue` | 需登录 | 库存查询（余额/低库存），低库存只做仓库自身预警 |
| `/warehouse/hua-xing-stock` | `hua-xing-stock` | `views/warehouse/HuaXingStockView.vue` | 需登录 | 华星总库存查询 + Excel 导入（`useImportJob`/`useImportConfirm`）+ 勾选行导出单列「批量查询表」；筛选/分页写 URL；不读取申购记录 |
| `/warehouse/lite` | `warehouse-lite` | `views/warehouse/SecondaryWarehouseLiteView.vue` | `lite:read` | 二级库 Lite：Excel 导入 + 只读查询（独立权限位，与二级库 Pro 并存） |
| `/warehouse/operations` | `operations` | `views/warehouse/OperationsView.vue` | 需登录 | 流水列表；行点击/流水号/「详情」都打开 `OperationDetailModal`（单据信息、物资明细、修改、反向冲销） |
| `/procurement/materials` | `purchase-materials` | `views/procurement/PurchaseMaterialsView.vue`（`keepAlive`） | 需登录 | 计划列表：筛选/批量更新/批量转记录/导出/调整顺序（拖动或上下移动当前页行并保存）、列显隐与 URL 同步；行点击打开计划详情弹窗（编辑、单条转入申购记录、删除、在新页面打开），单条/批量转入成功后关闭弹窗并刷新当前计划列表（不自动跳转） |
| `/procurement/purchase-plan-templates` | `purchase-plan-templates` | `views/procurement/PurchasePlanTemplatesView.vue`（`keepAlive`） | 需登录 | 模板列表/编辑/生成申购计划 |
| `/procurement/uncoded-materials` | `uncoded-materials` | `views/procurement/UncodedMaterialsView.vue` | 需登录 | 未编码物资（`coded: false`）批量编码与导出 |
| `/procurement/material-code-library` | `material-code-library` | `views/procurement/MaterialCodeLibraryView.vue` | 需登录 | 编码库列表 + Excel 导入 |
| `/procurement/records` | `purchase-records` | `views/procurement/PurchaseRequestsView.vue`（`keepAlive`） | 需登录 | 记录列表：批量更新/分享/导出/调整顺序（拖动或上下移动当前页行并保存）；行点击打开记录详情弹窗（编辑、恢复为计划、再次申购、在新页面打开）；「转为申购计划」/「再次申购」成功后关闭弹窗并刷新当前记录列表、标记计划列表失效（不自动跳转） |
| `/my-shares` | `my-shares` | `views/settings/ShareLinksView.vue`（`props: { mineOnly: true }`，`keepAlive`） | 需登录 | 我的分享：只列当前用户创建的分享，可改展示列 / 到期时间、删除、复制链接、导出图片 |
| `/hazards` | `hazard-records` | `views/hazard/HazardRecordsView.vue`（`keepAlive`） | 需登录 | 隐患台账：筛选（类型/状态/等级/单位/整改员工/区域/关键字/日期）/分页/列显隐与 URL 同步、整行点击编辑弹窗、逾期标记 |
| `/hazard-types` | `hazard-types` | `views/hazard/HazardTypesView.vue` | 需登录 | 隐患类型：两级横向树（大类在左、小类在右，连线由 `vue3-tree-org` 绘制），大类可折叠，点小类编辑 |
| `/hazard-units` | `hazard-units` | `views/hazard/HazardUnitsView.vue` | 需登录 | 责任单位：单位与责任人一一对应、行内启停 |
| `/ledger/browse` | `ledger-browse` | `views/ledger/LedgerBrowseView.vue`（`keepAlive`） | 需登录 | 台账浏览：左侧位置 / 设备混合树（顶层直接是位置分组、设备与元器件按 `parent_id` 展开、名称 / 型号字号层级区分、无有效型号不展示、关键字搜索）；左右分栏用可拖拽分隔条调整宽度并持久化（键盘方向键可调，双击恢复默认）；右侧顶部融合面包屑与标签筛选（`tag_ids`），当前层级台账表（`node_scope=all` + `location` / `parent_id`）、从位置开始的面包屑、树节点选中状态与 `?location=` / `?item=` URL 同步；无新增按钮；点击台账 / 叶子节点打开简洁详情弹窗并写入 `?detail=<id>`（以名称为唯一标题，型号 / 标签为摘要条，Tab：基本信息 / 关联台账 / 备注与附件，不含分享），点所属 / 下级台账时在弹窗栈顶部叠加新详情弹窗（保留原弹窗），关闭时按栈弹出；分享仅在台账表勾选记录后提供 |
| `/ledger/browse/:itemId` | — | 重定向到 `ledger-browse` | 需登录 | 旧台账详情页链接兼容：重定向到 `/ledger/browse?detail=<id>` 并打开详情弹窗 |
| `/ledger/table` | `ledger-table` | `views/ledger/LedgerItemsView.vue`（`keepAlive`） | 需登录 | 台账表：固定列（子项号 / 名称 + 型号（合并一列两行展示）/ 所属台账 / 标签完整路径 / 数量（合并单位展示）/ 用途 / 制作人 / 审核人 / 备注 / 图片）、关键字与标签多选及台账层级筛选（默认只查叶子节点，可切仅父节点 / 全部节点）、勾选记录后可链接分享、分页/列显隐与 URL 同步、整行点击编辑弹窗；旧 `/ledger/items` 重定向到本页并保留查询参数 |
| `/ledger/items` | — | 重定向到 `ledger-table` | 需登录 | 旧台账总览入口兼容：重定向到 `/ledger/table` 并保留查询参数 |
| `/ledger/tags` | `ledger-tags` | `views/ledger/LedgerTagsView.vue` | 需登录 | 标签管理：横向树（至多 3 层，`vue3-tree-org`）、节点上的数字是「使用该标签的台账记录数」（`item_count`，只算直接引用，不含子标签的使用量，含 0）、节点悬停浮层看备注、按「孤立标签 / 树标签」筛选、节点上新增子标签与编辑 |
| `/work/tasks` | `work-tasks` | `views/work/WorkTasksView.vue`（`keepAlive`） | 需登录 | 工作管理：一行一个任务（工作任务 / 事项或步骤 / 开始时间 / 完成时间 / 责任人 / 完成度 / 备注 / 标签 / 图片），按标签 / 完成状态 / 关键字筛选，分页 / 列显隐与 URL 同步，整行点击编辑弹窗（无写权限为只读详情） |
| `/repairs` | `repair-report` | `views/repair/RepairReportView.vue`（`keepAlive`，按视口切换 `RepairMobileReport` / `RepairDesktopReport`） | `repair:read` | 检修作业 · 报修：只列「我提交的」报修单。**手机（≤768px）**：问卷式报修表单（必填问题编号、选填折叠、现场照片）+ 我的报修记录卡片（分页、点开详情、本人待接单可直接编辑）；**桌面**：筛选 / 分页 / 列显隐列表 + 报修弹窗（登记需 `repair:create`），整行点击打开详情（接单 / 完成 / 验收 / 撤销按权限出现） |
| `/repairs/accept` | `repair-accept` | `views/repair/RepairAcceptView.vue` | `repair:read_all` | 检修作业 · 接单：全部待接单 / 维修中 / 待验收队列（默认待接单、报修时间正序）；`repair:write_all` 可行内接单并在详情里完成检修 |
| `/repairs/stats` | `repair-stats` | `views/repair/RepairStatsView.vue` | `repair:read_all` | 检修作业 · 统计：待接单 / 维修中 / 待验收 / 本月报修 / 本月关闭概览 + 《日常检修记录台账》全量明细（模板列逐列对应 + 报修 / 完工图片，列显隐、日期 / 单位 / 状态 / 关键字筛选、行点击只读详情） |
| `/admin` | — | `layouts/AppLayout.vue`（`props: { admin: true }`） | `system:admin` | 管理端与业务端共用同一外壳：同一侧栏宽度 / 品牌行 / 顶部标签栏 / 用户菜单 / 移动抽屉，只把菜单换成系统管理项（用户 / 组织架构 / 三方账号 / 项目 / 智能体能力 / 推送 / 高级设置 / 附件 / 分享 / 关于）；「返回业务系统」放在左下角用户菜单（与业务端「管理控制台」入口对称）；默认重定向到 `users` |
| `/admin/advanced` | `advanced-settings` | `views/settings/AdvancedSettingsView.vue` | `system:admin`（父路由） | 小程序注册开关 + 默认用户权限勾选矩阵（含标准 / 二级库 Lite 位） |
| `/admin/projects` | `projects` | `views/settings/ProjectsView.vue` | `system:admin`（父路由） | 项目管理：项目列表、新增/编辑（名称、启停）、默认项目标记、删除（有数据的项目不可删） |
| `/admin/agent-capabilities` | — | 按 `?tab=` 重定向到以下三个独立页面 | `system:admin`（父路由） | 旧能力页入口兼容跳转（缺省进入工具页） |
| `/admin/agent-tools` | `agent-tools` | `views/agent/AgentToolsView.vue` | `system:admin`（父路由） | 智能体能力 · 工具：按模块分组展示与启停（乐观锁），读取接口允许 `ai:use` 或 `system:admin` |
| `/admin/agent-prompts` | `agent-prompts` | `views/agent/AgentPromptsView.vue` | `system:admin`（父路由） | 智能体能力 · 提示词模板：查看 / 启停代码侧固定提示词模板（乐观锁），读取接口允许 `ai:use` 或 `system:admin` |
| `/admin/agent-agents` | `agent-agents` | `views/agent/AgentProfilesView.vue` | `system:admin`（父路由） | 智能体能力 · 智能体：查看 / 启停代码侧固定智能体（乐观锁），读取接口允许 `ai:use` 或 `system:admin` |
| `/admin/push-channels` | `push-channels` | `views/settings/PushChannelsView.vue` | `system:admin`（父路由） | 自定义推送：钉钉 / 飞书 WebHook 列表、凭证加密回显、启停、按事件勾选、测试发送 |
| `/admin/users` | `users` | `views/settings/UsersView.vue` | `system:admin`（父路由） | 用户管理：权限位勾选、组织归属（树选择 + 列表按组织筛选）、部门自由文本、令牌回显/重置、MCP 地址 / JSON 配置、三方账号数量（统一用户，不区分来源） |
| `/admin/organizations` | `organizations` | `views/settings/OrganizationsView.vue` | `system:admin`（父路由） | 组织架构：横向树（至多 3 层）、新增一级 / 下级、改名 / 排序 / 备注、默认组织唯一、删除校验（有下级 / 有用户 / 默认组织不可删） |
| `/admin/third-party-accounts` | `third-party-accounts` | `views/settings/ThirdPartyAccountsView.vue` | `system:admin`（父路由） | 三方账号：列表/筛选、绑定、解绑、转移；一个用户可绑定多个微信小程序账号 |
| `/admin/attachments` | `attachments` | `views/settings/AttachmentsView.vue` | `system:admin`（父路由） | 附件管理：列出全部图片与引用次数（含待删除，预览列照常显示缩略图、待删除的降透明度区分）、软删除单张、一键删除未引用附件（先调预检接口列出会被标记的清单与保护期跳过数量，再确认执行）、撤销删除 |
| `/admin/about` | `about` | `views/settings/AboutView.vue` | `system:admin`（父路由） | 版本信息与构建时间（`versionApi.get()`） |
| `/admin/share-links` | `share-links` | `views/settings/ShareLinksView.vue` | `system:admin`（父路由） | 分享链接列表/改列/改期/撤回 |
| `/share/:token` | `share` | `views/public/ShareView.vue` | 无（公开 `meta.public`） | 匿名分享预览（按配置列渲染） |
| `/:pathMatch(.*)*` | — | `views/NotFoundView.vue` | 无（公开 `meta.public`） | 404 页面，「返回首页」按落地页推导（当前可见的第一个主 tab） |

路由守卫 `router.beforeEach`（`async` 函数，顺序即执行顺序）：

| 序 | 规则 |
| --- | --- |
| 1 | 设置标题：`` document.title = `${to.meta.parent ? `${to.meta.parent} / ` : ''}${to.meta.title || '系统'} - 电气无忧` `` |
| 2 | 非 `public` 且 `auth.isAuthenticated` 为 false → `{ name: 'login', query: { redirect: to.fullPath } }` |
| 3 | 非 `public` 且不在 `/admin` 下时先 `await useProjectStore().ensureLoaded()`（拉取项目列表失败不拦导航；管理端页面不依赖申购项目） |
| 4 | 目标是 `login` 但已登录 → 落地页（见下） |
| 5 | 按 `to.matched` 逐层取第一个 `meta.permission`，`auth.can(permission)` 为 false → 落地页（见下）；`/admin` 的父路由统一要求 `system:admin` |

**落地页**：`/`、登录成功（`LoginView`，无 `?redirect=` 时）与上面第 4、5 条都落到「当前权限下可见的第一个主 tab」——
由 `utils/navigation.ts` 的 `resolveLandingRouteName(auth.can)` 推导，默认 `dashboard`
（工作台、备忘录不设权限门禁，始终可见；智能体分组需要 `ai:use`）。


| 项 | 实现 | 位置 |
| --- | --- | --- |
| 是否已登录 | `isAuthenticated` = `token && user` 同时存在 | `stores/auth.ts` |
| 权限点 | `can(permission)` 查登录用户 `permissions`（后端按位展开的权限键）：`system:admin`、各模块 `:read` / `:write`；`read` 通配命中任一读权限 | `types/navigation.ts`、`stores/auth.ts` |
| 无权限时 | 静默重定向到落地页（当前权限下可见的第一个主 tab，默认工作台）；无独立 403 页、无全局拦截，页面内用 `auth.can()` 自行隐藏入口 | `router/index.ts`、`layouts/AppLayout.vue` |
| 功能可见性 | 管理端与小程序端统一按权限位：有 `warehouse:read` 才显示二级库、`huaxing:read` 显示华星总库存等；系统管理页面收口在 `/admin`，父路由统一要求 `system:admin`，用户菜单另提供「管理控制台」入口。**不再有「后台可见功能」配置**；可见性只影响侧栏与落地页推导，不拦路由，接口按同一权限位返回 403 | `utils/navigation.ts`、`layouts/mainMenu.ts`、`layouts/UserMenu.vue` |
| keep-alive | `meta.keepAlive` 只在列表路由（`purchase-materials`、`purchase-plan-templates`、`purchase-records`、`hazard-records`、`ledger-browse`、`ledger-table`、`work-tasks` 等）声明，由 `<keep-alive>` 使用，路由守卫不读该字段 | 同上 |
### 状态管理
`web/src/stores/` 下只有 3 个 store，均为 setup 语法（`defineStore(id, () => {...})`）。

| store | state | getters | actions | 持久化 | 职责 |
| --- | --- | --- | --- | --- | --- |
| `stores/auth.ts`（`useAuthStore`） | `user: User \| null`、`token: string \| null` | `isAuthenticated`（`Boolean(token && user)`） | `login(payload)`、`adoptSession(response)`（扫码登录写登录态）、`refresh()`（调 `/auth/me` 回填 user）、`logout()`、`can(permission)` | 读写 `localStorage`：`access_token`、`refresh_token`、`auth_user`；`user`/`token` 初值在 store 定义时就读取 `auth_user` / `access_token` | 登录态与权限位门禁 |
| `stores/project.ts`（`useProjectStore`） | `projects: Project[]`、`currentProjectId: number \| null`（初值读本地 `current_project_id`）、`loaded: boolean` | `enabledProjects`、`currentProject` | `ensureLoaded()`（首次导航前拉 `projectApi.list()`，失败不抛出）、`select(id)`（写本地并 `location.reload()`）、`clear()`、`fetchProjects()` | `localStorage` key `current_project_id`；已存项目被停用/删除时回退默认项目 | 申购项目：项目仅作为申购计划 / 记录列表筛选条件（默认全部项目），当前项目用于未显式指定项目的申购请求 / 周期模板生成计划兜底，以及智能体工具上下文；全局接口忽略该参数 |
| `stores/theme.ts`（`useThemeStore`） | `mode: ThemeMode`（初值读本地 `theme.mode`，缺省 `'auto'`） | `isDark`（`auto` 时取 `usePreferredDark()`，否则看档位） | `setMode(mode)`（写本地并立即生效）、`apply()`（把解析结果写到 `<html data-theme>` + `color-scheme` + `meta[name=theme-color]`） | `localStorage` key `theme.mode`（`auto` / `light` / `dark`）；系统外观变化由 `watch(isDark)` 实时同步 | 界面外观，供 App.vue 切 Naive UI 主题、styles.css 切令牌 |
`main.ts` 在 `app.mount('#app')` 之前先 `await ensureBackendSelected()`（多后端时探测选路，见下文），同一处 `useThemeStore(pinia).apply()` 先把外观落到 `<html>`，与 `index.html` 首屏预置脚本结果一致，避免闪主题。



### API 客户端与契约生成
#### `web/src/api/client.ts`
- 实例：`axios.create({ baseURL: activeBackendUrl(), timeout: 30_000, paramsSerializer: { indexes: null } })`（数组参数序列化为重复 key，不带 `[]`）。
  实例上的 `baseURL` 只是初始值，每条请求由请求拦截器按当前选中的线路覆盖，换线路无需重建实例。
| 导出 | 来源 | 缺省行为 |
| --- | --- | --- |
| `apiBaseUrls` | `VITE_API_BASE_URLS` / `VITE_API_BASE_URL` | 逗号分隔的线路列表；未配置 `VITE_API_BASE_URLS` 时兼容旧的单地址变量 `VITE_API_BASE_URL`；都未配置时回退 `/api/v1`；只填域名（纯 origin）时逐项自动补 `/api/v1`，规范化后去重 |
| `buildTime` | 构建期注入的 `__BUILD_TIME__` | — |
| `resolveMcpUrl(resolvedApiBaseUrl, token, origin?)` | — | 拼出 `mcp/?token=` 地址（只带接口令牌，不带 project 参数） |
| `resolveMcpJson(resolvedApiBaseUrl, token, origin?)` | — | 拼出带 `X-API-Token` 请求头的 `mcpServers` JSON 配置（`type: http`，地址不带 `token`） |

位置：`web/src/config/env.ts`；当前线路的运行时状态在 `web/src/api/backend.ts`（`activeBackendUrl()`）。
- 请求拦截器：先 `config.baseURL = activeBackendUrl()`，再在 `localStorage` 有 `access_token` 时注入 `Authorization: Bearer <token>`；有 `current_project_id` 时仅给申购计划 / 记录 / 模板生成等申购接口注入 `?project_id=`（显式传 `project_id` 时不覆盖，全局接口忽略）；`config.headers['X-Request-ID']` 缺失时生成 `crypto.randomUUID()`（一个逻辑请求一个 id，重试复用同一个，服务端日志里多次尝试能串起来）；非 `GET/HEAD/OPTIONS` 请求再补 `Idempotency-Key`（重试复用同一份 config，键不变；表单可用 `useSubmitKey` 传入跨手动重试的稳定键）。
- 版本头：客户端**不统一注入**，由业务模块按需传 `If-Match`（值均为 `String(version)`），共 13 处：
  `procurement.deleteMaterial`、`procurement.restoreRecordToPlan`、`purchasePlanTemplates.deleteTemplate`、
  `inventory.deleteMaterial`、`dictionaries.deleteUser`、`projects.deleteProject`、
  `hazards.deleteHazard`、`hazards.deleteUnit`、`hazards.deleteType`、`ledger.deleteItem`、`ledger.deleteTag`、
  `work.deleteTask`、`work.deleteRecord`。
- `X-API-Token`：**前端业务请求不发该头**；接口令牌在「用户管理」与左下角「用户设置」里展示/复制，并用于拼 MCP 链接与 JSON 配置。用户设置读取自己的令牌时，后端在从未生成过的情况下自动补齐一次（不轮换已有令牌）。
- 401 处理：仅当 `status === 401 && data.code === 'INVALID_TOKEN' && 未重试过 && localStorage 有 refresh_token`
  时，调用 `renewAccessToken()`（`POST /auth/refresh`，`timeout: 30_000`）并重放原请求；并发请求共用模块级
  `refreshRequest` promise，避免刷新风暴。刷新失败或其余 401：`clearSession()` 后跳登录页。流式请求由 `api/agent.ts` 用 `fetch` 发送，401 时调用导出的 `refreshAccessToken()` 复用同一份刷新逻辑后重放一次。
- 错误归一化：响应体带 `code` 时抛 `AppError`（保留 `code` / `message` / `details` / `request_id`）；否则按有无 `response` 构造 `SERVER_ERROR`（`服务请求失败（HTTP <status>），请稍后重试`）或 `NETWORK_ERROR`（`无法连接服务器，请检查网络后重试`），`request_id` 取自本次请求的 `X-Request-ID`。已归一化的 `AppError` 会被后续拦截器直接透传，不会因重放被再次包装。
- 未消费响应头：**前端当前不读取任何响应头**（无 `X-Response-Time` / 服务端 `X-Request-ID` 的读取逻辑；`web/src/utils/download.ts` 的 `filenameFromContentDisposition` / `downloadBlobWithDisposition` 已实现但当前无调用点，导出下载走 `exportDownloadUrl` 拼地址）。
- 超时覆盖：默认 30s；`systemSettings.imageAcceleration`、`systemSettings.miniProgramFeatures` 为 3000ms 且 `retry: false`（都在启动路径上、带各自回退值，弱网下宁可快速失败也不拖住首屏）；`procurement.importMaterialCodes`、`secondaryWarehouse.import`、`huaXingInventory.import` 为 120s；`files.uploadImage`（图片上传）为 30 分钟——单张最大 10MB，慢上行光传输就可能超过 30s，而 XHR 的 `timeout` 是请求总时长，超时即中止、重传只能从头再来，故一次给足时间，把「传得慢」与「连接真断了」区分开（后者由浏览器/系统报错）。
#### 弱网自动重试（`web/src/api/retry.ts`）

瞬时失败（断网、超时、连接被重置、网关抖动）自动重放，用户不必手点重试；策略与小程序同一套参数：

| 维度 | 规则 |
| --- | --- |
| 可重放 | 缺省所有方法都可重放：写请求由 `client.ts` 统一带 `Idempotency-Key`，服务端按键去重（见「写接口幂等」）；`{ retry: false }` 关闭重试：图片 / Excel 上传、`/auth/*`、启动探针（扫码登录 SSE 不走 axios 重试，断线由页面自行重连） |
| 触发条件 | **只重试网络类失败**：无 `response`（连接层失败）或状态码 ∈ `408 / 502 / 503 / 504`；`429 / 500` 与全部业务 4xx 不重试；`axios.isCancel` 与已 `abort` 的请求不重试 |
| 次数与节奏 | 首次 + 5 次重试（共 6 次尝试）；失败后 600ms 起、每次 ×1.5：600 / 900 / 1350 / 2025 / 3038ms（单次上限 5s，不叠加抖动）；服务端带 `Retry-After` 时取较大值（上限 30s） |
| 最坏耗时 | 单次 30s × 6 + 退避 ≈ 3.1 分钟；连接被快速拒绝时约 8 秒结束 |
| 进度与取消 | `retry.ts` 通过 `subscribeRetry` 广播进度，`NetworkRetryAlert` 在页面底部显示「正在重试 n/5」并提供取消（`cancelRetry` 中止当前逻辑请求） |
| 重放方式 | 复用同一份 config 重发：`X-Request-ID` 与 `Idempotency-Key` 不变、`Authorization` 重新读取（等待期间 token 可能刚刷新） |
| 拦截器顺序 | 重试拦截器注册在 401 刷新与错误归一化**之前**：只有它拿得到原始 `AxiosError`（状态码、取消标记） |

#### 双后端线路（`web/src/api/backend.ts`）

`VITE_API_BASE_URLS` 用英文逗号配置一条或多条后端地址（缺省 `/api/v1`；未设置时兼容旧的单地址变量 `VITE_API_BASE_URL`）。行为：

| 项 | 规则 |
| --- | --- |
| 首次进入 | `main.ts` 在挂载前 `await ensureBackendSelected()`，并发 `GET <base>/version?probe=<时间戳>` 探测所有候选；只配置一条时不发探测请求 |
| 选路 | 取 2xx 响应中耗时最低的一条；延迟相同选配置顺序靠前；全部失败时保持第一条，不写会话 |
| 会话保持 | 选择写入 `sessionStorage` 的 `active_api_base_url`，同一标签页刷新直接复用；构建配置里已移除的地址自动作废重测 |
| 运行期切换 | 请求遇到连接失败 / 超时 / 502 / 503 / 504 时自动切离失败线路并写回会话；一次逻辑请求最多切一次，并发请求晚到的失败不会把线路切回刚失败的地址。业务 5xx、401、主动取消不切 |
| 手动切换 | 左下角用户菜单的「线路」子菜单（仅多地址时出现），切换后整页刷新 |
| 调用面 | 请求拦截器逐请求设置 `baseURL`；刷新令牌（裸 axios）用 `withBackendFallback` 切线路重放一次；图片、导出下载、MCP 链接都取 `activeBackendUrl()` |
| 探测接口 | `/version` 公开、轻量、不查数据库；带时间戳参数避免 CDN / 浏览器缓存伪造低延迟；无自定义请求头，不触发 CORS 预检 |

#### 契约生成
| 文件 | 说明 |
| --- | --- |
| `docs/openapi.yaml` | 唯一事实源（手工维护；后端用 `make sync-openapi` 同步内嵌副本） |
| `web/src/api/generated.raw.ts` | 由 `npm run generate:api`（`openapi-typescript`）从 `docs/openapi.yaml` 生成，**禁止手改** |
| `web/src/api/generated.ts` | 手写类型别名层：能一一映射的写 `export type X = components['schemas']['X']`，再补前端自建视图模型（`Page<T>`、`PagedQueryParams`、`ManagedUser`、`OperationWrite`、`PurchaseRequest` 等）；**不是生成产物，但生成段仍不应手改** |
#### `web/src/api/` 模块职责
| 模块 | 接口域 | 职责 |
| --- | --- | --- |
| `auth.ts` | `/auth/login`、`/auth/refresh`、`/auth/me`、`/auth/me/api-token`、`/auth/me/password`、`/auth/qr-sessions*`、`/auth/userscript-sessions/{id}/confirm`、`/auth/handoff-codes/{code}/exchange` | 登录、刷新令牌、取当前用户、读取自己的 MCP 令牌、修改自己的密码、创建扫码会话、SSE 监听扫码结果、取小程序码地址 / 手机端授权 URL Scheme、确认油猴脚本授权会话、兑换小程序登录交接码 |
| `inventory.ts` | `/dashboard/summary`、`/warehouse/materials*`、`/warehouse/inventory/*` | 工作台汇总、物资档案 CRUD + 小程序码、安全库存策略、库存查询、低库存预警、出入库、流水查询/修改/冲减 |
| `procurement.ts` | `/procurement/material-codes*`、`/procurement/plans*`、`/procurement/records*`、`/procurement/export-jobs/:id` | 申购计划/记录 CRUD 与批量操作、调整展示顺序、筛选选项、计划转记录、未编码物资、物料编码库导入（`table=material` 物料表 / `table=price` 价格表）与编码检查、各类导出与导出任务轮询 |
| `purchasePlanTemplates.ts` | `/procurement/plan-templates*` | 周期性计划模板 CRUD 与「生成申购计划」 |
| `huaXingInventory.ts` | `/warehouse/huaxing-inventory*` | 华星总库存查询、筛选选项、Excel 导入任务、最近导入与勾选行批量查询表导出 |
| `secondaryWarehouse.ts` | `/warehouse/lite-inventory*`（`lite:read` / `lite:write`） | 二级库 Lite 列表、Excel 导入任务与最近导入 |
| `dictionaries.ts` | `/users*`、`/system/permissions` | 统一用户 CRUD、权限目录、接口令牌重置与账号合并 |
| `thirdPartyAccounts.ts` | `/system/third-party-accounts*` | 三方账号列表、绑定/解绑/转移、已配置小程序 AppID |
| `pushChannels.ts` | `/system/push-channels*`、`/system/push-events` | 自定义推送渠道 CRUD、事件目录、测试发送 |
| `projects.ts` | `/projects*` | 项目列表、新增、编辑（名称/启停）与删除 |
| `organizations.ts` | `/organizations*` | 组织架构列表（登录用户可读，用户编辑与报修表单共用）、新增 / 编辑 / 删除（系统管理） |
| `systemSettings.ts` | `/system/settings/advanced` | 高级设置（注册开关 + 默认用户权限）读写 |
| `share.ts` | `/procurement/shares*` | 创建/读取/列取/更新/撤回匿名分享链接 |
| `memos.ts` | `/memos*` | 个人备忘录 CRUD |
| `hazards.ts` | `/hazards*`、`/hazards/types*`、`/hazards/units*` | 隐患台账 CRUD、概览统计与筛选项（整改员工）、隐患类型与责任单位字典维护 |
| `agent.ts` | `/agent/profile`、`/agent/agents*`、`/agent/tools*`、`/agent/prompt-templates*`、`/agent/conversations*` | 智能体列表与管理员启停、能力目录与模板启停、当前用户会话 CRUD 与读取消息；`/agent/profile` 仅用于兼容旧后端；流式发送与连接管理由 `agentSocket.ts` 承担并在此重导出 |
| `agentBot.ts` | `/agent/wechat-bot*` | 微信 ClawBot 绑定：读取绑定概要、创建扫码会话、长轮询扫码状态（`retry: false`）、提交配对数字、解绑；旧后端 404 判定为「未提供该能力」 |
| `agentSocket.ts` | `GET /agent/ws`（可选 `?project_id=` 工具上下文） | 智能体 WebSocket 客户端：`activeBackendUrl()` 转 `ws(s)`、首帧 `auth`、`ready` 后发送 `turn.start`（`turn_id` / `conversation_id` / `content`）；按 `turn_id` 分发 `turn.event`（`delta` / `tool` / `done` / `error`），`turn.rejected` / 连接错误归一成 `AppError`；鉴权失败刷新令牌重连一次，心跳 `ping` / `pong`，停止发送 `turn.cancel`，页面卸载 `closeAgentSocket()` |
| `ledger.ts` | `/ledger/tree`、`/ledger/items*`、`/ledger/tags*` | 台账浏览树、台账记录 CRUD（含浏览层级筛选）与分层标签维护（含孤立 / 树标签筛选、标签多选） |
| `work.ts` | `/work/tasks*`、`/work/tags` | 工作任务 CRUD（一行一个任务）与项目内标签清单（筛选下拉与标签输入辅助共用） |
| `repairs.ts` | `/repairs*` | 检修作业列表 / 详情 / 概览、报修登记与编辑、接单 / 完成 / 验收 / 撤销 |
| `files.ts` | `/files/images*` | 图片上传与删除、上传前摘要查重（`dedup-check`）、附件列表、未引用附件软删除与撤销 |
| `retry.ts` | —（axios 拦截器） | 弱网自动重试：可重放方法判定、退避与抖动（见下文「弱网自动重试」） |
| `idempotency.ts` | —（请求配置） | `submitConfig(key)`：把 `useSubmitKey()` 的幂等键放进 `Idempotency-Key` 请求头 |
| `version.ts` | `/system/version` | 版本信息（关于页） |
`web/src/utils/download.ts` 的 `exportDownloadUrl(fileUuid)` 直接拼导出文件下载地址（该端点不鉴权）。



### 公共组件清单
`web/src/components/` 下 48 个 `.vue`（不含 `.spec.ts`）：

列表页的统一装配层在 `web/src/components/data/`（不计入上面的顶层组件数）：

| 组件 | 职责 |
| --- | --- |
| `data/DataTable.vue` | 管理列表统一表格：多选（`v-model:selected-keys`）、分页、表格内导出、工具栏 / 筛选 / 批量操作 / 空态插槽；`embedded` 嵌在页面已有卡片内；表格模式（表格模式 / 紧凑列表 / 舒适列表）来自左下角用户菜单的全局偏好 `table.mode.v1`；内部调用 `PersistentDataTable`，按 `storageKey` 持久化列宽 |
| `data/FilterPanel.vue` | 统一筛选卡片：折叠 / 展开、生效条件计数、`#actions` 与 `#buttons` 插槽；页面只放筛选项，不重复写 `.filter-panel` / `.filter-actions` 布局 |
| `data/FormDialog.vue` | 一级编辑弹窗包装：在 `FormSurface` 之上统一取消 / 保存按钮、提交 loading 与页脚插槽 |
| `data/DetailDialog.vue` | 只读详情弹窗包装：沿用 `FormSurface` 的 `data-detail-modal` 标记与关闭语义 |

| 组件 | 职责 | 关键 props / emits |
| --- | --- | --- |
| `AccountSettingsModal.vue` | 用户设置弹窗：个人资料只读（不显示「账号」标签），展示自己的 MCP 地址 / JSON 配置 / 令牌并支持复制，只能修改密码（未设置密码的扫码账号可设置第一个密码） | props：`show: boolean`；emit：`update:show` |
| `ActionMenuButton.vue` | 列表操作行通用下拉菜单按钮（导出 / 导入 / 批量），`NDropdown trigger="hover"` 悬浮即展开；禁用 / 加载中 / 无选项时不可展开 | props：`label: string`、`options: DropdownOption[]`、`loading?`、`disabled?`、`secondary?`、`ariaLabel?`、`title?`；emit：`select: [key: string]` |
| `BackToTopButton.vue` | 圆形回到顶部按钮：只负责外观与点击事件，位置由外层决定（未选中行时独立悬浮在底部居中，选中行后并入批量悬浮条左侧，与批量条同高组成横向感叹号）；磨砂玻璃材质，`--floating-dock-height` 控制尺寸 | 无 props；emit：`click` |
| `ColumnVisibilityPicker.vue` | 表格列显隐勾选，可选按 `storageKey` 从 `localStorage` 恢复/持久化（最后一列不允许取消） | props：`value: string[]`、`options: ColumnOption[]`、`storageKey?: string`；emit：`update:value` |
| `ContextMenu.vue` | 应用内右键菜单面板（Apple 上下文菜单外观）：材质层半透明底 + 高斯模糊、10px 圆角、28px 行高、主色实底选中项；以指针为锚点并自动翻转，`role="menu"` + `aria-activedescendant`，↑↓ / Home / End / Enter / Esc 键盘操作，`prefers-reduced-transparency` 与 `prefers-contrast` 有降级 | props：`visible`、`x`、`y`、`entries: ContextMenuEntry[]` |
| `ContextMenuHost.vue` | 右键菜单挂载点：`App.vue` 内渲染一次，`onMounted` 安装全局 `contextmenu` 接管（`installContextMenu`），卸载时移除监听；命令构造与状态在 `composables/useContextMenu.ts` | 无 props / emits |
| `ExportButton.vue` | 导出下拉按钮（基于 `ActionMenuButton`，悬浮即展开），无选项或无数据时禁用 | props：`options: ExportOption[]`、`loading?`、`disabled?`（默认 false）；emit：`select: [key: string]` |
| `ExportLoadingOverlay.vue` | 全屏「正在生成 Excel，请稍候…」遮罩 | props：`show: boolean` |
| `FilterExpandButton.vue` | 筛选区展开/收起按钮（`aria-expanded`）：按筛选网格实际排版测量是否需要折叠，排得下一排时隐藏且不标记项，会换行时给第一排之后的项加 `filter-field--folded`，监听容器尺寸 / 子项变化重算 | props：`expanded: boolean`；emit：`update:expanded` |
| `FormSurface.vue` | 一级编辑表单的统一表面：居中弹窗；header / footer 固定、内容区单层滚动；遮罩 / ESC / × 只发事件，由调用方接 `useMaskCloseGuard`；ESC 先让给图片预览 / 下拉面板等已消费事件的上层（一次只关最上层）；`detail` 时带 `data-detail-modal` | props：`show`、`title`、`modalWidth?`、`detail?`、`draggable?`；emits：`update:show`、`close`、`mask-click`、`esc`；slots：`default`、`header-extra`、`footer` |
| `ImageThumbnails.vue` | 图片缩略图（最多显示 3 张 + 剩余数量），用 `imagePreviewUrl`/`imageUrl` | props：`images: FileObject[]` |
| `ImageUploader.vue` | 图片上传（校验类型/大小、多选后本地排队、最多 2 个并发、逐项进度与失败重试、删除二次确认、预览） | props：`files: FileObject[]`、`disabled?`、`max?`（默认 9）；emit：`update:files` |
| `LoadingMask.vue` | 元素内局部加载遮罩（模糊宿主 + 居中 loading） | props：`show: boolean`、`text?: string` |
| `LoginTerminal.vue` | 登录页左侧品牌区的装饰性 AI 终端卡片：内置场景洗牌轮播、逐字打字与 Thinking 动效（`prefers-reduced-motion` 时直接展示整段），不发送真实请求 | props：`scenes: TerminalScene[]`（`{ ask, answer }`） |
| `TurnstileField.vue` | 账号密码登录的 Cloudflare Turnstile 人机验证：仅在密码页签挂载，显式渲染 widget（`action=login`），暴露 `token()`（未完成时等待，超时 / 失败返回空串）与 `reset()`（提交结束换新令牌）；通过 `token-change` 事件实时通知父组件验证状态（未通过前禁用登录按钮），失败 / 超时在组件内展示中文错误文案；未配置 `VITE_TURNSTILE_SITE_KEY` 时不渲染；随深浅色主题重建 widget | 无 props（由父组件 `v-if` 控制挂载）；emit：`token-change(ready)`；`defineExpose: { token, reset, enabled }` |
| `MaterialCodeSelector.vue` | 物料编码库弹窗选择器，支持按编码/名称/型号检索分页 | props：`modelValue: string`、`defaultName?`、`defaultModelSpec?`、`disabled?`；emits：`update:modelValue`、`select: [MaterialCodeLibrary]` |
| `MaterialSelector.vue` | 二级库物资下拉选择（默认候选走 `stockMaterialCache` 的 15s 共享缓存，关键词搜索 300ms 防抖并丢弃过期响应，始终合并已选物资以免显示裸 id；支持排除已选） | props：`value: number \| null`、`selected?: StockMaterial \| null`、`disabled?`、`excludeIds?: number[]`；emits：`update:value`、`select: [StockMaterial?]` |
| `RouteProgress.vue` | 路由切换顶部进度条（无渲染输出，须放在 `n-loading-bar-provider` 内）：导航开始启动、结束收起、代码块加载失败标红；同路由只改 query 不触发 | 无 props / emits |
| `NetworkRetryAlert.vue` | 弱网重试进度条（挂在 `App.vue` 布局层）：订阅 `retry.ts` 的事件，显示「正在重试 n/5」，点「取消」中止当前逻辑请求；全部结束自动隐藏 | 无 props / emits |
| `OperationLinesEditor.vue` | 出入库行编辑器（选物资 + 数量，出库多一列领用信息） | props：`lines: OperationLineModel[]`、`type: 'INBOUND' \| 'OUTBOUND'`、`disabled?`；emit：`update:lines` |
| `StockMaterialFormModal.vue` | 二级库物资详情 / 新建 / 编辑弹窗（当前库存、安全库存策略、出库小程序码预览与下载、删除；无写权限时只读） | props：`show: boolean`、`materialId?: number \| null`（默认 null，null 为新建）；emits：`update:show`、`saved` |
| `MobileTableCards.vue` | 移动端「表格 → 卡片」渲染（≤768px 时由 `PersistentDataTable` 挂载）：第一列做标题、其余列「标签 + 值」、操作列放卡片底部，与桌面表格共用 columns / data / row-key / row-props；支持多选复选框与紧凑密度 | props：`columns`、`data`、`rowKey?`、`rowProps?`、`density?`、`selectable?`、`checkedKeys?`、`onToggleCheck?` |
| `PermissionMatrix.vue` | 权限位勾选矩阵（用户编辑弹窗与高级设置「默认用户权限」共用）：按模块分卡，权限做成「查看 / 读写 / 导入 / 可管理」胶囊；勾写自动带查看、取消查看同时取消写，支持模块级与全局全选 | props：`options: PermissionRead[]`、`modelValue: string[]`；emit：`update:modelValue` |
| `PasswordInput.vue` | 修改 / 重置密码场景统一密码输入框：真实输入框逐字段声明 `autocomplete`（`new-password` / `current-password`），前置 0 尺寸绝对定位的 text + password 诱饵输入框（`tabindex="-1"`），name / id 带随机后缀避免浏览器按历史字段名自动填充 | props：`value: string`、`autocomplete: 'current-password' \| 'new-password'`、`namePrefix?`、`placeholder?`、`disabled?`；emit：`update:value` |
| `PersistentDataTable.vue` | 低层可拖动列宽数据表格包装：按页面 `storage-key` 把列宽写入 localStorage（`table-column-widths:v1:*`），刷新后恢复；`scroll-x` 按当前列宽实时求和；≤768px 切换 `MobileTableCards` | props：`columns`、`storageKey`；`data` / `rowKey` / `rowProps` / `selectable` / `density` 等走 `$attrs`，其它 DataTable props / events 原样透传 |
| `PinyinSelect.vue` | 带拼音筛选的 `n-select` 包装：`filterable` 时除原有文本匹配外，输入全拼（`luoshuan`）或首字母（`ls`）也能命中；其余 props / events / 插槽原样透传（远程搜索的下拉不套用） | props：`filter?: SelectFilter \| null`（调用方过滤先执行）；其它走 `$attrs` |
| `PinyinTreeSelect.vue` | 带拼音筛选的 `n-tree-select` 包装，规则与 `PinyinSelect` 相同 | props：`filter?: (pattern, option) => boolean \| null`；其它走 `$attrs` |
| `OperationDetailModal.vue` | 出入库流水详情 / 编辑 / 冲销弹窗（Hero 摘要、单据信息、物资明细、修改影响提示与变化摘要确认、反向冲销） | props：`show: boolean`、`operationId?: number \| null`；emits：`update:show`、`saved`、`reversed: [id: number]` |
| `PurchasePlanDetailModal.vue` | 申购计划详情 / 编辑弹窗（申购计划页与未编码物资页共用：查看 / 编辑计划、图片附件、转入申购记录、「查历史」打开历史申购记录弹窗；无写权限时只读）。历史记录点开时在**本弹窗上层叠加**申购记录详情弹窗，不跳转到申购记录页（跳页会停用计划弹窗、丢掉正在填写的内容） | props：`show: boolean`、`plan: PurchaseMaterial \| null`（null 为新建）、`categories?: string[]`；emits：`update:show`、`saved`、`deleted`、`moved: [recordLineId: number]`、`listChanged`（历史记录转为计划 / 再次申购后父级重查计划列表） |
| `PurchaseRecordDetailModal.vue` | 申购记录详情 / 编辑弹窗（单据、物资、人员、备注、采购与发运、图片；转为计划 / 再次申购 / 新页面打开；申购记录页与申购计划详情弹窗的「查历史」共用） | props：`show: boolean`、`record: PurchaseRecord \| null`；emits：`update:show`、`saved`、`restored: [planId: number]`、`reapplyCreated: [planId: number]` |
| `PurchaseRecordHistoryDialog.vue` | 申购记录历史弹窗（按物料编码 / 名称 / 型号检索；点击行 emit `select`，由父页面在当前页叠加打开申购记录详情弹窗，不跳转页面） | props：`show: boolean`、`initialName?`、`initialMaterialCode?`、`initialModelSpec?`、`reloadToken?`；emits：`update:show`、`select: [PurchaseRecordRow]`、`search` |
| `QuantityInput.vue` | 数量输入框：正则限制 1 位小数，用 `isDecimalString` / `compareDecimal` 校验并显示 error/success 状态 | props：`value: string`、`decimalPlaces?`（默认 1）、`max?`、`disabled?`、`placeholder?`；emit：`update:value` |
| `ReorderDialog.vue` | 调整展示顺序弹窗（申购计划 / 申购记录共用）：列出当前页行，支持 Pointer Events 拖动行 / 把手（跟手克隆行、其它行 FLIP 让位、靠近滚动区边缘自动滚动）或上移 / 下移重排，未改动 / 仅一行 / 保存中时禁用保存；列表页通过 `composables/useReorderContextMenu.ts` 在表格行 / 手机记录卡右键菜单提供「调整顺序」入口；emit 新顺序 id 数组 | props：`show: boolean`、`title: string`、`items: ReorderItem[]`、`loading?`、`modalWidth?`；emits：`update:show`、`save: [ids]` |
| `ResponsivePagination.vue` | 响应式分页器：桌面端沿用 Naive `n-pagination`（页码 + 每页条数）；手机端（≤768px）渲染紧凑触屏分页条（上一页 / 第 x / y 页 / 共 N 条 / 下一页，隐藏密集页码与条数下拉），翻页后自动滚回列表顶部（桌面表体 / 手机列表卡片） | props：`page: number`、`pageSize: number`、`itemCount: number`、`pageSizes?: number[]`、`showSizePicker?`（默认 true）、`simple?`；emits：`update:page`、`update:page-size` |
| `ReverseOperationDialog.vue` | 出入库流水冲减弹窗（按行填写冲减数量，`reversed` 回传操作 id） | props：`show: boolean`、`operation: StockOperation \| null`；emits：`update:show`、`reversed: [id: number]` |
| `ShareColumnPicker.vue` | 分享展示列卡片多选器（至少保留 1 列），创建分享与编辑分享共用 | props：`modelValue: string[]`、`options: ShareColumnOption[]`、`minSelected?`；emit：`update:modelValue` |
| `ShareImageExportDialog.vue` | 分享图片导出弹窗：取公开分享数据与小程序码，用 Canvas 生成表格图片（始终排除图片列）并预览 / 保存 | props：`show: boolean`、`token: string`、`view?: SharePublicView \| null`；emit：`update:show` |
| `ShareLinkDialog.vue` | 分享链接生成弹窗（确认信息、失效时间与展示列 → 再次确认 → 生成、复制链接与导出图片） | props：`show: boolean`、`shareType: ShareType`、`itemIds?: number[]`、`title: string`；emit：`update:show` |
| `HazardFormModal.vue` | 隐患登记 / 编辑弹窗（新增与编辑共用，删除入口在页脚左下角，责任人由责任单位只读联动） | props：`show: boolean`、`hazardId?: number \| null`（默认 null，null 为新增）；emits：`update:show`、`saved` |
| `HazardLevelTag.vue` | 隐患等级标签（一般隐患 / 重大隐患），色值取自 `hazardLevelTypes` | props：`level: HazardLevel` |
| `HazardStatusTag.vue` | 整改状态标签（待整改 / 整改受阻 / 已整改），色值取自 `hazardStatusTypes` | props：`status: HazardStatus` |
| `LedgerItemDetailModal.vue` | 台账详情弹窗（以台账名称为唯一标题，型号作为标题下方副标题、标签单独一行；基本信息 / 关联台账 / 备注与附件三个 Tab 降低高度；所属台账并入关联台账、备注与图片合并，支持新增下级、编辑弹窗（含删除）与所属 / 下级台账叠加详情弹窗，不提供分享） | props：`show: boolean`、`itemId?: number \| null`；emits：`update:show`、`saved`、`deleted`、`open-item`（父级在弹窗栈顶部再叠一个详情弹窗） |
| `LedgerItemFormModal.vue` | 台账记录新增 / 编辑弹窗（所属台账远程搜索选择、标签多选树、制作人 / 审核人、图片上传、下级台账只读列表，删除入口在页脚） | props：`show: boolean`、`itemId?: number \| null`（默认 null，null 为新增）、`defaultParentId?: number \| null`、`defaultSubitemNo?: string`（新建时预填所属台账与子项号）；emits：`update:show`、`saved`、`deleted`、`open-item` |
| `LedgerTagFormModal.vue` | 标签新增 / 编辑弹窗（上级标签选择、备注；新增子标签时预填上级；标签不配图片） | props：`show: boolean`、`tag?: LedgerTag \| null`、`parentId?: number \| null`（组件自行加载全量标签）；emits：`update:show`、`saved` |
| `WorkTaskFormModal.vue` | 工作任务新增 / 编辑弹窗（工作任务 / 事项或步骤 / 开始时间 / 完成时间 / 责任人 / 完成度 / 备注 / 标签 / 图片，删除入口在页脚；`readonly` 时变成只读详情） | props：`show: boolean`、`taskId?: number \| null`（默认 null，null 为新增）、`readonly?`；emits：`update:show`、`saved` |
| `RepairFormModal.vue` | 报修登记 / 编辑弹窗（报修时间、报修车间、报送部门、子项 / 设备、故障描述、风险源、报修图片；报修单位默认当前用户所属组织，可改） | props：`show: boolean`、`repair?: Repair \| null`（默认 null，null 为新建）；emits：`update:show`、`saved` |
| `RepairQuestionnaire.vue` | 移动端报修表单（问卷式）：必填问题按序号排列（设备 / 故障 / 车间 / 时间），选填信息折叠、现场照片上传，提交后自动刷新「我的报修记录」；与桌面弹窗共用 `useRepairReportForm` | props：`repair?: Repair \| null`（传入为编辑）；emits：`saved`、`cancel-edit` |
| `RepairHandleModal.vue` | 检修任务单详情 / 处理弹窗（报修 / 检修 / 验收 / 撤销分段，按 `repair` 权限与当前状态出现接单、完成检修、确认验收、撤销、编辑报修入口；接单 / 完成 / 验收都带乐观锁） | props：`show: boolean`、`repairId?: number \| null`；emits：`update:show`、`saved`、`edit`（带当前单据回给报修页打开编辑弹窗） |
### Composable 清单
`web/src/composables/` 下 16 个 `.ts`（不含 `.spec.ts`），全部为函数式组合式 API：

| Composable | 职责 | 关键返回项 | 典型使用位置 |
| --- | --- | --- | --- |
| `useListRefresh.ts` | 列表数据失效标记：mutation 成功后 `markListStale(...keys)` 递增版本号，keepAlive 列表页在 `onActivated` 时用 `listVersion(key)` 比较决定是否重新加载 | `markListStale(...keys)`、`listVersion(key)` | 申购 / 隐患 / 台账 / 工作 / 检修等列表页与写操作弹窗 |
| `usePagedTable.ts` | 统一列表分页/加载/筛选/URL 同步（仓库 / 申购 / 设置 / 隐患 / 台账 / 工作 / 检修各列表共用）：`load/query/changePage/changePageSize/resetFilters`，可选 `rollbackEmptyPage` 防空页回退、`paginated: false` 全量拉取、`urlSync` 把 page/page_size/筛选写回 URL（`preservedQueryKeys` 声明要原样保留的非筛选参数，如详情弹窗的 `detail`，从当前 `route.query` 实时读）；只采纳最后一次发起的请求（旧响应丢弃）；不传 `onError` 时在组件内默认弹出错误消息，并暴露 `error` 供页面区分「加载失败」与「确实为空」；keepAlive 重新激活时若 URL 带了与本地不同的筛选条件（工作台指标卡等直达）则按 URL 恢复并重查，`create` 视为一次性动作参数不算筛选 | `items`、`total`、`page`、`pageSize`、`loading`、`error`、`filters`、`pageSizeOptions`、`load`、`query`、`changePage`、`changePageSize`、`resetFilters`、`syncRoute` | 19 个列表页（仓库 5、申购 5、设置 5、隐患 3、台账 1） |
| `useExportJob.ts` | 异步导出任务轮询：提交 → 轮询到 `SUCCEEDED`/`FAILED`（默认 1500ms 间隔），失败抛 `AppError` | `running`、`run(payload)` | `PurchaseRequestsView`、`PurchaseMaterialsView` |
| `useImportJob.ts` | 异步导入任务轮询：同样的提交+轮询流程，带同步重入保护（重复提交抛 `IMPORT_IN_PROGRESS`），成功返回 `result` | `running`、`run(file)` | `HuaXingStockView`、`SecondaryWarehouseLiteView`、`MaterialCodeLibraryView` |
| `useImportConfirm.ts` | 全量更新导入的确认弹窗：确认后立刻禁用按钮并切换进行中文案，防重复提交（`maskClosable/closeOnEsc` 均为 false），错误交给 `onError` | 返回 `confirmImport(options)` 函数 | 同上三个导入页面 |
| `useMaskCloseGuard.ts` | 详情弹窗的统一关闭入口（点遮罩 / ESC / 右上角 ×）：无未保存修改直接关，有修改先二次确认；脏判定由调用方实时求值 | `requestClose()` | 4 个详情弹窗（物资 / 流水 / 计划 / 记录） |
| `useFormDiff.ts` | 按「打开时快照 vs 当前值」计算本次修改了哪些字段（数组按值比较，可忽略 `version` 等服务端列）；`changedCount` 用于按钮「修改（n 项）」，`isDirty` 交给 `useMaskCloseGuard` | `changedKeys`、`changedCount`、`isDirty`、`markClean()` | 一级编辑表单（FormSurface 内的保存按钮与关闭守卫） |
| `useSubmitKey.ts` | 写表单的幂等键：一次「打开 → 保存成功」周期内复用同一个 `Idempotency-Key`，成功后 `reset()`；响应丢失后用户手动重试仍命中同一次提交，不会重复建档 | `key`、`current()`、`reset()` | 物资 / 隐患 / 台账 / 台账标签 / 工作任务 / 流水 / 申购计划 / 申购记录表单 |
| `useListRefresh.ts` | keepAlive 列表页的数据失效标记：mutation 成功后 `markListStale(key)` 递增模块级版本号，列表页在 `onActivated` 比较 `listVersion(key)` 决定是否重载；不响应式、不发请求 | `markListStale(...keys)`、`listVersion(key)` | 仓库 / 申购 / 设置 / 隐患 / 台账 / 工作等列表页 |
| `useShiftWheelHorizontalScroll.ts` | 在表格滚动容器上支持 Shift+滚轮横向滚动 | 无返回值（内部挂/卸 `wheel` 监听，`passive: false`） | 申购 3 个列表页 |
| `useTableMode.ts` | 全局表格模式（表格模式 / 紧凑列表 / 舒适列表）：模块级 `ref`，所有 `DataTable` 共用；`setMode` 写 `localStorage` 的 `table.mode.v1`，不产生请求 | `mode`、`setMode` | 用户菜单「表格」子菜单、`components/data/DataTable.vue` |
| `useRepairReportForm.ts` | 报修登记 / 编辑的表单状态与提交逻辑（桌面弹窗与移动端问卷共用）：组织树选项、必填校验、报修默认值（时间当前、单位本人组织）、幂等键、`apply(repair)` / `reset()` / `submit(repair, formRef)` | `form`、`rules`、`saving`、`organizationOptions`、`images`、`imagesUploading`、`submit`、`apply`、`reset` | `RepairFormModal`、`RepairQuestionnaire` |
| `useAppTabs.ts` | 顶部标签页状态：标签按路由名去重、记录每页最后一次的完整地址（切回连筛选一起还原）；关闭 / 淘汰标签时切换实例代号强制重新挂载；标签列表存 sessionStorage（刷新与发版自愈后保留）；`isTabRoute` 排除登录 / 分享 / 404 与 `meta.noTab` 单据页 | `tabs`、`activeKey`、`useAppTabs()`、`trackRoute`、`activateTab`、`closeAppTab`、`isTabRoute` | `layouts/AppTabs.vue`、`layouts/AppLayout.vue` |
| `useBackToTop.ts` | 回到顶部圆钮共享状态：`BACK_TO_TOP_THRESHOLD`（360px）、模块级 `showBackToTop` 与回顶动作注册；AppLayout 监听滚动（桌面内容区 / 手机外层滚动 / 表体）并设置可见性，DataTable 批量悬浮条据此在左侧显示同一个圆钮 | `BACK_TO_TOP_THRESHOLD`、`useBackToTop()`（`showBackToTop`、`scrollToTop`）、`setScrollToTopHandler` | `layouts/AppLayout.vue`、`components/data/DataTable.vue` |
| `useDropdownSafeTriangle.ts` | 左下角用户菜单级联子菜单（外观 / 表格 / 线路）的安全三角区：鼠标从父项斜向移入右侧子菜单时在 document 捕获阶段放行三角区内事件，避免 NDropdown 提前收起子菜单；移出三角区或停留超过 400ms 恢复原生行为 | `USER_MENU_DROPDOWN_CLASS`、`userMenuDropdownMenuProps`、`SAFE_TRIANGLE_MARGIN`、`SAFE_TRIANGLE_TIME_LIMIT_MS`、安全三角区 composable | `layouts/UserMenu.vue` |



### 其它 src 子目录
#### `web/src/utils/`
| 文件 | 职责 |
| --- | --- |
| `decimal.ts` | Decimal 字符串处理：**前端数量/库存全部用字符串而不是 number**，避免浮点误差与后端 `Decimal` 精度丢失。导出 `isDecimalString(value, decimalPlaces = 1, allowZero = false)`（正则 `^\d+(?:\.\d)?$` + 小数位/整数位上限 + 是否允许 0）、`decimalPlacesOf`、`normalizeDecimal`、`compareDecimal`、`subtractDecimal`，内部用 `BigInt` 对齐小数位比较与相减 |
| `download.ts` | Blob/URL 下载、`exportDownloadUrl(fileUuid)`、解析 `Content-Disposition` 文件名、`downloadBlobWithDisposition` |
| `escape.ts` | ESC 分层守卫：`main.ts` 启动时调用 `installEscapeLayerGuard()` 在捕获阶段记录当前 ESC 事件；图片预览（`n-image` 打开的 `.n-image-preview-container`）在上层时调用 `markEventEffectPerformed` 标记事件，避免弹窗一起关闭；`isImagePreviewOpen()`、`isEscapeHandledByInnerLayer()` 供 `FormSurface` 判断是否放行 `@esc` |
| `image.ts` | 图片类型/大小校验（允许 `image/jpeg`/`png`/`webp`，上限 10MB）、`configureImageBaseUrl`、`imageUrl`、`imagePreviewUrl`；免重复上传相关：`dedupMinBytes`（1MB 门槛）、`shouldCheckDuplicate(file)`、`matchesDedupSlice(file, slice)`（对本地同位置字节做二次校验） |
| `sha256.ts` | 纯 JS SHA-256（局域网 HTTP 下没有 `crypto.subtle`）：`createSha256()` 增量哈希、`sha256Hex(bytes)`、`readBlobBytes(blob)`（优先 `Blob.arrayBuffer`，回退 `FileReader`）、`hashBlob(blob, { chunkSize, onProgress, shouldAbort })` 分块哈希并在块间让出主线程 |
| `memoDrafts.ts` | 备忘录未保存草稿的 IndexedDB 暂存：按 `${userId}:${memoId}` 隔离，不可用时静默降级为无操作，另有 `hasPendingDraft` |
| `memoFontSize.ts` | 备忘录编辑区字号偏好（`localStorage` key `memos.font-size`，档位 `14/16/18/20/24`，默认 16px）：`MEMO_FONT_SIZE_OPTIONS`、`normalizeMemoFontSize`、`readMemoFontSize`、`writeMemoFontSize`；非法 / 越界值回落默认且不写回脏值，存储不可用时静默降级 |
| `naiveDarkTheme.ts` | Naive UI 深色主题按需加载：`loadNaiveDarkTheme()`（缓存同一个 Promise，首次需要深色时才动态导入 `naive-ui/es/themes/dark`）、`naiveDarkTheme`（已加载的主题，未加载为 null）；`App.vue` 在解析为深色时触发，`main.ts` 在深色档下 mount 前等它就绪避免首屏先浅后深 |
| `stockMaterialCache.ts` | 物资选择器的请求合并：`fetchDefaultStockMaterials()`（前 200 条，15s 短时缓存，失败不缓存）、`fetchStockMaterial(id)`（只合并同时发出的重复请求）、`invalidateStockMaterialCache()`（出入库成功后调用） |
| `tableMode.ts` | 表格模式偏好（`localStorage` key `table.mode.v1`，档位 `grid` / `compact` / `comfortable`，默认 `comfortable`）：`TABLE_MODE_OPTIONS`、`TABLE_MODE_LABELS`、`readTableMode`、`writeTableMode`、`isTableMode` |
| `turnstile.ts` | 账号密码登录的 Cloudflare Turnstile 前端接入：`turnstileSiteKey` / `turnstileEnabled` / `turnstileScriptUrl`（运行时配置 `window.__APP_CONFIG__` 优先于 `VITE_TURNSTILE_*`）、`loadTurnstile()` 懒加载 `api.js?render=explicit`、`renderTurnstile(container, theme)` 返回 widget 实例（`token` / `waitForToken` / `reset` / `dispose`）；未配置 site key 时为空实现不加载脚本；Challenge 使用固定 `action=login` |
| `themeMode.ts` | 界面外观偏好（`localStorage` key `theme.mode`，档位 `auto` / `light` / `dark`，默认 `auto`）：`THEME_MODE_OPTIONS`、`normalizeThemeMode`、`readThemeMode`、`writeThemeMode`；非法值回落 `auto` 且不写回脏值，存储不可用时静默降级。`index.html` 的首屏预置脚本用同一套 key 与档位规则 |
| `purchase.ts` | 申购默认值辅助：`defaultPurchaseOrderNo`、`getLastPurchaseResponsible`、`rememberPurchaseResponsible`（本地记住上次填写人） |
| `filterCollapse.ts` | 筛选折叠纯逻辑：`resolveFilterColumns(grid)` 按网格实际列数（回退按容器宽度与 `--list-filter-col-min-width` / `--list-filter-grid-gap` 估算），`computeFilterCollapse(children, columns, compact, wideEnabled)` 按普通 / `filter-field-wide` 占位模拟第一排项数并决定可见数量与是否需要折叠（排得下一排不折叠；手机端至少保留 2 项）；`FILTER_FOLDED_CLASS` 标记折叠隐藏项 |
| `pinyinFilter.ts` | 下拉框拼音筛选：把选项文本转成「原文 + 全拼 + 首字母」索引并缓存（上限 5000 条）；`pinyinSelectFilter`、`pinyinTreeSelectFilter` 供 `PinyinSelect` / `PinyinTreeSelect` 使用，原文包含匹配保持不变 |
| `routeQuery.ts` | 路由 query 读写辅助：`routeQueryString`、`routeQueryPositiveInteger`、`compactRouteQuery`（压缩空值） |
| `miniProgramWebview.ts` | 小程序 web-view 环境检测与退出：`index.html` 以 `async` 引入微信官方 JS-SDK（`https://res.wx.qq.com/open/js/jweixin-1.6.0.js`，静态站 CSP 的 `script-src` 已放行）；`detectMiniProgramWebview()` 调用 `wx.miniProgram.getEnv` 判定 `miniprogram`（结果写入响应式 `miniProgramWebview`，等待 SDK / getEnv 回调均有超时兜底，非微信浏览器按 false 收口）；`exitMiniProgramWebview()` 调 `wx.miniProgram.reLaunch('/pages/home/home')` 返回小程序首页，不清除登录态 |
| `appTabs.ts` | 顶部标签页纯逻辑（无 Vue 依赖）：`upsertTab`（按路由名去重、超限 FIFO 淘汰）、`closeTab`、`activeKeyAfterClose`（优先右邻居）、`evictedKeys`；`MAX_APP_TABS` 上限 8 |
| `staleChunk.ts` | 发版后旧代码块 404 自愈：`isStaleChunkError` 识别动态 import / 预加载 CSS 失败，`installStaleChunkRecovery` 记住目标路由后整页刷新、`resumePendingRoute` 刷新后继续跳转；15s 闸门防循环刷新，被拦下时广播 `STALE_CHUNK_BLOCKED_EVENT` |
| `sse.ts` | 纯增量 SSE 解析器（不依赖 fetch / DOM）：`SseParser` 的 `feed(chunk)` 按任意网络分片还原事件（支持 LF / CRLF / CR 与跨分片行尾、多条 `data:` 合并），`finish()` 处理流末尾残行；`parseSseText` 供测试 / 完整文本使用；供 `api/auth.ts` 消费扫码登录 SSE（智能体对话已改为 WebSocket） |
| `markdown.ts` | 助手消息的安全 Markdown 渲染：`renderMarkdown(source)` 用 `markdown-it`（`html: false`、`breaks`、`linkify`）解析 token 后直接生成 Vue VNode，不使用 `v-html`；文本由 Vue 转义，链接统一新窗口打开并带 `rel="noopener noreferrer"`，图片懒加载且不带 referrer |
| `think.ts` | 智能体助手消息的 `<think>` 思考过程拆分：`splitThinkContent(content, streaming)` 把流式 / 历史内容拆成正文 `visible` 与思考内容 `thinking`，兼容嵌套 `<think>` 与未闭合片段 |
| `navigation.ts` | 后台侧栏主 tab 可见性纯逻辑：`NAV_FEATURES`（11 个主 tab 的 key / 标签 / 代表路由，数组顺序即侧栏顺序；工作台 / 备忘录不设权限门禁、智能体需要 `ai:use`；二级库 Pro 与二级库 Lite 是两个独立一级项；系统管理不参与）、`visibleNavFeatureKeys(can)`、`resolveLandingRouteName(can)`（落地页推导） |
| `mobileCards.ts` | 移动端表格折叠逻辑：`buildMobileCards(columns, rows, rowKey?)` 把列定义与行数据折成「标题 + 字段 + 操作」卡片（选择列 / 展开列 / 无标题列跳过，空值显示 `—`，标题含「操作」的列进底部操作区） |
| `userscriptHandoff.ts` | 油猴脚本的「弹窗登录 → 授权 → 取令牌」协议：`sessionHandoffRequest(query)` 从 `?userscript=1&origin=…&session=<UUID>` 读出授权会话，授权时网页只调 `/auth/userscript-sessions/{id}/confirm` 登记当前用户、由脚本轮询取令牌，不依赖 `window.opener`；`hasHandoffIntent(query)` 校验白名单纯 origin 与合法会话 id，供路由守卫放行——已登录用户打开授权弹窗时不能被送去落地页 |
| `tableRowNavigation.ts` | `createTableRowClickGuard()`：区分行点击与行内按钮/选择交互，避免误跳转 |
| `organization.ts` | 组织架构纯逻辑：`ORGANIZATION_MAX_LEVEL`（3 层）、`buildOrganizationTree`（扁平组织 → 横向树，按 sort_order / id 排序）、`buildOrganizationOptions`（组织树选择项，默认组织带「默认」后缀）、`organizationNameOf` |
| `tableText.ts` | `renderTwoLineText(primary, secondary)`：表格单元格两行文本渲染；`renderMaterialCode(value)`：物料编码列等宽展示 |
| `shareImage.ts` | 分享图片纯前端 Canvas 渲染：`resolveShareImageColumns`（按配置列过滤并始终排除 `images`）、`shareImageCellText`（日期 / 数量单位格式化）、`renderShareImages`（标题、元信息、表格换行、按页拆分、右上角绘制小程序码，返回 PNG Blob 列表） |
| `time.ts` | 时间格式化（东八区）：`formatShanghaiTime`、`toIsoWithTimezone`、`toShanghaiDate`、`formatDate`、`dateToTimestamp`（空值返回 null，避免日期选择器默认成今天） |
| `hazard.ts` | 隐患纯逻辑：`hazardStatuses` / `hazardLevels` / `hazardStatusTypes` / `hazardLevelTypes`（状态与等级选项、标签色）、`initialHazardFilters()` / `hazardQuery(filters)`（筛选默认值与 URL query 互转）、`isHazardOverdue(dueDate, status, today)`（逾期判定）、`buildHazardTypeTree(types)`（扁平「大类 + 小类」→ 两级横向树） |
| `work.ts` | 工作管理纯逻辑：`initialWorkTaskFilters`（默认不限）/ `splitWorkTags` / `joinWorkTags`（标签英文逗号串与数组互转，去空白、去重）、`workTaskQuery` / `workTaskFiltersFromQuery`（筛选与 URL 互转）、`workTaskStatusOptions`（未完成 / 已完成）、`workProgressText`（完成度百分比展示，夹在 0~100） |
| `repair.ts` | 检修作业纯逻辑：`repairStatuses` / `repairStatusOptions` / `repairStatusTypes`（状态选项与标签色）、`repairStatusFilterOptions`、`initialRepairFilters` / `repairQuery` / `repairFiltersFromQuery`（筛选与 URL 互转）、`repairReportDate` / `repairReportTime`（报修日期与时间按东八区拆分）、`canAccessRepair` / `canEditOwnRepair`（本人 / 全局范围与编辑入口判定） |
| `ledger.ts` | 台账标签纯逻辑：`parseTagIds` / `formatTagIds`（`tag_ids` 逗号串与数组互转）、`isOrphanTag`（孤立标签判定）、`tagItemCount` / `tagItemCountHint`（节点上的台账使用数量与 tooltip 文案；字段缺失时返回 `null` 不显示徽标）、`tagPath`（完整层级路径）、`collectSubtreeIds`（节点自身 + 全部子孙，改上级时排除可选父节点）、`buildLedgerTagTree`（扁平标签 → 横向树，返回全新对象）、`tagSelectOptions` / `tagParentOptions`（标签选择器与上级选择器选项，后者支持按节点排除子树）、`tagColumnDisplay`（标签列展示切片）、`ledgerQuery` / `ledgerFiltersFromQuery`（筛选与 URL 同步） |
#### `web/src/constants/`、`types/`、`config/`
| 文件 | 职责 |
| --- | --- |
| `constants/branding.ts` / `constants/purchase.ts` | `LOGO_URL = publicUrl('logo.png')`（512px，登录页大图；按构建 base 拼前缀，子路径部署也正确）、`LOGO_MARK_URL = publicUrl('logo-96.png')`（侧栏 / 抽屉品牌行用的小图）；申购默认值/选项：`defaultPurchasePlanStatus`、`purchasePlanStatusOptions`、`defaultDemandDepartment`、`defaultPurchaseUrgency`、`purchaseUrgencyOptions`、`purchaseCategoryOptions` |
| `constants/shareColumns.ts` | 分享页可展示列定义（键名与后端 Literal 严格一致）：`SHARE_PLAN_COLUMNS`、`SHARE_RECORD_COLUMNS`、`SHARE_LEDGER_COLUMNS`、`shareColumnOptions()`、`SHARE_DEFAULT_HIDDEN_KEYS = ['status']`、`defaultShareColumnKeys()`，供 `ShareView` 渲染、创建分享与「我的分享」编辑勾选共用 |
| `constants/table.ts` | `tableColumnWidths`（unit/quantity/date/datetime/status/person/code/identifier/name/material/model/text/action）、`preventTableColumnCompression`、`getTableScrollX` |
| `types/navigation.ts` | `Permission` 字面量联合（`system:admin` + 各模块 `read/write` + 通配 `read`）、`hasPermission(perms, permission)` |
| `types/export.ts` / `types/reorder.ts` / `config/env.ts` | `ExportOption = DropdownOption & { label: string; key: string }`；`ReorderItem`（调整顺序弹窗行模型）；VITE_* 解析（见 API 客户端一节的 baseURL 说明） |
| `theme.ts` | Naive UI `themeOverrides`：明暗两套调色板按 Apple HIG 语义色组织（主色实底 `#0062ce` / 深色档强调色 `#409cff`、成功 / 警告 / 危险语义色、Dropdown / Popover 菜单材质、圆角与阴影），由 `App.vue` 传给 `n-config-provider` |
| `styles.css` | 全局样式与 CSS 变量：字体栈、`--color-primary`（强调色）/`--color-primary-solid`（承载白字的实底）、`--color-success/-warning/-danger` 与其 `*-fill` 实底、文本/边框/表面色、菜单材质（`--color-menu-*` / `--shadow-menu` / `--blur-menu`）、`--radius-control`、局部加载遮罩底色等 |
#### `web/src/layouts/`
页面文件与职责见「路由表」的职责列。`layouts/AppLayout.vue` 是唯一布局：顶部标签栏（`layouts/AppTabs.vue`，就是导航条本身，页面名显示在标签上，页面内不再渲染大标题；标签按路由名去重、等宽 8 个中文字宽、最多 8 个，切标签走 keep-alive 不重新请求数据，关闭 / 淘汰后下次打开是全新实例，标签列表存 sessionStorage；入库 / 出库这类单据页不进标签，末尾补一枚不可关闭的当前页签）；左侧 `n-layout-sider` 分三段——品牌行、菜单区（`menuOptions` 由 `layouts/mainMenu.ts` 的 `buildMainMenu()` 拼装，按 `auth.can()` 权限位过滤：工作台、备忘录、智能体（Ionicons `SparklesOutline` 星芒图标单入口，按 `ai:use` 显示）、二级库分组、二级库 Lite、华星总库存、申购管理、隐患管理、台账管理、工作管理、检修作业；无读权限的主 tab 整个分组不渲染）、**左下角用户菜单** `layouts/UserMenu.vue`；菜单区独立滚动，用户菜单固定在底部。系统管理不在业务侧栏：`/admin` 复用同一个 `layouts/AppLayout.vue`（`props: { admin: true }`，菜单由 `layouts/adminMenu.ts` 提供：用户管理 / 组织架构 / 三方账号 / 项目管理 / 智能体能力（工具 / 提示词模板 / 智能体三个独立页面）/ 自定义推送 / 高级设置 / 附件管理 / 分享链接 / 关于），仅 `system:admin` 可进入；顶部标签栏、品牌行、用户菜单与业务端完全一致。`UserMenu.vue` 从下往上弹出：「外观」二级菜单（悬浮父项向右展开自动/浅色/深色三档）、「表格」二级菜单、「线路：<当前线路名>」二级菜单（由 `layouts/backendMenu.ts` 的 `buildBackendMenuSubmenu()` 生成、`backendIndexFromMenuKey()` 解析选中项；只有配置了多条后端地址才显示，当前线路前显示对勾，切换后整页刷新），随后是系统切换入口（由 `layouts/consoleSwitchMenu.ts` 生成：业务端有 `system:admin` 时为「管理控制台」，管理端为「返回业务系统」，同一位置只显示一项），分隔线之后是「我的分享」（进入 `/my-shares`，通过 `mine=true` 只列自己的分享）与「用户设置」（打开 `components/AccountSettingsModal.vue`，个人资料只读，可复制自己的 MCP 地址 / 令牌并修改密码）与退出入口（由 `layouts/accountMenu.ts` 生成：普通浏览器为「退出登录」，调 `auth.logout()` + 跳 `login`；经微信 JS-SDK 的 `wx.miniProgram.getEnv` 检测为小程序 web-view 时改为「退出网页版」，调用 `wx.miniProgram.reLaunch('/pages/home/home')` 返回小程序首页且不清除登录态；`index.html` 以 `async` 引入 `jweixin-1.6.0.js`，静态站 CSP 的 `script-src` 因此允许 `https://res.wx.qq.com`）；界面不放独立的明暗切换图标。`useMediaQuery('(max-width: 768px)')` 时侧栏切换为抽屉（桌面 sider 与移动抽屉共用同一份 `menuOptions` 与同一个 `UserMenu`，可见性一处生效）；移动端没有侧栏，导航条左侧额外显示菜单按钮作为抽屉入口（不放用户信息），账号入口在抽屉左下角。




### 联调与 Mock
前端不再内置模拟数据：`npm run dev` 默认打 `/api/v1`，由 Vite 代理（`VITE_API_PROXY`，缺省
`http://localhost:8000`）转发到本地后端。要连 Mock 服务，把 `VITE_API_BASE_URLS` 直接指向
[Apifox Mock 环境](/api)（演示站的构建参数见 `web/.env.demo`），请求不再经过代理。

| 场景 | 配置 | 说明 |
| --- | --- | --- |
| 本地后端 | 不配（缺省）或 `VITE_API_PROXY=http://localhost:8000` | 走 Vite 同源代理 |
| Apifox Mock | `VITE_API_BASE_URLS=https://m1.apifoxmock.com/m1/•••/api/v1` | 直连 Mock，读写都作用于 Mock |
| 线上后端 | `VITE_API_BASE_URLS=https://api.example.com` | 只填域名时自动补 `/api/v1` |

Mock 数据由 `docs/openapi.yaml` 的响应示例（`responses.*.content.application/json.example`，
由 `server/scripts/openapi_examples.py` 生成）决定，后端不参与；没有响应示例的接口会降级到
Apifox 智能 Mock，按字段名自己编数据（见 [/api](/api)）。

### 构建与代理
| 项 | 值（`web/vite.config.ts`） |
| --- | --- |
| 插件 | `@vitejs/plugin-vue`、`unplugin-vue-components` + `NaiveUiResolver()`（Naive UI 组件自动按需引入，产物清单写入 `web/components.d.ts`） |
| alias | `@` → `web/src` |
| 全局常量 | `define: { __BUILD_TIME__: JSON.stringify(new Date().toISOString()) }` |
| 构建产物 | `build.assetsDir: 'yangrucheng-assets'`（静态资源目录名，与 `web/edgeone.json` 的缓存规则对应） |
| dev server | `server.port: 5173` |
| 代理 | `npm run dev` 始终启用 `{ '/api': env.VITE_API_PROXY \|\| 'http://localhost:8000' }`；`VITE_API_BASE_URLS` 填完整地址时不经过代理 |

| 文件 | 说明 |
| --- | --- |
| `web/vitest.config.ts` | 独立于 `vite.config.ts`：`environment: 'jsdom'`、`setupFiles: ['./src/test/setup.ts']`、同样的 `@` alias 与 `__BUILD_TIME__` |
| `web/tsconfig.json` | 空 `files`，只做 project references（`tsconfig.app.json`、`tsconfig.node.json`） |

| 文件 | 关键项 |
| --- | --- |
| `web/tsconfig.app.json` | 继承 `@vue/tsconfig/tsconfig.dom.json`；`paths: { "@/*": ["src/*"] }`；`types: ["vitest/globals"]`；`strict`、`noUnusedLocals`、`noUnusedParameters` 均为 true；`include` 覆盖 `src/**/*.ts\|tsx\|vue` |
| `web/tsconfig.node.json` | 覆盖 `vite.config.ts`、`vitest.config.ts`、`eslint.config.js`；`moduleResolution: Bundler`、`verbatimModuleSyntax`、`noEmit`、`strict` |
环境变量：`web/.env.example` **不存在**，模板在 `docs/env/frontend.env.example`，变量声明见 `web/src/env.d.ts`。

| 变量 | 说明 |
| --- | --- |
| `VITE_API_BASE_URLS` | 后端线路，英文逗号分隔，缺省 `/api/v1`；只填域名时自动补 `/api/v1`；配置多条时启动时探测选延迟最低的一条 |
| `VITE_API_BASE_URL` | 兼容旧的单地址后端变量；未设置 `VITE_API_BASE_URLS` 时生效 |
| `VITE_API_PROXY` | **仅供 `npm run dev` 的 Vite 代理目标**，生产构建不读取 |
| `VITE_BASE_PATH` | 子路径部署前缀（如 `/Electrical-Manager/demo/`），写进 Vite `base`；缺省 `/` 与既有部署一致（演示构建见 `web/.env.demo`） |
这些值在**构建阶段**被写入静态产物，部署后改环境变量无效，需重新构建（详见 [前后端分离部署](/guide#前后端分离部署)）。
### 部署
| 项 | 内容 |
| --- | --- |
| 构建变量与跨域/CDN | 见 [前后端分离部署](/guide#前后端分离部署) |
| `web/Dockerfile` | 两阶段：`node:22-alpine` 执行 `npm ci` + `npm run build`（`ARG VITE_API_BASE_URL` 与 `ARG VITE_API_BASE_URLS` 经 `ENV` 注入，后者优先），再用 `nginx:1.27-alpine` 托管 `/app/dist`；`EXPOSE 80`，健康检查 `wget -q --spider http://127.0.0.1/` |
| `web/nginx.conf` | `location /api/` 反代到 `http://backend:8000`（带 `X-Real-IP`/`X-Forwarded-*`，`proxy_read_timeout 60s`）；`location /` 用 `try_files $uri $uri/ /index.html` 支持 history 路由；静态资源（js/css/图片/字体）7 天 `immutable` 缓存；`client_max_body_size 50m` |
| `web/edgeone.json` | 静态托管的输出目录 `dist`、`/*/tSwWPSAZlo.txt` → `/tSwWPSAZlo.txt` 的校验文件回写，以及 `/yangrucheng-assets/*`、`*.png`、`*.jpg` 的 14 天缓存头 |



</TabsContent>

<TabsContent id="backend">

Go + Gin 单进程服务（PostgreSQL 16+ / pgx），源码在 `server/`，Go 模块名 `github.com/Sakana-1314/Electrical-Manager/server`，入口 `cmd/server`。

| 入口 | 路径 |
| --- | --- |
| 管理端 REST | `/api/v1/*` |
| 业务 REST（网页端与小程序共用） | `/api/v1/{auth,system,users,projects,organizations,memos,files,agent,warehouse,procurement,hazards,ledger,work,repairs,dashboard}/*` |
| MCP（Streamable HTTP） | `/api/v1/mcp/` |

运行：开发 `go run ./cmd/server`（或 `make run`）；容器 `ENTRYPOINT ["/app/server"]`，监听 `APP_HOST:APP_PORT`（默认 `0.0.0.0:8000`）。同一进程内还有若干常驻后台 goroutine（见「日志、配置与后台任务」）。

<Tabs :tabs="[
  { id: 'be-layers', title: '分层与请求链' },
  { id: 'be-auth', title: '认证与权限' },
  { id: 'be-errors', title: '错误与响应头' },
  { id: 'be-data', title: '项目归属与数据库' },
  { id: 'be-ops', title: '日志、配置与后台任务' },
  { id: 'be-mcp', title: '智能体、MCP、契约与部署' }
]">

<TabsContent id="be-layers">

## 分层架构
分层调用方向为 `api → service → schema / model`；service 之间单向依赖（如 `service/inventory` 调用 `service/webhook`），不得循环导入（Go 编译期即拒绝）。api 层只调 service，不直接写 SQL。

| 层 | 目录 | 职责 |
| --- | --- | --- |
| 路由层 | `server/internal/api/<模块>`、`server/internal/api/deps` | 用 `web.Router` 注册路由并列出依赖；经 `c.Params()` 解析与校验路径 / 查询 / 请求头 / 请求体（`ge=1`、`le=200`、`max=128`、`oneof=asc\|desc` 等规则写在参数调用或结构体 `v` 标签上）；把 service 结果组装成 `schema.Page[T]` 等响应；参数类业务错误用 `apperr.New` 返回 |
| 服务层 | `server/internal/service/<模块>` | 业务规则与状态流转校验、原子乐观锁（`WHERE id = ? AND version = ?` 条件更新，0 行返回 409 `VERSION_CONFLICT`，`common.RequireVersionWrite` 统一回查当前版本）、SQL（`?` 占位符；申购表显式带 `project_id` 过滤，全局表不带）、行锁（`FOR UPDATE` / `FOR UPDATE SKIP LOCKED`）、read 模型组装、后台任务编排 |
| 契约层 | `server/internal/schema`、`server/internal/domain` | 请求 / 响应结构体（与 `docs/openapi.yaml` 字段与格式逐一对应，`v` 标签声明校验规则）、`Page[T]`；领域枚举（`OperationType`、`SourceType`、`PurchasePlanStatus` 等）及名称 ↔ 值转换（`domain.<Enum>.ToDB` / `FromDB`） |
| 模型层 | `server/internal/model` | 表结构体与列清单常量（`models_gen.go`，与 `docs/references/database/init.sql` 一致），项目域表清单 `ProjectScopedTables` |
| 基础层 | `server/internal/{web,db,auth,middleware,config,logx,lifecycle,openapi,apperr,jtype,security,events}`、`server/internal/app` | 请求处理框架、事务会话与项目上下文、鉴权依赖、中间件、配置、日志、启动清理与后台任务登记、内嵌契约、错误体、JSON 类型（`jtype.UTCTime` / `jtype.Date` / `jtype.Decimal`）、密码哈希 / JWT / Fernet / UUIDv7；`app.New()` 组装 Gin 引擎 |

## 业务模块与数据所有权

后端按业务能力划成 9 个模块 + 适配层；**每张表只有一个归属模块**，跨模块只允许三种方式：同事务门面调用、事务内 `domain_event` outbox、提交后 `AfterCommit` 副作用。`internal/archtest` 守住「API 层零 SQL」与「service 只访问本模块拥有的表」，新越界会让 `go test ./...` 直接失败。

| 模块 | service 子包 | 拥有的表 |
| --- | --- | --- |
| **platform**（身份 / 项目 / 配置 / 集成） | project、organization、dictionary、thirdparty、appsettings、memo、qrlogin、userscriptauth、common、webhook、share；`internal/events` 事件总线 | `project`、`organization`、`app_user`、`third_party_account`、`system_setting`、`domain_event`、`webhook_delivery`、`memo`、`share_link` |
| **files**（附件） | file、attachment | `file_object`（业务图片关联表归各业务模块） |
| **agent**（能力 / 智能体） | agent（`server/internal/service/agent`：工具能力注册表、提示词模板、代码侧智能体目录、LLM 运行时、微信 Bot 绑定与消息中继；`agent/wechatbot` 只做 iLink 协议传输） | `agent_conversation`、`agent_message`、`agent_bot_binding`、`agent_bot_chat` |
| **warehouse**（二级库 / Lite / 华星） | material、inventory、replenishment、lite、huaxing | `stock_material`、`stock_balance`、`stock_operation(_line)`、`stock_material_image`、`stock_replenishment_policy`、`lite_inventory`、`huaxing_inventory` |
| **procurement**（申购） | purchaserequest、plantemplate、recordsync、codelib、price | `purchase_material(_image)`、`purchase_plan_template(_image)`、`purchase_request(_line)(_image)`、`material_code_library`、`material_price` |
| **hazard** | hazard | `hazard`、`hazard_unit`、`hazard_type`、`hazard_before_image`、`hazard_after_image` |
| **ledger** | ledger | `ledger`、`ledger_tag`、`ledger_image` |
| **work** | work | `work_task`、`work_task_image` |
| **repair** | repair | `repair_order`、`repair_report_image`、`repair_completion_image` |
| **adapters**（读模型 / 协议适配 / 表格任务） | miniprogram（微信登录 / 注册适配）、dashboard、importjob、exportjob、excelexport、importfile | `excel_import_job`、`excel_export_job` |

规则：

1. **写入口唯一**：每张表的 INSERT / UPDATE / DELETE 只允许出现在归属模块；其它模块通过该模块的 service / 门面函数读写，不直接拼 SQL。
2. **共享表**：`file_object`（附件池）、`project` / `app_user`（身份只读）可以跨模块读，但写入仍回到归属模块。
3. **API 层零 SQL**：路由包只做参数校验、调用 service、组装响应；`api/purchase`、`api/system`、`api/mcp` 里原有的 3 处 SQL 已下沉，`api/agent` 与 `api/mcp` 只做传输 / 流式适配，工具能力执行与业务读写都在 `service/agent` 与各业务 service 中。
4. **适配层可以跨模块读**：`dashboard`（工作台聚合）允许直接读多模块表，但必须在本节登记，不能写；`miniprogram` 仅保留微信登录 / 注册适配，只通过共享表与各模块 service 读写。
5. **集成方式**：同步读 / 命令走 service 门面（同一 `*db.Session`，共享事务）；异步副作用 / 通知走 `events.Publish` 写 `domain_event` outbox；提交后缓存失效走 `db.AfterCommit`。

### 领域事件与模块通信

| 项 | 实现 |
| --- | --- |
| 发布 | `events.Publish(s, eventType, data)` 在业务事务内写 `domain_event`；事务回滚时事件不落库 |
| 事件目录 | `server/internal/domain/events.go` 的 `EventCatalog`：事件值、中文名、所属模块、说明；管理端自定义推送按目录勾选 |
| 投递 | `domain-event-dispatcher` 用 `FOR UPDATE SKIP LOCKED` 认领 `PENDING` 事件（以及超过 5 分钟租约的 `PROCESSING` 事件），交给订阅者（环境变量 Webhook、管理端自定义推送），成功后标 `DONE`，失败按 1/5/15/60/180 分钟退避（最多 5 次重试、共 6 次尝试）；终态事件保留 30 天后由清理任务删除 |
| 幂等 | `domain_event.event_id` 唯一；`webhook_delivery` 以 `(event_id, platform)` 唯一，重复投递不会重复发送 |
| 项目 | `domain_event` 是全局 outbox，不带 `project_id`；事件载荷按业务需要携带项目信息 |
| 选型 | 同事务强一致 → service 门面；异步副作用 / 通知 → 事件；对外客户端 → HTTP API；禁止模块间在进程内互发 HTTP |

已接入事件：库存入库 / 出库、小程序用户绑定、用户创建 / 合并、申购计划创建 / 更新、申购记录创建、隐患登记 / 更新、台账建档 / 更新、工作任务创建 / 更新。

历史债务（`internal/archtest/allowedForeign` 逐条登记，清理一条删一条）：

- `service/material` 仍是「二级库物资 + 申购计划」双聚合，直接读写 `purchase_material` / `purchase_request_line`；
- `plantemplate` 读 `stock_material`、`replenishment` 读 `purchase_material`、`share` 读 `purchase_material`，等待仓储 / 采购门面；
- `dashboard` 的跨模块只读 SQL（适配层，已登记）；
- `file` 的引用计数通过 `ReferenceTables` 硬编码业务图片表（后续改为模块注册）。

## 后端目录结构
`server/` 下 `cmd/` 与 `internal/` 共 167 个非测试 Go 文件：

```text
server/
├── cmd/server/main.go  # 入口：读配置 → 连 Redis（失败退出）→ 建上传目录 → 初始化日志 → 打开连接池 → 启动清理 → 后台任务 → HTTP 服务；`server healthcheck` 子命令
├── internal/app/       # app.New()：中间件、NoRoute/NoMethod、/health（DB + Redis）、/api/v1/openapi.json、/api/docs、业务路由；路由一致性测试
├── internal/api/       # 20 个路由包：agent、codelib、deps、eventhooks、exportjob、files、hazard、huaxing、ledger、mcp、
│                       #   miniprogram、organization、purchase、repair、secondary、settings、share、stock、system、work
├── internal/service/   # 37 个业务包：agent、appsettings、attachment、codelib、common、dashboard、dictionary、excelexport、
│                       #   exportjob、file、hazard、huaxing、importfile、importjob、inventory、ledger、lite、material、memo、
│                       #   miniprogram、organization、plantemplate、price、project、purchaserequest、pushchannel、
│                       #   qrlogin、recordsync、repair、replenishment、share、thirdparty、userscriptauth、webhook、work
├── internal/events/    # 领域事件 outbox：Publish、dispatcher、事件目录与失败退避
├── internal/web/       # Router（依赖链）、Ctx、Params（参数校验 → 422）、先提交再写响应、统一错误体、HStream 流式响应
├── internal/db/        # 连接池、请求级事务会话、项目 / 系统上下文、`?` → `$n` 方言转换、语句耗时统计、SQLSTATE 错误分类
├── internal/auth/      # 管理端 / 小程序鉴权、权限位依赖、RequireProject / SystemScope、默认项目解析；登录失败限流（Redis）
├── internal/redisx/    # Redis 连接、键前缀、分布式锁、固定窗口计数、按前缀清理（仅测试钩子）
├── internal/cache/     # 读缓存：按「作用域 + 版本号」缓存 JSON，写后递增版本失效；Redis 故障 fail-open
├── internal/idempotency/ # 写接口幂等：Idempotency-Key → 已提交响应，Redis 去重
├── internal/archtest/  # 模块边界守护测试：API 零 SQL、service 只访问本模块拥有的表
├── internal/middleware/ # RealIP、RequestContext（request_id / 耗时头 / 访问日志）、Recovery、CORS
├── internal/config/    # Settings（APP_ 前缀环境变量 + server/.env）
├── internal/logx/      # 控制台 + 按天轮转、按月归档的文件日志（log/slog）
├── internal/lifecycle/ # 启动任务 / 常驻任务 / 退出收尾的登记与调度
├── internal/openapi/   # 内嵌契约副本 openapi.yaml（make sync-openapi 同步）及 JSON、Swagger UI
├── internal/schema/    # 请求 / 响应结构体
├── internal/model/     # 表结构体（models_gen.go）、列清单、ProjectScopedTables
├── internal/domain/    # 领域枚举
├── internal/apperr/    # 业务错误与默认状态码表
├── internal/jtype/     # UTCTime / Date / Decimal / JSON 等序列化类型
├── internal/security/  # argon2id、JWT、Fernet、SHA-256、UUIDv4 / UUIDv7
├── templates/          # Excel 导出模板（3 个 JSON 布局）
├── tools/run_contract_tests.sh  # 黑盒契约测试入口
└── tests/              # 黑盒契约测试（pytest，HTTP 调用运行中的服务）
```

`internal/api/<模块>` 与接口前缀的对应：

| 路由包 | 接口前缀 | 依赖（按需列出） |
| --- | --- | --- |
| `api/system` | `/auth`、`/auth/wechat/*`、`/auth/registration`、`/auth/handoff-codes*`、`/users`、`/system/*`、`/memos`、`/projects` | `auth.CurrentUser`、`auth.RegistrationCredential`、`auth.CurrentUserOrRegistration`、`auth.SystemAdmin`；`/auth/login`、`/auth/refresh`、`/auth/wechat/login`、`/auth/handoff-codes/{code}/exchange`、`/auth/qr-sessions*`（创建/取码/SSE 等待）、`/auth/userscript-sessions`（创建与轮询）公开，`/auth/registration` 需注册凭证，`/auth/qr-sessions/{id}/confirm` 与 `/auth/userscript-sessions/{id}/confirm` 需登录 |
| `api/organization` | `/organizations*` | 读：`auth.CurrentUserOrRegistration`（用户编辑与报修表单要选组织；注册页可持注册凭证读取）；写：`auth.SystemAdmin` |
| `api/settings` | `/system/settings/advanced` | 高级设置读写均需系统管理位（公开运行模式端点已移除） |
| `api/stock` | `/warehouse/materials*`、`/warehouse/inventory/*`、`/dashboard/summary` | `auth.WarehouseReader`、`auth.WarehouseWriter`、`deps.RequireFullSecondaryWarehouse`；仓库与仪表盘是全局数据，不要求项目参数 |
| `api/codelib` | `/procurement/material-codes*` | `auth.PurchaseReader`、`auth.PurchaseWriter`（全局数据） |
| `api/huaxing` | `/warehouse/huaxing-inventory*` | `auth.HuaxingReader`、`auth.HuaxingWriter`（全局库存）；`GET /periodic-feed` 免鉴权（微信数据周期性更新下载地址，返回 ≤256KB 紧凑 JSON 由小程序解码） |
| `api/secondary` | `/warehouse/lite-inventory*` | `auth.LiteReader`、`auth.LiteWriter`（全局库存） |
| `api/purchase` | `/procurement/plans*`、`/procurement/plan-templates*`、`/procurement/record-sync/*`、`/procurement/records*` | `auth.OptionalProject`（需要归属项目的动作再挂 `auth.RequireProject` 或 service 校验）、`auth.PurchaseReader`、`auth.PurchaseWriter` |
| `api/share` | `/procurement/shares` | 管理端点 `auth.CurrentUser`；`GET /procurement/shares/{token}` 匿名（全局表） |
| `api/exportjob` | `/procurement/export-jobs` | `GET /{job_id}` 挂 `auth.CurrentUser`；`GET /files/{file_uuid}` 匿名（全局任务表） |
| `api/files` | `/files/images` | 分组挂 `auth.SystemScope`；上传 / 查重用各写权限位（`auth.FileWriter`），附件治理用 `auth.SystemAdmin`；读图公开 |
| `api/hazard` | `/hazards*`、`/hazards/types*`、`/hazards/units*` | `auth.HazardReader`、`auth.HazardWriter`（全局数据） |
| `api/ledger` | `/ledger/tree`、`/ledger/items`、`/ledger/tags`、`/ledger/tag-options` | `auth.LedgerReader`、`auth.LedgerWriter`（全局数据） |
| `api/work` | `/work/tasks`、`/work/tags` | `auth.WorkReader`、`auth.WorkWriter`（全局数据） |
| `api/repair` | `/repairs*` | `auth.RepairReader`、`auth.RepairWriter`、`auth.RepairReaderAll`、`auth.RepairWriterAll`（全局数据；自己 / 全局范围在 service 统一判定） |
| `api/agent` | `/agent/profile`、`/agent/agents*`、`/agent/tools*`、`/agent/prompt-templates*`、`/agent/conversations*`、`/agent/wechat-bot*`、`/agent/ws` | 能力目录与配置读取挂 `auth.AICapabilityReader`（`ai:use` 或 `system:admin`），智能体 / 模板 / 工具启停写操作需 `auth.SystemAdmin`；`/agent/profile`、会话（含 PATCH 归档）与 `GET /agent/ws` 仍要求 `ai:use`（WS 鉴权在连接首帧 `auth` 完成，缺失返回 `PERMISSION_DENIED`）；`project_id` 仅作工具上下文，缺省/无效/停用回退默认项目（不走 HTTP 依赖链） |
| `api/mcp` | `/mcp/` | 自带接口令牌认证（见 MCP 小节） |

路由注册顺序集中在 `internal/api/api.go` 的 `Register`。`/__test__/*` 钩子只在 `APP_TEST_HOOKS=1` 时注册，供契约测试驱动后台任务与上游桩服务，生产环境不存在。

多端统一：网页端与小程序共用同一套模块端点与 schema，不设 `/mini-program/*` 业务命名空间，也不因某一端用不到某个字段或权限而另开接口；只有登录渠道差异保留在 `/auth/wechat/*`、`/auth/registration` 与 `/auth/qr-sessions/{id}/confirm`。小程序与网页端的本地化 / 展示裁剪在客户端完成。

## 请求处理链

中间件在 `internal/app` 里按 **由外到内** 注册：真实 IP → 请求上下文（request_id / 耗时头 / 访问日志）→ panic 兜底 → CORS；之后进入 `web.H` 包装的处理函数（流式接口使用 `web.Router.Stream` → `web.HStream`）。项目查询参数只在申购域路由的 `auth.RequireProject` 依赖里解析。

```mermaid
sequenceDiagram
    participant C as 客户端
    participant RIP as RealIP
    participant RC as RequestContext
    participant CORS as CORS
    participant H as web.H
    participant DB as PostgreSQL
    C->>RIP: HTTP 请求
    RIP->>RC: 取可信代理头里的真实 IP
    RC->>CORS: 生成 / 沿用 request_id，挂上 DB 计时器
    CORS->>H: 预检直接 200 返回；正常请求补 CORS 头
    H->>H: 新建请求会话
    H->>H: 依赖按声明顺序执行（分组依赖在前、路由依赖在后）
    H->>H: 参数统一校验，全部错误合并为一次 422
    H->>DB: 处理函数执行 SQL（首条语句时惰性开启事务）
    alt 处理函数返回错误
        H->>DB: 回滚
        H-->>C: 统一错误体
    else 成功
        H->>DB: 提交事务
        H-->>C: 写出响应（此刻写库已可见）
    end
    RC->>RC: 写耗时响应头与访问日志
```

| 环节 | 实现 |
| --- | --- |
| 中间件 | `middleware.RealIP()` → `middleware.RequestContext()` → `middleware.Recovery()` → `middleware.CORS()`（`internal/app/app.go`）；`RequestContext` 在 RealIP 内层以便日志读到改写后的 IP；CORS 在最内层，`NoRoute` 的 400 与各类错误体同样带 CORS 头 |
| 依赖顺序 | `web.Router.Group(prefix, deps...)` 的分组依赖先于路由依赖；习惯顺序为项目（`auth.RequireProject`）→ 鉴权（`auth.CurrentUser`）→ 权限位（`auth.WarehouseReader` / `auth.WarehouseWriter` 等，内部会先确保已鉴权）→ 其它（`deps.RequireFullSecondaryWarehouse`）；任一依赖返回错误立即中止，参数尚未校验 |
| 参数校验与 422 | 依赖全部通过后，处理函数用 `c.Params()` 读取路径（`PathInt`）、查询（`QueryStr` / `QueryInt` / `Page` …）、请求头（`IfMatch`）、JSON 请求体（`Body`），每处的错误都追加进同一个列表，最后 `p.Err()` 一次性返回 `*web.ValidationError` → 422 `VALIDATION_ERROR`，`details.errors` 为 `type` / `loc` / `msg` / `input` 结构（与 Pydantic 兼容） |
| 先提交再写响应 | 处理函数通过 `c.OK` / `c.Created` / `c.NoContent` / `c.File` 等只是**登记**响应；`web.H` 在函数返回后先 `c.DB.Commit()` 再写出响应，所以客户端拿到 2xx 时写库已可见；提交失败按数据库错误返回错误体。出错则 `Rollback()`。处理函数不手动提交，提交后才做的事登记 `c.DB.AfterCommit`（回滚后的补偿用 `AfterRollback`） |
| 流式响应（`web.HStream`） | 用于扫码登录 SSE（`GET /api/v1/auth/qr-sessions/{session_id}/events`）：依赖链先执行，失败则回滚、关闭会话并返回普通 JSON 错误；依赖成功后立即提交并关闭请求会话（`c.DB` 置空），再调用流式处理函数直接写 `ResponseWriter`。智能体对话改为 WebSocket（`api/agent/ws.go`），同样不占用长事务：校验 / 写入用户消息、每次工具执行、保存助手消息各自使用独立短事务；连接建立后的错误以协议帧返回。`HStream` 与 WS 都不进入通用响应重放流程；WS 的 `turn.start.turn_id` 作为该轮幂等键（见「写接口幂等」） |
| panic | 处理函数里的 panic 由 `web.H` 转成 500 `INTERNAL_SERVER_ERROR`；中间件层的 panic 由 `middleware.Recovery()` 兜底 |
| 路由细节 | Gin 关闭 `RedirectFixedPath`、开启 `RedirectTrailingSlash` 与 `HandleMethodNotAllowed`；路由定义沿用契约里的 `{item_id}` 写法，由 `web.Router` 转成 Gin 的 `:item_id`；multipart 内存上限 32 MB（超出部分落临时文件） |

</TabsContent>

<TabsContent id="be-auth">

### 认证与权限
#### 权限位与依赖（`server/internal/auth`、`server/internal/domain`）
| 名称 | 定义 | 说明 |
| --- | --- | --- |
| 权限位 | `app_user.permissions`（BIGINT 位图） | 每一位对应一个权限点；管理端与小程序端共用同一套权限，功能可见性与接口放行都按位判断，不再有角色表 |
| 权限目录 | `domain.PermissionCatalog` | `system:admin`、`warehouse:read|write`、`purchase:read|write`、`huaxing:read|write`、`ledger:read|write`、`hazard:read|write`、`work:read|write`、`repair:read|create|write|read_all|write_all`、`ai:use`，每项带键、位值与标签 |
| 位运算 | `domain.Permission.Has / Normalize / Keys`、`domain.PermissionBits` | `Has` 按位与判断；`Normalize` 丢掉未知位并让写权限自动带上同模块读权限；`Keys` 按目录顺序展开成接口里的权限键数组，`PermissionBits` 反向校验未知键 |
| `auth.RequirePermission(perm)` | 依赖工厂（参数是 `domain.Permission` 位） | 先确保 `CurrentUser`，登录用户位图不含该位返回 `PERMISSION_DENIED`（403） |
| `auth.CurrentUser` | 依赖 | 管理端用户（Bearer JWT、`X-API-Token` 或 Bearer 接口令牌）；同一请求只解析一次，并把用户名写进访问日志 |
| `auth.WarehouseReader` | `RequirePermission(PermWarehouseRead)` | 二级库 Pro 库存 / 操作记录读取 |
| `auth.LiteReader` | `RequirePermission(PermLiteRead)` | 二级库 Lite（`/warehouse/lite-inventory*`）读取 |
| `auth.LiteWriter` | `RequirePermission(PermLiteWrite)` | 二级库 Lite Excel 导入 |
| `auth.WarehouseWriter` | `RequirePermission(PermWarehouseWrite)` | 库存写操作 |
| `auth.PurchaseReader` | `RequirePermission(PermPurchaseRead)` | 申购计划 / 记录 / 物料编码库读取与导出 |
| `auth.PurchaseWriter` | `RequirePermission(PermPurchaseWrite)` | 申购写操作 |
| `auth.HuaxingReader` | `RequirePermission(PermHuaxingRead)` | 华星总库存读取 |
| `auth.HuaxingWriter` | `RequirePermission(PermHuaxingWrite)` | 华星总库存 Excel 导入 |
| `auth.HazardReader` | `RequirePermission(PermHazardRead)` | 隐患台账与两张字典表读取 |
| `auth.HazardWriter` | `RequirePermission(PermHazardWrite)` | 隐患管理写操作（台账与两张字典表） |
| `auth.LedgerReader` | `RequirePermission(PermLedgerRead)` | 台账记录与标签读取 |
| `auth.LedgerWriter` | `RequirePermission(PermLedgerWrite)` | 台账管理写操作（台账记录与标签） |
| `auth.WorkReader` | `RequirePermission(PermWorkRead)` | 工作管理任务读取 |
| `auth.WorkWriter` | `RequirePermission(PermWorkWrite)` | 工作管理写操作（任务与任务图片） |
| `auth.SystemAdmin` | `RequirePermission(PermSystemAdmin)` | 系统配置、用户、文件治理；没有独立「超级管理员角色」 |
| 图片上传 | `auth.FileWriter`（任一业务写权限位） | 图片上传与上传前查重 |
| `auth.RegistrationCredential` | 依赖 | 校验微信注册凭证（`token_type=registration`），`auth.Registration(c)` 返回 `(app_id, openid)`，供 `/auth/registration` 完成注册用 |
| `auth.CurrentUserOrRegistration` | 依赖 | 已登录用户或有效注册凭证（仅 `/organizations` 列表在读注册页组织选项时使用，不能访问业务接口） |
| `auth.OptionalProject` | 依赖 | 读取可选的 `?project_id=`：数字时校验并设为项目上下文，缺省 / 空 / `all` 时进入系统上下文（跨全部项目） |
| `auth.RequireProject` | 依赖 | 校验必须提供的 `?project_id=` 并设为本请求会话的项目上下文（项目只由查询参数传递，见「项目隔离与数据库」） |
| `auth.SystemScope` | 依赖 | 把整个请求切到系统（跨项目）上下文，用于全局附件池接口 |
| `c.DB` | `*db.Session` | 请求级会话，由 `web.H` 创建 |
| `p.IfMatch()` | 参数读取 | 从 `If-Match` 头读乐观锁版本 |

#### 接口令牌（`X-API-Token`）与双列存储
| 项 | 规则 |
| --- | --- |
| 取用顺序 | `auth.AuthenticateManagementUser` 依次尝试 `X-API-Token` → Bearer 值（长度 ≤ 36 时先按接口令牌试）→ 按 JWT 解析 |
| 查找 | 令牌为 36 位；`auth.FindUserByAPIToken` 先用长度 ≠ 36 快速排除，再按 SHA-256 命中 `app_user.api_token_hash` |
| 双列存储 | 生成令牌时同时写入 `api_token_hash`（SHA-256 认证查找）与 `api_token_enc`（Fernet 密文，管理界面解密回显） |
| MCP 入口 | MCP 认证同样走 `auth.FindUserByAPIToken`，取令牌顺序 `?token=` → `X-API-Token` → `Authorization: Bearer` |

#### JWT `token_type` 取值（`server/internal/security` 生成，`server/internal/auth` / `api/system` 校验）
签名算法取 `APP_JWT_ALGORITHM`（默认 `HS256`），校验时只接受该算法。

| `token_type` | 生成函数 | 有效期 | 校验点 |
| --- | --- | --- | --- |
| `access` | `security.CreateAccessToken`（所有登录方式共用：密码 / 扫码 / 油猴 / 微信登录与注册 / 交接码兑换） | `APP_ACCESS_TOKEN_MINUTES`（默认 30 分钟），带 `jti` | `auth.AuthenticateManagementUser`（缺失或不等于 `access` 一律 `INVALID_TOKEN`） |
| `refresh` | `security.CreateRefreshToken` | `APP_REFRESH_TOKEN_DAYS`（默认 7 天），带 `version` 与 `jti` 声明 | `POST /auth/refresh`（版本不匹配即 `INVALID_REFRESH_TOKEN`） |
| `registration` | `security.CreateRegistrationToken` | 固定 10 分钟，带 `app_id` 声明 | `auth.RegistrationCredential`（`/auth/registration`）与 `auth.CurrentUserOrRegistration`（仅组织列表） |
访问令牌、续期令牌与注册令牌互不通用；注册令牌只能用于绑定/注册与注册页读取组织（`token_type` 不匹配即 `INVALID_TOKEN`）。所有登录接口统一返回 `access + refresh + user`（`token_type: "Bearer"`），权限只看用户权限位。密码哈希为 argon2id（PHC 字符串，`t=3, m=65536, p=4`），同时能校验 argon2i 格式。

#### 小程序扫码登录（Redis 会话 + SSE）

网页登录页的「小程序扫码 / 小程序授权」页签调用匿名接口创建会话，服务把会话放在 Redis（`service/qrlogin`），**不写数据库、不写审计**；多副本共享，进程重启后已发起的会话仍可继续。电脑端默认展示小程序码，手机端改为按钮点击 URL Scheme 直接拉起小程序授权页：

```mermaid
sequenceDiagram
    participant W as 网页登录页
    participant API as 服务端（多个副本）
    participant R as Redis
    participant M as 微信小程序
    W->>API: POST /auth/qr-sessions
    API->>R: HSET qr:sess:<id> status=pending，TTL 5 分钟
    API-->>W: session_id（UUID）+ expires_at（5 分钟）
    alt 电脑端：微信扫码
        W->>API: GET /auth/qr-sessions/{id}/code
        API->>R: GET qr:code:<id>（命中直接返回）
        API->>微信: getwxacodeunlimit（scene=紧凑 UUID，page=pages/web-login/web-login）
        API->>R: SET qr:code:<id>（TTL 5 分钟）
        API-->>W: 小程序码 PNG
        W->>M: 用户用微信扫码
    else 手机端：URL Scheme
        W->>API: GET /auth/qr-sessions/{id}/scheme
        API->>R: GET qr:sess:<id>:scheme（命中直接返回）
        API->>微信: generatescheme（jump_wxa=/pages/web-login/web-login?scene=紧凑 UUID）
        API->>R: SET qr:sess:<id>:scheme（TTL 5 分钟）
        API-->>W: weixin://dl/business/?t=… 链接
        W->>M: 点击按钮打开小程序授权页
    end
    W->>API: GET /auth/qr-sessions/{id}/events（SSE）
    API->>R: SUBSCRIBE qr:sess:<id>:events，并 Take 检查当前状态
    API-->>W: 200 text/event-stream（`: connected`，等待期间每 15 秒 `: heartbeat`）
    M->>API: POST /auth/qr-sessions/{id}/confirm（统一访问令牌，路径带 session_id）
    API->>R: Lua 校验状态并写 user_id，PUBLISH qr:sess:<id>:events
    API-->>M: 会话标记 confirmed（记录 user_id）
    R-->>API: 订阅通知触发，Lua 读取并在 confirmed 时 DEL（一次性）
    API-->>W: event: confirmed + 一次性 access/refresh + user，关闭连接
```

- 会话状态只有 `pending` / `confirmed` / `expired`；SSE 取走登录结果后立即删除（一次性）；5 分钟未确认由 Redis TTL 自动过期，等待中的 SSE 收到 `expired` 事件后关闭。
- SSE 等待期间每 15 秒发送 `: heartbeat` 注释（连接建立即发 `: connected`），响应头带 `Cache-Control: no-cache, no-transform` 与 `X-Accel-Buffering: no`，防止 CDN / 反向代理因空闲超时或缓冲中断；客户端断线后自动重连，会话状态仍在 Redis。
- Redis 不可用时创建 / 取码 / 取 URL Scheme / 确认返回 503 `CACHE_UNAVAILABLE`（SSE 流开始前返回 JSON 503，流开始后直接关闭连接由客户端重连），不降级为进程内存。
- 确认接口要求小程序登录态；同一会话被不同账号重复确认返回 `QR_SESSION_CONFLICT`，过期/已消费返回 `QR_SESSION_EXPIRED`。
- 小程序码与 URL Scheme 的 `scene` 都是去掉连字符的 32 位 UUID；电脑端展示微信小程序码，微信扫码直接打开 `pages/web-login/web-login` 确认页；手机端点击按钮用 `weixin://dl/business/?t=…` 打开同一个确认页（会话本身 5 分钟过期，Scheme 1 天失效，按会话缓存）；已在小程序内时用首页「扫一扫」扫同一张码会进入同一个确认页。
- 确认页统一用一套图标 + title + description 展示加载 / 确认 / 已确认 / 失效状态，已确认或失效后提供「返回首页」按钮回到小程序首页。
- 登录成功后服务端签发统一的 `access` / `refresh` 令牌对（与密码登录、微信登录、交接码兑换完全相同），网页共享同一套权限位与项目选择逻辑。

#### 乐观锁版本（`If-Match`）
所有带乐观锁的写操作（PATCH/PUT/DELETE/restore）版本号放 `If-Match` 头而非 query 参数，**避免版本号进入访问日志**（`web.Params.IfMatch`，允许带引号）；缺失或非整数时返回 `nil`，由 service 决定是否强制。服务层把版本校验落进写语句：`UPDATE ... WHERE id = ? [AND project_id = ?] AND version = ?` 或 `DELETE ... WHERE ... AND version = ?`，0 行时回查当前版本返回 409 `VERSION_CONFLICT`（`details` 带 `expected`/`actual`）；Redis 锁只用于跨步骤互斥（申购转记录、导入登记、智能体会话租约），不替代版本号。

#### 权限位、能力与前端门禁

权限是 `app_user.permissions` 的 BIGINT 位图，没有角色表与用户-角色关联表；管理端「用户管理」直接勾选权限（勾写权限自动带同模块读权限），接口读取时把位图按目录顺序展开成 `permissions` 键数组。

| 权限键 | 位 | 能力 |
| --- | --- | --- |
| `system:admin` | 1 | 用户 / 项目管理、高级设置、附件池、分享链接治理 |
| `warehouse:read` | 2 | 二级库 Pro 库存、操作记录、小程序库存查看 |
| `warehouse:write` | 4 | 物资档案、入库 / 出库 / 冲销、小程序出库 |
| `lite:read` | 8192 | 二级库 Lite 查看（`/warehouse/lite-inventory`，网页端与小程序共用） |
| `lite:write` | 16384 | 二级库 Lite Excel 全量导入 |
| `purchase:read` | 8 | 申购计划 / 记录 / 物料编码库查看 |
| `purchase:write` | 16 | 申购计划与记录编辑、转入 / 恢复、采购跟踪回写、编码库导入 |
| `huaxing:read` | 32 | 华星总库存查看 |
| `huaxing:write` | 32768 | 华星总库存 Excel 全量导入 |
| `ledger:read` | 128 | 台账与标签查看 |
| `ledger:write` | 256 | 台账记录与标签维护 |
| `hazard:read` | 512 | 隐患台账查看 |
| `hazard:write` | 1024 | 隐患登记 / 整改、隐患类型与责任单位维护 |
| `work:read` | 2048 | 工作管理查看 |
| `work:write` | 4096 | 工作任务维护与任务图片上传 |
| `repair:read` / `repair:create` / `repair:write` / `repair:read_all` / `repair:write_all` | 65536 / 1048576 / 131072 / 262144 / 524288 | 检修作业：只看自己 / 报修登记 / 编辑自己 / 查看全部 / 维护全部 |
| `ai:use` | 2097152 | AI 能力：业务端智能体对话与小程序 AI 入口 / 页面；能力管理已迁入管理端（系统管理员通过 `system:admin` 读取配置） |
| 全开 | 4194239 | 旧「超级管理员」等价能力：系统管理位 + 全部功能读写位（位 6 已退役保留空位） |

管理端与小程序端共用同一套判断：网页侧栏主 tab 按读权限位显示（工作台 / 备忘录不设门禁，智能体分组按 `ai:use`），小程序首页入口按读权限位显示（AI 入口按 `ai:use`），写操作按写权限位；分享链接与导出任务的属主校验允许 `system:admin` 查看全部。新建用户 / 小程序新注册用户的默认权限取自高级设置的 `runtime_settings.default_permissions`，代码兜底为二级库 Lite 只读 + 申购只读 + 华星总库存只读（8232）。

#### 越权结果

| 越权场景 | 结果 | 实现 |
| --- | --- | --- |
| 写接口权限不足 | `403 PERMISSION_DENIED` | `auth.RequirePermission` |
| 查询已归档申购计划 | `403 ARCHIVED_PURCHASE_PLAN_FORBIDDEN` | `api/purchase` |

前端按 `auth.can(permission)` 隐藏入口（`layouts/AppLayout.vue`、`router/index.ts` 的 `meta.permission`），**权限的最终判定在后端**。

</TabsContent>

<TabsContent id="be-errors">

### 错误处理与响应头
#### 错误码 → 默认 HTTP 状态码（`server/internal/apperr`）
`apperr.New(code, message)` 按下表推断状态码，表中没有的 code 兜底为 `400`；`WithStatus(n)` 显式指定时以显式值为准，`WithDetails(...)` 附带结构化详情。

| code | 默认 HTTP | code | 默认 HTTP |
| --- | --- | --- | --- |
| `NOT_FOUND` | 400 | `PERMISSION_DENIED` | 403 |
| `VERSION_CONFLICT` | 409 | `FORBIDDEN` | 403 |
| `INVALID_STATUS_TRANSITION` | 409 | `INVALID_TOKEN` | 401 |
| `DATA_CONFLICT` | 409 | `UNAUTHORIZED` | 401 |
| `VALIDATION_ERROR` | 422 | `INVALID_CREDENTIALS` | 401 |
| `DUPLICATE_HAZARD_UNIT` | 409 | `DUPLICATE_HAZARD_TYPE` | 409 |
| `HAZARD_UNIT_IN_USE` | 409 | `HAZARD_TYPE_IN_USE` | 409 |
| `HAZARD_UNIT_PERSON_REQUIRED` | 400 | `DUPLICATE_LEDGER_TAG` | 409 |
| `LEDGER_TAG_HAS_CHILDREN` | 409 | `LEDGER_TAG_IN_USE` | 409 |
| `LEDGER_TAG_MAX_LEVEL` | 400 | `INVALID_TAG_ID` | 400 |
| `WORK_DATE_RANGE` | 400 | `PROJECT_REQUIRED` | 400 |
| `PROJECT_NOT_FOUND` | 400 | `PROJECT_DISABLED` | 400 |
| `PROJECT_MISMATCH` | 409 | `PROJECT_IS_DEFAULT` | 409 |
| `PROJECT_IN_USE` | 409 | `DUPLICATE_PROJECT_NAME` | 409 |
错误响应体统一为 `{code, message, details, request_id}`（`web.ErrorBody`，`details` 为空时输出 `{}`），`request_id` 取请求上下文里的 request_id。全量业务错误码清单见 [/api-error-codes](/api-error-codes)，约定背景见 [接口约定](/api-conventions)。
#### 错误映射（`web.WriteError`）
| 错误类型 | 返回 code / status |
| --- | --- |
| `*apperr.Error` | 用错误自身的 `Code` 与 `Status`；`Details` 原样透出 |
| `*web.ValidationError` | `422 VALIDATION_ERROR`（message「请求参数校验失败」），`details.errors` 为字段错误列表（`type` / `loc` / `msg` / `input`，部分带 `ctx`） |
| SQLSTATE `22` 输入类（`22001` 超长 / `22003` 数值越界 / `22021` 编码不合法 / `22P02` 文本无法解析，含 `22007` / `22018`） | `422 VALIDATION_ERROR`（message「请求参数校验失败」，记 warning 日志） |
| SQLSTATE `23` 类（唯一键 / 外键 / 非空 / CHECK） | `409 DATA_CONFLICT`（记 warning 日志） |
| SQLSTATE `42` 类（语法错误 / 未定义列 / 未定义表 / 列名歧义） | `500 DATABASE_QUERY_ERROR` |
| SQLSTATE `08` / `53` 类、`57P*`，以及连接被拒、连接已关闭、超时等驱动层错误 | `503 DATABASE_UNAVAILABLE` |
| 其它带 SQLSTATE 的数据库错误 | `500 DATABASE_ERROR` |
| 其余错误（含处理函数 panic） | `500 INTERNAL_SERVER_ERROR`（记 error 日志） |
禁止 HTTP 404：资源不存在时 service 用 `apperr.NotFound(resource)` → `400 NOT_FOUND`（message「<资源>不存在」）；未匹配路由由 Gin 的 `NoRoute` 返回 `400 ROUTE_NOT_FOUND`（message「接口路径不存在」）；方法不匹配由 `NoMethod` 返回 `405 HTTP_ERROR`（message `Method Not Allowed`）；后端对外不产生 404，文件类接口同样遵循。
#### 安全响应头与性能响应头（`server/internal/middleware`）
`SecurityHeaders` 注册在中间件链最外层（`SecurityHeaders` → `RealIP` → `RequestContext` → `Recovery` → `CORS`），所有响应（含 `NoRoute` / `NoMethod` / `Recovery`）都带以下安全头：

| 响应头 | 值 / 说明 |
| --- | --- |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `DENY` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Content-Security-Policy` | 普通接口 `default-src 'none'; frame-ancestors 'none'`；`/api/docs` 单独放行 jsDelivr CDN、`fastapi.tiangolo.com` 图标、内联脚本 / 样式与 `data:` 图片，并允许同源读取 `openapi.json`，保证 Swagger UI 可加载 |
| `Cache-Control` | 默认 `no-store`（在 `c.Next()` 之前设置）；图片 / 小程序码等长缓存接口在自身响应里覆盖同名头 |
| `Strict-Transport-Security` | 仅 `APP_ENVIRONMENT=production`：`max-age=31536000; includeSubDomains` |

刻意不设置 `Cross-Origin-Opener-Policy` / `Cross-Origin-Resource-Policy`：前者会切断油猴脚本等打开窗口对 `window.opener` 的访问，后者会阻止跨域页面直接加载图片。

`RequestContext` 为每个请求注入 `request_id`（取第一个 `X-Request-ID` 请求头，截断到 128 个字符，否则生成 UUIDv4）并写访问日志；耗时响应头在**响应头写出前一刻**补上（包住 `ResponseWriter`），因此包含事务提交耗时，只计量服务端时间。**耗时 / SQL 分项头仅在非生产环境输出**（`APP_ENVIRONMENT != production`），生产环境只保留 `X-Request-ID`，避免向客户端泄露内部执行细节。

| 响应头 | 含义 |
| --- | --- |
| `X-Request-ID` | 本次请求标识，与日志 `request_id` 一致（所有环境都输出） |
| `X-Response-Time` | 服务端处理总耗时（毫秒），从进入中间件到写出响应头（仅非生产环境） |
| `X-DB-Time` | 数据库语句执行耗时合计（毫秒），取 `min(采集值, 总耗时)`（仅非生产环境） |
| `X-Compute-Time` | `总耗时 - DB 耗时`（毫秒），含校验/权限/序列化（仅非生产环境） |
| `X-DB-Queries` | 本次请求执行的 SQL 条数（含提交），用于识别 N+1（仅非生产环境） |

CORS 的 `Access-Control-Expose-Headers` 暴露 `Content-Disposition`、`X-Request-ID`、`Retry-After` 与 `Idempotent-Replay`（登录限流等 429 响应的重试等待秒数、幂等重放标记）；性能头不再跨域暴露。

| 中间件 | 规则 |
| --- | --- |
| `SecurityHeaders` | 安全头、默认 `Cache-Control: no-store`、普通接口 CSP 与 `/api/docs` 专用 CSP；位于最外层，覆盖未匹配路由与 panic 兜底响应 |
| `RealIP` | 取可信边缘代理给出的真实 IP，优先级 `CF-Connecting-IP` → `EO-Connecting-IP` → `X-Real-IP` → `X-Forwarded-For` 的第一段；候选值需能被 `net.ParseIP` 解析，全部无效则用连接的远端地址 |
| `RequestContext` | request_id、DB 计时器、耗时响应头（仅非生产环境）、访问日志（见「日志与 request_id」） |
| `Recovery` | 兜底中间件层未捕获的 panic，响应尚未写出时返回 `500 INTERNAL_SERVER_ERROR` |
| `CORS` | **Referer 优先**（兼容不发 `Origin` 的内嵌 WebView/微信），无效或缺失回退 `Origin`；`Referer: null` 原样返回 `null`。白名单（`APP_CORS_ORIGINS`）为空表示不限制；否则需 `origin` 精确命中、或 `*`、或与 host 相同、或 `allowed` 以 `.` 开头时按 host 后缀匹配（`.example.com` 匹配 `app.example.com`）；未命中不回显 CORS 头。预检（`OPTIONS` + `Access-Control-Request-Method`）直接 200，方法白名单 `DELETE, GET, HEAD, OPTIONS, PATCH, POST, PUT`，回显请求的 `Access-Control-Request-Headers`，`Access-Control-Request-Private-Network: true` 时回私有网络头；正常响应补 `Vary: Origin, Referer` |

`internal/middleware` 的单元测试覆盖真实 IP、request_id 与耗时头（含生产环境收敛）、安全头与缓存覆盖、CORS 白名单与预检。

</TabsContent>

<TabsContent id="be-data">

### 项目归属与筛选（只属于申购计划 / 记录）

项目不是全局多租户：只有**申购计划**（`purchase_material`）与**申购记录**（`purchase_request` / `purchase_request_line`）3 张表带 `project_id`，并且项目是这两类列表的普通筛选条件（默认全部项目）。物料编码库、价格、周期计划模板及其图片、图片关联表、分享链接、导入导出任务、`domain_event`，以及仓库、华星、二级库 Lite、隐患、台账、工作管理都是全局数据。项目维度由「可选项目查询参数 → 会话上的项目上下文 → 项目域 SQL 按 `project_id` 过滤」实现，不参与全局中间件。

| 机制 | 实现 |
| --- | --- |
| 项目上下文 | `auth.OptionalProject` 读取 `?project_id=`：数字时校验存在且启用后 `c.DB.SetProject(id)`，缺省 / 空 / `all` 时 `c.DB.SetSystem()` 跨全部项目；`auth.RequireProject` 用于必须归属项目的动作（缺失 400 `PROJECT_REQUIRED`，非整数 422，项目不存在 / 停用 400 `PROJECT_NOT_FOUND` / `PROJECT_DISABLED`） |
| 读写过滤 | 项目域表的 SQL 用 `common.Where.Scope(s, alias)` / `s.ScopeFilter(alias)` 追加条件，项目 id 取 `s.ProjectID()`；写入时把项目 id 写入记录（如从计划转入记录沿用计划所属项目）；按 id 跨项目操作在系统上下文执行 |
| fail-closed | 需要项目的写入调用 `s.ProjectID()` 时未设定项目返回 400 `PROJECT_REQUIRED`，不会静默变成「写入任意项目」 |
| 全局数据 | 编码库 / 价格 / 周期模板 / 分享 / 导入导出任务 / 仓库 / 隐患 / 台账 / 工作服务不读取项目上下文，SQL 不带 `project_id`，也不挂项目依赖 |
| 系统上下文 | `s.System()`、`db.SystemSession(ctx)`、`auth.SystemScope`；系统上下文里 `ScopeFilter` 不加项目条件 |
| 唯一键 | 只有项目域表带 `project_id` 唯一键（`purchase_request_line` 的 `(project_id, source_plan_id)`）；全局表唯一键不按项目拆分 |

```mermaid
flowchart LR
    H["查询参数 ?project_id="] --> R["申购路由 auth.OptionalProject / auth.RequireProject：数字→项目上下文；缺省/all→系统上下文"]
    R --> S["web.H：会话设定项目或系统上下文"]
    S --> Q["申购 service：ScopeFilter / s.ProjectID() + SQL 显式 project_id = ?"]
    Q --> DB[("PostgreSQL")]
    G["全局接口 / 仓库 / 隐患 / 台账 / 工作路由：不读项目参数"] --> DB
    SYS["后台任务 / 匿名分享与下载 / 清理：db.SystemSession / s.System"] --> DB
```

项目域表清单在 `server/internal/model` 的 `ProjectScopedTables`（3 张，删除项目前的数据统计依赖它）；新增表默认全局，确属按项目维护的申购表才带 `project_id` 并登记，同时改 `init.sql` 与 Go 模型。

上下文来源：

| 入口 | 项目从哪来 |
| --- | --- |
| 申购计划 / 记录列表与筛选 | 筛选面板显式传 `?project_id=`（默认 `all` 全部项目，或具体项目 id）；筛选选项随项目筛选刷新 |
| 必须归属项目的写操作 | 网页端创建计划弹窗 / 行操作带目标项目 id；小程序详情页从列表行路由参数带上 `project_id`；周期模板生成计划使用当前默认项目 |
| 全局接口（编码库 / 价格 / 周期模板 CRUD / 分享 / 导出任务查询） | 不读取项目参数，路由无项目依赖 |
| MCP | 连接链接只携带 `?token=`，不带 `project_id` 参数；全部申购工具固定使用默认项目的项目上下文，`purchase_get_workbench` 回显当前用户、项目与项目来源 |
| 智能体 / 微信 Bot | 会话、消息与 WebSocket 连接都不按项目隔离；可选 `GET /agent/ws?project_id=` 作为申购类工具上下文（静默使用申购模块当前项目，缺省/无效/停用回退默认项目），页面不提供项目切换；微信 Bot 中继没有项目参数，统一使用默认项目作为工具上下文 |
| 匿名分享页 | 在系统上下文里按 token 取全局 `share_link`，再按 `item_ids` 读取计划 / 记录 / 台账数据 |
| 导入 / 导出后台任务 | 任务表是全局表，后台 goroutine 使用 `db.SystemSession` 系统上下文执行，不保存项目 |
| 事件投递 / 清理任务 / 附件引用统计 / 匿名导出下载 | 显式 `db.SystemSession(ctx)` / `s.System()` / `auth.SystemScope`（全局数据，不属于单个项目） |

### 数据库会话与事务
| 项 | 真实配置（`server/internal/db`） |
| --- | --- |
| 连接池 | `sqlx.Open("pgx", dsn)`：`MaxOpenConns=50`、`MaxIdleConns=20`、`ConnMaxLifetime=30m`、`ConnMaxIdleTime=5m` |
| DSN | `config.PostgresDSN()` 把 `postgresql+asyncpg://…` / `postgresql://…` 统一转成 `postgres://…`，未指定时追加 `timezone=UTC`（时间按 UTC 存取），`ssl=` 参数映射为 `sslmode=` |
| 会话 | `db.Session` 是工作单元：第一条语句时惰性 `BEGIN`，`Commit()` / `Rollback()` 后仍可继续使用（下一条语句开启新事务）；`Close()` 回滚未提交的事务 |
| 请求会话 | `web.H` 为每个请求 `db.NewSession(ctx)`，处理成功后先提交再写响应，失败回滚（见「分层与请求链」） |
| 提交回调 | `AfterCommit(fn)`：提交成功后执行（如提交后才回收的磁盘文件）；`AfterRollback(fn)`：回滚后执行（如回收本次已写入磁盘、记录却没落库的文件） |
| SQL 方言 | 业务 SQL 写 `?` 占位符与反引号标识符，`db.Translate` 转成 PostgreSQL 的 `$n` 与双引号（跳过字符串字面量，结果缓存）；`IN (?)` 由 `SelectIn` / `ExecIn` 展开；`Insert` 自动追加 `RETURNING id` |
| 错误分类 | `db.IsIntegrity` / `IsDuplicate` / `IsForeignKey` / `IsQueryError` / `IsConnectionError` 按 SQLSTATE 判断，供 `web.WriteError` 与 service 使用 |
需要「先落库再返回 / 再继续」的 service 会在请求中途自行提交：

| 自行提交的示例 | 说明 |
| --- | --- |
| `service/file` 上传 | 上传是独立提交，只有数据库记录真正提交后才返回成功；提交失败回收已写磁盘文件。软删除 / 撤销删除 / 清理悬空文件同样自行提交 |
| `service/importjob.EnqueueImport`、`service/exportjob` 登记任务 | 在独立的 `db.SystemSession` 里登记任务并立即提交，再启动后台 goroutine |
| 后台任务（常驻任务、导入 / 导出子任务、Webhook 投递） | 不使用请求会话，而是 `db.SystemSession` 自建会话并自行 `Commit()` |
| 并发控制 | 关键互斥写路径（申购计划转记录、导入登记、智能体会话轮次）先取 Redis 锁（fail-closed），锁覆盖到事务提交或整轮流式结束；数据库内库存余额 / 物资按 id 升序 `FOR UPDATE`，申购计划 / 记录批量操作按 id 加锁，Webhook 投递认领、附件清理用 `FOR UPDATE SKIP LOCKED` |
#### DB 计时实现（`server/internal/db` 的 `Timing`）
| 阶段 | 行为 |
| --- | --- |
| 传递 | `RequestContext` 新建 `db.Timing`，经 `db.WithTiming` 放进请求的 `context.Context` |
| 采集 | `db.NewSession(ctx)` 取出计时器；`Get` / `Select` / `Exec` / `Query` 与 `Commit` 每次执行后原子累加耗时并 `count += 1` |
| 响应前 | 写响应头前一刻读出合计，非生产环境生成 `X-DB-Time` / `X-DB-Queries` |
| 只统计请求内 SQL | 启动清理、常驻任务与请求派生的导入 / 导出 goroutine 都以 `context.Background()` 建会话，不携带计时器，不计入任何请求；并发请求互不干扰 |

### Redis 状态与缓存（`server/internal/redisx`）

Redis 是**必需依赖**：`config.Load()` 之后、连接池之前 `redisx.Open()` 做一次 PING，失败直接退出；`/health` 同时探测 DB 与 Redis。所有键统一加 `APP_REDIS_KEY_PREFIX`（默认 `em:`）。

| 用途 | Key | TTL | 故障行为 |
| --- | --- | --- | --- |
| 扫码登录会话 / 小程序码 / URL Scheme | `qr:sess:<id>` / `qr:code:<id>` / `qr:sess:<id>:scheme`（确认通知频道 `qr:sess:<id>:events`，Pub/Sub 无键无 TTL） | 5 分钟 | 创建/取码/取 Scheme/确认/等待 SSE 返回 503 `CACHE_UNAVAILABLE` |
| 油猴授权会话 | `userscript:sess:<id>` | 5 分钟 | 同上 |
| 登录失败计数 / 锁定 | `login:fail:<ip>` / `login:lock:<ip>` | 锁定分钟数 | fail-open（不锁定、不计数） |
| 微信 access_token | `wechat:token:<app_id>` | `expires_in-300s`（≥60s） | fail-open（直接调微信） |
| 物资小程序码 | `wechat:code:<hash>` | 7 天 | fail-open（直接调微信） |
| 分布式锁 | `lock:<domain>:<key>` | 短 TTL，令牌比对续期/释放；长任务可续期 | 关键写路径 fail-closed（503 `CACHE_UNAVAILABLE` / 409 `RESOURCE_BUSY`）；仅去重优化 fail-open |
| 微信 Bot 扫码绑定会话 | `agent-bot:wechat:qr:<session_id>` | 10 分钟 | 创建 / 轮询绑定返回 503 `CACHE_UNAVAILABLE` |
| 微信 Bot 消息轮询锁 | `lock:agent-bot-binding:<binding_id>` | 90 秒（30 秒续期） | 拿不到锁的实例跳过该绑定（多实例只允许一个轮询）；Redis 不可用时本轮不轮询 |

约束：

- **进程内不保存跨请求业务数据缓存**；只保留启动后固定的目录/反射元数据（内嵌 OpenAPI JSON、工具能力注册表、校验规则）与磁盘缩略图，业务缓存一律走 Redis。
- 会话类键都自带 TTL，一次性消费用 Lua 保证「读取 + 删除」原子。
- 关键互斥（申购转换、导入登记、智能体轮次）使用 Redis 锁并在 Redis 不可用时拒绝写入；锁只保护短临界区，长任务使用可续期租约，数据库行锁与唯一约束仍是最终保障。
- compose 的 Redis 用 AOF + `volatile-lru` + 256MB：只有带 TTL 的键会被淘汰，不会把无 TTL 的长期键清掉。

### 写接口幂等（`server/internal/idempotency` + `server/internal/web`）

`web.H` 在依赖执行后、处理函数前检查幂等（项目 / 用户 / 请求体此时已确定）：所有非安全方法必填 `Idempotency-Key`（1-64 位可见 ASCII），用 Redis 键 `idem:<project>:<user>:<method>:<path>:<hash(key)>` 占位；请求指纹包含规范化查询串与请求体（multipart 忽略 boundary），事务提交成功后把状态码 / `Content-Type` / 加密后的响应体写回（24 小时），失败或回滚则删除占位。

| 状态 | 行为 |
| --- | --- |
| 首次 | `SET NX PX 120s` 后正常执行 |
| 处理中 | 409 `REQUEST_IN_PROGRESS` + `Retry-After: 1` |
| 已完成且请求目标 / 查询串 / 请求体相同 | 重放原响应（响应体 Fernet 解密后返回）+ `Idempotent-Replay: true`，不执行处理函数 |
| 同 key 不同请求目标 / 查询串 / 请求体 | 409 `IDEMPOTENCY_KEY_REUSED` |
| 缺失 / 格式错误 | 400 `IDEMPOTENCY_KEY_REQUIRED` / `IDEMPOTENCY_KEY_INVALID` |

- 参与范围：所有 POST / PUT / PATCH / DELETE（含 `/api/v1/auth/*` 登录/刷新、用户管理、图片上传 multipart 等；响应体加密存储避免令牌明文落 Redis）。例外：`/api/v1/mcp`（JSON-RPC 长协议不按 HTTP 写接口去重）与 `/__test__/*` 测试钩子；GET / HEAD / OPTIONS 不参与。
- 智能体 WebSocket 回合（`turn.start.turn_id`）不做通用响应缓存：由 `agent_message` 唯一约束 `(conversation_id, turn_id, role)` 保证每轮只有一条用户消息与一条助手消息；同一 `turn_id` 已完成 / 失败时重放已保存事件，处理中返回 `REQUEST_IN_PROGRESS`（会话租约并发返回 `RESOURCE_BUSY`）。
- 请求体 >32MB 不做幂等（fail-open）；响应体 >512KB 不存（删占位并记日志）；Redis 故障时 fail-open：照常执行业务，只记错误日志。库存流水 / 隐患的 `client_request_id` + 唯一键仍是数据库层最后防线（并发撞键时回滚到保存点再回查，不向客户端抛 `DATA_CONFLICT`）。
- 客户端侧见 [接口约定](/api-conventions) 的「写接口幂等」；`docs/openapi.yaml` 在全部非安全操作上引用 `components.parameters.IdempotencyKey`（必填、最长 64）；工具能力的写操作通过参数里的 `version` 走业务乐观锁，不经过 HTTP `Idempotency-Key`。

#### 热点只读缓存（`server/internal/cache`）

按「作用域 + 版本号」缓存 JSON：数据键 `cache:v<version>:<scope>`（TTL 5 分钟 + 0~20% 抖动），版本键 `cache:ver:<versionScope>` 长期存在；写操作提交后、写响应前 `BumpAfterCommit` 递增版本（Redis 慢时最多等 1 秒），旧键自然过期，保证「写完立刻读」不读到旧值。同一组筛选项的不同参数变体共用一个版本作用域，一次写入即可全部失效。

| 缓存项 | 作用域（含项目） | 失效时机 |
| --- | --- | --- |
| 隐患筛选项（类型 / 单位 / 整改人） | `hazard:options:global` | 隐患、责任单位、隐患类型的增删改 |
| 申购计划筛选项（状态变体） | `purchase:plan-options:<project>:<status>` | 申购计划 / 记录 / 模板的增删改、批量更新、转入 / 退回 |
| 申购模板筛选项 | `purchase:template-options:<project>` | 同上（共用 `purchase:options:<project>` 版本） |
| 申购记录筛选项 | `purchase:record-options:<project>` | 同上 |
| 工作任务标签 | `work:tags:global` 及参数变体 | 工作任务增删改 |
| 台账标签树（含使用数量） | `ledger:tags:global:<keyword>:<scope>` | 台账记录 / 标签的增删改 |
| 项目列表 | `platform:projects` | 项目增删改 |
| 高级设置 | `platform:advanced-settings` | 高级设置保存 |
| 组织架构 | `platform:organizations` | 组织增删改 |
| 智能体工具启停 | `platform:agent-tool-settings` | 管理员保存工具启停配置 |

约束：

- 不做进程内回源合并；并发未命中最多各自查一次数据库。
- Redis / 反序列化失败按未命中处理，直接查库；写缓存失败只记日志。
- **不缓存**：库存余额、权限判定、按用户筛选的列表、分页结果、任何带写事务副作用的读模型；这些一律直查数据库。
- 缓存值为 JSON，不存敏感凭证；`/users`、`/auth/*` 等响应不进缓存。

### 分页与排序约定
| 项 | 约定 |
| --- | --- |
| 响应模型 | 列表统一为 `schema.Page[T]`：`items` / `page` / `page_size` / `total` |
| 参数 | `p.Page()` 读取 `page`（`ge=1`，默认 1）与 `page_size`（`ge=1,le=200`，默认 20）；个别接口用 `p.PageWithDefault(n)` 改默认页大小 |
| 通用实现 | service 先 `SELECT COUNT(*)` 取 `total`，再按 `LIMIT ? OFFSET ?`（`common.Offset(page, pageSize)`）取当页；列表避免 N+1：主表一次查询 + 每个关系一次 `IN` 查询 |
| 导出上限 | `common.ExportRowLimit = 10_000`：导出发起前以 `page_size=ExportRowLimit + 1` 试探，超限返回 `EXPORT_RESULT_LIMIT_EXCEEDED`（`details` 带 `total`/`limit`） |
| 排序参数 | 申购计划 / 申购记录不提供按列排序，接口已移除 `sort_by` / `sort_order` 参数；周期性计划列表仍支持 `sort_by` + `sort_order`（`sort_order` 为 `oneof=asc\|desc`，默认 `asc`） |
| 手动顺序 | 申购计划 / 申购记录列表与导出统一按 `sort_order ASC`（越小越靠前；0 表示未调整过或新插入），再回落到原有默认排序（计划 `id DESC`；记录申购单号、追溯号倒序后 `id DESC`）；`PATCH /procurement/plans/order`、`PATCH /procurement/records/order` 接收当前页新顺序的子集 `ids`，在事务内按 id 升序锁行后按排序值 1..N 整体回写，未选中的行保持原有相对位置；查询结果导出、WMS 申购表、申购评审表与未编码清单均与系统展示顺序一致 |
| 排序列白名单 | `plantemplate.SortColumns` 把周期性计划的 `sort_by` 映射到 SQL 列（防止任意列注入）；不在白名单时回退默认排序，固定次级排序键 `id DESC` |
| 关键词 OR 搜索 | 用 `\|` 或 `｜` 分隔，`common.ContainsAny` / `Where.ContainsAny` 生成 `(col LIKE ? ESCAPE '/' OR …)`，通配符按 `/` 转义 |

</TabsContent>

<TabsContent id="be-ops">

### 日志与 request_id
| 项 | 实现（`server/internal/logx`） |
| --- | --- |
| 初始化 | `cmd/server` 启动时 `logx.Configure(APP_LOG_DIR, APP_LOG_BACKUP_COUNT)`，设为 `log/slog` 的默认 handler |
| 行格式 | `时间 \| 级别 \| logger 名 \| 消息`，级别为 `INFO` / `WARNING` / `ERROR`，附加属性追加为 `key=value` |
| 文件 | `<log_dir>/spare-parts-api.log`（默认 `server/data/logs/`），本地时间午夜轮转 |
| 归档 | 轮转出的文件放进 `YYYY-MM/spare-parts-api.YYYY-MM-DD.log`，跨目录按日期排序，只保留最近 `APP_LOG_BACKUP_COUNT`（默认 90）份 |
| 控制台与级别 | 输出到 stdout，未设置 `NO_COLOR` 时 ANSI 彩色；消息含 `/health` 的行不输出到控制台（文件照写）；最低级别 INFO |
| logger 名 | 默认 `spare_parts.api`（`logx.Named(name)` 可取指定名称的日志器） |
| 访问日志字段 | `method`、`path`、`status`、`elapsed ms`、`db=<ms>/<query 数>`、`compute=<ms>`、`client_ip`、`user`（管理端为用户名，未认证为 `anonymous`，小程序为 `wx_<hash>`（用户名由 openid 派生））、`request_id`；`/health` 不写访问日志 |
| 敏感信息 | 访问日志不打印请求体、查询参数与请求头（`Authorization`/`X-API-Token` 均不出现）；乐观锁版本号刻意放 `If-Match` 头而非 query；代码中没有统一的字段级脱敏黑名单 |

### 配置项清单
| 项 | 值 |
| --- | --- |
| 配置类 | `server/internal/config` 的 `Settings`，`config.Load()` 启动时读取一次，结果放进进程级单例 `config.S` |
| 环境文件 | `<APP_BASE_DIR>/.env`（默认当前工作目录，即 `server/.env`）：逐行 `KEY=VALUE`，不覆盖已存在的环境变量 |
| 变量前缀 | `APP_`（如 `APP_DATABASE_URL`） |
| 解析失败 | 整数 / 布尔值非法、小于下限，或 `APP_JWT_SECRET` 不足 16 个字符时启动失败并退出 |
| 必填字段 | `APP_REDIS_URL` 不能为空且启动时必须能 PING 通；部署时由 compose 要求 `APP_DATABASE_URL`、`APP_JWT_SECRET` |

| 字段 | 环境变量 | 类型 | 默认值 | 校验/说明 |
| --- | --- | --- | --- | --- |
| `AppName` | `APP_APP_NAME` | `string` | `电气无忧` | Swagger UI 标题、`/version` 的 `app_name` |
| `Environment` | `APP_ENVIRONMENT` | `string` | `development` | 启动日志、生产环境安全头（HSTS）与隐藏性能响应头；compose 设 `production` |
| `DatabaseURL` | `APP_DATABASE_URL` | `string` | `postgresql+asyncpg://spare:spare@postgresql:5432/spare_parts` | 连接串，接受 `postgresql+asyncpg://` / `postgresql://` / `postgres://`，由 `PostgresDSN()` 转成 pgx DSN |
| `RedisURL` | `APP_REDIS_URL` | `string` | `redis://127.0.0.1:6379/0` | 必需；支持 `redis://` / `rediss://` 与 URL 内嵌密码。启动时 PING 失败直接退出 |
| `RedisKeyPrefix` | `APP_REDIS_KEY_PREFIX` | `string` | `em:` | 所有键的统一前缀（自动补末尾 `:`）；多环境共用一个 Redis 时用不同前缀隔离 |
| `JWTSecret` | `APP_JWT_SECRET` | `string` | `change-me-in-production` | 至少 16 个字符，生产必须替换 |
| `JWTAlgorithm` | `APP_JWT_ALGORITHM` | `string` | `HS256` | JWT 签名算法 |
| `AccessTokenMinutes` | `APP_ACCESS_TOKEN_MINUTES` | `int` | `30` | `≥1`；统一访问令牌有效期（网页端与小程序共用） |
| `RefreshTokenDays` | `APP_REFRESH_TOKEN_DAYS` | `int` | `7` | `≥1` |
| `LoginMaxAttempts` | `APP_LOGIN_MAX_ATTEMPTS` | `int` | `20` | `≥1`；同一客户端 IP 连续登录失败达到该次数后锁定（第 N 次失败仍返回 401，之后返回 429）；不按用户名，避免替别人封号 |
| `LoginLockMinutes` | `APP_LOGIN_LOCK_MINUTES` | `int` | `15` | `≥1`；锁定分钟数，同时作为失败计数的固定窗口长度 |
| `Turnstile` | `APP_TURNSTILE_ENABLED` / `APP_TURNSTILE_SECRET` / `APP_TURNSTILE_HOSTNAMES` | `struct` | 关闭 | 账号密码登录人机验证（Cloudflare Turnstile）；启用时 Secret 与 hostname 白名单（逗号分隔）必填；登录强制校验 `X-Turnstile-Token` 请求头（siteverify 的 `success` / `action=login` / `hostname` 全部通过），失败返回 403 `TURNSTILE_FAILED` 且不进入失败计数；前端对应 `VITE_TURNSTILE_SITE_KEY` |
| `FernetKey` | `APP_FERNET_KEY` | `string` | `""` | 为空时由 `APP_JWT_SECRET` 派生（经 SHA-256 定长，`internal/security`），影响用户接口令牌密文可解密性 |
| `WechatMiniProgramAppID` | `APP_WECHAT_MINI_PROGRAM_APP_ID` | `string` | `""` | 多个 AppID 逗号分隔，顺序须与 secret 一致（数量或唯一性不符返回 503 `WECHAT_CONFIGURATION_INVALID`） |
| `WechatMiniProgramAppSecret` | `APP_WECHAT_MINI_PROGRAM_APP_SECRET` | `string` | `""` | 同上，仅后端保存 |
| `WechatMiniProgramCodeEnv` | `APP_WECHAT_MINI_PROGRAM_CODE_ENV` | `string` | `release` | 小程序码环境：`trial` / `release` |
| `FeishuWebhook` | `APP_FEISHU_WEBHOOK_ENABLED` / `_URL` / `_SECRET` / `_EVENTS` | `struct` | 关闭 | 飞书机器人推送；事件逗号分隔 |
| `DingTalkWebhook` | `APP_DINGTALK_WEBHOOK_ENABLED` / `_URL` / `_SECRET` / `_EVENTS` | `struct` | 关闭 | 钉钉机器人推送；事件逗号分隔 |
| `AgentLLM` | `APP_AGENT_LLM_ENABLED` / `_BASE_URL` / `_API_KEY` / `_MODEL` | `struct` | 关闭 | 内置智能体使用的 OpenAI 兼容模型接口（仅环境变量、管理端不可改）；启用时三项必填，否则启动失败 |
| `AgentWeChatBotBaseURL` / `AgentWeChatBotClientVersion` | `APP_AGENT_WECHAT_BOT_BASE_URL` / `APP_AGENT_WECHAT_BOT_CLIENT_VERSION` | `string` | `https://ilinkai.weixin.qq.com` / `3.0.0` | 微信 ClawBot（iLink Bot API）地址与协议版本（`x.y.z`，用于 `channel_version` / `iLink-App-ClientVersion`）；地址必须是 http(s)，测试可指向本地桩 |
| `WechatAPIBase` | `APP_WECHAT_API_BASE` | `string` | `https://api.weixin.qq.com` | 微信接口根地址（去掉末尾 `/`），测试可指向本地桩服务 |
| `UploadDir` | `APP_UPLOAD_DIR` | `string` | `<server>/data/uploads` | 启动时自动创建；图片、导入临时文件（`imports/`）与导出文件（`exports/`）根目录 |
| `PreviewCacheDir` | `APP_PREVIEW_CACHE_DIR` | `string` | `<server>/data/preview-cache` | 缩略图缓存目录，独立于上传目录（可单独清理）；读写失败只告警，预览退化为每次渲染 |
| `PreviewConcurrency` | `APP_PREVIEW_CONCURRENCY` | `int` | `6` | `≥1`；同时渲染缩略图的上限，超出的请求排队等待 |
| `TemplateDir` | `APP_TEMPLATE_DIR` | `string` | `<server>/templates` | Excel 导出模板目录（`service/excelexport` 读取）；镜像内为 `/app/templates` |
| `LogDir` | `APP_LOG_DIR` | `string` | `<server>/data/logs` | 日志目录 |
| `LogBackupCount` | `APP_LOG_BACKUP_COUNT` | `int` | `90` | `≥1`，保留的历史日志文件数 |
| `MaxImageBytes` | `APP_MAX_IMAGE_BYTES` | `int64` | `10 * 1024 * 1024` | 图片上传上限 |
| `WebBaseURL` | `APP_WEB_BASE_URL` | `string` | 空 | 网页端站点地址（去掉末尾 `/`）；作为小程序登录/注册响应的 `web_base_url` 返回，供「进入网页版」拼 `/web-open?code=…`（code 来自 `POST /auth/handoff-codes`）；为空时小程序无法进入网页版并提示失败 |
| `CORSOrigins` | `APP_CORS_ORIGINS` | `[]string` | 空 | 逗号分隔字符串（如 `https://a.example.com,.example.com`），空表示不限制 |
| `CORSAllowCredentials` | `APP_CORS_ALLOW_CREDENTIALS` | `bool` | `true` | 是否回 `Access-Control-Allow-Credentials`；接受 `1/0`、`true/false`、`yes/no`、`on/off` 等写法 |
| `CORSMaxAge` | `APP_CORS_MAX_AGE` | `int` | `86400` | `≥0`，预检缓存秒数 |
| `AttachmentCleanupEnabled` | `APP_ATTACHMENT_CLEANUP_ENABLED` | `bool` | `true` | 关闭后不启动附件清理任务 |
| `BuildTime` | `APP_BUILD_TIME` | `*string` | 未设置 | 构建期注入（Docker ARG/ENV），`/version` 返回 |
| `GitSHA` | `APP_GIT_SHA` | `*string` | 未设置 | 同上 |
| `Host` | `APP_HOST` | `string` | `0.0.0.0` | 监听地址 |
| `Port` | `APP_PORT` | `int` | `8000` | 监听端口；`server healthcheck` 也按它探测 `/health` |

`<server>` 指 `APP_BASE_DIR`（未设置时为进程工作目录，本地即 `server/`；镜像内设为 `/app`）。另有两个只在测试中使用的开关（不进 `Settings`）：`APP_DISABLE_WORKERS`（非空时不启动常驻后台任务）、`APP_TEST_HOOKS=1`（注册 `/__test__/*` 测试钩子）。
#### 部署方需要配置的变量
`docs/env/backend.env.example` 模板项（前端对应 `docs/env/frontend.env.example`）：

| 模板中的变量 | 示例/说明 |
| --- | --- |
| `APP_ENVIRONMENT` | `development` |
| `APP_DATABASE_URL` | `postgresql+asyncpg://user:pass@host:5432/spare_parts` |
| `APP_REDIS_URL` | 必需，如 `redis://127.0.0.1:6379/0`；compose 内置 redis 服务时为 `redis://redis:6379/0` |
| `APP_REDIS_KEY_PREFIX` | 默认 `em:`；多环境共用一个 Redis 时必须区分 |
| `APP_JWT_SECRET` | `replace-with-at-least-32-random-characters` |
| `APP_ACCESS_TOKEN_MINUTES` / `APP_REFRESH_TOKEN_DAYS` | `30` / `7` |
| `APP_WEB_BASE_URL` | 网页端站点地址，如 `https://electrical.example.com`；小程序「进入网页版」创建一次性登录交接码后拼 `/web-open?code=…` |
| `APP_CORS_ALLOW_CREDENTIALS` / `APP_CORS_MAX_AGE` | `true` / `86400` |
| `APP_WECHAT_MINI_PROGRAM_APP_ID` / `APP_WECHAT_MINI_PROGRAM_APP_SECRET` | 多个小程序按相同顺序逗号分隔 |
| `APP_WECHAT_MINI_PROGRAM_CODE_ENV` | `trial` / `release`，默认 `release` |
| `APP_FEISHU_WEBHOOK_*` / `APP_DINGTALK_WEBHOOK_*` | 地址 / 密钥 / 订阅事件 |
| `APP_AGENT_LLM_ENABLED` / `APP_AGENT_LLM_BASE_URL` / `APP_AGENT_LLM_API_KEY` / `APP_AGENT_LLM_MODEL` | 智能体模型接口（OpenAI 兼容）；默认 `false`，未开启时站内智能体不可用、MCP 工具能力不受影响 |
| `APP_AGENT_WECHAT_BOT_BASE_URL` / `APP_AGENT_WECHAT_BOT_CLIENT_VERSION` | 微信 ClawBot 地址与协议版本；默认官方地址 / `3.0.0`，服务端需能访问外网 |
| `APP_TURNSTILE_ENABLED` / `APP_TURNSTILE_SECRET` / `APP_TURNSTILE_HOSTNAMES` | 账号密码登录人机验证（Cloudflare Turnstile）；默认 `false` / 空 / 空，启用时 Secret 与 hostname 白名单必填 |
| `APP_LOG_DIR` / `APP_LOG_BACKUP_COUNT` | `./data/logs` / `90` |
| `APP_PREVIEW_CONCURRENCY` / `APP_PREVIEW_CACHE_DIR` | `6` / `./data/preview-cache` |
模板未列出但代码支持的变量：`APP_FERNET_KEY`、`APP_CORS_ORIGINS`、`APP_UPLOAD_DIR`、`APP_TEMPLATE_DIR`、`APP_MAX_IMAGE_BYTES`、`APP_ATTACHMENT_CLEANUP_ENABLED`、`APP_APP_NAME`、`APP_JWT_ALGORITHM`、`APP_WECHAT_API_BASE`、`APP_HOST`、`APP_PORT`、`APP_BASE_DIR`、`APP_BUILD_TIME`、`APP_GIT_SHA`。
`docker-compose.yml` 中后端服务的取值：

| 变量 | 值 |
| --- | --- |
| `APP_ENVIRONMENT` | `production` |
| `APP_DATABASE_URL` | 必填，指向外部 PostgreSQL |
| `APP_REDIS_URL` / `APP_REDIS_KEY_PREFIX` | 默认 `redis://redis:6379/0` / `em:`；compose 同时启动 redis 服务（AOF、256MB、volatile-lru） |
| `APP_JWT_SECRET` | 必填 |
| `APP_ACCESS_TOKEN_MINUTES` | 默认 `480` |
| `APP_LOGIN_MAX_ATTEMPTS` / `APP_LOGIN_LOCK_MINUTES` | 默认 `20` / `15` |
| `APP_TURNSTILE_ENABLED` / `APP_TURNSTILE_SECRET` / `APP_TURNSTILE_HOSTNAMES` | 默认 `false` / 空 / 空，由 compose 从宿主环境变量透传 |
| `APP_WECHAT_MINI_PROGRAM_APP_ID` / `APP_WECHAT_MINI_PROGRAM_APP_SECRET` | 默认空 |
| `APP_AGENT_LLM_ENABLED` / `APP_AGENT_LLM_BASE_URL` / `APP_AGENT_LLM_API_KEY` / `APP_AGENT_LLM_MODEL` | 默认关闭；启用时由 compose 从宿主环境变量透传 |
| `APP_AGENT_WECHAT_BOT_BASE_URL` / `APP_AGENT_WECHAT_BOT_CLIENT_VERSION` | 默认官方地址 / `3.0.0`，由 compose 从宿主环境变量透传 |
| `APP_UPLOAD_DIR` | `/app/data/uploads` |
| `APP_PREVIEW_CACHE_DIR` | `/app/data/preview-cache` |
| `APP_LOG_DIR` | `/app/data/logs` |
| `BACKEND_PORT` / `FRONTEND_PORT`（主机侧） | `8000` / `8080` |

### 后台定时任务
各 service 在包的 `init()` 里向 `server/internal/lifecycle` 登记：`lifecycle.OnStartup(order, name, fn)`（启动清理）、`lifecycle.Worker(name, enabled, fn)`（常驻任务）、`lifecycle.OnShutdown(fn)`（退出收尾）。`cmd/server` 的启动顺序：

```mermaid
flowchart LR
    A["config.Load"] --> R["redisx.Open<br/>PING 失败直接退出"]
    R --> B["创建上传目录"]
    B --> C["logx.Configure"]
    C --> D["db.Open 连接池"]
    D --> E["lifecycle.RunStartup<br/>按 order 执行启动清理"]
    E --> F["lifecycle.StartWorkers<br/>每个常驻任务一个 goroutine"]
    F --> G["HTTP 服务 app.New()"]
    G --> H["SIGINT / SIGTERM：取消 ctx → Shutdown(20s) → 等待常驻任务 → OnShutdown → 关闭连接池与 Redis"]
```

#### 启动时的一次性清理（`lifecycle.RunStartup`）
单个任务失败只记 error 日志，不阻止启动。

| order | 调用 | 作用 | 保留/阈值 |
| --- | --- | --- | --- |
| 10 | `importjob.MarkStaleJobsFailed` | 重启前遗留的 `PENDING`/`RUNNING` 导入任务标记失败并删除临时文件 | — |
| 11 | `importjob.CleanupFinishedJobs` | 删除已终态（`SUCCEEDED`/`FAILED`）导入任务行 | `DefaultRetentionDays=30` |
| 20 | `exportjob.MarkStaleExportsFailed` | 同上，针对导出任务 | — |
| 21 | `exportjob.CleanupFinishedExports` | 删除已终态导出任务行及其文件 | `RetentionDays=3` |
| 30 | `share.CleanupExpired` | 删除已过期分享链接行 | `expires_at < now` |
每次清理命中的条数会打印 info 日志（如 `purged N expired share links`）。导入任务的终态清理**只在启动时执行一次**，代码中未定义周期性导入清理任务。
#### 常驻任务（`lifecycle.StartWorkers`，每个一个 goroutine，panic 会被记录而不拖垮进程）
| 任务名 | 实现 | 触发/周期 | 关键参数 |
| --- | --- | --- | --- |
| `domain-event-dispatcher` | `events.RunWorker` | 循环认领 `domain_event` 并投递，空闲时等待 2 秒再轮询 | `pollInterval=2s`；`maxAttempts=6`（5 次重试）；退避 `retryMinutes=(1,5,15,60,180)`；`processingLease=5m`；`FOR UPDATE SKIP LOCKED` |
| `domain-event-cleanup-worker` | `events.RunCleanupWorker` | 启动后立即清理一次，随后每 24 小时一次 | 删除终态（`DONE`/`FAILED`）且超过 30 天的事件 |
| `webhook-delivery-worker` | `webhook.RunDeliveryWorker` | 循环投递待发送 webhook，无可投递时等待 2 秒再轮询 | `pollInterval=2s`；`maxAttempts=6`（5 次重试）；退避 `retryMinutes=(1,5,15,60,180)`；`sendingLease=5m`；HTTP 读写超时 8s / 连接 3s，不跟随重定向 |
| `attachment-cleanup` | `attachment.RunCleanupWorker` | 睡到下一个北京时间 02:00（`file.AttachmentPurgeHour`，`common.Shanghai` 时区）后循环清理（一轮什么都没清也没撤销就结束） | 仅当 `APP_ATTACHMENT_CLEANUP_ENABLED` 为真时启动；批次上限 200；对 `file_object.deleted_at` 非空的待删除附件**逐张复查被引用次数**：复查到新增引用即撤销删除（不等保留期），仍无引用且已过保留期（提交删除的完整 7 天后的第一个 2 点，`file.AttachmentRetentionDays=7`）才物理删除数据库行与磁盘文件，保留期未满的继续留着；批量标记（`file.SoftDeleteUnreferenced`）另有**新人保护期**：上传未满 `file.AttachmentUnreferencedMinAgeDays=7` 天且从未被引用过的附件不会被标记，只在回执的 `skipped_recent_count` 里回报；`FOR UPDATE SKIP LOCKED`。物理清除只能由本任务完成，**没有手动物理删除接口** |
| `excel-export-cleanup-worker` | `exportjob.RunCleanupWorker` | 启动后立即清理一次，随后每 24 小时一次 | 终态任务保留 3 天；顺带清理 `<upload_dir>/exports` 下超过 24 小时的 `.tmp` 孤儿文件 |
| `share-link-cleanup-worker` | `share.RunCleanupWorker` | 启动后立即清理一次，随后每 24 小时一次 | 删除 `expires_at < now` 的行 |
| `agent-conversation-maintenance` | `agent.RunConversationMaintenanceWorker` | 睡到下一个北京时间 01:00（`common.Shanghai` 时区）后执行一次 | 未归档且 `updated_at` 超过 3 天的会话写入 `archived_at`；归档超过 7 天的会话连同消息级联删除；单事务、系统上下文 |
| `agent-wechat-bot` | `agent.RunWeChatBotWorker` | 常驻：启动后立即对账，随后每 30 秒或收到绑定变更通知时对账 | 每个 `ACTIVE` 绑定一个 iLink `getupdates` 长轮询 goroutine（Redis 锁保证单实例）；按绑定用户权限跑一轮智能体并回复微信；`ret=-14` 标记绑定 `EXPIRED`；游标落库以便重启续传；退出时取消并等待全部轮询 |

| 任务 | 生命周期 |
| --- | --- |
| 常驻任务 | 收到退出信号后 ctx 取消，各任务尽快返回；全部结束后执行 `OnShutdown` 收尾（`webhook.CloseClient` 关闭 HTTP 客户端空闲连接） |
| 请求内派生任务 | `importjob.EnqueueImport` 与 `exportjob` 登记任务后 `go RunJob(context.Background(), id, processor)`，由包级 `sync.WaitGroup` 跟踪（测试可 `Wait()`），单进程有效；进程重启时由启动清理把中断的任务标记失败 |
| 测试环境 | 设置 `APP_DISABLE_WORKERS` 时不启动常驻任务（启动清理照常执行），避免与用例并发改写数据 |

</TabsContent>

<TabsContent id="be-mcp">

### 其它
#### 工具、提示词模板与智能体配置（`server/internal/service/agent`、`server/internal/api/agent`）
| 项 | 内容 |
| --- | --- |
| 工具能力注册表 | `service/agent` 按 AI 任务定义注册 21 个工具能力（11 个申购工具 + 10 个台账工具，固定顺序，`registry.go` / `tools_purchase*.go` / `tools_ledger*.go`）：每项声明名称、标题、说明、模块、权限键、是否需要项目、只读 / 破坏性 / 幂等标记、输入 / 输出 JSON Schema 与处理函数；处理函数直接调用各业务模块 service 门面（如 `material`、`purchaserequest`、`codelib`、`plantemplate`、`project`、`ledger`），不转发 HTTP 接口、不依赖 OpenAPI 契约。MCP 与站内智能体共用同一份注册表。 |
| 工具清单 | 申购工具要求申购项目上下文，台账工具为全局数据（`RequiresProject: false`，不依赖项目）；按所需权限分读 / 写两类，读工具标记 `ReadOnly` 与 `Idempotent`（MCP `annotations` 输出 `readOnlyHint` / `destructiveHint` / `idempotentHint`）。 |
| 工具描述规范 | 工具描述按 `toolDescription` 统一组织为「用途 / 何时使用 / 关键规则 / 返回」四段：说明工具职责与调用时机、与相邻工具的边界、参数格式与默认值、ID 与版本语义、返回结构与错误行为；参数描述写明格式、默认值、取值范围或示例，避免只依赖字段名推断。注册表测试校验每个工具都包含四段描述。 |
| 申购工具（读） | `purchase_get_workbench`（当前用户 / 项目上下文、各阶段计划数量、待编码与可转记录示例、建议动作）、`purchase_search_plans`（按 `bucket` 业务阶段 + `query` 查询，游标分页，条目带 `ref` 与 `image_count`）、`purchase_get_plan`（按 `ref` 或 `query` 查看详情，多条匹配返回带 `ref` 的候选，详情返回带展示地址 `url` 的 `images`）、`purchase_lookup_material_code`（按编码 / 名称 / 型号查找候选并给出匹配理由）、`purchase_search_records`、`purchase_get_record`（按 `ref` 或 `query` 查看详情，详情返回带展示地址 `url` 的 `images`）、`purchase_search_templates`。 |
| 申购工具（写） | `purchase_create_plan`、`purchase_update_plan`、`purchase_transfer_plans`（`refs` 列表，支持 `dry_run` 预检，返回 ready / blocked，存在阻塞项时整批不执行）、`purchase_update_record`；要求权限 `purchase:write`，修改类工具必须传 `ref` 与最新 `version`（乐观锁）。 |
| 台账工具（读） | `ledger_get_workbench`（台账/标签概况与最近台账）、`ledger_search_tags`（按关键字/上级路径/层级查标签完整路径）、`ledger_search_items`（按关键字、标签路径与节点层级查询，默认只查叶子，游标分页）、`ledger_get_item`（`ref` 或 `query` 查看详情，返回图片元数据、`image_ref` 与展示地址 `url`）；要求 `ledger:read`。台账工具返回标签完整路径（如「配电柜 / 低压柜 / 抽屉柜」），不返回标签 id 或文件 id 字段。 |
| 台账工具（写） | `ledger_create_item`（可选 `parent_ref` 指定所属台账）、`ledger_update_item`（`fields` 局部修改 + `clear_fields` 显式清空（含 `parent` 解除所属台账）+ `parent_ref` 调整所属台账 + `add_tags` / `remove_tags` 按路径增删，不整表覆盖；`fields` 只放要改的标量字段，清空必须走 `clear_fields`）、`ledger_create_tag`、`ledger_add_item_image`（`data_base64` 或受控 `source_url` 二选一）、`ledger_remove_item_image`、`ledger_reorder_item_images`；要求 `ledger:write`。图片操作使用绑定台账的 `image_ref` 并与台账版本一起校验，不会修改其他字段或标签。 |
| AI 输出约定 | 工具不返回也不接受数据库内部 id（不在结果、错误详情或 `suggested_next` 参数中出现 `id` / `line_id` / `plan_ids` / `purchase_request_id` / `tag_ids` / `file_id`）：每条计划 / 记录 / 台账由 `service/agent` 签发限时签名引用 `ref`（载荷含实体类型、内部 id、所属项目与过期时间，用从 `APP_JWT_SECRET` 派生的密钥做 HMAC-SHA256 签名，有效期 30 分钟），台账图片用绑定台账的 `image_ref`，模型原样传回即可精确定位（避免按名称 / 型号匹配产生歧义），修改 / 转入只用 `ref` / `refs` + `version`；`ref` / `image_ref` 被篡改、跨类型或跨项目返回 `REF_INVALID`，过期返回 `REF_EXPIRED`，`suggested_next` 引导重新查询获取新引用；按 `query` 模糊查找多条时返回 `PLAN_AMBIGUOUS` / `RECORD_AMBIGUOUS` / `ITEM_AMBIGUOUS` 与带 `ref` 的候选。列表默认 `limit=10`（上限 50），用不透明 `cursor` / `next_cursor` 翻页；台账默认 `limit=10`、标签搜索默认 30；结果含 `summary` 与 `suggested_next`。台账更新缺省字段保持原值，清空只能通过 `clear_fields`，标签通过路径增删，图片增删排序单独工具处理。申购计划 / 记录详情与台账详情的 `images` 含公开只读展示地址 `url`（`/api/v1/files/images/<file_id>`，客户端按当前后端线路解析）供模型用 `![说明](url)` 做 Markdown 富文本图片展示；图片仍不返回 `file_id` 字段，台账图片的增删排序继续使用 `image_ref`。工具错误返回脱离外层包装的 JSON 错误对象 `{code, message, details, suggested_next}` 给模型用于修正参数：`PLAN_AMBIGUOUS` / `RECORD_AMBIGUOUS` / `ITEM_AMBIGUOUS` 带候选列表，`REF_INVALID` / `REF_EXPIRED` 提示重新查询，`VERSION_CONFLICT` 带 `current_version` 与 `ref`，`TRANSFER_BLOCKED` 带 `blocked` 列表与修复动作；会话轨迹只记录工具名、状态与耗时，不保存、不返回、不在界面展示原始报错文本。 |
| 权限与启停 | `ListVisibleTools` 只返回调用者有权限且未被管理员停用的工具；`ExecuteTool` 依次校验工具存在（`TOOL_NOT_FOUND`）、权限（`PERMISSION_DENIED`）、启停（`TOOL_DISABLED`）、项目（`PROJECT_REQUIRED`），失败统一翻译为 `ToolError`（业务错误保留原错误码，未预期错误隐藏细节为 `TOOL_EXECUTION_FAILED`）。停用配置存 `system_setting` 的 `agent_tool_settings`（JSON `disabled_tools`、`version`），默认全部启用，只有系统管理员可通过 `PATCH /api/v1/agent/tools/{tool_name}` 带版本号启停（乐观锁冲突 409 `VERSION_CONFLICT`）；停用配置通过 Redis 版本化缓存读取，保存提交后立即失效；停用后 MCP `tools/list` 隐藏该工具、`tools/call` 拒绝，站内智能体也不再把它交给模型。工具清单、权限键与智能体绑定范围都在代码侧固定，管理端不能新增、删除或修改工具。 |
| 默认值与边界 | `purchase_search_plans` 的 bucket 口径：`active` 正常（缺省）、`uncoded` 正常且无编码、`ready_to_transfer` 正常且已编码、`deferred` 暂不申购、`archived` 已归档（仅系统管理员）、`all` 全部可见状态；非系统管理员不能查询 / 查看已归档计划（`ARCHIVED_PURCHASE_PLAN_FORBIDDEN`）。`purchase_create_plan` 缺省 `plan_date=今天`、`status=正常`、`urgency=正常`、`demand_department=HXNI 检修维护部`；`purchase_transfer_plans` 缺省 `purchase_date=今天`、`status=已申购`、`refs` 1~200 条；仅状态正常且已编码的计划可转入，阻塞码包括 `MATERIAL_CODE_REQUIRED`、`PLAN_NOT_TRANSFERABLE`、`PLAN_NOT_FOUND`；`ref` 无效 / 过期在预检和写入前直接返回 `REF_INVALID` / `REF_EXPIRED`。 |
| 智能体配置 | 智能体定义在代码侧固定（`server/internal/service/agent/profiles.go` 的 `builtinProfiles`）：「申购助手」（id 1，绑定申购模块工具，启用工具）、「聊天小伙伴」（id 2，关闭全部业务工具）与「台账查询助手」（id 3，只绑定台账只读工具 `ledger_get_workbench`、`ledger_search_tags`、`ledger_search_items`、`ledger_get_item`，`ReadOnlyTools`）；名称、说明、系统提示词与可用工具范围均不可在管理端修改。启停状态存 `system_setting` 的 `agent_profile_settings`（JSON `disabled_profiles`、`version`，未列出即启用），系统管理员通过 `PATCH /api/v1/agent/agents/{agent_id}` 提交 `{enabled, version}` 启停（乐观锁）；不再提供新建、修改或删除接口。已停用或提示词为空的智能体不可用于对话（`AGENT_UNAVAILABLE`）；站内对话按会话所属智能体的工具范围与当前账号权限 / 全局启停过滤后交给模型（`VisibleToolsForProfile`），无工具智能体不提供工具、也不要求账号有可见工具，有工具智能体过滤后为空返回 403。可用性需模型接口已配置、所选智能体可用，开启工具时还需至少一个可见工具。`GET /api/v1/agent/agents` 返回全部智能体（`tools_enabled` / `tool_count` / `usable`，`system_prompt` 仅系统管理员可见）与全局 `llm_configured` / 默认智能体可用工具数量 `tool_count`；`GET /api/v1/agent/profile` 仅保留为默认可用智能体的兼容概要。能力目录与配置读取接口（agents / tools / prompt-templates）允许 `ai:use` 或 `system:admin`，启停写操作要求 `system:admin`；`/agent/profile`、会话接口与 `/agent/ws` 首帧鉴权要求 `ai:use`。网页业务侧栏只保留 `SparklesOutline` 星芒图标的「智能体」单入口（按 `ai:use` 显示），能力管理页面位于管理端「智能体能力」分组下的三个独立页面（`/admin/agent-tools`、`/admin/agent-prompts`、`/admin/agent-agents`）。 |
| 提示词模板 | 模板清单在代码侧固定（`server/internal/service/agent/capabilities.go` 的 `builtinPromptTemplates`）：名称、标题、说明、正文、参数与权限键都不可在管理端修改；启停状态存 `system_setting` 的 `agent_prompt_template_settings`（JSON `disabled_prompt_templates`、`version`，未列出即启用），系统管理员通过 `PATCH /api/v1/agent/prompt-templates/{prompt_name}` 提交 `{enabled, version}` 启停（乐观锁）；不再提供新建、修改、删除与 `/render` 接口。列表按权限键标记 `allowed`，非管理员看不到未授权或停用项的正文。模板渲染只做文本替换，供 MCP `prompts/get` 使用（内置智能体不读取提示词模板）。管理端「智能体能力」不再提供「资源」功能，MCP 也不再声明 `resources` 能力。 |
| 会话与消息 | 表 `agent_conversation`（全局，按 `user_id` 归属，`agent_profile_id` 保存代码侧智能体固定 id（无外键），历史会话为空或指向已不存在的智能体时在读取 / 首次对话时回退默认可用智能体；`agent_id` 仅为历史数据与回滚保留的占位值，`title`、`archived_at`、`created_at`、`updated_at`）与 `agent_message`（全局，`conversation_id`、`turn_id`、`seq`、`role=user / assistant`、`content`、`status=COMPLETE / FAILED / INTERRUPTED`、`error_message`、`tool_trace` JSON、`created_at`）；均归 `agent` 模块。会话只允许本人访问（他人会话按 `NOT_FOUND` 处理），删除会话级联删除消息；标题取自首条用户消息（空白折叠，超过 30 字加省略号）。会话读写返回所属智能体的 `agent_id` / `agent_name`，每轮对话按会话绑定的智能体提示词构造系统上下文并在轮次开始前校验其仍可用。会话列表按 `archived=false`（默认）/`true` 分组；`PATCH /agent/conversations/{id}` 归档只写 `archived_at`，取消归档同时刷新 `updated_at`；已归档会话不可发送新消息（`CONVERSATION_ARCHIVED`）。后台任务每日凌晨 1 点（北京时间）将超过 3 天未更新的未归档会话自动归档，并删除归档超过 7 天的会话。 |
| 微信 Bot（ClawBot） | 表 `agent_bot_binding`（全局，每个用户每个渠道一条：`provider=wechat_clawbot`、`status=ACTIVE / EXPIRED`、`bot_id`、`external_user_id`（渠道侧绑定者，只接受该发送者）、`base_url`、`token_enc`（Fernet 密文、接口不回显）、`cursor` 游标、`last_error`、`last_active_at`、`version`）与 `agent_bot_chat`（全局，`(binding_id, chat_key)` 唯一 → `conversation_id`，会话删除级联）；均归 `agent` 模块。绑定走腾讯 iLink Bot API（协议细节对齐 `@tencent-weixin/openclaw-weixin` / `wong2/weixin-agent-sdk`：每个请求带 `base_info` 与 `iLink-App-*` 头，POST 另带 `AuthorizationType` / `X-WECHAT-UIN`，GET 只带公共头）：`POST /agent/wechat-bot/qr-sessions` 申请二维码（`bot_type=3`，只在已有 ACTIVE 绑定时回传本地 token 供微信判断「已绑定」；服务端用 `go-qrcode` 渲染成 PNG data URL），前端立即长轮询 `GET .../qr-sessions/{id}`（服务端最多挂 35 秒，返回 wait / scaned / need_verifycode / confirmed / expired），`scaned_but_redirect` 时改用 `https://<redirect_host>` 继续轮询；`need_verifycode` 时先 `POST .../verify` 提交手机上的配对数字，连续输错 3 次或二维码过期 / 被封锁时自动换一张新二维码（最多 3 次，响应里的 `qrcode_image` / `content_url` 携带新码）；confirmed 的凭证（`bot_token` / `ilink_bot_id` / `ilink_user_id` / `baseurl`）在状态响应顶层，加密入库后通知后台任务。后台任务为每个 ACTIVE 绑定起一个 `getupdates` 长轮询（按上游 `longpolling_timeout_ms` 设客户端超时，缺省 35 秒，超时按空批次处理；Redis 锁 `lock:agent-bot-binding:<id>` 保证多实例只轮询一次，游标落库续传），忽略机器人自己的消息（`message_type=2` 或 `from_user_id` 等于 `bot_id`）与生成中的分段帧，只接受绑定者本人微信的消息：`/help`、`/status`、`/clear`（`/new`）、`/agent [序号|名称]` 直接回复且不进入模型；普通文字（引用消息时在正文前补 `[引用: …]`）按 `turn_id=wechat-<binding_id>-<message_id>` 幂等跑一轮智能体（项目上下文用默认项目），处理期间每 10 秒续期「正在输入」，最终文本先去掉 `<think>…</think>` 思考过程（`SplitThinkContent`，规则与网页端折叠一致；会话里仍保留完整内容）再折成纯文本（去 Markdown 标记、链接拆成标题 + 地址、表格按单元格铺开）后按 1200 字分片回复，缺少 `context_token` 的消息不回复；图片 / 文件 / 视频只提示不支持，语音转写文字可用；`ret=-14` 标记 `EXPIRED` 等待重新扫码。 |
| 管理接口 | `GET/DELETE /api/v1/agent/wechat-bot`、`POST /api/v1/agent/wechat-bot/qr-sessions`、`GET /api/v1/agent/wechat-bot/qr-sessions/{session_id}`（长轮询）、`POST /api/v1/agent/wechat-bot/qr-sessions/{session_id}/verify`（当前用户自己的微信 Bot 绑定与解绑）；`GET /api/v1/agent/profile`（兼容默认智能体概要）；`GET /api/v1/agent/agents`、`PATCH /api/v1/agent/agents/{agent_id}`（仅启停，写只允许系统管理员）；`GET /api/v1/agent/tools`（登录用户读取工具目录、当前账号 `allowed` 与全局 `version`）；`PATCH /api/v1/agent/tools/{tool_name}`（系统管理员，`{enabled, version}`）；`GET /api/v1/agent/prompt-templates`、`PATCH /api/v1/agent/prompt-templates/{prompt_name}`（仅启停，写只允许系统管理员）；`GET/POST /api/v1/agent/conversations`（分页；新建身体可省略，缺省用默认可用智能体，可选 `{agent_id}` 绑定指定智能体，需模型已配置 201 或 503 `AGENT_NOT_CONFIGURED`，智能体不可用 400 `AGENT_UNAVAILABLE`）；`GET/DELETE /api/v1/agent/conversations/{conversation_id}`；`GET /api/v1/agent/ws`（WebSocket 升级握手；`Origin` 按 CORS 白名单校验，首帧 `auth` 鉴权并校验 `ai:use` 权限位，可选 `project_id` 回退默认项目）。以上接口均要求 `ai:use` 权限位。 |
| 流式对话（WebSocket） | 连接后 5 秒内首帧 `{"type":"auth","token"}`；通过后返回 `ready`（`protocol`、实际工具项目 `project_id`，无可用项目时省略），之后客户端发 `turn.start`（`turn_id` 1-64 位 ASCII、`conversation_id`、`content` 1-8000 字）、`turn.cancel`、`ping`。每次 `turn.start` 前检查令牌是否过期；单连接同一时间只运行一个回合（第二个返回 `turn.rejected` + `RESOURCE_BUSY`），处理前获取会话级 Redis 租约（`lock:agent-conversation:<id>`，自动续期，锁丢失会取消本轮）。服务端返回 `turn.started`，随后以 `turn.event` 包装 `delta`（`{text}`）、`tool`（`{id,name,title,status:running / done / error,duration_ms?,error?}`）、`error`（`{code,message}`）、`done`（`{conversation_id,message_id,status}`）；回合开始前校验失败为 `turn.rejected`（连接保持），鉴权 / 协议级错误为 `error` 后关闭。`turn.cancel` 或断连取消生成并落库 `INTERRUPTED`，连接仍可写时推送 `error` + `done`；客户端每 20 秒 `ping`，服务端 60 秒无帧关闭连接。 |
| 运行时与限制 | 模型配置仅来自环境变量 `APP_AGENT_LLM_ENABLED` / `APP_AGENT_LLM_BASE_URL` / `APP_AGENT_LLM_API_KEY` / `APP_AGENT_LLM_MODEL`（OpenAI 兼容 `/chat/completions` 流式接口 + tools，管理端不可改、不落库）；启用时三项必填，否则启动失败。一次对话最多进行 6 轮工具调用（超出报 `AGENT_TOOL_ROUNDS_EXCEEDED`），历史仅带最近 24 条消息且每条截断 8000 字，只把 `COMPLETE` 且有正文的助手消息送入模型；每次工具调用使用独立短事务执行（`ExecuteTool`），用户消息、助手消息与中断状态也各用独立短事务保存（不跨模型流式响应持有长事务）。`turn_id` 即幂等键：已完成 / 失败的同一 `turn_id` 直接重放已保存的轨迹与文本，用户消息已写入但助手消息未完成时返回 `REQUEST_IN_PROGRESS` / `RESOURCE_BUSY`。 |
| 一致性测试 | `internal/api/mcp/docs_test.go` 校验本小节与下方「MCP 服务」小节：注册表中的每个工具名（21 个）出现在 MCP 小节、含「工具能力」与 `service` 说明、不再出现已移除的通用接口调用工具，且 MCP 链接只带 `token`、不带 `project_id` 参数；`service/agent` 的 Go 测试校验工具数量 / 名称唯一 / 元数据与 Schema / 权限键合法 / 智能体可用性校验与模板渲染；黑盒测试 `tests/integration/test_mcp.py` 覆盖 AI 工作流（工作台、阶段查询、详情解析、预检、写入与可行动错误）并断言工具输出不含内部 id、支持 `ref` 精确编辑且篡改 `ref` 返回 `REF_INVALID`；`tests/integration/test_agent.py` 用本地模型桩与 WebSocket 客户端验证流式文本、工具调用、智能体配置与选择、取消中断、并发拒绝、持久化、重放、鉴权与用户隔离；`tests/integration/test_agent_wechat_bot.py` 用本地 iLink 桩验证扫码绑定 / 配对数字 / 凭证加密不回显 / 微信消息中继 / 命令 / 解绑 / 过期与权限隔离。 |

#### MCP 服务（`server/internal/api/mcp`）
| 项 | 内容 |
| --- | --- |
| 职责与传输 | `api/mcp` 只负责 Streamable HTTP 传输、接口令牌认证与项目解析；`tools/list` / `tools/call` 直接使用 `service/agent` 的工具能力注册表（不再维护 OpenAPI 操作目录、字段中文名或通用接口调用层）。传输为**无状态 JSON** 模式：只接受 `POST`（`GET` / `DELETE` 返回 405，不提供 SSE 流与会话），`Content-Type` 必须是 `application/json`，`Accept` 需含 `application/json` 或 `*/*`；响应为 JSON，支持 JSON-RPC 批量请求，纯通知返回 202；请求体上限 16 MB；协议版本 `2024-11-05` / `2025-03-26` / `2025-06-18` / `2025-11-25`；`serverInfo.name` 为 `spare-parts-management`、version `2.0.0`。 |
| 认证 | 取 `?token=`、`X-API-Token` 或 `Authorization: Bearer`，经 `auth.FindUserByAPIToken` 命中启用用户；无效时返回 `401` + `{"code":"INVALID_TOKEN", ...}`。 |
| 项目上下文 | 链接只带 `?token=`，固定的默认项目作为项目上下文（不读取 `project_id` 参数）；申购工具使用该项目的项目上下文，`purchase_get_workbench` 返回当前用户、项目名称与项目来源；台账工具是全局数据，不读取项目上下文。 |
| 工具（申购读） | `purchase_get_workbench`、`purchase_search_plans`（`bucket` 业务阶段）、`purchase_get_plan`（`ref` 或 `query`）、`purchase_lookup_material_code`、`purchase_search_records`、`purchase_get_record`（`ref` 或 `query`）、`purchase_search_templates`；要求 `purchase:read`。 |
| 工具（申购写） | `purchase_create_plan`、`purchase_update_plan`、`purchase_transfer_plans`（`refs` 列表，支持 `dry_run` 预检）、`purchase_update_record`；要求 `purchase:write`；修改类工具用 `ref` 精确定位、用参数里的 `version` 做乐观锁。 |
| 工具（台账读） | `ledger_get_workbench`、`ledger_search_tags`、`ledger_search_items`、`ledger_get_item`；要求 `ledger:read`；全局数据，不要求申购项目上下文。 |
| 工具（台账写） | `ledger_create_item`、`ledger_update_item`、`ledger_create_tag`、`ledger_add_item_image`、`ledger_remove_item_image`、`ledger_reorder_item_images`；要求 `ledger:write`；修改只传变更字段，清空走 `clear_fields`，标签按路径增删，图片用 `image_ref` 与最新 `version`。 |
| 提示词模板 | `initialize.capabilities` 只声明工具与 `prompts`（不提供 `resources`）；`prompts/list` 返回启用且有权限的代码侧固定模板，`prompts/get` 校验参数并渲染为一条用户消息；停用、无权限或不存在的模板不会出现在列表，读取时按协议返回错误。 |
| 调用行为 | 工具直接调用业务 service（不经过 HTTP / Gin 中间件）；`initialize.instructions` 引导先调 `purchase_get_workbench` 或 `ledger_get_workbench`、用 `bucket` 表达查询意图、后续用结果里的限时签名 `ref` 精确定位并配合 `version`（`ref` 原样传回、篡改返回 `REF_INVALID`、过期返回 `REF_EXPIRED`），台账修改只传变更字段并用 `clear_fields` 显式清空，标签按路径增删，图片用 `image_ref` 操作；工具不返回也不接受数据库内部 id，写操作只在用户明确要求时执行。工具成功时返回紧凑 JSON 文本与 `structuredContent`；失败时 `isError: true` 且文本为 JSON 错误对象（`code` / `message` / `details` / `suggested_next`），不再带 `Error executing tool ...` 前缀；权限不足或管理员停用的工具不会出现在 `tools/list`，直接调用也会被拒绝。工具注解同时输出 `readOnlyHint` / `destructiveHint` / `idempotentHint`。 |
| 一致性测试 | `internal/api/mcp` 的 Go 测试校验注册表与 `toolDefinition`（名称 / 标题 / 描述 / `inputSchema` / `annotations` / `outputSchema`）一致；`docs_test.go` 校验本节列出注册表全部 21 个工具名、含「工具能力」与 `service` 说明、不描述已移除的通用接口调用工具，并校验 MCP 链接只带 `token`、不带 `project_id`；改工具、提示词协议或启停配置时同步本小节。 |
#### 健康检查与接口文档
| 项 | 内容 |
| --- | --- |
| `GET /health` | 不在契约内；5 秒超时先 `SELECT 1`，再 PING Redis；两者都成功返回 `{"status":"ok"}`；数据库失败返回 `503 DATABASE_UNAVAILABLE`，Redis 失败返回 `503 CACHE_UNAVAILABLE`；不写访问日志 |
| 容器健康检查 | `/app/server healthcheck` 子命令请求 `http://127.0.0.1:$APP_PORT/health`（3 秒超时），200 返回 0，否则 1 |
| Swagger / OpenAPI | Swagger UI 在 `/api/docs`（页面从 jsDelivr 加载 swagger-ui-dist），OpenAPI JSON 在 `/api/v1/openapi.json`，内容即内嵌契约转成的 JSON（版本号取契约 `info.version`） |
| 契约文件 | `docs/openapi.yaml` 是**手工维护**的唯一来源：改接口时先改契约，再 `make sync-openapi` 把它复制到 `server/internal/openapi/openapi.yaml`（`go:embed` 内嵌）；`TestEmbeddedSpecMatchesDocs` 校验两份一致。示例数据由 `server/scripts/openapi_examples.py` 补齐，前端类型由契约生成 |
| 路由一致性 | `internal/app` 的 `TestRoutesMatchOpenAPIContract` 校验契约里的每个操作都有 Gin 路由、且没有契约外的 `/api/v1` 业务路由（MCP、`openapi.json` 与 `/__test__` 除外） |
| 错误响应声明 | 契约里各操作统一声明 `400/401/403/409/422` 使用 `ApiError` 结构 |
#### 测试与 CI
| 层次 | 内容 |
| --- | --- |
| 静态检查 | `gofmt -l .`（应无输出）、`go vet ./...` |
| Go 单元测试 | `go test ./...`：中间件、健康检查与未知路由、契约 / 路由一致性、MCP / 工具能力注册表与文档一致性、各 service 的纯逻辑（Excel 渲染、导入解析、图片重编码、附件保留期、Webhook 等）；少数需要 PostgreSQL 的用例默认连本机 `em_go_test` 库（可用 `GO_TEST_DATABASE_URL` 覆盖，CI 指向服务容器），连不上时跳过 |
| 黑盒契约测试 | `server/tools/run_contract_tests.sh`：重建本地 PostgreSQL 测试库（导入 `init.sql`）→ 清空独立 Redis 库（`APP_REDIS_URL` 默认 `redis://127.0.0.1:6379/1`）→ 编译并启动 Go 服务（独立上传 / 日志目录，`APP_DISABLE_WORKERS=1`、`APP_TEST_HOOKS=1`）→ 运行 `server/tests/` 下的 pytest 用例，通过 HTTP 调用服务并直连同一数据库校验落库结果；`PGHOST` / `PGPORT` / `PGUSER` / `PGPASSWORD` 可覆盖连接 |
| CI | PR 阶段只跑测试：`api-test.yml`（PostgreSQL 16 + Redis 7 服务容器 + 静态检查 + `go test ./...` + 黑盒契约测试）、`contract-check.yml`（契约与内嵌副本、路由一致，前端生成类型未漂移与类型检查）、`e2e-simulation.yml`（编译后端连真实 PostgreSQL + Redis 跑 `server/scripts/e2e_simulation.py` 模拟用户操作）、`web-test.yml`（前端 lint + vitest）、`miniprogram-test.yml`（小程序检查 + 页面逻辑冒烟）；合并后由 `deploy.yml` 构建并发布（网页端产物只构建一次，复用到 Cloudflare Workers 与 `:web` 镜像；服务端镜像推送 ghcr.io；演示与站点发布 gh-pages），不再重复跑测试 |
#### Docker 与部署
| 项 | 内容（`server/Dockerfile`、`docker-compose.yml`） |
| --- | --- |
| 构建阶段 | `golang:1.26-alpine`，`CGO_ENABLED=0`、`-trimpath`，先 `go mod download` 再 `go build -ldflags="-s -w" -o /out/server ./cmd/server`（构建上下文是 `server/` 自身） |
| 运行阶段 | `alpine:3.22` + `ca-certificates`、`tzdata`，非 root 用户 `app`；`WORKDIR /app`，复制二进制 `/app/server` 与 `templates/` 到 `/app/templates`，创建 `/app/data/uploads`、`/app/data/preview-cache`、`/app/data/logs` |
| 环境与构建参数 | `ENV APP_BASE_DIR=/app`、`APP_TEMPLATE_DIR=/app/templates`、`APP_UPLOAD_DIR=/app/data/uploads`、`APP_PREVIEW_CACHE_DIR=/app/data/preview-cache`、`APP_LOG_DIR=/app/data/logs`；`ARG BUILD_TIME` / `ARG GIT_SHA` → `APP_BUILD_TIME` / `APP_GIT_SHA` |
| 端口/启动 | `EXPOSE 8000`；`ENTRYPOINT ["/app/server"]`；`HEALTHCHECK` 执行 `/app/server healthcheck`（15s 间隔、5s 超时、10s 起始宽限、10 次重试） |
| compose 后端 | 镜像 `ghcr.io/sakana-1314/electrical-manager:server`，端口 `${BACKEND_PORT:-8000}:8000`，卷 `uploads:/app/data/uploads`、`preview-cache:/app/data/preview-cache`、`logs:/app/data/logs`，`depends_on: redis: service_healthy`，健康检查 `["CMD", "/app/server", "healthcheck"]`（15s 间隔，30s 起始宽限） |
| compose Redis | `redis:7-alpine`，`--appendonly yes --maxmemory 256mb --maxmemory-policy volatile-lru`，卷 `redis-data:/data`，仅在 `1panel-network` 内暴露（不映射主机端口） |
| compose 前端 | 镜像 `ghcr.io/sakana-1314/electrical-manager:web`，端口 `${FRONTEND_PORT:-8080}:80`，`depends_on: backend: service_healthy` |
| 网络 | 外部网络 `1panel-network` |
运行时依赖全部编译进二进制，镜像内不需要 Go 工具链；依赖清单见 `server/go.mod`。

</TabsContent>

</Tabs>

</TabsContent>

<TabsContent id="miniprogram">

原生微信小程序（WXML / WXSS / CommonJS JS），组件库 TDesign Mini Program，通过 `wx.login` 静默登录后使用。

### 页面构成（`miniprogram/app.json`：主包 9 页 + 8 个分包）

页面按功能分组拆成独立分包（目录风格统一为：`packages/<组>/pages/<页面>/<页面>`）。
主包只保留启动与扫码直达页——物资小程序码固定指向 `pages/outbound/outbound`、网页登录码固定指向
`pages/web-login/web-login`（见 `server/internal/service/miniprogram/wechat.go`），已打印的历史码依赖
这两个路径，因此不挪分包；分包页面的启动 / 回跳路径 `/packages/<组>/pages/...` 由绑定页与
`utils/navigation.js` 统一放行。主包装有**完整的 TDesign 组件库**：上传脚本用 `ci.packNpm` 构建后
**不做组件裁剪**（按 `usingComponents` 裁剪会漏掉组件 JS 的 import 依赖，`t-picker` 曾因此真机加载失败），
并校验主包 ≤ 2048KB（当前约 1.72MB）。静态资源不在代码包里：分享卡片图等放在网页前端
`https://electrical.yangrucheng.top/miniprogram/`（仓库 `web/public/miniprogram/`），由 `utils/assets.js` 拼地址引用。进入网页版由小程序的 `pages/web-open/web-open` 用 `<web-view>` 加载（需在小程序后台把网页端域名配置为业务域名），不再唤起中转小程序；公开分享查看由独立页面 `pages/share/share` 用 `<web-view>` 加载公开分享页，不等待登录态。

| 包 | 页面 |
| --- | --- |
| 主包 `pages/` | `pages/home/home`（首页）、`pages/bind/bind`（绑定，回跳中转）、`pages/web-login/web-login`（网页扫码登录确认）、`pages/web-open/web-open`（进入网页版，小程序内 `web-view`）、`pages/share/share`（公开分享查看，小程序内 `web-view`）、`pages/profile/profile`（个人信息）、`pages/outbound/outbound`（扫码出库）、`pages/outbound-success/outbound-success`、`pages/registration-closed/registration-closed` |
| `packages/warehouse` | 二级库库存（Pro / Lite 同页，`source=pro|lite`）、物资详情、物资档案、物资表单、扫码入库、出入库记录 |
| `packages/procurement` | 申购计划 / 计划详情、申购记录 / 记录详情、物料编码 / 编码详情、该物料的申购记录 |
| `packages/ledger` | 台账查看、台账详情 |
| `packages/hazard` | 隐患管理、隐患详情、隐患登记 |
| `packages/warehouse`（华星） | 华星总库存、华星库存详情（与二级库同分包） |
| `packages/tools` | 水印相机、水印设置 |
| `packages/agent` | 智能体：首页左下角 AI 入口只在持有 `ai:use` 权限位时显示，直接进入页面也会在无权限时只展示无权限提示（不请求智能体接口）；会话历史入口在导航栏右侧（文字「历史」），顶部横向切换管理端配置的可用智能体（历史会话自动切回所属智能体），支持历史会话 / 新建 / 删除、流式 Markdown 回答（`t-chat-markdown`，包含图片：工具结果中的 `/api/v1/files/images/` 地址按当前接口线路解析）、工具轨迹与 `<think>` 思考过程（流式生成时自动展开最后一条回复，回答结束后自动收起；历史消息默认折叠；失败只显示失败状态，不展示原始报错）、停止生成、语音输入（`WechatSI` 插件 `0.3.10` 的 `getRecordRecognitionManager`，结果追加到输入框）；界面保持简洁、不渲染说明/提示文案、头像或状态图标（模板只提供给 MCP prompts），不显示/不切换项目；`utils/agentSocket.js` 复用网页端 WebSocket 协议（首帧 `auth`、`turn.start` / `turn.cancel` / `ping`）；`app.json` 配置 `WechatSI` 插件，拒绝麦克风权限时提供 `open-type="openSetting"` 入口 |

公共组件有 `material-summary-card`（物资摘要卡）、`filter-panel`（列表页搜索 + 筛选面板）与 `copy-text`（字段值虚线下划线，点击写入剪贴板并提示「已复制」；只用于下方分组卡片里需要复制的标识类字段值——编码 / 单号 / 子项号 / 位号 / 合同号 / 船号 / 追溯号 / 电话 / 型号规格，空值与占位符不渲染，头图内不使用，其余字段为普通 `user-select` 文本）；顶部头图（首页品牌头图、绑定页品牌面板、个人信息身份卡、详情页摘要卡、物资摘要卡）统一复用 `app.wxss` 的 `.detail-hero` 底座，明暗两档的渐变与柔光色由 `theme.wxss` 的 `--td-brand-strong-gradient` / `--td-hero-glow-*` / `--td-hero-sheen` 分别配置，`.detail-hero::before` / `::after` 提供柔光漂移与流光扫过动画。工具层在 `utils/`：`auth.js`（登录与建档）、`request.js`（请求、弱网重试、项目查询参数与图片上传、静默重登）、`project.js`（当前项目：列表、默认项目兜底与切换）、`features.js`（权限位与功能可见性）、`material.js`（物资 uuid 与幂等键）、`inventory.js`、`hazard.js`（隐患展示装饰与逾期判定）、`filters.js`（筛选值的归一 / 生效判定 / 相等比较）、`display.js`（字段展示值清洗：空串与单一 `-` / `\` 等占位符视为空）、`purchase.js`（申购记录卡片的日期 / 数量 / 状态色展示装饰）、`navigation.js`、`share.js`（分享链接的搜索 / 筛选参数编解码）、`assets.js`（网页前端静态资源地址）、`utils/agentSocket.js`（智能体 WebSocket 客户端）、`utils/agentThink.js`（拆分 `<think>` 思考内容）、`i18n.agent.js`（智能体双语文案）、`i18n.js`。后端地址来自 `config/index.js` 的 `apiBaseUrl`。

### 列表页筛选面板（`components/filter-panel`）

筛选维度一多，常驻的 `t-dropdown-menu` 会把首屏挤满，所以列表页统一改用共享组件：收起态只有一行「搜索 + 筛选按钮（带已选数量）」，点开是底部弹层；单选分区平铺胶囊，多选分区是下拉框（展开为带勾选的选项列表，触发框内文字回显已选值）。

| 项 | 实现 |
| --- | --- |
| 组件契约 | props：`keyword` / `placeholder` / `fieldDefs`（`[{ key, label, placeholder }]`）/ `fieldValues`（`{ [fieldKey]: value }`）/ `sections` / `active`；events：`search`（`{ value }`）、`change`（`{ values, fields }`） |
| 分区类型 | `kind` 取 `single` / `multi` / `range` / `dateRange`：单选用 `selectOption`（再点一次取消）；多选为下拉框 + 复选列表（`toggleMultiSection` 展开 / 收起，`toggleOption` 切换，点「全部」清空，触发框内文字回显已选值，不用 tag / 胶囊代替选中）；数值区间与日期区间写进 `{ from, to }` |
| 分字段搜索 | **多字段组合（AND）**：`fieldDefs` 里的每个字段渲染成一个输入框，页面把已填的字段放进 `fieldValues`。`buildFieldQuery` 把每个非空字段映射到它自己的请求参数，多个字段同时发；收起态搜索框只发 `keyword`（综合搜索），两条通道独立叠加；面板内不放辅助说明小字（tips） |
| 草稿与生效 | 面板里改的值只进草稿，点「确定」才发 `change`；「重置」则清空草稿**并立即发 `change`**（清空即生效，否则收起后角标还挂着已清掉的条件）。`visible` 为真时外部 `active` / `fieldValues` 变化不覆盖草稿 |
| 收起态 | 只有「搜索 + 筛选按钮」，**不渲染已选条件胶囊**（重复信息，且吃掉一行高度）；`activeCount` 只用于按钮角标，具体条件在面板里看与改 |
| 角标计数 | 由 `countValue()` 按「值里真有内容」判断：空串 / 空数组 / 空区间都是 0。**不按分区 `kind` 分支**——`kind` 是页面传入的元数据，漏传会退化成单选，而多选默认值 `[]` 在 JS 里是 truthy，会让没有任何筛选时也显示徽标 |
| 选项来源 | 固定枚举在页面内置；自由文本来自各页 `filter-options`。分享值不在候选里时由页面 `buildSection()` 补一项 |
| 选项加载失败 | 页面把 `optionsFailed` 传给组件，面板顶部显示一行可点重试的提示并发 `retryoptions`；页面只需重拉选项（`onRetryOptions` → `loadFilterOptions`），不重新登录、不重查列表。**不弹 toast**：列表可用，弹错误提示会让人以为整页坏了且无重试入口。`check.js` 会拦住对这一行为的回退 |
| 页面侧 | 各页维护 `filters` / `fieldConditions` / `filtered`，`onFilterChange` 用 `utils/filters.js` 的 `normalizeFilters` / `hasActiveFilter` 归一；`sameFilters` 为真时直接返回，不重复请求 |
| 请求拼装 | `utils/filters.js` 统一把状态换算成参数：`buildSearchQuery`（综合 → `keyword`）、`buildFieldQuery`（每个非空字段落到自己的参数，多字段 AND）、`buildFilterQuery`（多选 `\|` 连接、区间拆 `from` / `to`）、`buildFieldShare` / `readFieldShare`（分享往返） |
| 日期区间 | 用 `t-date-time-picker`（`mode="date"`、`auto-close`），取消 / 点遮罩 / 确认都绑定 `close` 复位 `datePickerVisible`（兜底也监听 `cancel`），避免 picker 关闭后状态仍为可见、再次点按打不开；`popup-props` 抬高选择器面板与遮罩层级 |
| Lite 数据源 | 入口带 `source=lite`（或只有 `lite:read` 的旧链接按权限兜底）时库存页走 Lite 接口：`filterSections` 为空，组件退化为纯搜索栏（不显示筛选按钮与已选条件）；同时持有 Pro 权限时也能从「二级库 Lite」入口进入该数据源 |

### 分享带搜索 / 筛选（`utils/share.js`）

列表页转发给同事时，把当前的搜索词与筛选值一并写进分享 `path`：对方点开分享卡片，**已注册直接落到同一份筛选结果**；未注册则先走绑定页，注册完由 `redirect` 回跳到同一份结果（`buildRedirectQuery(buildSharePath(route, shared))`）。

| 环节 | 实现 |
| --- | --- |
| 写 | 各页重写 `sharePath()`，用 `buildSharePath(route, params)` 拼 query：空值 / `null` / `undefined` 一律省略，其余逐个 `encodeURIComponent`（中文与 `&` `=` `#` 都不会破坏结构） |
| 读 | 小程序 `onLoad(options)` 的 query **不会自动解码**，统一走 `readShareParams(options, SHARE_PARAMS)`：按白名单 key 取值并解码，对已解码 / 含裸 `%` 的值做兜底，不抛错 |
| 携带范围 | 各页的 `SHARE_PARAMS` 与网页端筛选项一一对应：申购计划 `keyword`/`searchField`/`urgency`/`category`/`actualDemandPerson`/`purchaseResponsible`/`demandDepartment`/`subitemNo`/`name`/`modelSpec`/`materialCode`/`planDateFrom`/`planDateTo`；申购记录再加 `traceNo`/`purchaseOrderNo`/`usage`；隐患 `keyword`/`searchField`/`status`/`level`/`rectifyPerson`/`overdue`/`hazardTypeId`/`hazardUnitId`/`inspectionDateFrom`/`inspectionDateTo`；二级库库存 `source`/`keyword`/`searchField`/`stockStatus`/`stockQtyFrom`/`stockQtyTo`/`name`/`modelSpec`；华星总库存 `keyword`/`searchField`/`purchaseDepartment`/`purchaser`/`name`/`modelSpec`/`materialCode`/`inboundFrom`/`inboundTo`；物料编码 `keyword`/`searchField`/`name`/`modelSpec`/`materialCode`；台账 `keyword`/`tagId` |
| 回填时机 | 带筛选的页面先 `loadFilterOptions()` 再回填——面板要靠选项才能把当前值解析成文案，早于选项写入会显示成原值 |
| 值已不在候选项 | 页面 `buildSection()` 把缺失值补成一项，避免面板看不到「筛了什么」而列表其实仍在过滤 |
| 固定枚举 | 隐患状态 / 等级、库存状态是固定档位，用 `isAllowedShareValue()` 校验，非法值直接忽略（不能凭空造出选项）；「仅逾期」只接受 `overdue` |
| 精简数据源 | 精简数据源下没有库存状态筛选，既不分享该参数，也忽略外部传入值 |

### 界面外观（明 / 暗）

三档语义与网页端一致：`auto`（自动，跟随系统，默认）、`light`、`dark`；档位按本机存在 storage（`miniProgramThemeMode`），不落库、不产生请求，入口在首页「个人信息」弹窗的「外观」一行（收起态显示当前档位），点击后弹出 `t-picker` + `t-picker-item` 滚轮选择器（确认才写入本机偏好）。

| 层 | 实现 |
| --- | --- |
| 原生外观 | `app.json` 开启 `darkmode` 并指定 `themeLocation`，窗口与导航栏颜色以 `@变量` 引用 `theme.json` 的 light / dark 调色板；自动档由此跟随系统 |
| 主题运行时 | `utils/theme.js` 把档位解析成实际外观（`auto` 读 `wx.getAppBaseInfo().theme`，取不到回落 `wx.getSystemInfoSync().theme`），系统切换由单个 `wx.onThemeChange` 广播给已绑定页面；页面统一 `Page(withTheme({…}))` 接入，`withTheme` 注入 `themeMode` / `theme` / `themeClass` 并在 `onLoad`、`onShow`、`onUnload` 完成应用与订阅 |
| 样式令牌 | `app.wxss` 中浅色令牌定义在 `page`，深色同名覆盖在 `.theme-dark`（由 `themeClass` 加到页面根节点）；`page, .theme-dark` 把 TDesign 的 `--td-*` 语义令牌桥接到 `--app-*`，两个作用域共用一套声明 |
| 显式档覆盖系统 | 导航栏与窗口底色由 `wx.setNavigationBarColor` / `wx.setBackgroundColor` 按解析结果纠正；软键盘、原生选择器弹层等系统级外观仍跟随系统 |

不使用 `@media (prefers-color-scheme)` 切换主题（媒体查询只跟随系统，与显式档并存会互相覆盖），也不引入 `tdesign-miniprogram` 自带的 `common/style/theme/*` 媒体查询主题；页面样式只引用令牌，颜色字面量只允许出现在 `app.wxss` 的令牌定义里，以上均由 `node scripts/check.js` 校验。

### 当前项目（申购筛选条件）

只有申购计划 / 申购记录按项目归属，项目是这两类列表的普通筛选条件（筛选面板首项为「全部项目」，默认 `all` 跨全部项目）。小程序不提供全局项目切换条或顶部 `project-switcher`；仓库 / 隐患 / 台账 / 工作 / 检修作业 / 智能体 / 个人信息 / 组织架构都使用全局数据，物料编码库 / 价格 / 周期计划模板也是全局数据。智能体连接只静默沿用当前项目作为申购工具上下文（缺省回退默认项目）。

| 项 | 实现 |
| --- | --- |
| 列表来源 | `GET /projects`（统一访问令牌鉴权，返回全部项目含停用项，前端只展示启用项作为筛选选项） |
| 存储 | storage 键 `currentProjectId`，用于未显式指定项目的申购请求兜底；本机修改不影响网页端 |
| 查询参数 | `utils/request.js` 只给申购计划 / 记录 / 记录同步请求注入当前项目（调用方显式传 `project_id` 时以调用方为准，列表默认传 `all`）；全局接口不注入 |
| 筛选入口 | 申购计划 / 申购记录筛选面板的 `project` 分区（`kind: single`，首项「全部项目」`value: 'all'`（列表请求默认传 `all`））；切换项目时重拉筛选选项 |
| 失效恢复 | 显式筛选或详情请求返回 `PROJECT_DISABLED` / `PROJECT_NOT_FOUND` 时，由页面提示并重置筛选为全部项目；自动注入的请求会清掉旧缓存并重试一次 |

### 登录与建档

```mermaid
sequenceDiagram
    participant U as 小程序用户
    participant App as 小程序
    participant API as 服务端
    participant DB as PostgreSQL
    U->>App: 打开小程序
    App->>App: wx.login 取 code（附 wx.getAccountInfoSync 的 AppID）
    App->>API: 静默登录（auth=false，不参与重登重试）
    API->>API: 按 AppID 选择对应小程序的 AppSecret，换取 OpenID
    API->>DB: 查 OpenID 绑定关系
    alt 已绑定
        API-->>App: access_token + refresh_token + 用户档案（每次刷新最近使用时间；与密码登录统一令牌）
    else 未绑定
        API-->>App: registration_token（10 分钟有效）+ requires_profile
        App->>U: 跳「绑定」页并提示提交姓名、选择所属组织
        U->>App: 选择所属组织（默认预选默认组织）并提交姓名
        App->>API: 用 registration_token 读取组织列表（/organizations），再完成注册绑定（/auth/registration）
        API->>DB: 新建用户档案与 OpenID 映射（organization_id 未指定时落默认组织）
        API-->>App: access_token + refresh_token + 用户档案，回到原页面
    else 注册已关闭
        API-->>App: MINI_PROGRAM_REGISTRATION_DISABLED
        App->>U: 跳「注册已关闭」页
    end
```

微信 openid 与姓名的绑定关系只在用户提交姓名与所属组织后建立；同一人的网页账号与微信账号可由管理员合并，合并后权限与 openid 归到同一账号。

### 扫一扫（物资码与网页登录码）

首页「扫一扫」是所有扫码类操作的统一入口，**不按权限隐藏**：只操作二级库 Lite 的用户也要用它确认网页登录。扫码结果先按小程序码的页面路径区分类型，再分流：

```mermaid
flowchart TD
    A["首页「扫一扫」<br/>所有已登录用户都展示"] --> B["解析扫码结果<br/>先认页面路径，再解析 scene"]
    B --> C{"小程序码页面"}
    C -- "pages/web-login/web-login" --> D["网页登录确认页<br/>scene = 登录会话 id"]
    C -- "含物资 uuid（pages/outbound/outbound 等）" --> E["解析物资 uuid（兼容带连字符与旧参数）"]
    C -- "其它" --> K["提示未识别的二维码"]
    E --> F{"持有 warehouse:write？"}
    F -- "是" --> G["进入出库页：数量、用途、子项号"]
    F -- "否" --> H{"持有 warehouse:read？"}
    H -- "是" --> I["物资详情页（只读）"]
    H -- "否" --> J["提示无二级库 Pro 权限"]
    G --> L["生成一次幂等键 client_request_id<br/>（提交重试复用，成功后作废）"]
    L --> M["提交出库"]
    M --> N{"服务端结果"}
    N -- "成功" --> O["出库成功页：物资、数量、剩余库存"]
    N -- "幂等键被不同物资复用" --> P["提示冲突，重新发起"]
    N -- "鉴权失效" --> Q["静默重登后重试（见下）"]
```

两种小程序码的 `scene` 都是 32 位十六进制（登录码是会话 UUID、物资码是物资 UUID），物资 UUID 可能正好满足紧凑 UUID 的版本位规则，所以**必须先按页面路径判定登录码**，否则登录码会被误认成物资 UUID。

出库必须填写用途；来源标记为小程序，领用人取当前小程序用户姓名并随流水保存快照。出库是二级库 Pro 能力：扫到物资码后只有 `warehouse:write` 的用户会进入出库页，只有 `warehouse:read` 时进入只读的物资详情页。

### 隐患管理（登记与跟进）

```mermaid
flowchart TD
    A["首页「隐患管理」入口"] --> B{"hazard:read"}
    B -- "无" --> B1["不展示入口"]
    B -- "有" --> C["隐患列表<br/>搜索检查区域或隐患描述"]
    C --> D["筛选面板：整改状态、隐患等级、整改员工、仅逾期"]
    C --> E["点开详情：登记信息 + 整改前/后图片"]
    B -- "同时有 hazard:write" --> F["登记隐患：区域、日期、描述、责任单位、类型、整改前图片"]
    F --> G["生成一次幂等键 client_request_id<br/>（弱网重试复用，重复提交不新增）"]
    G --> H["提交登记"]
    E --> I["跟进整改：整改状态、整改员工、备注、整改后图片"]
    I --> J["带 version 提交，冲突时提示刷新"]
```

- 列表与网页端共用 `/api/v1/hazards`：关键字统一匹配检查区域 / 隐患描述 / 建议 / 备注 / 检查人员 / 责任人，筛选项（整改员工 + 启用中的责任单位 + 隐患类型）来自统一 `/api/v1/hazards/filter-options`。
- 登记时检查人员缺省为当前登录用户姓名（网页端与小程序一致），责任人仍由所选责任单位带出快照；`client_request_id` 是幂等键，重复提交返回同一条隐患而不是新增。
- 跟进走与网页端同一个更新接口：状态是普通可编辑字段，`version` 为乐观锁，提交旧版本会被拒（`VERSION_CONFLICT`）。
- 图片上传走统一 `POST /api/v1/files/images`，与网页端共用同一套存储与去重规则，附件管理按两张关联表统计引用次数。
- 隐患类型与责任单位只在小程序里选择，维护仍在网页端。

### 工作管理（任务列表与只读详情）

```mermaid
flowchart TD
    A["首页「工作管理」入口"] --> B{"work:read"}
    B -- "无" --> B1["不展示入口"]
    B -- "有" --> C["任务列表<br/>开始时间倒序，没有开始时间的排最后"]
    C --> D["筛选面板：标签（多选，命中任意一个）、完成状态（未完成 / 已完成）"]
    C --> E["点开详情：任务名、步骤、起止时间、责任人、完成度、标签、备注、图片"]
```

- 分包 `packages/work` 两个页面：列表（`work-tasks`）、详情（`work-task-detail`）；小程序端不提供新增 / 编辑 / 删除任务能力（原 `work-task-form` 已移除），任务维护统一在网页端完成。列表卡片的完成度进度条连同百分比占数据区宽度的 2/3，右侧留白；详情页顶部复用统一的 `.detail-hero` 摘要卡，下方为「任务信息」分组卡（标签收成 `标签` 字段，不再单独成卡）与图片附件卡，与其它详情页字段行样式一致。
- 接口与网页端完全统一：`/api/v1/work/tasks`（列表）、`/api/v1/work/tasks/{task_id}`（详情）、`/api/v1/work/tags`（标签候选），共用 `internal/service/work` 与同一套 SQL / 校验。
- 筛选口径与网页端一致：关键字跨任务名 / 步骤 / 责任人 / 备注 / 标签，`tags` 以英文逗号串传、命中任意一个即可，完成状态以 `progress >= 100` 判定；标签候选与列表刷新共用 `utils/request.js` 的短时缓存。
- 权限位：读取走 `work:read`；`utils/features.js` 的入口表用 `workTasks: 'work:read'`。写权限 `work:write` 仅在网页端生效，小程序端不再展示任何写入口。
- 列表页不提供分享（分享入口收口在详情页），但旧分享链接的 `keyword` / `tags` / `status` 仍按白名单解析并回填；未注册用户经 `redirect` 绑定后回到同一份筛选结果。
- 详情页分享图由后端按 id 实时渲染顶部摘要卡（`GET /api/v1/<模块>/.../{id}/share-image`，PNG、`Cache-Control: no-store`，仅路径 id 参数）：`service/sharecard` 用内嵌 Noto Sans SC 字体按 5:4 生成卡片，小程序 `utils/shareCard.js` 带登录令牌下载并缓存本地文件后作为 `onShareAppMessage.imageUrl`，未就绪时用兜底 Logo + 限时 promise，不使用默认截屏；接口要求与详情相同的读权限（报修单仍按本人 / 全部权限校验）。

### 检修作业（报修 / 接单 / 统计）

```mermaid
flowchart TD
    A["首页「报修 / 接单 / 统计」入口"] --> B{"repair:read"}
    B -- "有" --> C["报修：我的报修列表 + 报修登记 / 编辑"]
    B -- "同时有 repair:read_all" --> D["接单：默认待接单、报修时间正序"]
    B -- "同时有 repair:read_all" --> E["统计：5 个概览 + 全量明细"]
    C --> C1{"repair:create"}
    C1 -- "有" --> C2["报修登记（新建）"]
    C1 -- "无" --> C3["只看列表"]
    C --> F["详情：报修信息 / 报修图片"]
    D --> G{"repair:write_all"}
    G -- "有" --> H["行内接单 / 详情接单 / 完成检修"]
    F --> I["报修人 + repair:write：待接单可编辑 / 撤销"]
    F --> J["报修人（或 write_all）在待验收时填写验收结果"]
```

- 分包 `packages/repair` 六个页面：报修（`repair-report`）、接单（`repair-accept`）、统计（`repair-stats`）、详情（`repair-detail`）、报修登记 / 编辑（`repair-form`）、完成检修（`repair-complete`）。报修登记（新建）按 `repair:create` 展示入口，编辑已有报修按 `repair:write`。首页三个入口按权限位显示：`repair:read` 显示报修，`repair:read_all` 额外显示接单与统计。报修列表固定传 `mine=true`（只看自己提交的单，read_all 账号也一样），全部工单在接单 / 统计页。
- **直接复用网页端同款接口**，不新增小程序专用端点：列表 / 登记 / 编辑 / 接单 / 完成 / 验收 / 撤销 / 统计走 `/api/v1/repairs*`，报修单位候选走 `/api/v1/organizations`，报修 / 完工图片上传走 `/api/v1/files/images`（`uploadImage` 的 `file` 字段）。小程序与网页端共用同一套登录态令牌（`access` + `refresh`，同一用户、同一权限位；401 时先 refresh，失败再微信静默重登），权限只看用户权限位；后端仍只有一套检修作业接口与 SQL。
- 状态流转与并发：待接单 →（接单）维修中 →（完成）待验收 →（报修人验收）已关闭，待接单可撤销；所有流转带 `version` 乐观锁，冲突提示刷新后重试。报修时间 / 完成时间 / 验收时间默认当前，提交时转成带时区 ISO（后端按 UTC 落库、按上海时区统计自然月）。
- 接单队列默认 `status=待接单`、`sort_asc=true`（最早报修优先）；持 `repair:write_all` 可在列表卡上直接接单（检修部门由后端落到当前用户所属组织），也可在详情弹层填写检修部门 / 车间 / 电话后接单。完成检修页处理办法必填，安全确认 6 项与完工图片随 `completion_image_ids` 提交。
- 权限位：`repair:read` 看自己的报修、`repair:create` 报修登记、`repair:write` 编辑 / 撤销 / 验收自己的报修；`repair:read_all` / `repair:write_all` 覆盖全部工单（创建与编辑互相独立）；小程序端 `utils/features.js` 的入口表用 `repairReport: 'repair:read'`、`repairAccept/repairStats: 'repair:read_all'`，深链进入无 `read_all` 的接单 / 统计页时给出无权限提示。
- 列表与详情都支持分享（分享链接带搜索词与状态 / 车间 / 日期筛选）；未注册用户经 `redirect` 绑定后回到同一份结果。

### 弱网自动重试与鉴权失效的静默重登（`utils/request.js`）

请求统一走 `utils/request.js`：单次 `timeout` 30s，瞬时失败自动重放，策略与网页端 `web/src/api/retry.ts` 同一套参数。

| 维度 | 规则 |
| --- | --- |
| 可重放 | 缺省所有方法都可重放：写请求自动带 `Idempotency-Key`（一次逻辑请求一个，重试复用），服务端按键去重；`retry: false` 关闭重试 |
| 触发条件 | 只重试网络类失败：`fail` 回调（断网、超时、连接被重置）或状态码 ∈ `408 / 502 / 503 / 504`；`429 / 500` 与业务 4xx 不重试 |
| 次数与节奏 | 首次 + 5 次重试（共 6 次尝试）；失败后 600ms 起、每次 ×1.5（600 / 900 / 1350 / 2025 / 3038ms，上限 5s） |
| 最坏耗时 | 单次 30s × 6 + 退避 ≈ 3.1 分钟；连接被快速拒绝时约 8 秒结束；第 2 次重试起 toast 提示「网络不稳定，正在重试」 |
| 重放方式 | 复用同一份 `options`（`data` 与 `Idempotency-Key` 不变），每次重新读取 token，重登后自动带上新凭证 |
| 图片上传 | `uploadImage`（`wx.uploadFile`）单次 120s 且不自动重放：包体大、慢，重发会重复建附件 |

鉴权失效单独走一次静默重登，不占用弱网重试额度（两者计数分开：`_attempt` 与 `_retried`）：

```mermaid
flowchart TD
    A["请求返回 401"] --> B{"请求需要鉴权且未显式带 token？"}
    B -- "否（登录/设置/绑定注册）" --> C["直接抛错"]
    B -- "是" --> D{"已有进行中的重登？"}
    D -- "是" --> E["复用同一个重登 Promise<br/>并发 401 只重登一次"]
    D -- "否" --> F["wx.login 静默重登"]
    E --> G
    F --> G{"重登结果"}
    G -- "需要补档案" --> H["跳绑定页，绑定后回跳原页面"]
    G -- "注册关闭" --> I["清空本地凭证<br/>跳「注册已关闭」页"]
    G -- "成功" --> J["用新凭证重放原请求"]
```

登录（`auth: false`）、绑定注册（显式 `token`）与写请求不参与自动重放：前者的一次性 `code` / `registration_token` 不能复用，后者的副作用由服务端幂等键决定。重试额度用尽后仍按原样抛错，页面提示与改造前一致。

### 权限位与功能可见性（`utils/features.js`）

```mermaid
flowchart LR
    U["登录会话：app_user.permissions"] --> R1["warehouse:read → 二级库 Pro 入口（库存 / 出入库记录）"]
    U --> R1b["lite:read → 二级库 Lite 入口（Excel 只读台账）"]
    U --> R2["purchase:read → 申购计划 / 记录"]
    U --> R3["huaxing:read / ledger:read / hazard:read / work:read / repair:read → 对应入口"]
    U --> R4["repair:read_all → 接单 / 统计入口"]
    U --> R5["ai:use → 首页 AI 入口 / 智能体页面"]
    U --> W1["warehouse:write → 扫到物资码进入出库确认"]
    U --> W2["hazard:write → 登记隐患、更新整改状态"]
    U --> W4["repair:write / repair:write_all → 报修登记、接单、完成、验收、撤销"]
```

功能是否展示与可写**只看权限位**：入口按对应模块的 `:read` 权限显示，写操作（出库、隐患登记 / 整改）按 `:write` 权限显示；首页「扫一扫」是例外，它是物资码与网页登录码的统一入口，所有已登录用户都展示。管理端与小程序端共用同一套权限，不再有 `*_mode` 功能开关，也没有公开运行模式端点。二级库 Pro 与二级库 Lite 是两套独立权限，**同时持有时首页两个入口都展示、两套数据都能进**：两个入口打开同一个库存页，用 `source=pro` / `source=lite` 决定数据源（`utils/features.js` 的 `resolveInventorySource`；没带 `source` 的旧链接按权限兜底优先 Pro），页面标题随数据源切换。出入库记录是 Pro 能力，入口挂在 Pro 库存页顶部操作条；扫码入库不放在库存页，入口在二级库管理页（`pages/stock-materials`，`warehouse:write` 可见）；Pro 列表卡左上角展示该物资的首次入库时间（统一 `/api/v1/warehouse/inventory/balances` 的 `first_inbound_at`，取最早一笔入库流水、排除冲销来源）。权限来自登录会话返回的 `permissions`（后端按位展开），后端数据接口按同一权限位鉴权。AI 入口同样只看 `ai:use`：首页不展示入口，无权限用户通过页面路径直接进入智能体页面时只显示无权限提示、不请求 `/agent/*`（后端接口也按同一权限位返回 403）。

### 构建与上传

- 依赖：`npm install` + 微信开发者工具「构建 npm」（TDesign 组件库）。
- 检查：`node scripts/check.js`；上传：`node scripts/upload.js`（`miniprogram-ci`）。
- CI 在 `miniprogram/` 变更时：PR 由 `miniprogram-test.yml` 做检查与冒烟测试；合并到 `main` 后由 `upload-miniprogram.yml` 上传开发版本，版本号取北京时间日期（如 `v2026.07.26`），版本描述取触发构建的 main 提交标题（squash 合并后即 PR 标题），同一版本依次上传到两个小程序；`AppID` 与上传私钥只存在于仓库 Secret，运行时由小程序上报自身 AppID，服务端据此选择对应 AppSecret。
- 请求合法域名需在小程序后台配置为 `apiBaseUrl` 的域名。

接口清单以[接口文档](/api)为准，库存与申购的数据模型见[数据模型](/dev-data-model)。

</TabsContent>

</Tabs>
