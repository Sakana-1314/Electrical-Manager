/**
 * 前端 API 契约类型层。
 *
 * 单一事实源：docs/openapi.yaml（由后端 export_openapi.py 导出）。
 * 自动生成：generated.raw.ts 由 openapi-typescript 从 openapi.yaml 生成（勿手改）。
 * 本文件：类型别名 + 前端自建视图模型。
 *  - 能一一映射到 openapi schema 的类型，直接 `export type X = components['schemas']['X']`，
 *    后端改契约后重新生成即自动同步。
 *  - 前端自建的视图模型 / 泛型 / Literal（openapi 中无对应 schema）保留手写定义。
 *
 * 生成命令：npm run generate:api（先 cd backend && python scripts/export_openapi.py 同步 yaml）
 */
import type { components } from './generated.raw'

/* ===== 类型枚举（映射自 openapi，值来自后端 domain/enums.go） ===== */
export type OperationType = components['schemas']['OperationType']
export type SourceType = components['schemas']['SourceType']
export type PurchasePlanStatus = components['schemas']['PurchasePlanStatus']
export type MiniProgramCodeEnv = components['schemas']['MiniProgramCodeEnv']
export type MiniProgramStockStatus = components['schemas']['MiniProgramStockStatus']

/* ===== 接口类型（映射自 openapi schema） ===== */
export type ApiError = components['schemas']['ApiError']
export type User = components['schemas']['UserRead']
export type UserApiTokenRead = components['schemas']['UserApiTokenRead']
export type ThirdPartyAccountRead = components['schemas']['ThirdPartyAccountRead']
export type ThirdPartyAccountCreate = components['schemas']['ThirdPartyAccountCreate']
export type ThirdPartyAccountUpdate = components['schemas']['ThirdPartyAccountUpdate']
export type ThirdPartyAppRead = components['schemas']['ThirdPartyAppRead']
export type ThirdPartyAppsRead = components['schemas']['ThirdPartyAppsRead']
export type PushChannelRead = components['schemas']['PushChannelRead']
export type PushChannelCreate = components['schemas']['PushChannelCreate']
export type PushChannelUpdate = components['schemas']['PushChannelUpdate']
export type PushEventRead = components['schemas']['PushEventRead']
export type PushEventsRead = components['schemas']['PushEventsRead']
export type PushChannelTestRead = components['schemas']['PushChannelTestRead']
export type PasswordChangeRequest = components['schemas']['PasswordChangeRequest']
export type UserCreate = components['schemas']['UserCreate']
export type UserUpdate = components['schemas']['UserUpdate']
/* 权限目录项：bit 是权限位图里的数值（用户权限按位判断） */
export type PermissionRead = components['schemas']['PermissionRead']
export type UserMergeRequest = components['schemas']['UserMergeRequest']
export type LoginRequest = components['schemas']['LoginRequest']
export type LoginResponse = components['schemas']['LoginResponse']
export type WechatLoginRequest = components['schemas']['WechatLoginRequest']
export type WechatLoginResponse = components['schemas']['WechatLoginResponse']
export type RegistrationRequest = components['schemas']['RegistrationRequest']
export type HandoffCodeRead = components['schemas']['HandoffCodeRead']
export type QrLoginSession = components['schemas']['QrLoginSessionRead']
export type QrLoginScheme = components['schemas']['QrLoginSchemeRead']
export type QrLoginResult = components['schemas']['QrLoginResultRead']
/** 油猴脚本弹窗授权：网页确认会话的响应。 */
export type UserScriptAuthSessionConfirmRead =
  components['schemas']['UserScriptAuthSessionConfirmRead']
