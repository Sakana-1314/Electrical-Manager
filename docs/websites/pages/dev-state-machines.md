# 状态机

枚举取值来自 `server/internal/domain`，流转规则来自 `server/internal/service/` 与 `server/internal/api/`，错误码来自 `server/internal/apperr` 与各服务内返回的业务错误。全部错误码见[错误码总表](/api-error-codes)。

```mermaid
flowchart LR
    A["业务状态字段"] --> B["「平台数据为准」的双向同步<br/>申购记录行状态"]
    A --> C["有写权限的用户可直接赋值<br/>申购计划状态、申购记录状态"]
    A --> D["缺少通用审批流引擎<br/>非法流转错误码已定义但没有调用点"]
```

<Tabs :tabs="[
  { id: 't0', title: '枚举与申购计划' },
  { id: 't1', title: '库存流水与冲销' },
  { id: 't2', title: '异步任务与推送' },
  { id: 't3', title: '小程序与分享' },
  { id: 't4', title: '隐患整改闭环' },
  { id: 't5', title: '检修作业闭环' }
]">

<TabsContent id="t0">

### 枚举总表

| 枚举 | 取值（代码/API 层） | 数据库存储 | 说明 |
| --- | --- | --- | --- |
| 权限位 | `system:admin`、`warehouse:read|write`、`lite:read|write`、`purchase:read|write`、`huaxing:read|write`、`ledger:read|write`、`hazard:read|write`、`work:read|write`、`repair:read|create|write|read_all|write_all`、`ai:use` | `app_user.permissions`（BIGINT 位图） | 管理端与小程序端共用；功能是否展示与接口是否放行都按位判断；权限目录的 `implies` 声明包含关系（写包含读、`repair:read_all` 包含 `repair:read`、`repair:write_all` 包含 `repair:read_all + repair:write`，`repair:create` 只包含 `repair:read`（创建与编辑互不包含））；二级库 Pro（warehouse）与二级库 Lite（lite）是两套独立权限；`ai:use` 控制业务端智能体对话（`/agent/profile`、会话与 `/agent/ws`），能力管理位于管理端且读取接口允许 `system:admin`；无权限时小程序入口隐藏、直接进入页面只显示无权限提示 |
| `OperationType` | `INBOUND` / `OUTBOUND` | ENUM 同名 | 流水类型 |
| `SourceType` | `MANUAL` / `MINI_PROGRAM` / `REVERSAL` / `INITIALIZATION` | ENUM 同名 | 来源类型；**无** `PURCHASE_RECEIPT` |
| `PurchasePlanStatus` | `正常` / `暂不申购` / `已归档` | ENUM `NORMAL` / `DEFERRED` / `ARCHIVED` | DB 存枚举名，API 返回中文值 |
| `MiniProgramCodeEnv` | `trial` / `release` | — | 小程序码环境 |
| `MiniProgramStockStatus` | `normal` / `out_of_stock` / `low_stock` | 计算得出，不落库 | 小程序库存标签 |
| `WebhookPlatform` | `FEISHU` / `DINGTALK` | ENUM 同名 | 推送渠道 |
| `WebhookEventType` | `stock.outbound.created` / `stock.inbound.created` / `mini_program.user.bound` | `webhook_delivery.event_type` 存枚举**名**（`STOCK_OUTBOUND_CREATED` 等） | `APP_*_WEBHOOK_EVENTS` 环境变量存**值**（点号形式，逗号分隔） |
| `WebhookDeliveryStatus` / `ExcelImportJobStatus` / `ExcelExportJobStatus` | 前者 `PENDING` / `SENDING` / `SUCCEEDED` / `FAILED`，后两者 `PENDING` / `RUNNING` / `SUCCEEDED` / `FAILED` | ENUM 同名 | 投递队列 / 异步任务 |
| `ShareType` | `purchase_plan` / `purchase_record` | ENUM 同名 | 分享数据类型 |
| `ShareExpiryOption` | `24h` / `3d` / `7d` / `30d` / `permanent` | 换算为 `share_link.expires_at`（`permanent` → `NULL`） | 前端选择码，不落库 |
| 申购记录状态 | 自由字符串（`VARCHAR(128)`，默认 `已申购`） | 原样存字符串 | 取值非枚举，筛选项由库中 `DISTINCT` 得出 |
| `urgency` / `category` | 自由字符串 | 原样字符串 | 前端候选：`正常/紧急/非常紧急`、`工具/消耗物资/备品备件` |

