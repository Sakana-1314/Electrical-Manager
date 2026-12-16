import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type {
  DashboardSummary,
  InventoryBalance,
  OperationUpdate,
  OperationWrite,
  Page,
  PagedQueryParams,
  ReplenishmentPolicy,
  StockMaterial,
  StockMaterialWrite,
  StockOperation,
} from './generated'

/** 物资档案列表查询 */
export interface StockMaterialListQuery extends PagedQueryParams {
  keyword?: string
}

/** 库存查询（balances / lowStock 共用） */
export interface InventoryBalanceListQuery extends PagedQueryParams {
  keyword?: string
  min_qty?: string
  max_qty?: string
}

/** 操作记录列表查询 */
export interface StockOperationListQuery extends PagedQueryParams {
  operation_no?: string
  operation_type?: string
  material_name?: string
  start_at?: string
  end_at?: string
}

export const inventoryApi = {
  summary: () => apiClient.get<DashboardSummary>('/dashboard/summary').then((r) => r.data),
  materials: (params?: StockMaterialListQuery) =>
    apiClient.get<Page<StockMaterial>>('/warehouse/materials', { params }).then((r) => r.data),
  material: (id: number) =>
    apiClient.get<StockMaterial>(`/warehouse/materials/${id}`).then((r) => r.data),
  materialMiniProgramCode: (id: number) =>
    apiClient
      .get<Blob>(`/warehouse/materials/${id}/mini-program-code`, {
        responseType: 'blob',
      })
      .then((r) => r.data),
  createMaterial: (payload: StockMaterialWrite, config?: AxiosRequestConfig) =>
    apiClient.post<StockMaterial>('/warehouse/materials', payload, config).then((r) => r.data),
  updateMaterial: (id: number, payload: StockMaterialWrite, config?: AxiosRequestConfig) =>
    apiClient
      .patch<StockMaterial>(`/warehouse/materials/${id}`, payload, config)
      .then((r) => r.data),
  deleteMaterial: (id: number, version: number) =>
    apiClient.delete(`/warehouse/materials/${id}`, { headers: { 'If-Match': String(version) } }),
  savePolicy: (
    id: number,
    payload: Pick<ReplenishmentPolicy, 'minimum_qty' | 'enabled'> & { version?: number },
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .put<StockMaterial>(`/warehouse/materials/${id}/replenishment-policy`, payload, config)
      .then((r) => r.data),
  balances: (params?: InventoryBalanceListQuery) =>
    apiClient
      .get<Page<InventoryBalance>>('/warehouse/inventory/balances', { params })
      .then((r) => r.data),
  balance: (materialId: number) =>
    apiClient
      .get<InventoryBalance>(`/warehouse/inventory/balances/${materialId}`)
      .then((r) => r.data),
  lowStock: (params?: InventoryBalanceListQuery) =>
    apiClient
      .get<Page<InventoryBalance>>('/warehouse/inventory/low-stock', { params })
      .then((r) => r.data),
  // 出入库/冲销都携带 client_request_id（服务端按键去重），业务上幂等：允许弱网自动重试。
  inbound: (payload: OperationWrite, config?: AxiosRequestConfig) =>
    apiClient
      .post<StockOperation>('/warehouse/inventory/inbounds', payload, { retry: true, ...config })
      .then((r) => r.data),
  outbound: (payload: OperationWrite, config?: AxiosRequestConfig) =>
    apiClient
      .post<StockOperation>('/warehouse/inventory/outbounds', payload, { retry: true, ...config })
      .then((r) => r.data),
  operations: (params?: StockOperationListQuery) =>
    apiClient
      .get<Page<StockOperation>>('/warehouse/inventory/operations', { params })
      .then((r) => r.data),
  operation: (id: number) =>
    apiClient.get<StockOperation>(`/warehouse/inventory/operations/${id}`).then((r) => r.data),
  updateOperation: (id: number, payload: OperationUpdate, config?: AxiosRequestConfig) =>
    apiClient
      .patch<StockOperation>(`/warehouse/inventory/operations/${id}`, payload, config)
      .then((r) => r.data),
  reverseOperation: (
    id: number,
    payload: {
      client_request_id: string
      reason: string
      lines: Array<{ stock_material_id: number; quantity: string }>
    },
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<StockOperation>(`/warehouse/inventory/operations/${id}/reverse`, payload, {
        retry: true,
        ...config,
      })
      .then((r) => r.data),
}
