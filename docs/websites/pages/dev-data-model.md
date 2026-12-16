# 数据模型

PostgreSQL 16+，共 **45 张表**，结构出自 `docs/references/database/init.sql`（结构与种子数据的唯一来源，仓库不提交增量迁移脚本）。

```mermaid
flowchart LR
    SQL["init.sql<br/>结构与种子数据唯一来源"]
    GO["Go 表结构体<br/>server/internal/model/models_gen.go"]
    SQL <-->|"必须完全一致"| GO
    CHECK["Go 测试<br/>比对表、列与 NULL 约束"] -.->|守护| SQL
    CHECK -.->|守护| GO
```

<Tabs :tabs="[
  { id: 'terms', title: '术语表' },
  { id: 'conventions', title: '公共约定' },
  { id: 'project', title: '项目与数据隔离' },
  { id: 'relations', title: '表清单与域关系' },
  { id: 'basics', title: '基础与平台表' },
  { id: 'imports', title: '导入、分享与快照表' },
  { id: 'purchase', title: '申购单据与物资' },
  { id: 'balance', title: '余额、策略、模板与图片' },
  { id: 'stock', title: '记录行、流水行与备忘' },
  { id: 'constraints', title: '约束与种子数据' }
]">

<TabsContent id="terms">

| 术语 | 代码标识 | 定义 |
| --- | --- | --- |
| 二级库 | `stock_material` | 电气车间自管小库，物资档案不要求物料编码；每条记录有稳定 `uuid`（小程序码扫码用） |
| 默认用户权限 | `runtime_settings.default_permissions` | 新建用户 / 小程序新注册用户的默认权限位（BIGINT）：在高级设置里勾选，写权限自动带同模块读权限；未配置时默认二级库 Lite 只读 + 申购只读 + 华星总库存只读（8232） |
| Lite 库存表 | `lite_inventory` | 二级库 Lite 的独立库存表（`lite:read` / `lite:write` 权限位）：物资名称/型号规格/单位/数量/备注，全量替换导入，与二级库 Pro 并存、互不依赖 |
| 库存余额 / 库存流水 | `stock_balance.quantity`；`stock_operation` + `stock_operation_line` | 余额是查询加速数据，每物资一行，唯一合法写入口是流水重放（`service/inventory` 的 `replayMaterials`）；流水是出入库单据与明细，保存操作前后数量快照与物资快照，为审计依据 |
| 入库 / 出库 | `OperationType.INBOUND` / `OUTBOUND` | 两种流水类型；单号形如 `IN20260717000001` / `OUT...` |
| 冲销 | `SourceType.REVERSAL` + `reversal_of_id` | 以反向类型的新流水抵消原流水，按行记录 `remaining_qty`（剩余可冲数量），累计冲销不得超过原数量 |
| 初始化 / 小程序出库 | `SourceType.INITIALIZATION` / `SourceType.MINI_PROGRAM` | 初始化库存是首次建账入库（仍是正常入库流水，且只能是入库）；小程序出库落库时 `source_type` 记为 `MANUAL`，以 `mini_program_user_name_snapshot` 非空作为来源判据 |
| 安全库存 | `stock_replenishment_policy.minimum_qty` | 每物资一条策略，可单独启用；`enabled=false` 时不计入低库存，`CHECK (minimum_qty >= 0)` |
| 低库存 | `is_low_stock` | 查询时实时计算、不落库：`policy.enabled && current_qty <= minimum_qty`；只做仓库自身预警，不读取申购数据 |
| 申购计划 | `purchase_material` | 一条记录代表一次申购计划；`plan_no` 形如 `PLAN-20260717-001`，同日序号递增，上限 999；不再关联二级库物资 |
| 未编码物资 | `material_code IS NULL` | 无独立状态字段；未编码计划不能转入申购记录，也不能导出采购申请表 |
| 申购记录 | `purchase_request` + `purchase_request_line` | 一条记录行对应一个计划快照 + 采购跟踪字段；转入时把计划字段全部快照到行上 |
| 申购单号 / 追溯号 | `purchase_request.purchase_order_no` / `purchase_request_line.trace_no` | 申购单号是公司系统单据号，默认「申购 2026/7/17」，可编辑，整单同步按它分组；追溯号是外部平台查询键，同一追溯号可命中多行 |
| 子项号 | `subitem_no` | 自由文本，用于标识设备/系统子项，非唯一键 |
| 申购状态 | `purchase_request_line.status` | `VARCHAR(128)`，默认「已申购」；取值由数据决定（筛选项由 `purchase_status_options` 从库中 distinct 得出），同步时以平台数据为准、可进可退 |
| 计划状态 | `PurchasePlanStatus` | `NORMAL`（正常）/ `DEFERRED`（暂不申购）/ `ARCHIVED`（已归档）；仅系统管理员（`system:admin` 权限位）可查询/打开已归档计划 |
| 周期性计划 | `purchase_plan_template` | 计划模板，`generate` 时复制为当天的一条申购计划，模板本身不改动 |
| 编码库 / 物料价格 / 华星总库存 | `material_code_library` / `material_price` / `huaxing_inventory` | 均为 Excel 全量替换导入：编码库是公司编码参照表（用于编码存在性校验），物料价格按「货品编码 = 物料编码」挂单价、只在物料编码库页面展示，华星总库存是上游总库库存快照（仅查询） |
| 图片 / 附件与悬空文件 | `file_object` / orphan | 磁盘 `data/uploads/{uuid7}.png` + 元数据行；上传时统一转 PNG 并按 SHA-256 去重。大于 1MB 的图片另记原始字节摘要与中间片段窗口摘要（`source_sha256` / `source_probes`），供网页端上传前查重、命中即免重复上传。悬空文件指未被任何 `*_image` 关联表引用的记录、无记录的磁盘文件、缺失的磁盘文件，由系统管理员接口清理 |
| 分享链接 | `share_link` | 匿名公开页 `/share/{token}`，token 为 UUIDv7；可配置展示列与失效时间，`columns=NULL` 表示默认列（全部列去掉「状态」） |
| 导出 / 导入任务 | `excel_export_job` / `excel_import_job` | 同一状态机 `PENDING → RUNNING → SUCCEEDED/FAILED`；导出成功后文件保留 3 天、按 uuid 匿名下载；导入同类型同时只允许一个进行中任务（409 `IMPORT_IN_PROGRESS`），完成后删临时文件 |
| 扫码登录会话 | `service/qrlogin` | 网页端小程序扫码登录的临时会话：UUID 键，存在 Redis（5 分钟 TTL，多副本共享）；不建表、不落库，网页轮询确认后一次性取走登录令牌并删除会话 |
| 接口令牌 | `app_user.api_token_hash` / `api_token_enc` | 36 位令牌，SHA-256 哈希用于查找 + Fernet 密文用于界面回显；请求头 `X-API-Token` |
| 权限位 | `app_user.permissions` | `BIGINT` 位图，每一位对应一个权限点（`system:admin` + 各功能 `read/write`）；管理端与小程序端共用，功能是否展示与接口是否放行都按位判断，写权限自动包含同模块读权限。权限目录见 `server/internal/domain/permissions.go` |
| 领域事件 / Webhook 投递 / 业务事件日志 | `domain_event` / `webhook_delivery` / `business_event_log` | 领域事件是业务事务内写入的 outbox（dispatcher 异步投递）；`webhook_delivery` 是具体渠道的发送队列（最多 5 次尝试，退避 `1/5/15/60/180` 分钟），渠道地址 / 密钥 / 订阅事件来自服务端环境变量；后者记录库存流水创建/修改/冲销等动作的前后 JSON 快照与操作者（`common.LogEvent`） |
| MCP | `server/internal/api/mcp` | 两层工具：业务工具（`list_*` / `create_*` / `batch_update_*`，如 `list_purchase_plans` 默认「正常 + 未转入」、`list_work_overview` 默认本月，参数默认值与网页端一致），以及基础 / 高级工具 `get_current_user`（当前用户与项目）、`list_projects`（可用项目）、`find_api_operations`（接口目录）、`describe_api_operation`（接口参数与参数落位）与 `call_api_operation`（执行任意管理端接口，附件用 `file.content_base64`，带乐观锁的写操作用 `headers` 传 `If-Match`）；按接口令牌对应用户的权限位鉴权 |
| 隐患台账 / 整改闭环 | `hazard` | 现场隐患排查记录：登记（检查信息 + 责任单位 + 类型 + 整改前图片）→ 整改（整改员工 + 整改后图片 + 状态）→ 复查验收；责任人取自责任单位的快照，不随单位换人回写 |
| 隐患类型 | `hazard_type` | 一行一个「大类 + 小类」组合（如 `电气安全 / 电缆敷设不规范`），无父子层级；同一项目内同一组合唯一，隐患只引用行 id。隐患类型页把同一 `major` 的行按前端分组呈现为两级横向树，层级只存在于展示层。`init.sql` 预置 157 条组合（16 个大类）作为种子字典 |
| 责任单位 | `hazard_unit` | 单位与责任人一一对应；停用后不出现在登记下拉里，历史隐患仍保留名称与责任人快照 |
| 隐患登记幂等键 | `hazard.client_request_id` | 小程序登记隐患时生成一次、重试复用：重复提交返回同一条隐患而不是新增；网页端登记留空，因此「非空」也表示该条来自小程序 |
| 整改状态 / 隐患等级 | `HazardStatus` / `HazardLevel` | 状态三态：待整改 / 整改受阻 / 已整改；等级两档：一般隐患 / 重大隐患。逾期 = `due_date` 早于今天且状态非已整改（今天到期不算逾期） |
| 台账标签 | `ledger_tag` / `ledger.tag_ids` | 标签是自引用邻接表（`parent_id`，一级标签为 NULL），至多 3 层，同一层级下名称唯一；标签可改上级（PATCH 传 `parent_id`，`null` 即移为一级标签），改后整棵子树重新计入层级，超过 3 层或移入自身子孙下会被拒绝。台账记录的标签以英文逗号分隔的标签 id 存在 `ledger.tag_ids`（空串 = 未挂标签），读接口按 id 回填名称与完整层级路径。孤立标签 = 既无父节点又无子节点，树标签 = 有父或有子；按标签筛选时命中选中标签及其全部子孙标签 |

</TabsContent>

<TabsContent id="conventions">

### 类型与精度

```mermaid
flowchart LR
    subgraph Q["业务数量：DECIMAL(18,1)，最多 1 位小数"]
        Q1["出入库数量 / 剩余可冲量 / 前后数量快照"]
        Q2["物资库存余额"]
        Q3["计划数量 / 申购数量 / 最低库存"]
    end
    subgraph X["外部导入数量：DECIMAL(18,2)，保留原始精度"]
        X1["华星总库存"]
        X2["Lite 库存"]
    end
    subgraph D["时间：DATETIME(6)，UTC 语义"]
        D1["默认取当前时间；写入侧统一取 UTC 当前时刻"]
    end
```

### 审计列组合

`AuditMixin` 提供 `created_at`、`updated_at`（更新时自动刷新）与 `version`（乐观锁版本）；字段明细表不再重复列出审计列。

```mermaid
flowchart TD
    M["AuditMixin：创建时间 / 更新时间 / 乐观锁版本"]
    M --> A["id 自增 + 三个审计列<br/>用户、小程序用户、申购计划、计划模板、申购记录与记录行、二级库物资、出入库单据与明细行、备忘录、台账记录与标签"]
    M --> B["id 为 UUID 字符串 + 三个审计列<br/>文件对象"]
    M --> C["id + 创建与更新时间，无乐观锁版本<br/>导入任务、导出任务、分享链接、Webhook 投递"]
    M --> D["id + 创建时间，无更新时间与乐观锁版本<br/>物料编码库、物料价格、华星总库存、Lite 库存"]
    M --> E["无独立 id，主键即业务键<br/>安全库存策略：主键为物资，含完整审计列<br/>库存余额、系统设置：主键为物资 / 设置键，有更新时间与乐观锁版本"]
    M --> F["无 id、无审计列，主键 = 父级 + 文件<br/>九张图片关联表"]
    M --> G["只有 id 与业务时间<br/>业务事件日志"]
```