export type TokenPairResponse = components['schemas']['TokenPairResponse']
export type AdvancedSettings = components['schemas']['AdvancedSettingsRead']
export type AdvancedSettingsWrite = components['schemas']['AdvancedSettingsUpdate']
/* 申购项目：只有申购数据挂在项目下，申购页面在左下角用户菜单切换。 */
export type Project = components['schemas']['ProjectRead']
export type ProjectCreate = components['schemas']['ProjectCreate']
export type ProjectUpdate = components['schemas']['ProjectUpdate']
/* 组织架构：全局树（一级组织 + 二级单位），管理端可编辑，用户与报修单引用。 */
export type Organization = components['schemas']['OrganizationRead']
export type OrganizationCreate = components['schemas']['OrganizationCreate']
export type OrganizationUpdate = components['schemas']['OrganizationUpdate']
export type MaterialCodeLibrary = components['schemas']['MaterialCodeLibraryRead']
/* 物料编码库页面的导入表格类型：material=物料表，price=价格表 */
export type MaterialCodeImportTable = components['schemas']['MaterialCodeImportTable']
export type MaterialCodeExists = components['schemas']['MaterialCodeExistsRead']
export type LastImport = components['schemas']['LastImportRead']
export type ExcelImportJobStatus = components['schemas']['ExcelImportJobStatus']
export type ExcelImportJob = components['schemas']['ExcelImportJobRead']
export type ExcelExportJobStatus = components['schemas']['ExcelExportJobStatus']
export type ExcelExportJob = components['schemas']['ExcelExportJobRead']
export type HuaXingInventory = components['schemas']['HuaXingInventoryRead']
export type HuaXingFilterOptions = components['schemas']['HuaXingFilterOptions']
export type LiteInventory = components['schemas']['LiteInventoryRead']
export type FileObject = components['schemas']['FileObjectRead']
export type ImageDigestMatch = components['schemas']['ImageDigestMatchRead']
export type Attachment = components['schemas']['AttachmentRead']
export type AttachmentDelete = components['schemas']['AttachmentDeleteRead']
export type AttachmentBulkDelete = components['schemas']['AttachmentBulkDeleteRead']
export type UnreferencedDeletionPreview =
  components['schemas']['UnreferencedDeletionPreviewRead']
export type ReplenishmentPolicy = components['schemas']['ReplenishmentPolicyRead']
export type StockMaterial = components['schemas']['StockMaterialRead']
export type InventoryBalance = components['schemas']['InventoryBalanceRead']
export type StockOperationLine = components['schemas']['StockOperationLineRead']
export type StockOperation = components['schemas']['StockOperationRead']
export type OperationUpdate = components['schemas']['OperationUpdate']
export type DashboardSummary = components['schemas']['DashboardSummaryRead']
export type PurchaseFilterOptions = components['schemas']['PurchaseFilterOptions']
export type PurchaseRecordFilterOptions = components['schemas']['PurchaseRecordFilterOptions']
export type PurchasePlanResultExportRequest =
  components['schemas']['PurchasePlanResultExportRequest']
export type PurchaseRecordResultExportRequest =
  components['schemas']['PurchaseRecordResultExportRequest']
export type PurchaseMaterial = components['schemas']['PurchaseMaterialRead']
export type PurchaseRecord = components['schemas']['PurchaseRecordRead']
export type PurchaseReorderRequest = components['schemas']['PurchaseReorderRequest']
export type PurchasePlanCopyRequest = components['schemas']['PurchasePlanCopyRequest']
export type PurchasePlanTemplate = components['schemas']['PurchasePlanTemplateRead']
export type PurchasePlanTemplateWrite = components['schemas']['PurchasePlanTemplateCreate']
export type PurchasePlanTemplateUpdate = components['schemas']['PurchasePlanTemplateUpdate']
export type PurchasePlanTemplateFilterOptions =
  components['schemas']['PurchasePlanTemplateFilterOptions']
export type VersionInfo = components['schemas']['VersionInfoRead']
export type ShareType = components['schemas']['ShareType']
export type ShareExpiryOption = components['schemas']['ShareExpiryOption']
export type ShareCreateRequest = components['schemas']['ShareCreateRequest']
export type ShareUpdateRequest = components['schemas']['ShareUpdateRequest']
export type ShareRead = components['schemas']['ShareRead']
export type ShareListRead = components['schemas']['ShareListRead']
export type SharePublicView = components['schemas']['SharePublicView']
export type Memo = components['schemas']['MemoRead']
export type MemoCreate = components['schemas']['MemoCreate']
export type MemoUpdate = components['schemas']['MemoUpdate']
export type Hazard = components['schemas']['HazardRead']
export type HazardWrite = components['schemas']['HazardCreate']
export type HazardUpdate = components['schemas']['HazardUpdate']
export type HazardStats = components['schemas']['HazardStatsRead']
export type HazardStatus = components['schemas']['HazardStatus']
export type HazardLevel = components['schemas']['HazardLevel']
export type HazardType = components['schemas']['HazardTypeRead']
export type HazardTypeWrite = components['schemas']['HazardTypeCreate']
export type HazardTypeUpdate = components['schemas']['HazardTypeUpdate']
export type HazardUnit = components['schemas']['HazardUnitRead']
export type HazardUnitWrite = components['schemas']['HazardUnitCreate']
export type HazardUnitUpdate = components['schemas']['HazardUnitUpdate']
export type HazardFilterOptions = components['schemas']['HazardFilterOptionsRead']
export type LedgerItem = components['schemas']['LedgerItemRead']
export type LedgerItemWrite = components['schemas']['LedgerItemCreate']
export type LedgerItemUpdate = components['schemas']['LedgerItemUpdate']
export type LedgerTag = components['schemas']['LedgerTagRead']
export type LedgerTagWrite = components['schemas']['LedgerTagCreate']
export type LedgerTagUpdate = components['schemas']['LedgerTagUpdate']
export type LedgerTagRef = components['schemas']['LedgerTagRefRead']
export type LedgerTree = components['schemas']['LedgerTreeRead']
export type LedgerTreeLocation = components['schemas']['LedgerTreeLocationRead']
export type LedgerTreeItem = components['schemas']['LedgerTreeItemRead']
/* 工作管理：一行一个任务（工作任务 / 事项或步骤 / 开始时间 / 完成时间 / 责任人 / 完成度 / 备注 / 标签 / 图片）。 */
export type WorkTask = components['schemas']['WorkTaskRead']
export type WorkTaskWrite = components['schemas']['WorkTaskCreate']
export type WorkTaskUpdate = components['schemas']['WorkTaskUpdate']

