# 错误码总表

> 后端当前会返回的全部业务错误码，按分类列出；「HTTP」列是该 code 实际返回的状态码。

## 认证与权限

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `INVALID_CREDENTIALS` | 401 | 用户名或密码错误 | `api/system` |
| `TOO_MANY_LOGIN_ATTEMPTS` | 429 | 登录失败次数过多，请稍后再试 | `api/system` |
| `TURNSTILE_FAILED` | 403 | 人机验证未通过或已失效，请完成验证后重试 | `api/system`、`security/turnstile` |
| `INVALID_REFRESH_TOKEN` | 401 | 续期凭证无效或已过期 | `api/system` |
| `INVALID_HANDOFF_CODE` | 400 | 登录交接码无效或已过期（小程序进入网页版的一次性 code） | `service/handoff` |
| `INVALID_TOKEN` | 401 | 接口令牌无效 | `auth` |
| `UNAUTHORIZED` | 401 | 请先登录 | `auth` |
| `FORBIDDEN` | 403 | 没有执行此操作的权限（非权限位门禁的属主校验，如撤回分享链接） | `service/share` |
| `PERMISSION_DENIED` | 403 | 没有执行此操作的权限（权限位图不包含所需权限） | `auth`（`RequirePermission`） |
| `QR_SESSION_EXPIRED` | 400 | 登录二维码已过期或已被消费，请刷新后重新扫码 | `service/qrlogin` |
| `USER_SCRIPT_SESSION_EXPIRED` | 400 | 授权会话已过期或已被使用，请回到脚本重新打开授权窗口 | `service/userscriptauth` |
| `USER_SCRIPT_SESSION_CONFLICT` | 409 | 该授权窗口已被其他账号确认，请重新打开授权窗口 | `service/userscriptauth` |
| `QR_SESSION_CONFLICT` | 409 | 扫码登录会话已被其他账号确认 | `service/qrlogin` |
| `WECHAT_AUTH_FAILED` | 401 | 微信登录凭证无效，请重试 | `service/miniprogram` |
| `MINI_PROGRAM_REGISTRATION_DISABLED` | 403 | 当前暂未开放新用户绑定 | `service/miniprogram` |
| `ARCHIVED_PURCHASE_PLAN_FORBIDDEN` | 403 | 仅系统管理员可查询已归档申购计划 | `api/purchase` |
| `ARCHIVED_PURCHASE_PLAN_WRITE_FORBIDDEN` | 403 | 仅系统管理员可新建、修改、删除、归档或转入已归档申购计划 | `service/material`、`service/purchaserequest`、`service/agent` |

## 智能体

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `AGENT_NOT_CONFIGURED` | 503 | 智能体模型接口尚未配置（需设置 `APP_AGENT_LLM_*` 环境变量） | `service/agent` |
| `AGENT_UNAVAILABLE` | 400 | 智能体不存在、已停用或未配置提示词，无法使用 | `service/agent` |
| `CONVERSATION_ARCHIVED` | 409 | 会话已归档，需先取消归档后才能继续对话 | `service/agent` |
| `INVALID_MESSAGE` | 400 | 智能体 WebSocket 帧不是有效 JSON / 缺少 `type` / 首帧不是 `auth` / 使用了未知消息类型 | `api/agent`（WS 协议） |
| `IDLE_TIMEOUT` | 无固定 | 智能体 WebSocket 连接空闲超时（60 秒未收到任何帧），连接随后关闭 | `api/agent`（WS 协议） |