### 归属、删除与级联

```mermaid
flowchart TD
    R["数据生命周期"]
    R --> C["created_by 指向 app_user.id<br/>导入任务、导出任务、分享链接（可空）、备忘录（必填，随用户删除级联）"]
    R --> U["没有 updated_by 列"]
    R --> S["业务表没有软删除列：删除一律物理删除（唯一例外是 file_object.deleted_at，附件的软删标记：保留 7 天后第一个凌晨 2 点复查清除）"]
    R --> D["ON DELETE CASCADE：库存余额、安全库存策略、九张图片关联表随主表一并删除"]
```

</TabsContent>

<TabsContent id="project">

### 项目：只属于申购模块的隔离维度

只有**申购管理**区分项目：申购计划、申购记录、物料编码库、价格、分享链接、导入导出任务带 `project_id`；二级库、华星总库存、二级库 Lite、隐患、台账、工作管理都是全局数据。同一用户可访问全部项目，但同一时刻只处理一个项目下的申购数据（网页端在左下角用户菜单里切换，且只在申购页面显示；小程序在「个人信息」页里切换）。

```mermaid
erDiagram
    project ||--o{ purchase_material : "归属项目"
    project ||--o{ purchase_request : "归属项目"
    project ||--o{ material_code_library : "归属项目"
    project ||--o{ share_link : "归属项目"
```

| 列 | 类型 | 说明 |
| --- | --- | --- |
| `id` | `BIGSERIAL` | 自增主键，项目的唯一标识（内部使用，界面不外显） |
| `name` | `VARCHAR(128)` | 项目名称（唯一），界面与接口对外只用名称 |
| `enabled` | `BOOLEAN` | 停用后不能再被选为当前项目，数据仍保留 |
| `is_default` | `BOOLEAN` | 唯一默认项目：小程序 / MCP 未指定项目时兜底 |
| `remark` | `VARCHAR(500)` | 备注 |

项目没有编码字段：标识一律用自增 `id`（申购接口的 `?project_id=` 查询参数、小程序 / MCP 链接的 `project_id` 都是它），
人读的部分只有名称，因此名称不能重复（`uq_project_name`）。

默认项目不能停用、不能删除，也不能直接取消默认（把别的项目设为默认即可）；项目下已有申购数据时不能删除，只能停用。

### 项目域表（12 张）

`excel_import_job`、`excel_export_job`、`material_code_library`、`material_price`、`purchase_material`、`purchase_material_image`、`purchase_plan_template`、`purchase_plan_template_image`、`purchase_request`、`purchase_request_line`、`purchase_request_line_image`、`share_link`。

每张表都有 `project_id BIGINT NOT NULL` + 索引 + 外键 `fk_<表>_project_id_project`（`ON DELETE` 不级联：有申购数据的项目删不掉）。Go 侧清单登记在 `server/internal/model` 的 `ProjectScopedTables`，申购业务 SQL 显式按 `project_id` 过滤。`project` 表本身是全局表。

### 全局表（33 张，不隔离）

`project`、`app_user`、`third_party_account`、`system_setting`、`organization`、`file_object`、`memo`、`webhook_delivery`、`domain_event`、`push_channel`、`business_event_log`，以及原来的仓库 / 隐患 / 台账 / 工作表：`stock_material`、`stock_balance`、`stock_operation`、`stock_operation_line`、`stock_material_image`、`stock_replenishment_policy`、`huaxing_inventory`、`lite_inventory`、`hazard`、`hazard_unit`、`hazard_type`、`hazard_before_image`、`hazard_after_image`、`ledger`、`ledger_tag`、`ledger_image`、`ledger_tag_image`、`work_task`、`work_task_image`、`repair_order`、`repair_report_image`、`repair_completion_image`。

| 表 | 不隔离的原因 |
| --- | --- |
| `project` | 项目自身就是申购模块的隔离维度 |
| `app_user` | 用户与权限位属用户管理 |
| `third_party_account` | 三方身份是全局账号体系（一个用户可绑定多个微信账号） |
| `organization` | 组织架构是全车间共用的一棵树，用户归属与报修单都引用它 |
| `system_setting` | 系统配置类（高级设置：小程序注册开关、默认用户权限位） |
| `webhook_delivery` | 集成投递队列（环境变量渠道与管理端自定义渠道共用，`channel_id` 为空表示环境变量渠道） |
| `push_channel` | 管理端自定义推送渠道（WebHook URL / Secret 加密入库、读取回显；事件按渠道勾选） |
| `domain_event` | 领域事件 outbox：申购事件带可空 `project_id`，全局业务事件为空，由 dispatcher 异步投递 |
| `business_event_log` | 审计基础设施（同时承载系统配置事件与业务事件） |
| `file_object` | 全局附件池：按 `sha256` 全局去重、引用计数跨模块统计 |
| `memo` | 个人备忘录按创建人隔离，不随项目切换 |
| 仓库 / 隐患 / 台账 / 工作 / 检修表 | 全车间共用一份数据，不再按项目拆分 |

### 项目域唯一键

申购模块的编号 / 编码按项目生成，跨项目允许出现相同的业务键：

| 表 | 唯一键 |
| --- | --- |
| `material_code_library` | `uq_material_code_library_project_material_code` (`project_id`, `material_code`) |
| `material_price` | `uq_material_price_project_material_code` (`project_id`, `material_code`) |
| `purchase_material` | `uq_purchase_material_project_plan_no` (`project_id`, `plan_no`) |

`plan_no` 必须按项目唯一：计划号规则是「本项目当天最大号 + 1」，跨项目共用唯一键会撞号。

### 项目上下文从哪来

```mermaid
flowchart TD
    H["查询参数 ?project_id="] --> P["申购接口：缺失即 400 PROJECT_REQUIRED"]
    M["小程序：申购接口缺失时落默认项目"] --> D["默认项目 is_default"]
    MCP["MCP：申购操作请求头优先，缺省用默认项目"] --> D
    ANON["匿名分享页：按 share_link.project_id"] --> R["读取时切到该分享所属项目"]
    JOB["导入 / 导出后台任务：按任务行的 project_id"] --> R
    G["仓库 / 隐患 / 台账 / 工作接口"] --> ALL["不读取项目参数，直接读写全局数据"]
```

</TabsContent>

<TabsContent id="relations">

### 表清单（含 Go 结构体名）

表结构体全部定义在 `server/internal/model/models_gen.go`（同目录的 `cols.go` 放列清单辅助函数）。

| 表名 | Go 结构体（`model.<名称>`） | 中文含义 | 所属域 |
| --- | --- | --- | --- |
| `app_user` | `User` | 统一用户（网页端 + 小程序端共用；权限位图直接落 `permissions`；`organization_id` 指向组织树；`wechat_openid` 为过渡期兼容字段） | 用户 |
| `organization` | `Organization` | 组织架构树（一级组织 + 二级单位，至多 3 层；`is_default` 标记新用户默认归属） | 用户 |
| `third_party_account` | `ThirdPartyAccount` | 三方账号（一个用户可绑定多个；provider + app_id + openid 唯一） | 用户 |
| `system_setting` | `SystemSetting` | 系统设置键值表 | 系统配置 |
| `business_event_log` | `BusinessEventLog` | 业务事件日志（状态流转与数据快照） | 系统配置 |
| `domain_event` | `DomainEvent` | 领域事件 outbox（事件值、聚合、可空项目、载荷、投递状态） | 平台 |
| `webhook_delivery` | `WebhookDelivery` | Webhook 投递记录与重试状态（环境变量渠道或 `push_channel`） | Webhook |
| `push_channel` | `PushChannel` | 管理端自定义推送渠道（加密凭证、启用状态、订阅事件） | Webhook |
| `file_object` | `FileObject` | 文件对象元数据（图片等） | 文件 |
| `excel_import_job` | `ExcelImportJob` | Excel 导入任务 | 导入导出 |
| `excel_export_job` | `ExcelExportJob` | Excel 导出任务（`file_uuid` 为派生属性，无独立列） | 导入导出 |
| `material_code_library` | `MaterialCodeLibrary` | 物资编码库（编码 / 名称 / 型号对照） | 导入导出 |
| `material_price` | `MaterialPrice` | 物料价格（货品编码 → 物料编码 + 全成本单价-人民币） | 导入导出 |
| `share_link` | `ShareLink` | 匿名分享链接 | 分享 |
| `stock_material` | `StockMaterial` | 二级库物资 | 二级库（完整模式） |
| `stock_balance` | `StockBalance` | 物资库存余额 | 二级库（完整模式） |
| `stock_replenishment_policy` | `StockReplenishmentPolicy` | 安全库存策略（最低库存阈值，仅仓库预警） | 二级库（完整模式） |
| `stock_operation` | `StockOperation` | 出入库单据头 | 二级库（完整模式） |
| `stock_operation_line` | `StockOperationLine` | 出入库单据明细行 | 二级库（完整模式） |
| `stock_material_image` | `StockMaterialImage` | 二级库物资图片关联 | 二级库（完整模式） |
| `lite_inventory` | `LiteInventory` | 二级库 Lite 库存 | 二级库（精简模式） |
| `purchase_material` | `PurchaseMaterial` | 申购计划物资行 | 申购 |
| `purchase_material_image` | `PurchaseMaterialImage` | 申购计划图片关联 | 申购 |
| `purchase_plan_template` | `PurchasePlanTemplate` | 周期性申购计划模板 | 申购 |
| `purchase_plan_template_image` | `PurchasePlanTemplateImage` | 计划模板图片关联 | 申购 |
| `purchase_request` | `PurchaseRequest` | 申购记录头（订单 / 合同 / 船期等） | 申购 |
| `purchase_request_line` | `PurchaseRequestLine` | 申购记录物资行（含计划快照） | 申购 |
| `purchase_request_line_image` | `PurchaseRequestLineImage` | 申购记录行图片关联 | 申购 |
| `memo` | `Memo` | 个人备忘录 | 备忘 |
| `huaxing_inventory` | `HuaxingInventory` | 华兴库存（外部库存导入数据） | 华兴库存 |
| `hazard_unit` | `HazardUnit` | 隐患责任单位（单位与责任人一一对应） | 隐患管理 |
| `hazard_type` | `HazardType` | 隐患类型（一行一个「大类 + 小类」组合） | 隐患管理 |
| `hazard` | `Hazard` | 隐患台账主表（检查信息 + 责任人快照 + 整改状态） | 隐患管理 |
| `hazard_before_image` | `HazardBeforeImage` | 隐患「整改前」图片关联 | 隐患管理 |
| `hazard_after_image` | `HazardAfterImage` | 隐患「整改后」图片关联 | 隐患管理 |
| `ledger_tag` | `LedgerTag` | 台账标签节点（自引用邻接表，至多 3 层） | 台账管理 |
| `ledger_tag_image` | `LedgerTagImage` | 台账标签图片关联 | 台账管理 |
| `ledger` | `Ledger` | 台账记录（名称 / 型号 / 子项号 / 数量 / 单位 / 用途 / 备注 / 标签） | 台账管理 |
| `ledger_image` | `LedgerImage` | 台账记录图片关联 | 台账管理 |
| `work_task` | `WorkTask` | 工作任务（一行一个）：工作任务 / 事项或步骤 / 开始时间 / 完成时间 / 责任人 / 完成度 / 备注 / 标签 | 工作管理 |
| `work_task_image` | `WorkTaskImage` | 任务图片关联 | 工作管理 |
| `repair_order` | `RepairOrder` | 检修任务单（日常检修记录台账；状态机 + 报修 / 检修 / 验收信息与姓名快照） | 检修作业 |
| `repair_report_image` | `RepairReportImage` | 报修图片关联（每条任务单最多 9 张） | 检修作业 |
| `repair_completion_image` | `RepairCompletionImage` | 完工图片关联（每条任务单最多 9 张） | 检修作业 |