### 申购计划状态

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 正常 : 新建计划 / 周期性计划生成
    正常 --> 暂不申购 : 人工修改状态
    暂不申购 --> 正常 : 人工修改状态
    正常 --> 已归档 : 人工修改状态
    已归档 --> 正常 : 人工修改状态
    暂不申购 --> 已归档 : 人工修改状态
    已归档 --> 暂不申购 : 人工修改状态
    已归档 --> [*] : 删除（需写入权限与版本号）
    note right of 已归档
        三个状态是运营标记，不是流程阶段：任意互转，只校验版本号
        无系统管理权限看不到「已归档」（显式筛选会 403 ARCHIVED_PURCHASE_PLAN_FORBIDDEN）；
        不传 status 时查询默认只返回「正常」，「暂不申购」可以显式筛选出来
        转入申购记录会立即删除计划；恢复时按记录快照重建新计划
    end note
```

### 转入申购记录与恢复

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 待转记录 : 新建计划
    待转记录 --> 申购记录 : 转入申购记录（单条或批量，同事务删除计划）
    申购记录 --> 待转记录 : 从申购记录按快照重建计划
    note right of 申购记录
        未编码的计划不能转入：MATERIAL_CODE_REQUIRED
        同一批重复提交按 source_plan_id 返回已生成的记录
        只包含部分已转入 id 时返回 PLAN_ALREADY_MOVED
        行状态默认「已申购」；申购单号默认按当天日期生成
        批量转入单次最多 200 条，全部成功或全部回滚
    end note
    note left of 待转记录
        转换先获取项目级 Redis 互斥锁（409 RESOURCE_BUSY / 503 CACHE_UNAVAILABLE），
        再按 id 锁计划行并完成记录写入与计划删除
    end note
```

### 申购记录行状态（平台数据为准，可进可退）

```mermaid
stateDiagram-v2
    direction LR
    state "已申购" as S1
    state "已采购" as S2
    state "部分入库" as S3
    state "已入库" as S4
    [*] --> S1 : 转入申购记录（默认值）
    S1 <--> S2 : 外部平台回写
    S1 <--> S3 : 外部平台回写（允许跳跃）
    S1 <--> S4 : 外部平台回写（允许跳跃）
    S2 <--> S3 : 外部平台回写
    S2 <--> S4 : 外部平台回写（允许跳跃）
    S3 <--> S4 : 外部平台回写
    note right of S4
        状态由平台报表推导，脚本侧是权威来源：可以升级，也可以回退
        例如平台撤销入库时间后，已入库会退回已采购
        本地状态（已取消 / 已领用等）不在同步白名单，不会被覆盖
        状态是自由字符串，可被人工批量改成任意值（只校验版本号）
        没有「到货数量」字段，入库流水不自动推进状态
    end note
```

### 外部平台回写规则

```mermaid
flowchart TD
    A["按追溯号或按申购单号整单回写"] --> B["只补空值：文本字段当前为空才写，日期字段为空才写"]
    B --> C["只有实际发生变更才递增版本号"]
    A --> D["未知字段被拒绝；追溯号不存在时计入未命中并继续处理其余项"]
    A --> E["状态可进可退：已入库也会进入同步目标，平台修正后可以回退"]
    A --> F["已取消 / 已领用等本地状态不在同步白名单，不会被覆盖"]
```

</TabsContent>

<TabsContent id="t1">