## 智能体 Bot（微信 ClawBot）

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `WECHAT_BOT_BIND_SESSION_EXPIRED` | 400 | 扫码会话不存在、已过期或不属于当前用户（重新创建二维码） | `service/agent` |
| `WECHAT_BOT_VERIFY_CODE_INVALID` | 400 | 配对数字不是 4-8 位数字 | `service/agent` |
| `WECHAT_BOT_SESSION_EXPIRED` | 409 | 微信 Bot 凭证已失效（上游 ret/errcode -14），需要重新扫码绑定 | `service/agent` |
| `WECHAT_BOT_UPSTREAM_ERROR` | 502 | 微信 Bot 接口返回非 0 ret，`details.ret` 为上游错误码 | `service/agent` |
| `WECHAT_BOT_INVALID_RESPONSE` | 502 | 微信 Bot 服务返回无法解析的响应 | `service/agent` |
| `WECHAT_BOT_UNAVAILABLE` | 503 | 访问微信 Bot 服务失败（网络错误 / 上游 5xx） | `service/agent` |

## 申购项目（数据归属与筛选）

> 项目只属于申购计划与申购记录，并作为这两类列表的普通筛选条件（缺省 / `all` 为全部项目）；必须归属项目的写操作缺少有效 `?project_id=` 时返回 `PROJECT_REQUIRED`。物料编码库、价格、周期模板、分享链接、导入导出任务、图片关联及仓库 / 隐患 / 台账 / 工作等全局接口不读取该参数。

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `PROJECT_REQUIRED` | 400 | 必须归属项目的操作缺少有效 `project_id`，或项目域 SQL 在未设定项目上下文时执行 | `db`（`Session.ProjectID`）、`auth`（`RequireProject` / `OptionalProject`） |
| `PROJECT_NOT_FOUND` | 400 | 项目不存在 | `auth`、`service/project` |
| `PROJECT_DISABLED` | 400 | 项目已停用，请切换到其他项目 | `auth` |
| `PROJECT_MISMATCH` | 409 | 不能跨项目写入或删除数据 | `apperr`（默认状态码已登记；业务 SQL 显式按 `project_id` 过滤，当前没有调用点会返回它） |
| `PROJECT_IS_DEFAULT` | 409 | 默认项目不能停用、删除或取消默认（请改设其他项目为默认） | `service/project` |
| `PROJECT_IN_USE` | 409 | 项目下已有业务数据，不能删除（请改为停用） | `service/project` |
| `DUPLICATE_PROJECT_NAME` | 409 | 项目名称已存在 | `service/project` |
| `DUPLICATE_ORGANIZATION_NAME` | 409 | 同一上级下已有同名组织 | `service/organization` |
| `ORGANIZATION_HAS_CHILDREN` | 409 | 组织下还有下级，不能删除 | `service/organization` |
| `ORGANIZATION_IN_USE` | 409 | 组织下还有用户，不能删除（请先把用户移到其他组织） | `service/organization` |
| `ORGANIZATION_IS_DEFAULT` | 409 | 默认组织不能删除，也不能直接取消（请先把其他组织设为默认） | `service/organization` |
| `ORGANIZATION_DEFAULT_MISSING` | 409 | 未配置默认组织（组织架构里没有 `is_default` 节点） | `service/organization` |
| `ORGANIZATION_MAX_LEVEL` | 400 | 组织最多 3 层，新增下级或改上级后会超过层级上限 | `service/organization` |
| `INVALID_ORGANIZATION_PARENT` | 400 | 上级组织非法（不能把组织挂到它自己下面） | `service/organization` |