每个结构体旁有表名常量 `Table<名称>` 与列清单常量 `Cols<名称>`（SELECT 时直接拼接）；`file_uuid` 由 `schema.ExportFileUUID(file_path)` 在响应里派生，无独立列。

### 用户与身份

```mermaid
erDiagram
    organization ||--o{ app_user : "组织归属"
    organization ||--o{ organization : "上级 / 下级"
    app_user ||--o{ third_party_account : "绑定多个三方账号"
    app_user ||--o{ memo : "拥有备忘录"
    app_user ||--o{ share_link : "创建分享链接"
    app_user ||--o{ excel_import_job : "创建导入任务"
    app_user ||--o{ excel_export_job : "创建导出任务"
```

`organization` 是全局组织树（一级组织 + 二级单位，至多 3 层）：同级名称唯一用 `COALESCE(parent_id, 0)` 表达式唯一索引兜底；`is_default` 标记唯一的默认组织，新建用户与小程序首次注册未指定组织时落在默认组织（种子为一级组织「游客」）。`app_user.organization_id` 是必填归属，历史种子账号统一在「检修维护部」。

`app_user` 是网页端与小程序端共用的统一账号：不再有来源字段，任何账号都可以设置密码、接口令牌；权限是 `permissions` 字段里的 `BIGINT` 位图（不再有角色表与用户-角色关联表），接口令牌双列存储（查询用哈希 + 回显用密文）。三方身份拆到 `third_party_account`：同一用户可绑定多个微信小程序账号，`(provider, app_id, openid)` 唯一，登录按账号反查用户；`app_user.wechat_openid` 仅为旧库迁移与旧客户端的过渡字段，首次绑定仍会同步写入，但不再作为唯一身份来源。

### 二级库库存

```mermaid
erDiagram
    stock_material ||--|| stock_balance : "当前余额（逐行重放维护）"
    stock_material ||--|| stock_replenishment_policy : "安全库存（最低库存）"
    stock_material ||--o{ stock_material_image : "物资图片"
    stock_material ||--o{ stock_operation_line : "出入库明细"
    stock_operation ||--o{ stock_operation_line : "单据明细行"
    stock_operation ||--o{ stock_operation : "冲销原单"
    file_object ||--o{ stock_material_image : "被图片引用"
```

Lite 库存是独立表，与完整模式的物资、余额、流水没有外键关系。

### 申购与采购跟踪

```mermaid
erDiagram
    purchase_material ||--o{ purchase_material_image : "计划图片"
    purchase_material ||--o{ purchase_request_line : "转入申购记录（计划清理后置空）"
    purchase_plan_template ||--o{ purchase_plan_template_image : "模板图片"
    purchase_request ||--o{ purchase_request_line : "记录物料行"
    purchase_request_line ||--o{ purchase_request_line_image : "行图片"
    file_object ||--o{ purchase_material_image : "被图片引用"
    file_object ||--o{ purchase_plan_template_image : "被图片引用"
    file_object ||--o{ purchase_request_line_image : "被图片引用"
```

记录行保存计划快照，因此计划被每日清理任务删除后，采购跟踪字段仍然完整。

### 导入、文件与分享

```mermaid
erDiagram
    app_user ||--o{ excel_import_job : "创建导入任务"
    app_user ||--o{ excel_export_job : "创建导出任务"
    app_user ||--o{ share_link : "创建分享链接"
    file_object ||--o{ excel_export_job : "导出结果文件"
```

物料编码库、物料价格、华星总库存、Lite 库存四张表是各自模块的全量替换导入结果，没有外键（物料价格靠 `material_code` 弱关联编码库，不做外键约束）。

### Webhook、事件日志与设置

```mermaid
erDiagram
    business_event_log {
        VARCHAR business_type
        BIGINT business_id
    }
```

`business_event_log` 没有外键：`business_type` + `business_id` 弱关联任意业务表，仅靠实体索引检索。

### 隐患管理

```mermaid
erDiagram
    hazard_unit ||--o{ hazard : "责任单位（登记时快照责任人）"
    hazard_type ||--o{ hazard : "隐患类型（大类 + 小类）"
    hazard ||--o{ hazard_before_image : "整改前图片"
    hazard ||--o{ hazard_after_image : "整改后图片"
    file_object ||--o{ hazard_before_image : "图片对象"
    file_object ||--o{ hazard_after_image : "图片对象"
```

隐患的两张图片关联表与二级库/申购模块同一写法，因此附件管理的「被引用次数」把它们一并计入。

### 台账管理

```mermaid
erDiagram
    ledger_tag ||--o{ ledger_tag : "上级标签（自引用，至多 3 层）"
    ledger_tag ||--o{ ledger_tag_image : "标签图片"
    ledger ||--o{ ledger_image : "台账图片"
    file_object ||--o{ ledger_tag_image : "图片对象"
    file_object ||--o{ ledger_image : "图片对象"
```

台账记录与标签**没有关联表**：一条记录的标签是 `ledger.tag_ids` 里的逗号分隔标签 id（读接口另外回填名称与完整路径），因此 ER 图里两者之间没有连线，标签的引用计数也由服务端按字符串匹配统计——标签读模型回填 `item_count`（直接引用该标签的台账记录数，不含子标签的使用量）供标签管理页的节点徽标展示。`ledger_tag.parent_id` 的外键是 RESTRICT，删除父节点必须先删子节点；两张图片关联表沿用同一写法，附件管理的「被引用次数」同样把它们计入。

### 工作管理

```mermaid
erDiagram
    work_task ||--o{ work_task_image : "任务图片"
    file_object ||--o{ work_task_image : "图片对象"
```

工作管理**一行一个任务**，列与车间《任务详细计划》表一致：工作任务 / 事项或步骤 / 开始时间 / 完成时间 / 责任人 / 完成度 / 备注。责任人只是任务上的文本（可多人），没有人员表；标签是 `work_task.tags` 里的英文逗号分隔字符串，没有标签表；任务图片关联表沿用其它图片表的写法，附件管理的「被引用次数」同样把它计入。

### 检修作业

```mermaid
erDiagram
    organization ||--o{ repair_order : "报修车间"
    app_user ||--o{ repair_order : "报修人 / 检修负责人 / 验收人（可空）"
    repair_order ||--o{ repair_report_image : "报修图片"
    repair_order ||--o{ repair_completion_image : "完工图片"
    file_object ||--o{ repair_report_image : "图片对象"
    file_object ||--o{ repair_completion_image : "图片对象"
```

检修作业**一单一条记录**，字段与车间《日常检修记录台账》模板逐列对应：报修段（子项 / 设备 / 报修车间 / 报修人 / 故障描述 / 风险源 / 报修图片）、检修段（检修部门 / 负责人 / 接修时间 / 故障现象 / 原因 / 处理办法 / 结果 / 六项安全确认 / 完工图片）、验收段（验收结果 / 服务质量 / 验收人签字 / 验收时间）。报修人、检修负责人、验收人都存姓名快照并保留可空的用户外键（删除用户只置空外键，历史台账不丢）；任务单号按报修时间生成、唯一；状态机见[状态机](/dev-state-machines)。


</TabsContent>

<TabsContent id="basics">

