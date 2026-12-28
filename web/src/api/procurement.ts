import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type {
  ExcelExportJob,
  ExcelImportJob,
  LastImport,
  MaterialCodeExists,
  MaterialCodeImportTable,
  MaterialCodeLibrary,
  Page,
  PagedQueryParams,
  MovePurchasePlansWrite,
  PurchaseFilterOptions,
  PurchaseMaterial,
  PurchaseMaterialBatchUpdate,
  PurchaseMaterialWrite,
  PurchasePlanCopyRequest,
  PurchasePlanStatus,
  PurchaseRecord,
  PurchaseRecordBatchUpdate,
  PurchaseRecordFilterOptions,
  PurchasePlanResultExportRequest,
  PurchaseRecordResultExportRequest,
  PurchaseRecordWrite,
  PurchaseReorderRequest,
} from './generated'

/** 项目筛选值：数字 = 单个项目；'all' / 空串 = 全部项目（显式传 query 以跳过客户端默认项目注入）。 */
export type ProcurementProjectFilter = number | 'all' | ''

/** 申购计划行：后端新契约带 project_id（生成类型待契约同步，先在本地补充）。 */
export type PurchaseMaterialRow = PurchaseMaterial & { project_id?: number | null }

/** 申购记录行：后端新契约带 project_id（生成类型待契约同步，先在本地补充）。 */
export type PurchaseRecordRow = PurchaseRecord & { project_id?: number | null }

/** 构造显式 project_id 查询参数；undefined / null 时交给客户端默认项目注入兜底。 */
function projectQuery(projectId?: ProcurementProjectFilter | null) {
  return projectId === undefined || projectId === null ? undefined : { project_id: projectId }
}

/** 把 project_id 合并进请求配置的 query（保留已有参数与请求头）。 */
function withProjectQuery(
  config: AxiosRequestConfig | undefined,
  projectId?: ProcurementProjectFilter | null,
): AxiosRequestConfig | undefined {
  if (projectId === undefined || projectId === null) return config
  return {
    ...config,
    params: {
      ...(config?.params as Record<string, unknown> | undefined),
      project_id: projectId,
    },
  }
}