## 并发与状态流转

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `VERSION_CONFLICT` | 409 | 数据已被其他用户修改，请刷新后重试（details 带 `expected`/`actual`） | `apperr`（`ValidateVersion`） |
| `INVALID_STATUS_TRANSITION` | 409 | 当前状态不允许执行此操作（details 带 `current_status`/`action`） | `apperr`（`InvalidTransition`；当前没有调用点会返回它） |
| `DATA_CONFLICT` | 409 | 数据约束冲突 | `web`（`WriteError`） |
| `REQUEST_IN_PROGRESS` | 409 | 同一幂等键的上一次提交仍在处理中，请稍后重试（响应带 `Retry-After: 1`） | `web`（幂等层） |
| `RESOURCE_BUSY` | 409 | 同一资源正在执行互斥操作，请稍后重试 | `service/importjob`、`service/purchaserequest`、`service/agent` |
| `IDEMPOTENCY_KEY_REQUIRED` | 400 | 写请求缺少 `Idempotency-Key` 请求头（POST/PUT/PATCH/DELETE 必填） | `web`（幂等层） |
| `IDEMPOTENCY_KEY_INVALID` | 400 | `Idempotency-Key` 格式无效（仅支持 1-64 位可见 ASCII 字符） | `web`（幂等层） |
| `IDEMPOTENCY_KEY_REUSED` | 409 | 同一幂等键已用于另一次不同内容的提交，请刷新页面后重试 | `web`（幂等层） |
| `DUPLICATE_MATERIAL` | 409 | 相同名称、型号规格和单位的物资已存在 | `service/material` |
| `DUPLICATE_USERNAME` | 409 | 用户名已存在 | `service/dictionary` |
| `INVALID_PERMISSIONS` | 422 | 用户保存时包含未知的权限键（details 带 `permissions`） | `service/dictionary` |
| `CANNOT_MERGE_SELF` | 400 | 不能将账号合并到自身 | `service/dictionary` |
| `USER_HAS_REFERENCES` | 409 | 该账号存在业务数据引用（导出任务 / 分享链接 / 备忘录等），无法合并或删除 | `service/dictionary` |
| `THIRD_PARTY_ACCOUNT_ALREADY_BOUND` | 409 | 该三方账号已绑定其他用户 | `service/thirdparty` |
| `PLAN_ALREADY_MOVED` | 409 | 部分申购计划已转入申购记录（仅混合了已转换与未转换 id 时返回） | `service/purchaserequest` |
| `STOCK_MATERIAL_IN_USE` | 409 | 该物资已有出入库操作记录，仅支持编辑，不能删除 | `service/material` |
| `MATERIAL_CODE_REQUIRED` | 409 | 未编码物资不能转入申购记录 | `service/purchaserequest` |
| `BALANCE_MISSING` | 409 | 库存余额记录不存在 | `service/inventory` |
| `INSUFFICIENT_QUANTITY` | 409 | 冲销数量超过剩余可冲数量 | `service/inventory` |
| `QUANTITY_BELOW_REVERSED` | 409 | 修改后的数量小于已冲销数量，或删除已冲销的物资行 | `service/inventory` |
| `INVALID_REVERSAL_LINE` | 400 | 冲销行不在原流水内 | `service/inventory` |
| `REVERSAL_NOT_ALLOWED` | 409 | 冲销记录不能再被冲销或编辑 | `service/inventory` |
| `CANNOT_DELETE_CURRENT_USER` | 409 | 不能删除当前登录用户 | `service/dictionary` |
| `IMPORT_IN_PROGRESS` | 409 | 同类导入任务正在进行中 | `service/importjob` |
| `FILE_IN_USE` | 409 | 图片已被业务引用，不能删除 | `service/file` |
| `WECHAT_USER_CREATE_CONFLICT` | 409 | 微信用户创建冲突，请重新登录 | `service/miniprogram` |
| `DUPLICATE_HAZARD_UNIT` | 409 | 责任单位名称已存在 | `service/hazard` |
| `DUPLICATE_HAZARD_TYPE` | 409 | 同一「大类 + 小类」的隐患类型已存在 | `service/hazard` |
| `HAZARD_UNIT_IN_USE` | 409 | 责任单位已被隐患记录引用，无法删除 | `service/hazard` |
| `HAZARD_TYPE_IN_USE` | 409 | 隐患类型已被隐患记录引用，只能修改，不能删除 | `service/hazard` |
| `DUPLICATE_LEDGER_TAG` | 409 | 同一层级下已有同名标签 | `service/ledger` |
| `LEDGER_TAG_HAS_CHILDREN` | 409 | 标签下还有子标签，不能删除 | `service/ledger` |
| `LEDGER_TAG_IN_USE` | 409 | 标签（或其子标签）已被台账记录引用，不能删除 | `service/ledger` |
| `LEDGER_ITEM_HAS_CHILDREN` | 409 | 台账下还有下级台账，不能删除 | `service/ledger` |