### 字段明细：基础与平台表

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `app_user` | `id` | BIGSERIAL | 否 | 自增 | 主键 |
| `app_user` | `username` | VARCHAR(64) | 否 | 无 | 登录名，唯一（仅小程序注册、未设置密码的账号由 openid 派生 `wx_<hash>`） |
| `app_user` | `password_hash` | VARCHAR(255) | 否 | `''` | Argon2id 密码哈希（未设置密码的账号为空串，可改用微信扫码登录） |
| `app_user` | `api_token_hash` | VARCHAR(64) | 否 | `''` | 接口令牌 SHA-256，非空值唯一（部分唯一索引，未设置令牌的账号为空串），用于认证查找 |
| `app_user` | `api_token_enc` | VARCHAR(512) | 否 | `''` | 接口令牌 Fernet 密文，供读取接口解密回显 |
| `app_user` | `display_name` | VARCHAR(128) | 否 | 无 | 显示名称 |
| `app_user` | `department_name` | VARCHAR(128) | 否 | `''` | 部门单位（自由文本补充说明；小程序绑定仍在写） |
| `app_user` | `organization_id` | BIGINT UNSIGNED | 否 | 无 | 所属组织（组织架构树节点，外键 RESTRICT；新用户未指定时落默认组织） |
| `app_user` | `wechat_openid` | VARCHAR(128) | 是 | NULL | 过渡期兼容字段：旧库迁移与旧客户端回显；新身份以 `third_party_account` 为准 |
| `app_user` | `permissions` | BIGINT | 否 | `0` | 权限位图（按位判断）：bit0 系统管理、其余位为各功能读写（含二级库 Pro warehouse 与二级库 Lite lite 两套位，见 `PermissionCatalog`）；写权限自动包含同模块读权限 |
| `app_user` | `last_used_at` | TIMESTAMP | 是 | NULL | 最近登录时间（网页密码登录与小程序登录均刷新，不自增 version） |
| `app_user` | *索引 / 外键* | — | — | — | 索引 `pk_app_user(id)`；唯一 `uq_app_user_username(username)`；部分唯一索引 `uq_app_user_api_token_hash(api_token_hash) WHERE api_token_hash <> ''`、`uq_app_user_wechat_openid(wechat_openid) WHERE wechat_openid IS NOT NULL`；`ix_app_user_organization_id(organization_id)`；外键 `organization_id → organization.id`（RESTRICT） |
| `organization` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `organization` | `parent_id` | BIGINT UNSIGNED | 是 | NULL | 上级组织；NULL 为一级组织 |
| `organization` | `name` | VARCHAR(128) | 否 | 无 | 组织名称（同级唯一） |
| `organization` | `sort_order` | INT | 否 | `0` | 同级排序，小的在前 |
| `organization` | `is_default` | BOOLEAN | 否 | `FALSE` | 是否默认组织（唯一；新用户未指定组织时落在这里） |
| `organization` | `remark` | VARCHAR(500) | 是 | NULL | 备注 |
| `organization` | *索引 / 外键* | — | — | — | 索引 `pk_organization(id)`、`ix_organization_parent_id(parent_id)`；唯一表达式索引 `uq_organization_parent_name((COALESCE(parent_id, 0)), name)`（同级名称唯一，NULL 上级不会因 `NULLS DISTINCT` 漏判）；部分唯一索引 `uq_organization_default(is_default) WHERE is_default`；外键 `parent_id → organization.id`（RESTRICT） |
| `third_party_account` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `third_party_account` | `user_id` | BIGINT UNSIGNED | 否 | 无 | 所属用户，删除用户时级联删除 |
| `third_party_account` | `provider` | VARCHAR(32) | 否 | 无 | 三方平台，当前为 `wechat_miniprogram` |
| `third_party_account` | `app_id` | VARCHAR(64) | 否 | `''` | 三方应用实例（微信小程序 AppID）；空串表示旧库迁移的未知来源 |
| `third_party_account` | `openid` | VARCHAR(128) | 否 | 无 | 三方平台内用户标识 |
| `third_party_account` | `unionid` | VARCHAR(128) | 是 | NULL | 预留的开放平台 unionid |
| `third_party_account` | `display_name` | VARCHAR(128) | 否 | `''` | 三方昵称 / 备注，不替代用户真实姓名 |
| `third_party_account` | `last_used_at` | TIMESTAMP | 是 | NULL | 该账号最近登录时间（不递增 version） |
| `third_party_account` | *索引 / 外键* | — | — | — | 索引 `pk_third_party_account(id)`；唯一 `uq_third_party_account_provider_app_openid(provider, app_id, openid)`；`ix_third_party_account_user_id(user_id)`、`ix_third_party_account_provider_app_id(provider, app_id)`；外键 `user_id → app_user.id ON DELETE CASCADE` |
| `system_setting` | `setting_key` | VARCHAR(64) | 否 | 无 | 设置键，主键 |
| `system_setting` | `setting_value` | JSON | 否 | 无 | 设置值（JSON 文档） |
| `system_setting` | *索引 / 外键* | — | — | — | 索引 `pk_system_setting(setting_key)`；外键：无 |
| `business_event_log` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `business_event_log` | `business_type` | VARCHAR(64) | 否 | 无 | 业务类型标识 |
| `business_event_log` | `business_id` | BIGINT UNSIGNED | 否 | 无 | 业务主键（弱关联，无外键） |
| `business_event_log` | `action` | VARCHAR(64) | 否 | 无 | 动作标识 |
| `business_event_log` | `old_status` | VARCHAR(32) | 是 | NULL | 变更前状态 |
| `business_event_log` | `new_status` | VARCHAR(32) | 是 | NULL | 变更后状态 |
| `business_event_log` | `occurred_at` | DATETIME(6) | 否 | CURRENT_TIMESTAMP(6) | 事件发生时间 |
| `business_event_log` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `business_event_log` | `before_data` | JSON | 是 | NULL | 变更前数据快照 |
| `business_event_log` | `after_data` | JSON | 是 | NULL | 变更后数据快照 |
| `business_event_log` | *索引 / 外键* | — | — | — | 索引 `pk_business_event_log(id)`、`ix_business_event_entity(business_type, business_id, id)`；外键：无 |
| `webhook_delivery` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `webhook_delivery` | `event_id` | VARCHAR(36) | 否 | 无 | 事件 id（与 `platform` / `channel_id` 组合幂等） |
| `webhook_delivery` | `event_type` | ENUM（库存 / 用户 / 申购 / 隐患 / 台账 / 工作事件） | 否 | 无 | 事件类型，接口值为 `stock.outbound.created` 等（见领域事件目录） |
| `webhook_delivery` | `platform` | ENUM('FEISHU','DINGTALK') | 否 | 无 | 目标平台
| `webhook_delivery` | `channel_id` | BIGINT UNSIGNED | 是 | NULL | 管理端自定义渠道 id；环境变量渠道为空 |
| `webhook_delivery` | `payload` | JSON | 否 | 无 | 投递报文 |
| `webhook_delivery` | `status` | ENUM('PENDING','SENDING','SUCCEEDED','FAILED') | 否 | `'PENDING'` | 投递状态 |
| `webhook_delivery` | `attempts` | TINYINT UNSIGNED | 否 | 0 | 已尝试次数 |
| `webhook_delivery` | `next_retry_at` | DATETIME(6) | 否 | CURRENT_TIMESTAMP(6) | 下次重试时间 |
| `webhook_delivery` | `response_status` | INT | 是 | NULL | 响应 HTTP 状态码 |
| `webhook_delivery` | `response_excerpt` | VARCHAR(1000) | 是 | NULL | 响应摘录 |
| `webhook_delivery` | `last_error` | VARCHAR(1000) | 是 | NULL | 最近错误信息 |
| `webhook_delivery` | `delivered_at` | DATETIME(6) | 是 | NULL | 投递成功时间 |
| `webhook_delivery` | *索引 / 外键* | — | — | — | 索引 `pk_webhook_delivery(id)`；唯一索引 `uq_webhook_delivery_env_event_platform(event_id, platform) WHERE channel_id IS NULL`、`uq_webhook_delivery_channel_event_platform(event_id, platform, channel_id) WHERE channel_id IS NOT NULL`；`ix_webhook_delivery_pending(status, next_retry_at, id)`、`ix_webhook_delivery_channel_id(channel_id)`；外键 `channel_id → push_channel.id`（`ON DELETE CASCADE`） |
| `file_object` | `id` | VARCHAR(36) | 否 | 无 | 主键，UUID 字符串（`uuid7_string`） |
| `file_object` | `original_name` | VARCHAR(255) | 否 | 无 | 原始文件名 |
| `file_object` | `mime_type` | VARCHAR(32) | 否 | 无 | MIME 类型 |
| `file_object` | `size_bytes` | BIGINT UNSIGNED | 否 | 无 | 文件字节数 |
| `file_object` | `width` | INT | 否 | 无 | 图片宽度 |
| `file_object` | `height` | INT | 否 | 无 | 图片高度 |
| `file_object` | `sha256` | VARCHAR(64) | 否 | 无 | 内容哈希（非唯一索引） |
| `file_object` | `source_sha256` | VARCHAR(64) | 是 | NULL | 原始上传字节（重编码成 PNG 之前）的 SHA-256，供网页端「先提交摘要比对、命中免上传」查找；老数据与不超过 1MB 的图片为空，空值表示不参与前端查重 |
| `file_object` | `source_probes` | JSON | 是 | NULL | 中间片段挑战材料 `{"size": 原始字节数, "windows": [{"offset", "length", "sha256"}, …]}`：查重命中时服务端随机取一个窗口返回，客户端对本地同位置字节算出同样的摘要即证明持有相同文件；只留摘要不留原文 |
| `file_object` | `deleted_at` | DATETIME(6) | 是 | NULL | 软删除时间；非空表示待删除：保留 7 个完整自然日，到期后的第一个凌晨 2 点复查引用仍无引用才物理清除（保留期内可撤销） |
| `file_object` | *索引 / 外键* | — | — | — | 索引 `pk_file_object(id)`、`ix_file_object_sha256(sha256)`、`ix_file_object_source_sha256(source_sha256)`、`ix_file_object_deleted_at(deleted_at)`；外键：无（由各图片关联表引用本表） |

</TabsContent>

<TabsContent id="imports">