### 类型与来源的合法组合

```mermaid
flowchart TD
    A["入库 / 出库请求"] --> B{"单据类型"}
    B -- "入库" --> C1{"来源"}
    C1 -- "手工 / 初始化建账" --> OK1["允许"]
    C1 -- "小程序" --> N1["拒绝：小程序来源只能是出库"]
    C1 -- "冲销" --> N2["只能由冲销接口内部创建"]
    C1 -- "填了领用人 / 领用单位" --> N3["拒绝：入库不能填领用人"]
    B -- "出库" --> C2{"来源"}
    C2 -- "手工" --> OK2["允许：必须填用途与领用人"]
    C2 -- "小程序" --> OK3["允许：只能由小程序出库入口创建"]
    C2 -- "冲销" --> OK4["允许：无领用人要求"]
```

```mermaid
flowchart LR
    A["小程序出库流水"] --> B["落库时来源改写为手工，同时写入小程序用户姓名快照"]
    B --> C["读取时按姓名快照判定来源为小程序"]
    C --> D["修改流水时清空该来源会被拒绝"]
```

### 客户端请求键的幂等

```mermaid
flowchart TD
    A["提交出入库：携带客户端请求键"] --> B{"库里已有同键单据？"}
    B -- "是" --> C["原样返回原单据（不比对物资与数量），库存不变"]
    B -- "否" --> E["落单据并重放余额"]
```

### 冲销生命周期

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 未冲销 : 入 / 出库，剩余可冲量等于数量
    未冲销 --> 部分冲销 : 冲销数量小于剩余可冲量
    部分冲销 --> 部分冲销 : 继续冲销剩余部分
    未冲销 --> 完全冲销 : 一次性全量冲销
    部分冲销 --> 完全冲销 : 剩余可冲量归零
    完全冲销 --> 完全冲销 : 再次冲销被拒绝
    note right of 部分冲销
        冲销不修改原行数量，只扣减剩余可冲量，并新建方向相反的流水指向原单
        超过剩余可冲量被拒绝：INSUFFICIENT_QUANTITY；冲销行不属于原流水：INVALID_REVERSAL_LINE
        对已是冲销的流水再冲销被拒绝：REVERSAL_NOT_ALLOWED；原流水不存在即找不到资源
        重复提交同一次冲销返回原冲销流水（幂等成功）
        「已冲销」标记表示「这条记录本身是冲销记录」，不是「已被冲销」
    end note
    note left of 完全冲销
        冲销单不投递 Webhook
        发生时间取「当前时间」与「原流水时间加 1 微秒」中较晚者
        子项号继承原流水，领用人与领用单位强制为空
    end note
```

### 已确认流水的修改（重放）

```mermaid
flowchart TD
    A["修改已确认流水：类型 / 时间 / 原因 / 领用人 / 子项号 / 明细与数量"] --> B["按时间、单据、明细行顺序重放受影响物资的全部流水"]
    B --> C["重算每条流水的前后数量快照与当前余额"]
    C --> D["允许结果为负库存"]
    E["流水号、客户端请求键、创建人属于系统字段"] --> F["不可修改，请求体多余字段被拒绝"]
```

### 余额与小程序库存标签

```mermaid
flowchart TD
    A["出入库 / 修改流水"] --> B{"余额行存在？"}
    B -- "否" --> C["拒绝：余额行缺失（物资建立时同事务建余额行）"]
    B -- "是" --> D["重放后写回余额"]
    D --> E["余额可以为负：出库不校验是否充足"]
    F["直接改余额的写入入口"] --> G["不存在：余额只能由流水重放改变"]
```

```mermaid
stateDiagram-v2
    direction LR
    state "无库存" as S1
    state "低库存" as S2
    state "正常" as S3
    [*] --> S1 : 数量小于等于 0
    [*] --> S2 : 数量大于 0，策略启用且不高于安全库存
    [*] --> S3 : 其余情况（无策略 / 策略停用 / 余额充足）