## 请求与业务校验

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `VALIDATION_ERROR` | 422 | 请求字段或筛选参数不合法 | `web`（参数校验）、各路由包与 service |
| `NOT_FOUND` | 400 | 资源不存在（不区分物资/用户/流水，message 里带具体对象） | 全局 |
| `BUSINESS_REASON_REQUIRED` | 400 | 出库必须填写用途 | `service/inventory` |
| `RECEIVER_REQUIRED` | 400 | 出库必须填写领用人 | `service/inventory` |
| `INVALID_RECEIVER` | 400 | 只有出库业务可以填写领用人 | `service/inventory` |
| `INVALID_RECEIVER_UNIT` | 400 | 只有出库业务可以填写领用单位 | `service/inventory` |
| `INVALID_SOURCE_TYPE` | 400 | 初始化业务只能是入库 | `service/inventory` |
| `INVALID_QUANTITY_PRECISION` | 400 | 数量小数位超出限制 | `service/common` |
| `EXPORT_RESULT_LIMIT_EXCEEDED` | 400 | 查询结果超过导出行数上限，请缩小筛选范围 | `api/purchase`、`api/exportjob` |
| `PURCHASE_APPLICATION_EXPORT_FIELDS_REQUIRED` | 409 | 导出 WMS 申购表前需补全字段（message 列出缺失项） | `service/material` |
| `PURCHASE_APPROVAL_EXPORT_FIELDS_REQUIRED` | 409 | 导出申购评审表前需补全字段 | `service/material` |
| `LEDGER_TAG_MAX_LEVEL` | 400 | 标签最多 3 层：不能在已到第 3 层的节点下新增子标签，也不能把标签移到会超过 3 层的位置或它自己的子孙下 | `service/ledger` |
| `LEDGER_PARENT_CYCLE` | 400 | 台账层级不能指向自身或自己的下级台账（不能形成环） | `service/ledger` |
| `INVALID_TAG_ID` | 400 | 标签不存在（details 带 `tag_ids`） | `service/ledger` |
| `WORK_DATE_RANGE` | 400 | 完成时间早于开始时间（两者都填时校验） | `service/work` |
| `HAZARD_UNIT_PERSON_REQUIRED` | 400 | 责任单位未配置责任人（单位与责任人一一对应） | `service/hazard` |

## 图片与文件

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `INVALID_IMAGE` | 400 | 图片无法解码 | `service/file` |
| `INVALID_IMAGE_ID` | 400 | 图片不存在 | `service/material`、`service/hazard`、`service/ledger`、`service/work` |
| `FILE_MISSING` | 400 | 图片文件不存在（记录在库但磁盘缺失） | `service/file` |
| `INVALID_IMAGE_TYPE` | 400 | 仅支持 JPEG、PNG 或 WebP 图片 | `service/file` |
| `IMAGE_TOO_LARGE` | 413 | 单张图片超过 10 MB | `service/file` |
| `FILE_ALREADY_DELETED` | 409 | 图片已提交删除，保留 7 天后由凌晨清理任务清除 | `service/file` |