### 字段明细：导入、分享与快照表

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `excel_import_job` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `excel_import_job` | `import_type` | VARCHAR(32) | 否 | 无 | 导入类型标识 |
| `excel_import_job` | `status` | ENUM('PENDING','RUNNING','SUCCEEDED','FAILED') | 否 | `'PENDING'` | 任务状态 |
| `excel_import_job` | `original_filename` | VARCHAR(255) | 否 | 无 | 上传文件名 |
| `excel_import_job` | `file_path` | VARCHAR(500) | 否 | 无 | 上传文件落盘路径 |
| `excel_import_job` | `result` | JSON | 是 | NULL | 导入结果统计 |
| `excel_import_job` | `error_code` | VARCHAR(64) | 是 | NULL | 错误码 |
| `excel_import_job` | `error_message` | VARCHAR(1000) | 是 | NULL | 错误信息 |
| `excel_import_job` | `created_by` | BIGINT UNSIGNED | 是 | NULL | 创建人 |
| `excel_import_job` | `started_at` | DATETIME(6) | 是 | NULL | 开始执行时间 |
| `excel_import_job` | `finished_at` | DATETIME(6) | 是 | NULL | 结束时间 |
| `excel_import_job` | *索引 / 外键* | — | — | — | 索引 `pk_excel_import_job(id)`、`ix_excel_import_job_type_status(import_type, status, id)`；外键 `created_by → app_user.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `excel_export_job` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `excel_export_job` | `export_type` | VARCHAR(32) | 否 | 无 | 导出类型标识 |
| `excel_export_job` | `status` | ENUM('PENDING','RUNNING','SUCCEEDED','FAILED') | 否 | `'PENDING'` | 任务状态 |
| `excel_export_job` | `download_filename` | VARCHAR(255) | 是 | NULL | 下载文件名 |
| `excel_export_job` | `file_path` | VARCHAR(500) | 是 | NULL | 生成文件路径（成功保留至保留期） |
| `excel_export_job` | `params` | JSON | 是 | NULL | 导出参数快照 |
| `excel_export_job` | `result` | JSON | 是 | NULL | 导出结果统计 |
| `excel_export_job` | `error_code` | VARCHAR(64) | 是 | NULL | 错误码 |
| `excel_export_job` | `error_message` | VARCHAR(1000) | 是 | NULL | 错误信息 |
| `excel_export_job` | `created_by` | BIGINT UNSIGNED | 是 | NULL | 创建人 |
| `excel_export_job` | `started_at` | DATETIME(6) | 是 | NULL | 开始执行时间 |
| `excel_export_job` | `finished_at` | DATETIME(6) | 是 | NULL | 结束时间 |
| `excel_export_job` | *索引 / 外键* | — | — | — | 索引 `pk_excel_export_job(id)`、`ix_excel_export_job_type_status(export_type, status, id)`；外键 `created_by → app_user.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `material_code_library` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `material_code_library` | `material_code` | VARCHAR(64) | 否 | 无 | 物资编码，项目内唯一 |
| `material_code_library` | `name` | VARCHAR(128) | 是 | NULL | 名称 |
| `material_code_library` | `model_spec` | VARCHAR(255) | 是 | NULL | 型号规格 |
| `material_code_library` | `unit_name` | VARCHAR(32) | 否 | 无 | 单位 |
| `material_code_library` | *索引 / 外键* | — | — | — | 索引 `pk_material_code_library(id)`；唯一 `uq_material_code_library_project_material_code(project_id, material_code)`（按项目唯一）；外键：无 |
| `material_price` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `material_price` | `material_code` | VARCHAR(64) | 否 | 无 | 物料编码（价格表的「货品编码」），项目内唯一 |
| `material_price` | `unit_price` | DECIMAL(18, 6) | 否 | 无 | 全成本单价-人民币；没有价格的行导入时跳过，因此不会存 NULL |
| `material_price` | *索引 / 外键* | — | — | — | 索引 `pk_material_price(id)`；唯一 `uq_material_price_project_material_code(project_id, material_code)`（按项目唯一）；外键：无 |
| `share_link` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `share_link` | `token` | VARCHAR(36) | 否 | 无 | 分享令牌（UUID，唯一，不可猜解） |
| `share_link` | `share_type` | ENUM('PURCHASE_PLAN','PURCHASE_RECORD') | 否 | 无 | 分享数据类型，接口值为 `purchase_plan` / `purchase_record` |
| `share_link` | `item_ids` | JSON | 否 | 无 | 被分享数据行 id 数组（弱关联） |
| `share_link` | `columns` | JSON | 是 | NULL | 展示列键名数组；NULL 表示全部默认列 |
| `share_link` | `expires_at` | DATETIME(6) | 是 | NULL | 失效时间；NULL 表示永久有效 |
| `share_link` | `created_by` | BIGINT UNSIGNED | 是 | NULL | 创建人 |
| `share_link` | *索引 / 外键* | — | — | — | 索引 `pk_share_link(id)`；唯一 `uq_share_link_token(token)`；`ix_share_link_expires_at(expires_at)`、`ix_share_link_share_type(share_type)`；外键 `created_by → app_user.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `huaxing_inventory` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `huaxing_inventory` | `first_inbound_date` | DATE | 是 | NULL | 首次入库日期 |
| `huaxing_inventory` | `warehouse` | VARCHAR(128) | 是 | NULL | 仓库 |
| `huaxing_inventory` | `material_code` | VARCHAR(64) | 是 | NULL | 物资编码 |
| `huaxing_inventory` | `name` | VARCHAR(255) | 是 | NULL | 名称 |
| `huaxing_inventory` | `model_spec` | VARCHAR(255) | 是 | NULL | 型号规格 |
| `huaxing_inventory` | `quantity` | DECIMAL(18, 2) | 是 | NULL | 数量（外部导入原始精度） |
| `huaxing_inventory` | `unit_name` | VARCHAR(32) | 是 | NULL | 单位 |
| `huaxing_inventory` | `purchaser` | VARCHAR(128) | 是 | NULL | 申购人 |
| `huaxing_inventory` | `purchase_department` | VARCHAR(128) | 是 | NULL | 申购部门 |
| `huaxing_inventory` | `subitem_no_name` | VARCHAR(255) | 是 | NULL | 子项号名称 |
| `huaxing_inventory` | *索引 / 外键* | — | — | — | 索引 `pk_huaxing_inventory(id)`、`ix_huaxing_inventory_first_inbound_date(first_inbound_date)`；外键：无 |
| `lite_inventory` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `lite_inventory` | `name` | VARCHAR(128) | 否 | 无 | 名称 |
| `lite_inventory` | `model_spec` | VARCHAR(255) | 是 | NULL | 型号规格 |
| `lite_inventory` | `unit_name` | VARCHAR(32) | 是 | NULL | 单位 |
| `lite_inventory` | `quantity` | DECIMAL(18, 2) | 是 | NULL | 数量（导入原始精度） |
| `lite_inventory` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `lite_inventory` | *索引 / 外键* | — | — | — | 索引 `pk_lite_inventory(id)`；外键：无 |

</TabsContent>

<TabsContent id="purchase">

### 字段明细：申购单据与物资

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `purchase_request` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `purchase_request` | `purchase_order_no` | VARCHAR(128) | 是 | NULL | 采购订单号 |
| `purchase_request` | `contract_no` | VARCHAR(128) | 是 | NULL | 合同号 |
| `purchase_request` | `vessel_no` | VARCHAR(128) | 是 | NULL | 船号（兼容/兜底；明细行为空时使用） |
| `purchase_request` | `consolidation_date` | DATE | 是 | NULL | 集港日期 |
| `purchase_request` | `consolidation_port` | VARCHAR(128) | 是 | NULL | 集港港口 |
| `purchase_request` | `sailing_date` | DATE | 是 | NULL | 开船日期 |
| `purchase_request` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `purchase_request` | `purchase_date` | DATE | 是 | NULL | 采购日期 |
| `purchase_request` | *索引 / 外键* | — | — | — | 索引 `pk_purchase_request(id)`；外键：无 |
| `stock_material` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `stock_material` | `uuid` | VARCHAR(36) | 否 | 无 | 对外 UUID，唯一 |
| `stock_material` | `name` | VARCHAR(128) | 否 | 无 | 名称 |
| `stock_material` | `name_id` | VARCHAR(128) | 是 | NULL | 名称编号（别名索引） |
| `stock_material` | `alias` | VARCHAR(128) | 是 | NULL | 别名 |
| `stock_material` | `model_spec` | VARCHAR(255) | 否 | 无 | 型号规格 |
| `stock_material` | `unit_name` | VARCHAR(32) | 否 | 无 | 单位 |
| `stock_material` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `stock_material` | `identity_hash` | VARCHAR(64) | 否 | 无 | 名称+型号+单位归一化哈希，唯一，用于去重 |
| `stock_material` | *索引 / 外键* | — | — | — | 索引 `pk_stock_material(id)`；唯一 `uq_stock_material_uuid(uuid)`、`uq_stock_material_identity_hash(identity_hash)`；外键：无 |
| `stock_operation` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `stock_operation` | `operation_no` | VARCHAR(32) | 否 | 无 | 单据编号，项目内唯一 |
| `stock_operation` | `operation_type` | ENUM('INBOUND','OUTBOUND') | 否 | 无 | 出入库方向 |
| `stock_operation` | `occurred_at` | DATETIME(6) | 否 | 无 | 业务发生时间（必填，无默认值） |
| `stock_operation` | `business_reason` | VARCHAR(500) | 否 | 无 | 业务原因 |
| `stock_operation` | `receiver_unit` | VARCHAR(128) | 是 | NULL | 领用单位 |
| `stock_operation` | `receiver_name` | VARCHAR(64) | 是 | NULL | 领用人 |
| `stock_operation` | `subitem_no` | VARCHAR(64) | 是 | NULL | 子项号 |
| `stock_operation` | `source_type` | ENUM('MANUAL','MINI_PROGRAM','REVERSAL','INITIALIZATION') | 否 | 无 | 来源：管理端/小程序/冲销/初始化 |
| `stock_operation` | `reversal_of_id` | BIGINT UNSIGNED | 是 | NULL | 被冲销单据（自引用） |
| `stock_operation` | `client_request_id` | VARCHAR(64) | 否 | 无 | 客户端请求 id，唯一，幂等键 |
| `stock_operation` | `mini_program_user_name_snapshot` | VARCHAR(128) | 是 | NULL | 小程序提交人姓名快照 |
| `stock_operation` | *索引 / 外键* | — | — | — | 索引 `pk_stock_operation(id)`；唯一 `uq_stock_operation_operation_no(operation_no)`、`uq_stock_operation_client_request_id(client_request_id)`；`ix_stock_operation_occurred_at(occurred_at)`、`ix_stock_operation_occurred_id(occurred_at DESC, id DESC)`、`ix_stock_operation_source_occurred(source_type, occurred_at)`、`ix_stock_operation_type_occurred(operation_type, occurred_at)`、`ix_stock_operation_reversal_of_id(reversal_of_id)`；外键 `reversal_of_id → stock_operation.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `purchase_material` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `purchase_material` | `plan_no` | VARCHAR(32) | 否 | 无 | 计划编号，项目内唯一 |
| `purchase_material` | `plan_date` | DATE | 否 | 无 | 计划日期 |
| `purchase_material` | `material_code` | VARCHAR(64) | 是 | NULL | 物资编码；NULL 即未编码 |
| `purchase_material` | `category` | VARCHAR(64) | 是 | NULL | 分类 |
| `purchase_material` | `urgency` | VARCHAR(32) | 否 | `'正常'` | 紧急程度 |
| `purchase_material` | `demand_department` | VARCHAR(128) | 否 | `'HXNI 检修维护部'` | 需求部门 |
| `purchase_material` | `name` | VARCHAR(128) | 否 | 无 | 名称 |
| `purchase_material` | `model_spec` | VARCHAR(255) | 否 | 无 | 型号规格 |
| `purchase_material` | `unit_name` | VARCHAR(32) | 否 | 无 | 单位 |
| `purchase_material` | `actual_demand_person` | VARCHAR(128) | 否 | 无 | 实际需求人 |
| `purchase_material` | `purchase_responsible` | VARCHAR(128) | 否 | 无 | 采购负责人 |
| `purchase_material` | `planned_qty` | DECIMAL(18, 1) | 否 | 无 | 计划数量 |
| `purchase_material` | `usage` | VARCHAR(500) | 否 | 无 | 用途 |
| `purchase_material` | `subitem_no` | VARCHAR(64) | 是 | NULL | 子项号 |
| `purchase_material` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `purchase_material` | `status` | ENUM('NORMAL','DEFERRED','ARCHIVED') | 否 | `'NORMAL'` | 计划状态，接口序列化为 正常 / 暂不申购 / 已归档 |
| `purchase_material` | *索引 / 外键* | — | — | — | 索引 `pk_purchase_material(id)`；唯一 `uq_purchase_material_project_plan_no(project_id, plan_no)`；`ix_purchase_material_project_status(project_id, status)` |

</TabsContent>

<TabsContent id="balance">

### 字段明细：余额、策略、模板与图片

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `stock_balance` | `stock_material_id` | BIGINT UNSIGNED | 否 | 无 | 主键，1:1 关联物资 |
| `stock_balance` | `quantity` | DECIMAL(18, 1) | 否 | 0 | 当前余额 |
| `stock_balance` | *索引 / 外键* | — | — | — | 索引 `pk_stock_balance(stock_material_id)`；外键 `stock_material_id → stock_material.id`，`ON DELETE CASCADE` |
| `stock_material_image` | `material_id` | BIGINT UNSIGNED | 否 | 无 | 主键之一，关联物资 |
| `stock_material_image` | `file_id` | VARCHAR(36) | 否 | 无 | 主键之一，关联文件 |
| `stock_material_image` | `sort_order` | TINYINT UNSIGNED | 否 | 0 | 展示排序 |
| `stock_material_image` | *索引 / 外键* | — | — | — | 索引 `pk_stock_material_image(material_id, file_id)`；`ix_stock_material_image_file_id(file_id)`（附件引用反查）；外键 `material_id → stock_material.id`（`ON DELETE CASCADE`）、`file_id → file_object.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `stock_replenishment_policy` | `stock_material_id` | BIGINT UNSIGNED | 否 | 无 | 主键，1:1 关联物资 |
| `stock_replenishment_policy` | `minimum_qty` | DECIMAL(18, 1) | 否 | 无 | 最低库存阈值，`CHECK (minimum_qty >= 0)` |
| `stock_replenishment_policy` | `enabled` | TINYINT(1) | 否 | 1 | 是否启用安全库存策略 |
| `stock_replenishment_policy` | *索引 / 外键* | — | — | — | 索引 `pk_stock_replenishment_policy(stock_material_id)`；检查约束 `ck_stock_replenishment_policy_minimum_nonnegative`；外键 `stock_material_id → stock_material.id`，`ON DELETE CASCADE` |
| `purchase_material_image` | `material_id` | BIGINT UNSIGNED | 否 | 无 | 主键之一，关联申购计划 |
| `purchase_material_image` | `file_id` | VARCHAR(36) | 否 | 无 | 主键之一，关联文件 |
| `purchase_material_image` | `sort_order` | TINYINT UNSIGNED | 否 | 0 | 展示排序 |
| `purchase_material_image` | *索引 / 外键* | — | — | — | 索引 `pk_purchase_material_image(material_id, file_id)`；`ix_purchase_material_image_file_id(file_id)`（附件引用反查）；外键 `material_id → purchase_material.id`（`ON DELETE CASCADE`）、`file_id → file_object.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `purchase_plan_template` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `purchase_plan_template` | `material_code` | VARCHAR(64) | 是 | NULL | 物资编码；NULL 即未编码 |
| `purchase_plan_template` | `category` | VARCHAR(64) | 是 | NULL | 分类 |
| `purchase_plan_template` | `urgency` | VARCHAR(32) | 否 | `'正常'` | 紧急程度 |
| `purchase_plan_template` | `demand_department` | VARCHAR(128) | 否 | `'HXNI 检修维护部'` | 需求部门 |
| `purchase_plan_template` | `name` | VARCHAR(128) | 否 | 无 | 名称 |
| `purchase_plan_template` | `model_spec` | VARCHAR(255) | 否 | 无 | 型号规格 |
| `purchase_plan_template` | `unit_name` | VARCHAR(32) | 否 | 无 | 单位 |
| `purchase_plan_template` | `actual_demand_person` | VARCHAR(128) | 否 | 无 | 实际需求人 |
| `purchase_plan_template` | `purchase_responsible` | VARCHAR(128) | 否 | 无 | 采购负责人 |
| `purchase_plan_template` | `planned_qty` | DECIMAL(18, 1) | 否 | 无 | 计划数量 |
| `purchase_plan_template` | `usage` | VARCHAR(500) | 否 | 无 | 用途 |
| `purchase_plan_template` | `subitem_no` | VARCHAR(64) | 是 | NULL | 子项号 |
| `purchase_plan_template` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `purchase_plan_template` | *索引 / 外键* | — | — | — | 索引 `pk_purchase_plan_template(id)` |
| `purchase_plan_template_image` | `plan_id` | BIGINT UNSIGNED | 否 | 无 | 主键之一，关联计划模板 |
| `purchase_plan_template_image` | `file_id` | VARCHAR(36) | 否 | 无 | 主键之一，关联文件 |
| `purchase_plan_template_image` | `sort_order` | TINYINT UNSIGNED | 否 | 0 | 展示排序 |
| `purchase_plan_template_image` | *索引 / 外键* | — | — | — | 索引 `pk_purchase_plan_template_image(plan_id, file_id)`；`ix_purchase_plan_template_image_file_id(file_id)`（附件引用反查）；外键 `plan_id → purchase_plan_template.id`（`ON DELETE CASCADE`）、`file_id → file_object.id`（无 `ON DELETE` 子句，即 RESTRICT） |

</TabsContent>

<TabsContent id="stock">