/* 检修作业：日常检修记录台账（报修 → 接单 → 完成 → 验收），全局数据。 */
export type Repair = components['schemas']['RepairRead']
export type RepairWrite = components['schemas']['RepairCreate']
export type RepairUpdate = components['schemas']['RepairUpdate']
export type RepairAcceptRequest = components['schemas']['RepairAcceptRequest']
export type RepairCompleteRequest = components['schemas']['RepairCompleteRequest']
export type RepairVerifyRequest = components['schemas']['RepairVerifyRequest']
export type RepairCancelRequest = components['schemas']['RepairCancelRequest']
export type RepairStats = components['schemas']['RepairStatsRead']

/* 智能体：配置、工具、资源、提示词模板、会话与流式消息。 */
export type AgentRead = components['schemas']['AgentRead']
export type AgentListRead = components['schemas']['AgentListRead']
export type AgentCreate = components['schemas']['AgentCreate']
export type AgentUpdate = components['schemas']['AgentUpdate']
export type AgentToolRead = components['schemas']['AgentToolRead']
export type AgentToolListRead = components['schemas']['AgentToolListRead']
export type AgentToolUpdateRequest = components['schemas']['AgentToolUpdateRequest']
export type AgentToolUpdateRead = components['schemas']['AgentToolUpdateRead']
export type AgentProfileRead = components['schemas']['AgentProfileRead']
export type AgentResourceRead = components['schemas']['AgentResourceRead']
export type AgentResourceListRead = components['schemas']['AgentResourceListRead']
export type AgentResourceCreate = components['schemas']['AgentResourceCreate']
export type AgentResourceUpdate = components['schemas']['AgentResourceUpdate']
export type AgentPromptArgument = components['schemas']['AgentPromptArgument']
export type AgentPromptTemplateRead = components['schemas']['AgentPromptTemplateRead']
export type AgentPromptTemplateListRead = components['schemas']['AgentPromptTemplateListRead']
export type AgentPromptTemplateCreate = components['schemas']['AgentPromptTemplateCreate']
export type AgentPromptTemplateUpdate = components['schemas']['AgentPromptTemplateUpdate']
export type AgentPromptRenderRequest = components['schemas']['AgentPromptRenderRequest']
export type AgentPromptRenderRead = components['schemas']['AgentPromptRenderRead']
export type AgentConversationCreate = components['schemas']['AgentConversationCreate']
export type AgentConversationRead = components['schemas']['AgentConversationRead']
export type AgentConversationPage = components['schemas']['AgentConversationPage']
export type AgentConversationDetail = components['schemas']['AgentConversationDetail']
export type AgentMessageRead = components['schemas']['AgentMessageRead']
export type AgentToolTraceEntry = components['schemas']['AgentToolTraceEntry']
/* 智能体 Bot（微信 ClawBot）：绑定概要、扫码会话与状态、配对数字。 */
export type AgentBotCommandRead = components['schemas']['AgentBotCommandRead']
export type AgentBotBindingRead = components['schemas']['AgentBotBindingRead']
export type AgentBotQrSessionRead = components['schemas']['AgentBotQrSessionRead']
export type AgentBotQrStatusRead = components['schemas']['AgentBotQrStatusRead']
export type AgentBotVerifyCodeRequest = components['schemas']['AgentBotVerifyCodeRequest']

/* ===== 前端自建视图模型 / 泛型 / Literal（openapi 无对应 schema，手写保留） ===== */

/** 分页查询基础参数（每个列表接口都含，各 api 模块的 XxxListQuery 继承它） */
export interface PagedQueryParams {
  page?: number
  page_size?: number
}

/** 分页包装（对应后端 Page[T] 泛型，openapi 里是 Page_Xxx_ 具体类型） */
export interface Page<T> {
  items: T[]
  page: number
  page_size: number
  total: number
}

/** 用户 + 接口令牌（后端 UserApiTokenRead；令牌加密入库，读取接口每次解密回显） */
export type ManagedUser = UserApiTokenRead