## 表格导入

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `UNSUPPORTED_EXCEL_FILE` | 400 | 仅支持 `.xls`、`.xlsx` 或 `.csv` | `service/importfile` |
| `INVALID_EXCEL_FILE` | 400 | 无法读取 Excel 文件 | `service/importfile` |
| `INVALID_CSV_FILE` | 400 | 无法解析 CSV 编码（需 UTF-8 或 GBK） | `service/importfile` |
| `EXCEL_FILE_TOO_LARGE` | 400 | 导入文件超过大小上限 | `service/importjob` |
| `HUAXING_IMPORT_EMPTY` / `LITE_IMPORT_EMPTY` / `MATERIAL_CODE_IMPORT_EMPTY` / `MATERIAL_PRICE_IMPORT_EMPTY` | 400 | 表格中没有可导入的数据 | `service/huaxing`、`service/lite`、`service/codelib`、`service/price`（按导入类型） |
| `HUAXING_IMPORT_HEADERS_MISSING` / `LITE_IMPORT_HEADERS_MISSING` / `MATERIAL_CODE_IMPORT_HEADERS_MISSING` / `MATERIAL_PRICE_IMPORT_HEADERS_MISSING` | 400 | 缺少必需列（message 列出列名） | `service/huaxing`、`service/lite`、`service/codelib`、`service/price`（按导入类型） |
| `HUAXING_IMPORT_CODE_REQUIRED` / `LITE_IMPORT_NAME_REQUIRED` / `MATERIAL_CODE_IMPORT_CODE_REQUIRED` | 400 | 某行缺少必需字段 | `service/huaxing`、`service/lite`、`service/codelib`、`service/price`（按导入类型） |
| `HUAXING_IMPORT_INVALID_QUANTITY` / `LITE_IMPORT_INVALID_QUANTITY` | 400 | 某行数量不是有效数值 | `service/huaxing`、`service/lite`、`service/codelib`、`service/price`（按导入类型） |
| `HUAXING_IMPORT_VALUE_TOO_LONG` / `LITE_IMPORT_VALUE_TOO_LONG` / `MATERIAL_CODE_IMPORT_VALUE_TOO_LONG` / `MATERIAL_PRICE_IMPORT_VALUE_TOO_LONG` | 400 | 某行单元格超长 | `service/huaxing`、`service/lite`、`service/codelib`、`service/price`（按导入类型） |
| `MATERIAL_CODE_IMPORT_UNIT_REQUIRED` | 400 | 某行缺少记账单位名称（仓储导出表里叫「单位」） | `service/codelib` |
| `MATERIAL_CODE_IMPORT_DUPLICATE` / `MATERIAL_PRICE_IMPORT_DUPLICATE` | 400 | 表格内编码重复 | `service/huaxing`、`service/lite`、`service/codelib`、`service/price`（按导入类型） |
| `MATERIAL_PRICE_IMPORT_INVALID_PRICE` | 400 | 「全成本单价-人民币」能解析成数值但超出可存范围（负数 / 整数超 12 位）；空值、「配件」这类非数值文本按「没有价格」跳过，不报错 | `service/price` |
| `MATERIAL_CODE_IMPORT_INVALID_REFERENCE_USD_PRICE` | 400 | 物料表的「参考美元单价」为负数，或乘以 7 折算为人民币后超出可存范围（超过 12 位整数）；空值、非数值与 0.00 跳过并保留已有价格 | `service/price` |

## 导出任务

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `EXPORT_FILE_EXPIRED` | 400 | 导出文件已过期或不存在，请重新导出 | `service/exportjob` |
| `INTERNAL_EXPORT_ERROR` | 400 | 导出任务未返回有效结果 | `service/exportjob` |
| `EXPORT_TEMPLATE_MISSING` | 400 | 导出模板缺失（检查 `server/templates/`，运行时目录由环境变量 APP_TEMPLATE_DIR 指定） | `service/excelexport` |
| `EXPORT_TEMPLATE_INVALID` | 400 | 导出模板编码错误 | `service/excelexport` |

## 分享链接

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `SHARE_NOT_FOUND` | 400 | 分享链接不存在或已失效 | `service/share` |
| `SHARE_EXPIRED` | 400 | 分享链接已失效，请联系分享人重新分享 | `service/share` |