### 字段明细：申购记录行与库存流水行

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `purchase_request_line` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `purchase_request_line` | `purchase_request_id` | BIGINT UNSIGNED | 否 | 无 | 所属申购记录头 |
| `purchase_request_line` | `purchase_material_id` | BIGINT UNSIGNED | 是 | NULL | 来源申购计划（计划删除后置空） |
| `purchase_request_line` | `plan_no_snapshot` | VARCHAR(32) | 否 | 无 | 计划编号快照 |
| `purchase_request_line` | `plan_date_snapshot` | DATE | 否 | 无 | 计划日期快照 |
| `purchase_request_line` | `material_code_snapshot` | VARCHAR(64) | 是 | NULL | 物资编码快照；NULL 即未编码 |
| `purchase_request_line` | `category_snapshot` | VARCHAR(64) | 是 | NULL | 分类快照 |
| `purchase_request_line` | `demand_department_snapshot` | VARCHAR(128) | 否 | 无 | 需求部门快照 |
| `purchase_request_line` | `material_name_snapshot` | VARCHAR(128) | 否 | 无 | 名称快照 |
| `purchase_request_line` | `model_spec_snapshot` | VARCHAR(255) | 否 | 无 | 型号规格快照 |
| `purchase_request_line` | `unit_name_snapshot` | VARCHAR(32) | 否 | 无 | 单位快照 |
| `purchase_request_line` | `actual_demand_person_snapshot` | VARCHAR(128) | 否 | 无 | 实际需求人快照 |
| `purchase_request_line` | `purchase_responsible_snapshot` | VARCHAR(128) | 否 | 无 | 采购负责人快照 |
| `purchase_request_line` | `plan_remark_snapshot` | VARCHAR(1000) | 是 | NULL | 计划备注快照 |
| `purchase_request_line` | `purchase_qty` | DECIMAL(18, 1) | 否 | 无 | 申购数量，`CHECK (purchase_qty > 0)` |
| `purchase_request_line` | `status` | VARCHAR(128) | 否 | `'已申购'` | 申购状态文本（普通字符串列，非 ENUM） |
| `purchase_request_line` | `usage` | VARCHAR(500) | 否 | 无 | 用途 |
| `purchase_request_line` | `usage_hash` | VARCHAR(32) | 否 | 无 | `usage` 的 SHA-256 前 32 位，参与唯一键 |
| `purchase_request_line` | `subitem_no` | VARCHAR(64) | 是 | NULL | 子项号 |
| `purchase_request_line` | `trace_no` | VARCHAR(128) | 是 | NULL | 追溯号 |
| `purchase_request_line` | `vessel_no` | VARCHAR(128) | 是 | NULL | 船号（物资级；平台按追溯号同步，为空时界面回落到申购单头） |
| `purchase_request_line` | `salesperson` | VARCHAR(128) | 是 | NULL | 业务员 |
| `purchase_request_line` | `contract_sign_date` | DATE | 是 | NULL | 合同签订日期（物资级） |
| `purchase_request_line` | `unit_price` | DECIMAL(18, 2) | 是 | NULL | 单价（人民币，物资级；平台同步只补空值，也可人工填写） |
| `purchase_request_line` | *索引 / 外键* | — | — | — | 索引 `pk_purchase_request_line(id)`；唯一 `uq_purchase_request_line_purchase_request_id(purchase_request_id, purchase_material_id, subitem_no, usage_hash)`；`ix_purchase_request_line_trace_no(trace_no)`、`ix_purchase_request_line_purchase_material_id(purchase_material_id)`、`ix_purchase_request_line_project_status(project_id, status)`；检查约束 `ck_purchase_request_line_purchase_positive`；外键 `purchase_request_id → purchase_request.id`（`ON DELETE CASCADE`）、`purchase_material_id → purchase_material.id`（`ON DELETE SET NULL`） |
| `purchase_request_line_image` | `line_id` | BIGINT UNSIGNED | 否 | 无 | 主键之一，关联申购记录行 |
| `purchase_request_line_image` | `file_id` | VARCHAR(36) | 否 | 无 | 主键之一，关联文件 |
| `purchase_request_line_image` | `sort_order` | TINYINT UNSIGNED | 否 | 0 | 展示排序 |
| `purchase_request_line_image` | *索引 / 外键* | — | — | — | 索引 `pk_purchase_request_line_image(line_id, file_id)`；`ix_purchase_request_line_image_file_id(file_id)`（附件引用反查）；外键 `line_id → purchase_request_line.id`（`ON DELETE CASCADE`）、`file_id → file_object.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `stock_operation_line` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `stock_operation_line` | `operation_id` | BIGINT UNSIGNED | 否 | 无 | 所属单据头 |
| `stock_operation_line` | `stock_material_id` | BIGINT UNSIGNED | 否 | 无 | 物资（与 `operation_id` 组合唯一） |
| `stock_operation_line` | `quantity` | DECIMAL(18, 1) | 否 | 无 | 本次数量，`CHECK (quantity > 0)` |
| `stock_operation_line` | `remaining_qty` | DECIMAL(18, 1) | 否 | 无 | 剩余可冲销数量 |
| `stock_operation_line` | `before_qty` | DECIMAL(18, 1) | 否 | 无 | 操作前余额 |
| `stock_operation_line` | `after_qty` | DECIMAL(18, 1) | 否 | 无 | 操作后余额 |
| `stock_operation_line` | `material_name_snapshot` | VARCHAR(128) | 否 | 无 | 名称快照 |
| `stock_operation_line` | `model_spec_snapshot` | VARCHAR(255) | 否 | 无 | 型号规格快照 |
| `stock_operation_line` | `unit_name_snapshot` | VARCHAR(32) | 否 | 无 | 单位快照 |
| `stock_operation_line` | *索引 / 外键* | — | — | — | 索引 `pk_stock_operation_line(id)`；唯一 `uq_stock_operation_line_operation_id(operation_id, stock_material_id)`；`ix_operation_line_material_operation(stock_material_id, operation_id)`；检查约束 `ck_stock_operation_line_operation_quantity_positive`；外键 `operation_id → stock_operation.id`（`ON DELETE CASCADE`）、`stock_material_id → stock_material.id`（无 `ON DELETE` 子句，即 RESTRICT） |

### 字段明细：隐患管理表

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `hazard_unit` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `hazard_unit` | `name` | VARCHAR(128) | 否 | 无 | 单位名称（唯一） |
| `hazard_unit` | `person` | VARCHAR(64) | 否 | 无 | 责任人（与单位一一对应，登记隐患时快照到隐患） |
| `hazard_unit` | `remark` | VARCHAR(255) | 是 | 无 | 备注 |
| `hazard_unit` | `enabled` | TINYINT(1) | 否 | `1` | 0=停用（登记下拉不可选）1=启用 |
| `hazard_unit` | `created_at` / `updated_at` | DATETIME(6) | 否 | `CURRENT_TIMESTAMP(6)` | 审计列 |
| `hazard_unit` | `version` | INT UNSIGNED | 否 | `1` | 乐观锁版本 |
| `hazard_unit` | *索引 / 外键* | — | — | — | 主键 `pk_hazard_unit(id)`；唯一 `uq_hazard_unit_name(name)`（全局唯一） |
| `hazard_type` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `hazard_type` | `major` | VARCHAR(128) | 否 | 无 | 大类 |
| `hazard_type` | `minor` | VARCHAR(128) | 否 | 无 | 小类 |
| `hazard_type` | `created_at` / `updated_at` | DATETIME(6) | 否 | `CURRENT_TIMESTAMP(6)` | 审计列 |
| `hazard_type` | `version` | INT UNSIGNED | 否 | `1` | 乐观锁版本 |
| `hazard_type` | *索引 / 外键* | — | — | — | 主键 `pk_hazard_type(id)`；唯一 `uq_hazard_type_major(major, minor)`（全局唯一） |
| `hazard` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `hazard` | `inspection_area` | VARCHAR(128) | 否 | `'华星现场'` | 检查区域 |
| `hazard` | `inspection_date` | DATE | 否 | 无 | 检查日期 |
| `hazard` | `inspector` | VARCHAR(64) | 否 | `'电气自查'` | 检查人员：网页端登记缺省为「电气自查」，小程序登记缺省为当前小程序用户姓名 |
| `hazard` | `description` | TEXT | 否 | 无 | 隐患描述 |
| `hazard` | `suggestion` | TEXT | 是 | 无 | 建议整改方案 |
| `hazard` | `hazard_unit_id` | BIGINT UNSIGNED | 否 | 无 | 责任单位 |
| `hazard` | `person` | VARCHAR(64) | 否 | `''` | 责任人快照（登记时取自单位，之后单位换人不回写） |
| `hazard` | `due_date` | DATE | 否 | 无 | 要求完成整改时间（缺省 = 检查日期 + 7 天） |
| `hazard` | `recheck_person` | VARCHAR(64) | 是 | 无 | 复查人员（缺省同检查人员） |
| `hazard` | `rectify_person` | VARCHAR(64) | 是 | 无 | 整改员工（可选） |
| `hazard` | `status` | ENUM('PENDING','BLOCKED','DONE') | 否 | `'PENDING'` | 整改状态：待整改 / 整改受阻 / 已整改 |
| `hazard` | `hazard_type_id` | BIGINT UNSIGNED | 否 | 无 | 隐患类型（「大类+小类」组合行） |
| `hazard` | `level` | ENUM('GENERAL','MAJOR') | 否 | `'GENERAL'` | 隐患等级：一般隐患 / 重大隐患 |
| `hazard` | `remark` | TEXT | 是 | 无 | 备注 |
| `hazard` | `client_request_id` | VARCHAR(64) | 是 | 无 | 小程序登记的幂等键（形如 `mp-<时间戳>-<随机串>`）；网页端登记为空，非空即表示小程序登记 |
| `hazard` | `created_at` / `updated_at` | DATETIME(6) | 否 | `CURRENT_TIMESTAMP(6)` | 审计列 |
| `hazard` | `version` | INT UNSIGNED | 否 | `1` | 乐观锁版本 |
| `hazard` | *索引 / 外键* | — | — | — | 主键 `pk_hazard(id)`；唯一 `uq_hazard_client_request_id(client_request_id)`；`ix_hazard_unit_id`、`ix_hazard_type_id`、`ix_hazard_status(status)`、`ix_hazard_created(created_at DESC, id DESC)`、`ix_hazard_due_date`；外键 `hazard_unit_id → hazard_unit.id`、`hazard_type_id → hazard_type.id` |
| `hazard_before_image` | `hazard_id` | BIGINT UNSIGNED | 否 | 无 | 隐患（与 `file_id` 组合主键） |
| `hazard_before_image` | `file_id` | VARCHAR(36) | 否 | 无 | 图片对象 |
| `hazard_before_image` | `sort_order` | TINYINT UNSIGNED | 否 | `0` | 展示顺序（按上传顺序） |
| `hazard_before_image` | *索引 / 外键* | — | — | — | 主键 `pk_hazard_before_image(hazard_id, file_id)`；`ix_hazard_before_image_file_id(file_id)`（附件引用反查）；外键 `hazard_id → hazard.id`（`ON DELETE CASCADE`）、`file_id → file_object.id` |
| `hazard_after_image` | `hazard_id` | BIGINT UNSIGNED | 否 | 无 | 隐患（与 `file_id` 组合主键） |
| `hazard_after_image` | `file_id` | VARCHAR(36) | 否 | 无 | 图片对象 |
| `hazard_after_image` | `sort_order` | TINYINT UNSIGNED | 否 | `0` | 展示顺序 |
| `hazard_after_image` | *索引 / 外键* | — | — | — | 主键 `pk_hazard_after_image(hazard_id, file_id)`；`ix_hazard_after_image_file_id(file_id)`（附件引用反查）；外键同整改前表 |

### 字段明细：台账管理表

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `ledger_tag` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `ledger_tag` | `parent_id` | BIGINT UNSIGNED | 是 | NULL | 上级标签；NULL 表示根节点（该节点层级 1，全树至多 3 层） |
| `ledger_tag` | `name` | VARCHAR(128) | 否 | 无 | 标签名称（同一层级下唯一，由服务端校验） |
| `ledger_tag` | `remark` | VARCHAR(500) | 是 | NULL | 备注（节点悬停浮层展示） |
| `ledger_tag` | `created_at` / `updated_at` | DATETIME(6) | 否 | `CURRENT_TIMESTAMP(6)` | 审计列 |
| `ledger_tag` | `version` | INT UNSIGNED | 否 | `1` | 乐观锁版本 |
| `ledger_tag` | *索引 / 外键* | — | — | — | 主键 `pk_ledger_tag(id)`；`ix_ledger_tag_parent_id(parent_id)`；外键 `parent_id → ledger_tag.id`（无 `ON DELETE` 子句，即 RESTRICT，删父节点前必须先删子节点） |
| `ledger_tag_image` | `tag_id` | BIGINT UNSIGNED | 否 | 无 | 标签（与 `file_id` 组合主键） |
| `ledger_tag_image` | `file_id` | VARCHAR(36) | 否 | 无 | 图片对象 |
| `ledger_tag_image` | `sort_order` | TINYINT UNSIGNED | 否 | `0` | 展示顺序（按上传顺序，每个标签最多 9 张） |
| `ledger_tag_image` | *索引 / 外键* | — | — | — | 主键 `pk_ledger_tag_image(tag_id, file_id)`；`ix_ledger_tag_image_file_id(file_id)`（附件引用反查）；外键 `tag_id → ledger_tag.id`（`ON DELETE CASCADE`）、`file_id → file_object.id`（无 `ON DELETE` 子句，即 RESTRICT） |
| `ledger` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `ledger` | `name` | VARCHAR(128) | 否 | 无 | 名称 |
| `ledger` | `model_spec` | VARCHAR(255) | 否 | 无 | 型号 |
| `ledger` | `subitem_no` | VARCHAR(64) | 是 | NULL | 子项号（技改项目下的子项编号，可留空；PATCH 传空串即清空） |
| `ledger` | `quantity` | INT UNSIGNED | 否 | `0` | 数量（整数件数，按台 / 套 / 件统计） |
| `ledger` | `unit_name` | VARCHAR(32) | 否 | 无 | 单位；列表与数量合并展示（如「12 台」），因此必填 |
| `ledger` | `usage` | VARCHAR(500) | 否 | 无 | 用途 |
| `ledger` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `ledger` | `tag_ids` | VARCHAR(500) | 否 | `''` | 标签 id，英文逗号分隔（如 `'3,12,15'`），空串 = 未挂标签；写入时由服务端校验 id 存在并去重、升序规范化，单条记录最多 20 个标签 |
| `ledger` | `created_at` / `updated_at` | DATETIME(6) | 否 | `CURRENT_TIMESTAMP(6)` | 审计列 |
| `ledger` | `version` | INT UNSIGNED | 否 | `1` | 乐观锁版本 |
| `ledger` | *索引 / 外键* | — | — | — | 主键 `pk_ledger(id)`；索引 `ix_ledger_created(created_at DESC, id DESC)`；标签只在 `tag_ids` 里以字符串表达，没有关联表与外键，读接口按 id 回填标签名称与完整路径 |
| `ledger_image` | `ledger_id` | BIGINT UNSIGNED | 否 | 无 | 台账记录（与 `file_id` 组合主键） |
| `ledger_image` | `file_id` | VARCHAR(36) | 否 | 无 | 图片对象 |
| `ledger_image` | `sort_order` | TINYINT UNSIGNED | 否 | `0` | 展示顺序（按上传顺序，每条记录最多 9 张） |
| `ledger_image` | *索引 / 外键* | — | — | — | 主键 `pk_ledger_image(ledger_id, file_id)`；`ix_ledger_image_file_id(file_id)`（附件引用反查）；外键 `ledger_id → ledger.id`（`ON DELETE CASCADE`）、`file_id → file_object.id`（无 `ON DELETE` 子句，即 RESTRICT） |

### 字段明细：工作管理表

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `work_task` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `work_task` | `name` | VARCHAR(500) | 否 | 无 | 工作任务（允许重名：同一件活可在不同周重复登记） |
| `work_task` | `steps` | VARCHAR(1000) | 是 | NULL | 事项或步骤（PATCH 传空串即清空） |
| `work_task` | `start_date` / `end_date` | DATE | 是 | NULL | 开始 / 完成时间；都填时完成不得早于开始（400 `WORK_DATE_RANGE`） |
| `work_task` | `owner` | VARCHAR(255) | 是 | NULL | 责任人（文本，可多人） |
| `work_task` | `progress` | SMALLINT | 否 | `0` | 完成度百分比（0~100，100 = 已完成），`CHECK (progress BETWEEN 0 AND 100)`（`ck_work_task_progress_range`） |
| `work_task` | `remark` | VARCHAR(1000) | 是 | NULL | 备注 |
| `work_task` | `tags` | VARCHAR(500) | 否 | `''` | 标签，英文逗号分隔（如 `'安全,检修'`），空串 = 无标签；写入时去空、去重、按英文逗号规范化，最多 20 个 |
| `work_task` | `created_at` / `updated_at` | DATETIME(6) | 否 | `CURRENT_TIMESTAMP(6)` | 审计列 |
| `work_task` | `version` | INT UNSIGNED | 否 | `1` | 乐观锁版本 |
| `work_task` | *索引 / 外键* | — | — | — | 主键 `pk_work_task(id)`；索引 `ix_work_task_created(created_at DESC, id DESC)` |
| `work_task_image` | `task_id` | BIGINT UNSIGNED | 否 | 无 | 任务（与 `file_id` 组合主键） |
| `work_task_image` | `file_id` | VARCHAR(36) | 否 | 无 | 图片对象 |
| `work_task_image` | `sort_order` | TINYINT UNSIGNED | 否 | `0` | 展示顺序（按上传顺序，每个任务最多 9 张） |
| `work_task_image` | *索引 / 外键* | — | — | — | 主键 `pk_work_task_image(task_id, file_id)`；`ix_work_task_image_file_id(file_id)`（附件引用反查）；外键 `task_id → work_task.id`（`ON DELETE CASCADE`）、`file_id → file_object.id`（无 `ON DELETE` 子句，即 RESTRICT） |

列表按开始时间倒序（没有开始时间的排在最后）；标签筛选把 `tags` 用英文逗号包起来做精确匹配，选中多个标签时命中任意一个即可。工作管理没有人员表、工作记录表或物化表：责任人只是任务上的文本，标签只是任务上的字符串。

### 字段明细：检修作业表

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `repair_order` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `repair_order` | `order_no` | VARCHAR(32) | 否 | 无 | 任务单号：报修时间 `yyyymmddHHMMSS`（上海时区），唯一 `uq_repair_order_order_no` |
| `repair_order` | `sub_item_no` / `sub_item_name` | VARCHAR(64) / VARCHAR(128) | 是 | NULL | 子项号 / 子项名称（报修人填写，可留空） |
| `repair_order` | `equipment_no` / `equipment_name` | VARCHAR(64) / VARCHAR(128) | 是 / 否 | NULL / 无 | 设备位号（可空）与设备名称（必填） |
| `repair_order` | `organization_id` | BIGINT UNSIGNED | 否 | 无 | 报修车间（组织架构节点，外键 RESTRICT） |
| `repair_order` | `organization_name` | VARCHAR(128) | 否 | 无 | 报修车间名称快照（组织改名后历史单据不变） |
| `repair_order` | `reporter_id` | BIGINT UNSIGNED | 是 | NULL | 报修人用户（删除用户时置空） |
| `repair_order` | `reporter_name` | VARCHAR(128) | 否 | 无 | 报修人姓名快照（登录用户提交时自动写入） |
| `repair_order` | `reporter_phone` / `report_department` | VARCHAR(32) / VARCHAR(128) | 是 | NULL | 报修人电话 / 报送部门（报送部门默认同报修车间） |
| `repair_order` | `reported_at` | TIMESTAMP | 否 | 无 | 报修日期 + 报修时间（默认当前，可回填） |
| `repair_order` | `fault_description` / `risk_control` | TEXT | 否 / 是 | 无 / NULL | 故障描述（必填）/ 风险源及控制措施 |
| `repair_order` | `status` | ENUM('PENDING','PROCESSING','PENDING_ACCEPTANCE','CLOSED','CANCELLED') | 否 | 无 | 待接单 / 维修中 / 待验收 / 已关闭 / 已取消；接口输出中文值 |
| `repair_order` | `maintenance_department` / `maintenance_workshop` | VARCHAR(128) | 是 | NULL | 检修部门（接单时默认接单人所属组织名称）/ 检修车间 |
| `repair_order` | `maintenance_leader_id` / `maintenance_leader_name` | BIGINT UNSIGNED / VARCHAR(128) | 是 | NULL | 检修负责人用户（删除用户时置空）/ 姓名快照 |
| `repair_order` | `maintenance_leader_phone` / `accepted_at` | VARCHAR(32) / TIMESTAMP | 是 | NULL | 检修负责人电话 / 接修时间（接单动作写入） |
| `repair_order` | `maintenance_participants` / `workshop_support` | VARCHAR(500) | 是 | NULL | 参与维修人员 / 车间配合人员（文本） |
| `repair_order` | `fault_phenomenon` / `fault_cause` / `handling_method` | TEXT | 是 | NULL | 故障现象 / 故障原因 / 处理办法（完成检修时必填） |
| `repair_order` | `maintenance_result` / `fault_category` | VARCHAR(500) / VARCHAR(64) | 是 | NULL | 检修结果 / 故障分类 |
| `repair_order` | `personnel_evacuated` / `materials_checked` / `temporary_facilities_removed` / `site_cleaned` / `trial_run` / `delivered` | BOOLEAN | 否 | `FALSE` | 六项安全确认（人员撤离 / 材料清点 / 临时设施拆除 / 清理现场 / 试车 / 交付使用） |
| `repair_order` | `leader_signature` / `finished_at` | VARCHAR(128) / TIMESTAMP | 是 | NULL | 检修负责人签字 / 检修完成时间（完成时默认当前） |
| `repair_order` | `acceptance_result` / `service_quality` | VARCHAR(128) / VARCHAR(64) | 是 | NULL | 验收结果（验收时必填）/ 服务质量 |
| `repair_order` | `acceptor_id` / `acceptor_signature` / `verified_at` | BIGINT UNSIGNED / VARCHAR(128) / TIMESTAMP | 是 | NULL | 验收人用户（删除用户时置空）/ 验收人签字 / 验收时间 |
| `repair_order` | `cancel_reason` / `cancelled_at` | VARCHAR(255) / TIMESTAMP | 是 | NULL | 撤销原因（撤销时必填）/ 撤销时间 |
| `repair_order` | `created_at` / `updated_at` / `version` | TIMESTAMP / INT | 否 | `now()` / `1` | 审计列与乐观锁版本 |
| `repair_order` | *索引 / 外键* | — | — | — | 主键 `pk_repair_order(id)`；唯一 `uq_repair_order_order_no(order_no)`；索引 `ix_repair_order_status_reported(status, reported_at)`、`ix_repair_order_reported_at(reported_at DESC, id DESC)`、`ix_repair_order_organization_id(organization_id)`、`ix_repair_order_reporter_id(reporter_id)`；外键 `organization_id → organization.id`（RESTRICT）、`reporter_id / maintenance_leader_id / acceptor_id → app_user.id ON DELETE SET NULL` |
| `repair_report_image` | `repair_id` / `file_id` | BIGINT UNSIGNED / VARCHAR(36) | 否 | 无 | 任务单（组合主键）/ 图片对象 |
| `repair_report_image` | `sort_order` | SMALLINT | 否 | `0` | 展示顺序（每条任务单最多 9 张） |
| `repair_report_image` | *索引 / 外键* | — | — | — | 主键 `pk_repair_report_image(repair_id, file_id)`；`ix_repair_report_image_file_id(file_id)`（附件引用反查）；外键 `repair_id → repair_order.id ON DELETE CASCADE`、`file_id → file_object.id`（RESTRICT） |
| `repair_completion_image` | `repair_id` / `file_id` | BIGINT UNSIGNED / VARCHAR(36) | 否 | 无 | 任务单（组合主键）/ 完工图片对象 |
| `repair_completion_image` | `sort_order` | SMALLINT | 否 | `0` | 展示顺序（每条任务单最多 9 张） |
| `repair_completion_image` | *索引 / 外键* | — | — | — | 主键 `pk_repair_completion_image(repair_id, file_id)`；`ix_repair_completion_image_file_id(file_id)`（附件引用反查）；外键 `repair_id → repair_order.id ON DELETE CASCADE`、`file_id → file_object.id`（RESTRICT） |

检修作业与《日常检修记录台账》模板逐列对应：报修人填写报修段（子项 / 设备 / 报修车间 / 故障描述 / 风险源 / 报修图片），检修人员填写检修段（检修部门 / 负责人 / 故障现象 / 原因 / 处理办法 / 结果 / 六项安全确认 / 完工图片），报修人验收并填写验收结果与签字。任务单不做物理删除，撤销只发生在「待接单」。

### 字段明细：备忘表

| 表 | 字段 | 类型 | NULL | 默认值 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `memo` | `id` | BIGINT UNSIGNED | 否 | 自增 | 主键 |
| `memo` | `title` | VARCHAR(64) | 否 | `'未命名备忘录'` | 标题 |
| `memo` | `content` | TEXT | 否 | 无 | 正文纯文本 |
| `memo` | `created_by` | BIGINT UNSIGNED | 否 | 无 | 归属用户（不可为空） |
| `memo` | *索引 / 外键* | — | — | — | 索引 `pk_memo(id)`、`ix_memo_created_by(created_by)`；外键 `created_by → app_user.id`，`ON DELETE CASCADE` |

</TabsContent>

<TabsContent id="constraints">

### 库存写入与余额

```mermaid
flowchart TD
    O["入库 / 出库 / 修改流水 / 冲销"] --> L["按物资加锁（按 id 升序，固定加锁顺序）"]
    L --> R["重放该物资的全部流水<br/>按发生时间、单据、明细行顺序累加"]
    R --> S["回写每行的前后数量快照"]
    R --> Q["更新库存余额与乐观锁版本"]
    Q --> G["余额没有直接写入接口，只能由流水重放改变"]