/** 物资档案导入结果 */
export interface MaterialCodeLibraryImportResult {
  imported_count: number
  blank_name_count: number
  blank_model_spec_count: number
}

/** 物资写入（version 可选，新建/更新共用） */
export interface StockMaterialWrite {
  name: string
  name_id?: string
  alias?: string
  model_spec: string
  unit_name: string
  remark?: string
  image_ids: string[]
  version?: number
}

/** 出入库流水写入（新建入库/出库共用） */
export interface OperationWrite {
  client_request_id: string
  occurred_at: string
  source_type: SourceType
  business_reason: string
  receiver_unit?: string
  receiver_name?: string
  subitem_no?: string
  lines: Array<{ stock_material_id: number; quantity: string }>
}

/** 申购计划导出列（前端 UI 用 Literal） */
export type PurchasePlanResultColumn =
  | 'plan_date'
  | 'material_code'
  | 'category'
  | 'urgency'
  | 'demand_department'
  | 'name'
  | 'model_spec'
  | 'planned_qty'
  | 'unit_name'
  | 'actual_demand_person'
  | 'purchase_responsible'
  | 'subitem_no'
  | 'usage'
  | 'images'

/** 申购记录导出列（前端 UI 用 Literal） */
export type PurchaseRecordResultColumn =
  | 'purchase_qty'
  | 'plan_date'
  | 'purchase_order_no'
  | 'trace_no'
  | 'contract_no'
  | 'vessel_no'
  | 'consolidation_date'
  | 'consolidation_port'
  | 'sailing_date'
  | 'unit_price'
  | 'category'
  | 'demand_department'
  | 'material_name'
  | 'model_spec'
  | 'material_code'
  | 'actual_demand_person'
  | 'usage'
  | 'purchase_responsible'
  | 'salesperson'
  | 'status'
  | 'purchase_date'
  | 'images'
  | 'subitem_no'

/** 申购计划批量更新 */
export interface PurchaseMaterialBatchUpdate {
  materials: Array<{ id: number; version: number }>
  plan_date?: string
  /** 仅支持清空（传 null 或空字符串） */
  material_code?: string | null
  category?: string | null
  urgency?: string
  demand_department?: string
  actual_demand_person?: string
  purchase_responsible?: string
  planned_qty?: string
  subitem_no?: string | null
  usage?: string
  status?: PurchasePlanStatus
}

/** 申购记录批量更新 */
export interface PurchaseRecordBatchUpdate {
  records: Array<{ line_id: number; version: number }>
  plan_date?: string
  purchase_order_no?: string | null
  trace_no?: string | null
  contract_no?: string | null
  vessel_no?: string | null
  consolidation_date?: string | null
  consolidation_port?: string | null
  sailing_date?: string | null
  contract_sign_date?: string | null
  unit_price?: string | null
  purchase_date?: string | null
  actual_demand_person?: string
  purchase_responsible?: string
  salesperson?: string | null
  status?: string
  record_remark?: string | null
}

/** 申购计划写入（新增计划） */
export interface PurchaseMaterialWrite {
  plan_date?: string
  material_code?: string
  category?: string
  urgency?: string
  demand_department?: string
  name: string
  model_spec: string
  unit_name: string
  actual_demand_person?: string
  purchase_responsible?: string
  planned_qty: string
  usage: string
  subitem_no?: string
  remark?: string
  image_ids: string[]
  status?: PurchasePlanStatus
  /** 仅编辑时传：修改计划所属项目（新建时用查询参数 project_id） */
  project_id?: number
  version?: number
}

/** 申购记录写入（新建记录） */
export interface PurchaseRecordWrite {
  plan_date: string
  material_code?: string
  category?: string
  demand_department: string
  material_name: string
  model_spec: string
  unit_name: string
  actual_demand_person: string
  purchase_responsible: string
  purchase_qty: string
  usage: string
  subitem_no?: string
  plan_remark?: string
  image_ids: string[]
  purchase_order_no?: string | null
  trace_no?: string | null
  contract_no?: string | null
  vessel_no?: string | null
  consolidation_date?: string
  consolidation_port?: string | null
  sailing_date?: string
  contract_sign_date?: string
  unit_price?: string | null
  purchase_date: string
  salesperson?: string
  status: string
  record_remark?: string
  version: number
}

/** 计划批量转入记录 */
export interface MovePurchasePlansWrite {
  purchase_order_no?: string | null
  trace_no?: string | null
  contract_no?: string | null
  vessel_no?: string | null
  consolidation_date?: string
  consolidation_port?: string | null
  sailing_date?: string
  contract_sign_date?: string
  purchase_date: string
  salesperson?: string
  status: string
  record_remark?: string
}
