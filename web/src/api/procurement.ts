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
  PurchasePlanStatus,
  PurchaseRecord,
  PurchaseRecordBatchUpdate,
  PurchaseRecordFilterOptions,
  PurchasePlanResultExportRequest,
  PurchaseRecordResultExportRequest,
  PurchaseRecordWrite,
} from './generated'

/** 申购计划列表查询（materials 与导出共享筛选字段） */
export interface PurchaseMaterialListQuery extends PagedQueryParams {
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
    apiClient.get<Page<PurchaseMaterial>>('/procurement/plans', { params }).then((r) => r.data),
  materialFilterOptions: () =>
    apiClient.get<PurchaseFilterOptions>('/procurement/plans/filter-options').then((r) => r.data),
  material: (id: number) =>
    apiClient.get<PurchaseMaterial>(`/procurement/plans/${id}`).then((r) => r.data),
  createMaterial: (payload: PurchaseMaterialWrite, config?: AxiosRequestConfig) =>
    apiClient.post<PurchaseMaterial>('/procurement/plans', payload, config).then((r) => r.data),
  updateMaterial: (id: number, payload: PurchaseMaterialWrite, config?: AxiosRequestConfig) =>
    apiClient
      .patch<PurchaseMaterial>(`/procurement/plans/${id}`, payload, config)
      .then((r) => r.data),
  batchUpdateMaterials: (payload: PurchaseMaterialBatchUpdate, config?: AxiosRequestConfig) =>
    apiClient
      .patch<PurchaseMaterial[]>('/procurement/plans/batch', payload, config)
      .then((r) => r.data),
  deleteMaterial: (id: number, version: number) =>
    apiClient.delete(`/procurement/plans/${id}`, { headers: { 'If-Match': String(version) } }),
  movePlanToRecord: (id: number, payload: MovePurchasePlansWrite, config?: AxiosRequestConfig) =>
    apiClient
      .post<PurchaseRecord>(`/procurement/plans/${id}/move-to-record`, payload, config)
      .then((r) => r.data),
  batchMovePlansToRecord: (
    materialIds: number[],
    payload: MovePurchasePlansWrite,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<PurchaseRecord[]>(
        '/procurement/plans/batch-move-to-record',
        {
          ...payload,
          material_ids: materialIds,
        },
        config,
      )
      .then((r) => r.data),
  exportPurchaseApplication: (materialIds: number[]) =>
    apiClient
      .post<Blob>(
        '/procurement/plans/export-purchase-application',
        { material_ids: materialIds },
        { responseType: 'blob' },
      )
      .then((r) => r.data),
  /** 申购审批表导出（嵌入原图，文件可能很大）：202 秒回任务，前端轮询后下载。 */
  exportPurchaseApproval: (materialIds: number[]) =>
    apiClient
      .post<ExcelExportJob>('/procurement/plans/export-purchase-approval', {
        material_ids: materialIds,
      })
      .then((r) => r.data),
  exportMaterialResults: (payload: PurchasePlanResultExportRequest) =>
    apiClient
      .post<ExcelExportJob>('/procurement/plans/export-results', payload)
      .then((r) => r.data),
  exportUncodedMaterials: (params?: UncodedMaterialListQuery) =>
    apiClient
      .get<Blob>('/procurement/plans/export-uncoded', { params, responseType: 'blob' })
      .then((r) => r.data),
  uncodedMaterials: (params?: UncodedMaterialListQuery) =>
    apiClient
      .get<Page<PurchaseMaterial>>('/procurement/plans', { params: { ...params, coded: false } })
      .then((r) => r.data),
  records: (params?: PurchaseRecordListQuery) =>
    apiClient.get<Page<PurchaseRecord>>('/procurement/records', { params }).then((r) => r.data),
  batchUpdateRecords: (payload: PurchaseRecordBatchUpdate, config?: AxiosRequestConfig) =>
    apiClient
      .patch<PurchaseRecord[]>('/procurement/records/batch', payload, config)
      .then((r) => r.data),
  recordFilterOptions: () =>
    apiClient
      .get<PurchaseRecordFilterOptions>('/procurement/records/filter-options')
      .then((r) => r.data),
  exportRecordResults: (payload: PurchaseRecordResultExportRequest) =>
    apiClient
      .post<ExcelExportJob>('/procurement/records/export-results', payload)
      .then((r) => r.data),
  /** 异步导出任务状态轮询 */
  excelExportJob: (jobId: number) =>
    apiClient.get<ExcelExportJob>(`/procurement/export-jobs/${jobId}`).then((r) => r.data),
  record: (lineId: number) =>
    apiClient.get<PurchaseRecord>(`/procurement/records/${lineId}`).then((r) => r.data),
  restoreRecordToPlan: (lineId: number, version: number, config?: AxiosRequestConfig) =>
    apiClient
      .post<PurchaseMaterial>(`/procurement/records/${lineId}/restore-to-plan`, null, {
        ...config,
        headers: { ...config?.headers, 'If-Match': String(version) },
      })
      .then((r) => r.data),
  updateRecord: (lineId: number, payload: PurchaseRecordWrite, config?: AxiosRequestConfig) =>
    apiClient
      .patch<PurchaseRecord>(`/procurement/records/${lineId}`, payload, config)
      .then((r) => r.data),
}