```

一张单据内同一物资只能有一行明细，数量必须为正，出入方向由单据头类型表达。

### 冲销

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 未冲销 : 建立流水，剩余可冲量 = 数量
    未冲销 --> 部分冲销 : 冲销数量不超过剩余可冲量
    部分冲销 --> 部分冲销 : 继续部分冲销
    未冲销 --> 全部冲销 : 一次冲销原数量
    部分冲销 --> 全部冲销 : 累计冲销 = 原数量
    全部冲销 --> 全部冲销 : 再冲销被拒绝
    note right of 部分冲销
        剩余可冲量逐行扣减，超额被拒
        冲销单以「冲销」来源指向原单
    end note
```

### 幂等与乐观锁

```mermaid
flowchart TD
    A["写请求：携带 Idempotency-Key"] --> A1{"Redis 有同键记录？"}
    A1 -- "已完成且请求体一致" --> A2["重放原响应，不再执行"]
    A1 -- "处理中" --> A3["409 REQUEST_IN_PROGRESS"]
    A1 -- "无记录" --> A4["占位后执行；提交成功后保存响应"]
    B0["入库 / 出库 / 小程序隐患：携带 client_request_id"] --> B{"库里已有同键单据？"}
    B -- "是" --> C["返回原单据，不重复改库存"]
    B -- "否" --> D["落新单据"]
    E["修改 / 删除：携带版本号"] --> F{"版本一致？"}
    F -- "否" --> G["版本冲突，提示刷新后重试"]
    F -- "是" --> H["写入并递增版本"]
```

