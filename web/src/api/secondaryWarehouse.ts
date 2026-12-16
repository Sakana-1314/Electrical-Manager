import { apiClient } from './client'
import type { ExcelImportJob, LastImport, LiteInventory, Page, PagedQueryParams } from './generated'

/** 二级库 Lite 列表查询 */
export interface LiteInventoryListQuery extends PagedQueryParams {
  name?: string
  model_spec?: string
}

export const secondaryWarehouseApi = {
  list: (params?: LiteInventoryListQuery) =>
    apiClient.get<Page<LiteInventory>>('/warehouse/lite-inventory', { params }).then((r) => r.data),
  import: (file: File) => {
    const formData = new FormData()
    formData.append('file', file)
    return apiClient
      .post<ExcelImportJob>('/warehouse/lite-inventory/import', formData, {
        retry: false,
        timeout: 120_000,
      })
      .then((r) => r.data)
  },
  importJob: (jobId: number) =>
    apiClient
      .get<ExcelImportJob>(`/warehouse/lite-inventory/import-jobs/${jobId}`)
      .then((r) => r.data),
  lastImport: () =>
    apiClient.get<LastImport>('/warehouse/lite-inventory/last-import').then((r) => r.data),
}