```

这三个标签是查询时算出来的，不落库；列表筛选与标签用同一套判定。

</TabsContent>

<TabsContent id="t2">

### Excel 导入任务

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 待处理 : 上传文件并登记任务（立即返回任务号）
    待处理 --> 处理中 : 后台 goroutine 接手
    处理中 --> 成功 : 处理器返回导入与去重条数
    处理中 --> 失败 : 业务错误记录错误码与消息，未知异常记为内部导入错误
    待处理 --> 失败 : 服务重启
    处理中 --> 失败 : 服务重启并删除临时文件
    成功 --> [*] : 启动时清理 30 天前的终态行
    失败 --> [*] : 同上
    note right of 待处理
        文件过大或后缀不在支持范围内会被拒绝
        同一类型同时只允许一个进行中的任务，重复上传被拒绝：IMPORT_IN_PROGRESS
        失败时记录错误码与消息（消息截断到 1000 字符），服务重启导致的失败错误码为 SERVER_RESTARTED
        进程内按类型串行，单进程有效
    end note
```

| `import_type` | 必需表头 | 写入方式 |
| --- | --- | --- |
| `LITE_INVENTORY` | 物资名称、型号规格、单位、数量、备注 | 全量替换（`DELETE` 全表 + 分批 2000 行 `INSERT`，单次 `commit`），无逐行状态 |
| `MATERIAL_CODE_LIBRARY` | 编码（物料编码）、名称（物料名称）、型号、记账单位名称（单位）；可选「参考美元单价」 | 编码库全量替换；含可选列时在同一事务内按编码增量新增/更新 `material_price.unit_price`（参考美元单价 × 7 换算，0.00/空值跳过并保留旧值） |
| `MATERIAL_PRICE` | 货品编码、全成本单价-人民币（价格表里「货品编码」即物料编码） | 同上（写 `material_price`，按编码在物料编码库页面展示） |
| `HUAXING_INVENTORY` | 见导入模板 | 同上 |

`MATERIAL_CODE_LIBRARY` 同时兼容两种表头：旧模板的「编码 / 名称 / 型号 / 记账单位名称」与仓储管理导出表的「物料编码 / 物料名称 / 型号 / 单位」；表头里的空白忽略（导出表的「型号」列头带尾部 Tab 也能识别），其余列（序号、旧物料编码、启用状态等）一律忽略。名称以 `(停)`（兼容全角 `（停）` 与首尾空白）结尾的停用编码在解析阶段自动排除（不参与校验与去重），条数随任务结果（`excluded_stopped_count`）回报；Excel 导入与油猴脚本同步共用同一导入接口，两种入口都会排除。型号是自由文本，超过 `VARCHAR(255)` 的部分截断保存，截断条数随任务结果（`truncated_model_spec_count`）回报。读取器还把 `<dimension>` 只当提示（仓储导出文件会错写成 `A1`），并把 `t="n"` 单元格里的非数值文本按文本兜底，避免个别坏单元格让整表读取失败。若表头含「参考美元单价」列，非零值先乘以 7 并按 6 位小数银行家舍入后写入 `material_price.unit_price`（同事务、按编码 upsert，不删除其它编码），0.00、空值与非数值跳过并保留已有价格（`reference_usd_price_imported_count` / `reference_usd_price_skipped_count`），负数或折算后超范围整表失败（`MATERIAL_CODE_IMPORT_INVALID_REFERENCE_USD_PRICE`）；旧模板没有该列时不动价格库。

物料编码库与价格表的「上次导入时间」（`GET /procurement/material-codes/last-import`）直接取数据表行的最新 `created_at`：整表替换导入时由后端把当前时刻写入每行 `created_at`，即使 `excel_import_job` 历史任务按保留期清理后导入时间也不会丢失，Excel 导入与油猴脚本同步都会刷新该时间。

