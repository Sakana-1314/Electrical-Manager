import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type {
  Page,
  ShareCreateRequest,
  ShareListRead,
  SharePublicView,
  ShareRead,
  ShareUpdateRequest,
} from './generated'

/** 链接分享：把勾选的申购计划/申购记录/台账记录分享为无鉴权页面。 */
export const shareApi = {
  /** 创建匿名分享链接（需登录），返回 token 与失效时间。 */
  createShare: (payload: ShareCreateRequest, config?: AxiosRequestConfig) =>
    apiClient.post<ShareRead>('/procurement/shares', payload, config).then((r) => r.data),
  /** 匿名读取分享数据（无需登录，凭 token）。 */
  getShare: (token: string) =>
    apiClient
      .get<SharePublicView>(`/procurement/shares/${encodeURIComponent(token)}`)
      .then((r) => r.data),
  /** 分享列表：普通用户只看自己创建的，超管默认看全部；传 mine=true 时超管也只看自己。 */
  listShares: (query: { page?: number; page_size?: number; mine?: boolean }) =>
    apiClient
      .get<Page<ShareListRead>>('/procurement/shares', { params: query })
      .then((r) => r.data),
  /** 更新分享链接的展示列与到期时间（缺省/None = 不修改），仅创建者或超管。 */
  updateShare: (token: string, data: ShareUpdateRequest, config?: AxiosRequestConfig) =>
    apiClient
      .patch<ShareRead>(`/procurement/shares/${encodeURIComponent(token)}`, data, config)
      .then((r) => r.data),
  /** 撤回/删除分享（仅创建者本人或超级管理员）。 */
  revokeShare: (token: string) =>
    apiClient.delete(`/procurement/shares/${encodeURIComponent(token)}`).then((r) => r.data),
  /** 获取分享查看页的小程序码（公开接口，返回 PNG blob）。 */
  getShareMiniProgramCode: (token: string) =>
    apiClient
      .get<Blob>(`/procurement/shares/${encodeURIComponent(token)}/mini-program-code`, {
        responseType: 'blob',
      })
      .then((r) => r.data),
}