/** 申购计划列表查询（materials 与导出共享筛选字段） */
export interface PurchaseMaterialListQuery extends PagedQueryParams {
  /** 数字 = 筛选该项目；'all' / 空串 = 全部项目 */
  project_id?: ProcurementProjectFilter
  name?: string
  model_spec?: string
  actual_demand_person?: string
  empty_actual_demand_person?: boolean
  subitem_no?: string
  empty_subitem_no?: boolean
  category?: string
  status?: PurchasePlanStatus[]
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

/** 申购记录列表查询（records 与导出共享筛选字段） */
export interface PurchaseRecordListQuery extends PagedQueryParams {
  /** 数字 = 筛选该项目；'all' / 空串 = 全部项目 */
  project_id?: ProcurementProjectFilter
  name?: string
  model_spec?: string
  usage?: string
  trace_no?: string
  purchase_order_no?: string
  actual_demand_person?: string
  purchase_responsible?: string
  salesperson?: string
  status?: string
  empty_status?: boolean
  subitem_no?: string
  empty_subitem_no?: boolean
  /** 单字段搜索的字段名（后端白名单，如 material_code）；需与 search_value 成对使用 */
  search_field?: string
  search_value?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

/** 未编码物资查询（uncodedMaterials 内部追加 coded:false） */
export interface UncodedMaterialListQuery extends PagedQueryParams {
  /** 数字 = 筛选该项目；'all' / 空串 = 全部项目 */
  project_id?: ProcurementProjectFilter
  status?: PurchasePlanStatus
}

/** 物料编码库列表查询 */
export interface MaterialCodeLibraryListQuery extends PagedQueryParams {
  material_code?: string
  name?: string
  model_spec?: string
}

export const procurementApi = {
  materialCodes: (params?: MaterialCodeLibraryListQuery) =>
    apiClient
      .get<Page<MaterialCodeLibrary>>('/procurement/material-codes', { params })
      .then((r) => r.data),
  materialCodeExists: (materialCode: string) =>
    apiClient
      .get<MaterialCodeExists>(`/procurement/material-codes/exists`, {
        params: { material_code: materialCode },
      })
      .then((r) => r.data),
  /** 导入物料编码库或物料价格：`table` 决定整表替换哪张表（material=物料表，price=价格表）。 */
  importMaterialCodes: (file: File, table: MaterialCodeImportTable = 'material') => {
    const formData = new FormData()
    formData.append('file', file)
    return apiClient
      .post<ExcelImportJob>('/procurement/material-codes/import', formData, {
        params: { table },
        retry: false,
        timeout: 120_000,
      })
      .then((r) => r.data)
  },
  materialCodeImportJob: (jobId: number, table: MaterialCodeImportTable = 'material') =>
    apiClient
      .get<ExcelImportJob>(`/procurement/material-codes/import-jobs/${jobId}`, {
        params: { table },
      })
      .then((r) => r.data),
  materialCodeLastImport: (table: MaterialCodeImportTable = 'material') =>
    apiClient
      .get<LastImport>('/procurement/material-codes/last-import', { params: { table } })
      .then((r) => r.data),
  materials: (params?: PurchaseMaterialListQuery) =>
    apiClient.get<Page<PurchaseMaterialRow>>('/procurement/plans', { params }).then((r) => r.data),
  materialFilterOptions: (projectId?: ProcurementProjectFilter) =>
    apiClient
      .get<PurchaseFilterOptions>('/procurement/plans/filter-options', {
        params: projectQuery(projectId),
      })
      .then((r) => r.data),
  material: (id: number, projectId?: number | null) =>
    apiClient
      .get<PurchaseMaterialRow>(`/procurement/plans/${id}`, {
        // 详情按 id 定位；未显式指定项目时传 'all' 跳过客户端默认项目注入，避免跨项目深链打不开。
        params: projectQuery(projectId ?? 'all'),
      })
      .then((r) => r.data),
  createMaterial: (
    payload: PurchaseMaterialWrite,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<PurchaseMaterialRow>('/procurement/plans', payload, withProjectQuery(config, projectId))
      .then((r) => r.data),
  updateMaterial: (
    id: number,
    payload: PurchaseMaterialWrite,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .patch<PurchaseMaterialRow>(
        `/procurement/plans/${id}`,
        payload,
        withProjectQuery(config, projectId),
      )
      .then((r) => r.data),
  batchUpdateMaterials: (
    payload: PurchaseMaterialBatchUpdate,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .patch<PurchaseMaterialRow[]>(
        '/procurement/plans/batch',
        payload,
        withProjectQuery(config, projectId),
      )
      .then((r) => r.data),
  /** 批量复制申购计划：新计划名称追加「_副本」，其余字段、项目与图片保持不变 */
  copyMaterials: (
    materialIds: number[],
    projectId?: ProcurementProjectFilter | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<PurchaseMaterialRow[]>(
        '/procurement/plans/copy',
        { material_ids: materialIds } satisfies PurchasePlanCopyRequest,
        withProjectQuery(config, projectId),
      )
      .then((r) => r.data),
  /** 调整申购计划展示顺序：ids 为当前页按新展示顺序排列的计划 id */
  reorderMaterials: (
    payload: PurchaseReorderRequest,
    projectId?: ProcurementProjectFilter,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .patch<void>('/procurement/plans/order', payload, withProjectQuery(config, projectId))
      .then((r) => r.data),
  deleteMaterial: (id: number, version: number, projectId?: number | null) =>
    apiClient.delete(`/procurement/plans/${id}`, {
      headers: { 'If-Match': String(version) },
      params: projectQuery(projectId),
    }),
  movePlanToRecord: (
    id: number,
    payload: MovePurchasePlansWrite,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<PurchaseRecordRow>(
        `/procurement/plans/${id}/move-to-record`,
        payload,
        withProjectQuery(config, projectId),
      )
      .then((r) => r.data),
  batchMovePlansToRecord: (
    materialIds: number[],
    payload: MovePurchasePlansWrite,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<PurchaseRecordRow[]>(
        '/procurement/plans/batch-move-to-record',
        {
          ...payload,
          material_ids: materialIds,
        },
        withProjectQuery(config, projectId),
      )
      .then((r) => r.data),
  exportPurchaseApplication: (materialIds: number[]) =>
    apiClient
      .post<Blob>(
        '/procurement/plans/export-purchase-application',
        { material_ids: materialIds },
        // 按勾选 id 跨项目导出；显式传 all 跳过客户端默认项目注入（兼容旧后端按项目过滤）。
        { params: { project_id: 'all' }, responseType: 'blob' },
      )
      .then((r) => r.data),
  /** 申购评审表导出：202 秒回任务，前端轮询后下载。 */
  exportPurchaseApproval: (materialIds: number[]) =>
    apiClient
      .post<ExcelExportJob>(
        '/procurement/plans/export-purchase-approval',
        { material_ids: materialIds },
        // 与 WMS 申购表一致：按勾选 id 跨项目导出，不走客户端默认项目注入。
        { params: { project_id: 'all' } },
      )
      .then((r) => r.data),
  exportMaterialResults: (
    payload: PurchasePlanResultExportRequest,
    projectId?: ProcurementProjectFilter,
  ) =>
    apiClient
      .post<ExcelExportJob>('/procurement/plans/export-results', payload, {
        params: projectQuery(projectId),
      })
      .then((r) => r.data),
  exportUncodedMaterials: (params?: UncodedMaterialListQuery) =>
    apiClient
      .get<Blob>('/procurement/plans/export-uncoded', { params, responseType: 'blob' })
      .then((r) => r.data),
  uncodedMaterials: (params?: UncodedMaterialListQuery) =>
    apiClient
      .get<Page<PurchaseMaterialRow>>('/procurement/plans', {
        params: { ...params, coded: false },
      })
      .then((r) => r.data),
  records: (params?: PurchaseRecordListQuery) =>
    apiClient.get<Page<PurchaseRecordRow>>('/procurement/records', { params }).then((r) => r.data),
  batchUpdateRecords: (
    payload: PurchaseRecordBatchUpdate,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .patch<PurchaseRecordRow[]>(
        '/procurement/records/batch',
        payload,
        withProjectQuery(config, projectId),
      )
      .then((r) => r.data),
  /** 调整申购记录展示顺序：ids 为当前页按新展示顺序排列的申购记录行 id */
  reorderRecords: (
    payload: PurchaseReorderRequest,
    projectId?: ProcurementProjectFilter,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .patch<void>('/procurement/records/order', payload, withProjectQuery(config, projectId))
      .then((r) => r.data),
  recordFilterOptions: (projectId?: ProcurementProjectFilter) =>
    apiClient
      .get<PurchaseRecordFilterOptions>('/procurement/records/filter-options', {
        params: projectQuery(projectId),
      })
      .then((r) => r.data),
  exportRecordResults: (
    payload: PurchaseRecordResultExportRequest,
    projectId?: ProcurementProjectFilter,
  ) =>
    apiClient
      .post<ExcelExportJob>('/procurement/records/export-results', payload, {
        params: projectQuery(projectId),
      })
      .then((r) => r.data),
  /** 异步导出任务状态轮询 */
  excelExportJob: (jobId: number) =>
    apiClient.get<ExcelExportJob>(`/procurement/export-jobs/${jobId}`).then((r) => r.data),
  record: (lineId: number, projectId?: number | null) =>
    apiClient
      .get<PurchaseRecordRow>(`/procurement/records/${lineId}`, {
        // 与申购计划详情一致：未指定项目时跨项目按 id 查找。
        params: projectQuery(projectId ?? 'all'),
      })
      .then((r) => r.data),
  restoreRecordToPlan: (
    lineId: number,
    version: number,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<PurchaseMaterialRow>(
        `/procurement/records/${lineId}/restore-to-plan`,
        null,
        withProjectQuery(
          {
            ...config,
            headers: { ...config?.headers, 'If-Match': String(version) },
          },
          projectId,
        ),
      )
      .then((r) => r.data),
  updateRecord: (
    lineId: number,
    payload: PurchaseRecordWrite,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .patch<PurchaseRecordRow>(
        `/procurement/records/${lineId}`,
        payload,
        withProjectQuery(config, projectId),
      )
      .then((r) => r.data),
  /** 物理删除一条申购记录行（不恢复为申购计划）；该申购单无其他行时同时删除单头 */
  deleteRecord: (
    lineId: number,
    version: number,
    projectId?: number | null,
    config?: AxiosRequestConfig,
  ) =>
    apiClient.delete(
      `/procurement/records/${lineId}`,
      withProjectQuery(
        {
          ...config,
          headers: { ...config?.headers, 'If-Match': String(version) },
        },
        projectId,
      ),
    ),
}
