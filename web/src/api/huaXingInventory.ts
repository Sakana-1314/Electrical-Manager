import { apiClient } from './client'
import type {
  ExcelImportJob,
  HuaXingFilterOptions,
  HuaXingInventory,
  LastImport,
  Page,
  PagedQueryParams,
} from './generated'

/** 华星库存列表查询（申购部门/申购人为多选，| 分隔后精确匹配；date_from/date_to 为首次入库日期闭区间） */
export interface HuaXingInventoryListQuery extends PagedQueryParams {
  material_code?: string
  name?: string
  model_spec?: string
  purchase_department?: string
  purchaser?: string
  date_from?: string
  date_to?: string
}

export const huaXingInventoryApi = {
  list: (params?: HuaXingInventoryListQuery) =>
    apiClient
      .get<Page<HuaXingInventory>>('/warehouse/huaxing-inventory', { params })
      .then((r) => r.data),
  filterOptions: () =>
    apiClient
      .get<HuaXingFilterOptions>('/warehouse/huaxing-inventory/filter-options')
      .then((r) => r.data),
  import: (file: File) => {
    const formData = new FormData()
    formData.append('file', file)
    return apiClient
      .post<ExcelImportJob>('/warehouse/huaxing-inventory/import', formData, {
        retry: false,
        timeout: 120_000,
      })
      .then((r) => r.data)
  },
  exportBatchQuery: (ids: number[]) =>
    apiClient
      .post<Blob>(
        '/warehouse/huaxing-inventory/export-batch-query',
        { ids },
        { responseType: 'blob' },
      )
      .then((r) => r.data),
  importJob: (jobId: number) =>
    apiClient
      .get<ExcelImportJob>(`/warehouse/huaxing-inventory/import-jobs/${jobId}`)
      .then((r) => r.data),
  lastImport: () =>
    apiClient.get<LastImport>('/warehouse/huaxing-inventory/last-import').then((r) => r.data),
}