`MATERIAL_PRICE` 只取「货品编码 + 全成本单价-人民币」两列（平台导出的 SAP 对账表里还有物料编码、物料名称、结存、结算单价、更新月份等列，一律不导入）；没有货品编码的行（空单元格，或平台把「没有货品编码」写进该列）、单价不是有效数值的行（空单元格、「-」占位符，或「配件」这类非价格文本）都跳过，两类跳过的条数随任务结果（`skipped_missing_code` / `skipped_missing_price`）回报；只有单价能解析成数值却超出 `DECIMAL(18, 6)` 可存范围（负数 / 整数超 12 位）才整表失败、不动现有数据。

解析失败的错误码以类型前缀区分，如 `LITE_IMPORT_HEADERS_MISSING`、`HUAXING_IMPORT_CODE_REQUIRED`、`MATERIAL_CODE_IMPORT_DUPLICATE`、`MATERIAL_PRICE_IMPORT_INVALID_PRICE`。

### Excel 导出任务

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 待处理 : 创建导出（立即返回任务号）
    待处理 --> 处理中 : 后台 goroutine 接手
    处理中 --> 成功 : 生成文件并保留 3 天
    处理中 --> 失败 : 业务错误或未知异常，半成品文件立即删除
    待处理 --> 失败 : 服务重启
    成功 --> 已过期 : 3 天后清理任务删除行与文件
    失败 --> [*] : 3 天后清理行
    note right of 待处理
        导出允许并发，不像导入那样串行
        记录结果导出行数超过上限时任务直接失败：EXPORT_RESULT_LIMIT_EXCEEDED
        下载缺失或过期的文件被拒绝：EXPORT_FILE_EXPIRED
        写盘中途崩溃留下的临时文件 24 小时后被清理
    end note
```

```mermaid
flowchart LR
    A["导出"] --> B["异步任务：计划结果、记录结果、申购评审表<br/>生成任务号、轮询进度、按文件号下载"]
    A --> C["同步返回：未编码清单、WMS 申购表"]
    C --> D["必填字段缺失时导出被拒绝：WMS 申购表 / 申购评审表字段不足"]
    B --> E["文件保留 3 天，过期或缺失的下载被拒绝"]
    B --> F["任务状态只对创建者与系统管理员可见，文件本身按文件号匿名下载"]
```

### Webhook 投递

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 待投递 : 事件入队（按订阅事件为每个启用渠道建一条）
    待投递 --> 投递中 : worker 每 2 秒认领一条，尝试次数加一
    投递中 --> 成功 : 平台返回成功码
    投递中 --> 待投递 : 失败且未满 5 次重试，按退避时间重排
    投递中 --> 失败 : 第 6 次尝试失败
    投递中 --> 投递中 : 投递中超过 5 分钟租约后被重新认领
    note right of 待投递
        退避 1 / 5 / 15 / 60 / 180 分钟
        认领时跳过已锁定行，多 worker 不会重复投递
        进程崩溃后由租约超时恢复，无需重启清理
    end note
    note left of 成功
        终态没有重试入口
        环境变量变更需重启服务；已入队的投递不受影响
    end note
```

Webhook 渠道配置只来自服务端环境变量：

```mermaid
flowchart TD
    A["启动读取 APP_*_WEBHOOK_*"] --> B{"ENABLED？"}
    B -- "否" --> D["渠道关闭，不产生新投递"]
    B -- "是" --> C{"URL 已填？"}
    C -- "否" --> N1["启动失败：启用时必须配置 URL"]
    C -- "是" --> E{"EVENTS 包含事件？"}
    E -- "否" --> D
    E -- "是" --> F["事件入队，投递失败按 1/5/15/60/180 分钟重试"]
```

管理端不再提供渠道地址 / 密钥 / 订阅事件的读取或保存接口，也没有「测试推送」接口；地址不合法或平台拒绝会在投递阶段记入 `webhook_delivery.last_error` 并按退避重试。

</TabsContent>

<TabsContent id="t4">