两套幂等并存：通用键由 `server/internal/web` 在 Redis 去重（不落库、60 分钟重放窗口，见 [接口约定](/api-conventions)），业务键 `client_request_id` 仍由 `stock_operation` / `hazard` 的数据库唯一约束兜底（并发撞键时回滚保存点后回查既有记录）。两者都只保证「同一次逻辑提交不重复写入」，不校验两次请求的业务字段是否等价。

### 编号、编码与去重

```mermaid
flowchart TD
    A["物料编码为空"] --> A1["视为未编码：不能转入申购记录，也不能导出采购申请表"]
    B["二级库物资去重"] --> B1["名称 + 型号规格 + 单位归一化后取 SHA-256<br/>唯一索引防重"]
    C["计划单号"] --> C1["按日期序列生成，单日上限 999 条，撞号回滚保存点后重试"]
    C --> C2["出入库单号：前缀 IN / OUT + 日期 + 序号"]
```

### 开关语义

```mermaid
flowchart LR
    U["用户启用开关"] --> U1["决定能否登录"]
    W["Webhook 环境变量开关"] --> W1["默认关闭；启用时必须配置地址，事件为空则不推送"]
    P["安全库存策略开关"] --> P1["默认开启；关闭后不计入低库存判定"]
    M["小程序注册开关"] --> M1["决定能否新绑定；新注册用户直接启用，权限取默认权限位"]
    L["标准 / 二级库 Lite 权限位"] --> L1["各自独立控制入口与写接口，两种库存可并存"]
```

### 凭证加密与回显

```mermaid
sequenceDiagram
    participant U as 管理端界面
    participant S as 服务端
    participant DB as PostgreSQL
    U->>S: 生成或保存接口令牌 / Webhook 地址与密钥
    S->>S: 计算哈希（用于认证查找）并加密（用于回显）
    S->>DB: 写入哈希列与密文列
    U->>S: 再次打开配置页
    S->>DB: 读取密文列
    S->>U: 解密回显明文，无需重新生成
    note over S,DB: 历史仅存哈希的接口令牌，在下次成功用于接口调用时自动加密回填
```

### 快照字段

```mermaid
flowchart LR
    A["业务发生时写入快照<br/>计划 / 单据 / 物资的名称与规格"] --> B["读取历史记录不再依赖主数据表"]
    B --> C["主数据改名或清理后，记录仍可完整读出"]
```

### 其它约定（参考表）

| 约定 | 说明 |
| --- | --- |
| JSON 列 | `system_setting.setting_value`、`webhook_delivery.payload`、`excel_import_job.result`、`excel_export_job.params` / `result`、`share_link.item_ids` / `columns`、`business_event_log.before_data` / `after_data`、`push_channel.events` 为 PostgreSQL `JSON` 类型，不建额外索引 |
| 默认值差异 | `memo.content` 在 `init.sql` 无 `DEFAULT`，由 `service/memo` 插入时显式写入；`file_object.mime_type` 同样由 `service/file` 上传时显式写 `image/png`（Go 测试不校验默认值） |
| DDL 导入与变更 | `init.sql` 不创建数据库与账号、不由业务容器自动执行，需部署方手工导入（`psql -f`）；脚本按依赖顺序建表，无需关闭外键检查；当前不存在增量迁移脚本、`updated_by` 列与数据库分区/视图，业务表也没有软删除列（唯一例外是 `file_object.deleted_at`：附件的软删标记，保留 7 个完整自然日、到期后的第一个凌晨 2 点复查引用后才物理清除），表结构变更必须同时改 `init.sql` 与 Go 表结构体（`server/internal/model`） |


### 种子数据
`init.sql` 有四段 `INSERT`：先插入项目表里的默认项目，再插入 `organization` 组织架构，接着插入 `hazard_type` 隐患类型字典（全局字典），最后插入 `app_user` 表 7 个初始账号。

#### 组织架构

`organization` 预置一级组织「波马拉火法事业部」+ 8 个二级单位（检修维护部、冶炼厂、动力厂、生产调度中心、储运物流部、质量保证部、应急管理部、综合管理部），以及一级组织「游客」（`is_default = TRUE`，新用户与小程序首次注册的默认归属）。重复导入按「父节点 + 名称」跳过已存在节点，不覆盖管理员改名 / 排序 / 默认组织设置。

#### 隐患类型字典

`hazard_type` 预置 **157 条「大类 + 小类」组合、共 16 个大类**（源自车间原有隐患系统的类型清单），使新库导入后隐患登记页的「隐患类型」下拉即可用，无需先人工录入。语句按 `(major, minor)` 唯一键幂等，重复导入不会产生重复行。

| 大类 | 条数 | 大类 | 条数 |
| --- | --- | --- | --- |
| 高风险作业安全 | 17 | 人的不安全行为 | 17 |
| 电气安全 | 16 | 生产设备设施安全 | 11 |
| 建设施工安全 | 11 | 其他管理缺陷 | 11 |
| 环保 | 11 | 消防安全 | 10 |
| 交通安全 | 8 | 作业环境因素 | 8 |
| 危险化学品安全 | 8 | 安全警示和安全标识 | 8 |
| 特种设备安全 | 7 | 文明施工 | 5 |
| 现场5S | 5 | 个人防护用品 | 4 |

#### 初始账号

`app_user` 表插入 7 个初始账号（口令哈希相同，默认密码 123456，重复导入不会重置已有账号密码与权限位，语句带 `ON CONFLICT (username) DO UPDATE display_name/department_name`；`organization_id` 首次导入统一指向「检修维护部」，重复导入不覆盖管理员调整后的组织归属）：

| `username` | `display_name` | 权限位（十进制） | `api_token_hash` |
| --- | --- | --- | --- |
| `admin` | 系统管理员 | 2097087（系统管理 + 全部功能读写，含检修作业五个权限位） | `sha256(gen_random_uuid())` |
| `warehouse` | 仓库管理员 | 57382（标准 / 二级库 Lite 读写 + 华星总库存查看与导入） | `sha256(gen_random_uuid())` |
| `purchase` | 申购管理员 | 24（申购读写） | `sha256(gen_random_uuid())` |
| `hazard` | 隐患管理员 | 1536（隐患读写） | `sha256(gen_random_uuid())` |
| `ledger` | 台账管理员 | 384（台账读写） | `sha256(gen_random_uuid())` |
| `work` | 工作管理员 | 6144（工作管理读写） | `sha256(gen_random_uuid())` |
| `readonly` | 只读用户 | 10922（各功能只读，含二级库 Pro 查看） | `sha256(gen_random_uuid())` |

七个接口令牌由 `gen_random_uuid()` 生成，经 `sha256(...)` 计算后写入 `api_token_hash`；`api_token_enc` 未在种子语句中赋值，取默认空串，首次用令牌通过认证后被加密回写（`server/internal/auth` 的 `FindUserByAPIToken`）。除 `project`、`organization`、`hazard_type` 与 `app_user` 四表外，其余 41 张表当前不含种子数据（含责任单位字典表），由运行期接口或导入任务写入。

约束名直接写在 `init.sql` 里，按统一前缀命名，Go 代码不生成 DDL：

| 约束 | 命名规则 | `init.sql` 示例 |
| --- | --- | --- |
| 主键 | `pk_<表>` | `PRIMARY KEY` |
| 唯一约束 | `uq_<表>_<列>`（多列时为业务名） | `uq_stock_operation_line_operation_id` |
| CHECK 约束 | `ck_<表>_<约束名>` | `ck_stock_replenishment_policy_minimum_nonnegative` |
| 索引 | `ix_<表>_<列>` | `CREATE INDEX` 语句 |
| 外键 | `fk_<表>_<列>_<被引用表>` | 写明 `ON DELETE` 的才带该子句 |

`init.sql` 与 `server/internal/model/models_gen.go` 的表、列与 NULL 约束由 Go 测试逐表比对；唯一键、索引、外键等约束名以 `init.sql` 为准。

相关页面：[状态机](/dev-state-machines)、[数据流](/dev-flows)、[架构设计](/dev-architecture)、[接口约定](/api-conventions)

</TabsContent>

</Tabs>
