import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type {
  LedgerItem,
  LedgerItemUpdate,
  LedgerItemWrite,
  LedgerTag,
  LedgerTagUpdate,
  LedgerTagWrite,
  LedgerTree,
  Page,
  PagedQueryParams,
} from './generated'

/** 台账列表查询：tag_ids 是英文逗号分隔的标签 id，命中任一（含其子孙标签）即返回。 */
export interface LedgerItemListQuery extends PagedQueryParams {
  keyword?: string
  tag_ids?: string
  node_scope?: 'leaf' | 'parent' | 'all'
  /** 台账浏览层级：root 只看顶层台账，正整数只看该台账的直接下级 */
  parent_id?: string
  /** 台账浏览位置分组：匹配顶层台账的 subitem_no，__unassigned__ 表示未填写位置 */
  location?: string
}

/** 标签列表查询：scope 不传即不限（orphan=孤立标签，tree=处在层级里的标签）。 */
export interface LedgerTagListQuery {
  keyword?: string
  scope?: 'orphan' | 'tree'
}

export const ledgerApi = {
  tree: () => apiClient.get<LedgerTree>('/ledger/tree').then((r) => r.data),
  items: (params?: LedgerItemListQuery) =>
    apiClient.get<Page<LedgerItem>>('/ledger/items', { params }).then((r) => r.data),
  item: (id: number) => apiClient.get<LedgerItem>(`/ledger/items/${id}`).then((r) => r.data),
  createItem: (payload: LedgerItemWrite, config?: AxiosRequestConfig) =>
    apiClient.post<LedgerItem>('/ledger/items', payload, config).then((r) => r.data),
  // 更新走请求体里的 version 乐观锁（与隐患/申购等模块一致）
  updateItem: (id: number, payload: LedgerItemUpdate, config?: AxiosRequestConfig) =>
    apiClient.patch<LedgerItem>(`/ledger/items/${id}`, payload, config).then((r) => r.data),
  // 删除走 If-Match 头，避免版本号进入访问日志
  deleteItem: (id: number, version: number) =>
    apiClient.delete(`/ledger/items/${id}`, { headers: { 'If-Match': String(version) } }),

  tags: (params?: LedgerTagListQuery) =>
    apiClient.get<LedgerTag[]>('/ledger/tags', { params }).then((r) => r.data),
  createTag: (payload: LedgerTagWrite, config?: AxiosRequestConfig) =>
    apiClient.post<LedgerTag>('/ledger/tags', payload, config).then((r) => r.data),
  updateTag: (id: number, payload: LedgerTagUpdate, config?: AxiosRequestConfig) =>
    apiClient.patch<LedgerTag>(`/ledger/tags/${id}`, payload, config).then((r) => r.data),
  deleteTag: (id: number, version: number) =>
    apiClient.delete(`/ledger/tags/${id}`, { headers: { 'If-Match': String(version) } }),
}