### 隐患整改状态

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 待整改 : 登记隐患
    待整改 --> 整改受阻 : 客观条件不允许（备件未到、需停产窗口）
    待整改 --> 已整改 : 整改完成并复查验收
    整改受阻 --> 待整改 : 条件恢复后继续整改
    整改受阻 --> 已整改 : 条件恢复并完成整改
    已整改 --> 待整改 : 复查不通过，退回重新整改
```

状态是**普通可编辑字段**，没有服务端流转校验，也不记录流转历史：登记时缺省「待整改」，
之后由 `PATCH /api/v1/hazards/{id}`（带 `version` 乐观锁）修改；网页端与小程序端共用同一个端点，
请求体只传需要更新的字段（小程序整改跟进只传状态 / 整改员工 / 复查人 / 备注 / 整改后图片 / version），
复用同一套字段校验与状态机。
判「逾期」只看数据不看状态机：`due_date` 早于今天且状态不是「已整改」，因此
待整改与整改受阻都可能逾期，今天到期不算逾期（与工作台卡片的统计口径一致）。
小程序端写操作按 `hazard:write` 权限位鉴权；入口与按钮的展示同样只看权限位，不再有 `hazards_mode` 功能开关。

### 工作任务的完成度

工作管理没有任务状态机：一行一个任务，进度用 `progress`（0~100 的整数百分比）表达，
100 即「已完成」；`PATCH /api/v1/work/tasks/{id}`（带 `version` 乐观锁）可任意改写，
唯一的服务端校验是完成时间不得早于开始时间（400 `WORK_DATE_RANGE`）。
筛选「未完成 / 已完成」以 100 为界，不做状态流转校验、不记录流转历史。

### 责任单位与隐患类型字典

```mermaid
flowchart TD
    A["删除责任单位 / 隐患类型"] --> B{"是否已被隐患记录引用"}
    B -- "是" --> C["409 拒绝：HAZARD_UNIT_IN_USE / HAZARD_TYPE_IN_USE"]
    B -- "否" --> D["物理删除"]
    D --> E["名称 / 大类+小类组合可被后续新建复用"]
```

隐患、责任单位与隐患类型都是**物理删除**（无软删除列）：删除后名称与「大类+小类」组合
即可重新使用，不存在软删行占用唯一索引的问题。责任单位停用（`enabled=false`）只影响登记
下拉是否可选，不影响历史隐患。

</TabsContent>

<TabsContent id="t3">

### 小程序用户

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 未绑定 : 静默登录，微信身份尚未建档
    未绑定 --> 未绑定 : 返回注册凭证（10 分钟有效）并要求补档案
    未绑定 --> 已启用 : 提交姓名与所属组织建档（注册开关开启时）
    已启用 --> 已合并 : 身份合并（身份转移到目标用户，源用户删除）
    已启用 --> [*] : 删除
    note right of 已启用
        注册开关关闭时新用户无法建档：MINI_PROGRAM_REGISTRATION_DISABLED
    end note
    note left of 已启用
        每次静默登录刷新「最近使用时间」，不递增版本号
        合并到自身被拒绝：MINI_PROGRAM_USER_MERGE_SAME_ACCOUNT
        微信换码失败：WECHAT_AUTH_FAILED / WECHAT_AUTH_UNAVAILABLE
    end note
```

### 权限位

功能是否展示与可写不再有配置：管理端与小程序端统一按 `app_user.permissions` 位图判断。小程序首页入口按各模块 `:read` 权限显示，写操作（出库、隐患登记 / 整改）按 `:write` 权限显示；网页侧栏主 tab 同理。二级库 Pro 与二级库 Lite 没有运行模式：两者是独立权限位，可以单独或同时授予；后端数据接口按同一权限位鉴权。

### 物资小程序码

