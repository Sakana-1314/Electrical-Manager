import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type {
  Page,
  PagedQueryParams,
  Repair,
  RepairAcceptRequest,
  RepairCancelRequest,
  RepairCompleteRequest,
  RepairStats,
  RepairUpdate,
  RepairVerifyRequest,
  RepairWrite,
} from './generated'

export interface RepairListQuery extends PagedQueryParams {
  status?: string
  organization_id?: number
  keyword?: string
  date_from?: string
  date_to?: string
  /** true：只看自己提交的报修（报修页固定传 true） */
  mine?: boolean
  /** true：按报修时间正序（接单队列：最早报修优先） */
  sort_asc?: boolean
}

/**
 * 检修作业接口：列表 / 详情对「自己」开放（read），全局范围由 repair:read_all 控制；
 * 报修登记需要 repair:create，编辑 / 撤销 / 验收自己的报修需要 repair:write，接单 / 完成需要 repair:write_all。
 */
export const repairApi = {
  list: (params?: RepairListQuery) =>
    apiClient.get<Page<Repair>>('/repairs', { params }).then((r) => r.data),
  get: (id: number) => apiClient.get<Repair>(`/repairs/${id}`).then((r) => r.data),
  stats: () => apiClient.get<RepairStats>('/repairs/stats').then((r) => r.data),
  create: (payload: RepairWrite, config?: AxiosRequestConfig) =>
    apiClient.post<Repair>('/repairs', payload, config).then((r) => r.data),
  update: (id: number, payload: RepairUpdate, config?: AxiosRequestConfig) =>
    apiClient.patch<Repair>(`/repairs/${id}`, payload, config).then((r) => r.data),
  accept: (id: number, payload: RepairAcceptRequest, config?: AxiosRequestConfig) =>
    apiClient.post<Repair>(`/repairs/${id}/accept`, payload, config).then((r) => r.data),
  complete: (id: number, payload: RepairCompleteRequest, config?: AxiosRequestConfig) =>
    apiClient.post<Repair>(`/repairs/${id}/complete`, payload, config).then((r) => r.data),
  verify: (id: number, payload: RepairVerifyRequest, config?: AxiosRequestConfig) =>
    apiClient.post<Repair>(`/repairs/${id}/verify`, payload, config).then((r) => r.data),
  cancel: (id: number, payload: RepairCancelRequest, config?: AxiosRequestConfig) =>
    apiClient.post<Repair>(`/repairs/${id}/cancel`, payload, config).then((r) => r.data),
}