## 微信小程序（上游）

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `WECHAT_NOT_CONFIGURED` | 503 | 微信小程序登录尚未配置 | `service/miniprogram` |
| `WECHAT_CONFIGURATION_INVALID` | 503 | AppID 与 AppSecret 配置无效 | `service/miniprogram` |
| `WECHAT_AUTH_UNAVAILABLE` | 503 | 微信登录服务暂时不可用 | `service/miniprogram` |
| `WECHAT_AUTH_INVALID_RESPONSE` | 502 | 微信登录服务返回异常 | `service/miniprogram` |
| `WECHAT_ACCESS_TOKEN_FAILED` | 502 | 微信接口凭证获取失败 | `service/miniprogram` |
| `WECHAT_ACCESS_TOKEN_UNAVAILABLE` | 503 | 微信接口调用暂时不可用 | `service/miniprogram` |
| `WECHAT_MINI_PROGRAM_CODE_FAILED` | 502 | 小程序码生成失败 | `service/miniprogram` |
| `WECHAT_MINI_PROGRAM_CODE_INVALID_RESPONSE` | 502 | 小程序码生成服务返回异常 | `service/miniprogram` |
| `WECHAT_MINI_PROGRAM_CODE_UNAVAILABLE` | 503 | 小程序码生成服务暂时不可用 | `service/miniprogram` |
| `WECHAT_MINI_PROGRAM_SCHEME_FAILED` | 502 | 小程序授权链接生成失败 | `service/miniprogram` |
| `WECHAT_MINI_PROGRAM_SCHEME_INVALID_RESPONSE` | 502 | 小程序授权链接生成服务返回异常 | `service/miniprogram` |
| `WECHAT_MINI_PROGRAM_SCHEME_UNAVAILABLE` | 503 | 小程序授权链接生成服务暂时不可用 | `service/miniprogram` |

## Webhook / 自定义推送

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `DUPLICATE_PUSH_CHANNEL` | 409 | 推送渠道名称已存在 | `service/pushchannel` |
| `INVALID_PUSH_CREDENTIALS` | 500 | 推送渠道凭证无法解密（加密密钥不匹配） | `service/pushchannel` |
| `PUSH_TEST_FAILED` | 502 | 管理端测试推送失败（上游返回错误或网络不可达） | `api/system` |

## 系统与框架

| code | HTTP | 含义 | 主要来源 |
| --- | --- | --- | --- |
| `ROUTE_NOT_FOUND` | 400 | 接口路径不存在（框架 404 重映射） | `app`（Gin `NoRoute`） |
| `INTERNAL_SERVER_ERROR` | 500 | 服务内部异常 | `web`、`middleware`（panic 兜底） |
| `DATABASE_ERROR` | 500 | 数据库操作失败 | `web`（`WriteError`） |
| `DATABASE_QUERY_ERROR` | 500 | 数据库查询执行失败 | `web`（`WriteError`） |
| `DATABASE_UNAVAILABLE` | 503 | 数据库暂时不可用 | `web`（`WriteError`）、`app`（`/health`） |
| `CACHE_UNAVAILABLE` | 503 | Redis 缓存服务暂时不可用（扫码会话、登录锁定、幂等状态与关键写路径的并发锁依赖它） | `service/qrlogin`、`service/userscriptauth`、`service/common`、`service/agent`、`app`（`/health`） |

## 不在上表的码

- `HTTP_ERROR`：请求方法与路由不匹配时由 Gin 的 `NoMethod`（`internal/app`）返回，状态码 405，message 为 `Method Not Allowed`；不在默认状态码表里。
- SERVER_RESTARTED：异步任务（Excel 导入/导出）记录的 `error_code` 字段内部标记（服务重启导致任务中断），不是 HTTP 错误响应的 `code`。

## 新增错误码时的要求

1. 在 `server/internal/apperr` 的 `defaultStatusByCode` 里登记默认状态码（除非所有调用点都用 `WithStatus` 显式指定）。
2. 在本页对应分类下补一行：code、HTTP 状态码、含义、来源包。
3. 运行 `cd server && go test ./...`（含文档一致性校验）。