```mermaid
flowchart LR
    A["生成物资小程序码"] --> B{"带了 env 与 appid 查询参数？"}
    B -- "缺失" --> N0["拒绝：422 VALIDATION_ERROR（env / appid 是必填查询参数）"]
    B -- "都带了" --> D{"appid 在已配置的小程序列表里？"}
    D -- "不在" --> N1["拒绝：微信凭据未配置（503 WECHAT_NOT_CONFIGURED）"]
    D -- "在" --> C["调用微信接口生成"]
    C -- "微信侧失败" --> N2["返回上游失败（WECHAT_MINI_PROGRAM_CODE_FAILED）"]
```

### 分享链接生命周期

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 生效 : 创建分享（按选项换算到期时间，永久则无到期时间）
    生效 --> 生效 : 修改展示列或到期时间（含改为永久）
    生效 --> 已过期 : 到达到期时间，行仍在库中
    生效 --> [*] : 撤回（行被删除）
    已过期 --> [*] : 每日清理任务删除行
    note right of 生效
        展示列为空表示默认列：该类型的全部列去掉「状态」
        非创建者且无系统管理权限不能修改或撤回
        勾选项包含不存在的计划 / 记录会被拒绝
    end note
    note left of 已过期
        读取已过期链接：SHARE_EXPIRED；读取不存在的链接：SHARE_NOT_FOUND
        展示列包含该类型不支持的列会被拒绝；非创建者且无系统管理权限的修改或撤回被拒绝
    end note
```

### 检修任务单状态

```mermaid
stateDiagram-v2
    direction LR
    [*] --> 待接单 : 报修登记（生成任务单号）
    待接单 --> 维修中 : 接单（repair:write_all，写入检修负责人与接修时间）
    待接单 --> 已取消 : 撤销（报修人本人或 repair:write_all，原因必填）
    维修中 --> 待验收 : 完成检修（处理办法必填，完成时间默认当前）
    待验收 --> 已关闭 : 报修人验收（验收结果必填，写入验收人与验收时间）
```

与隐患不同，检修任务单的服务端**强制状态流转**：接单只接受「待接单」、完成只接受「维修中」、验收只接受「待验收」、撤销只接受「待接单」，非法流转返回 409 `INVALID_STATUS_TRANSITION`。所有动作都带 `version` 乐观锁（`VERSION_CONFLICT`）。

| 动作 | 接口 | 权限 | 写入 |
| --- | --- | --- | --- |
| 报修登记 | `POST /repairs` | `repair:create` | 任务单号（报修时间 `yyyymmddHHMMSS`，撞号顺延一秒）、报修人姓名 / 部门快照、状态「待接单」 |
| 编辑报修 | `PATCH /repairs/{id}` | 本人 + `repair:write`（仅待接单）或 `repair:write_all` | 报修字段 / 报修图片；检修字段只有 `write_all` 能改 |
| 接单 | `POST /repairs/{id}/accept` | `repair:write_all` | 状态「维修中」、检修负责人 = 当前用户、接修时间 = 当前时间、检修部门默认当前用户所属组织 |
| 完成检修 | `POST /repairs/{id}/complete` | `repair:write_all` | 状态「待验收」、处理办法（必填）、完成时间（默认当前）、六项安全确认、完工图片 |
| 验收 | `POST /repairs/{id}/verify` | 本人 + `repair:write` 或 `repair:write_all` | 状态「已关闭」、验收结果（必填）、验收人、验收时间 |
| 撤销 | `POST /repairs/{id}/cancel` | 本人 + `repair:write` 或 `repair:write_all` | 状态「已取消」、撤销原因（必填）、撤销时间 |

查看范围同样由权限决定：无 `repair:read_all` 时列表强制只返回 `reporter_id = 当前用户` 的单据，详情按「本人或全局」判定；任务单不做物理删除。统计页的「本月报修 / 本月关闭」按上海时区自然月统计。

</TabsContent>

</Tabs>

相关页面：[数据模型](/dev-data-model)、[数据流](/dev-flows)、[架构设计](/dev-architecture)。
