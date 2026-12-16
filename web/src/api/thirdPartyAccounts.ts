import { apiClient } from './client'
import type {
  Page,
  ThirdPartyAccountCreate,
  ThirdPartyAccountRead,
  ThirdPartyAccountUpdate,
  ThirdPartyAppsRead,
} from './generated'

export interface ThirdPartyAccountListQuery {
  page?: number
  page_size?: number
  user_id?: number
  provider?: string
  app_id?: string
  keyword?: string
}

/** 三方账号管理（管理端）：一个用户可绑定多个微信小程序账号。 */
export const thirdPartyAccountApi = {
  list: (params?: ThirdPartyAccountListQuery) =>
    apiClient
      .get<Page<ThirdPartyAccountRead>>('/system/third-party-accounts', { params })
      .then((r) => r.data),
  apps: () =>
    apiClient.get<ThirdPartyAppsRead>('/system/third-party-accounts/apps').then((r) => r.data),
  create: (payload: ThirdPartyAccountCreate) =>
    apiClient
      .post<ThirdPartyAccountRead>('/system/third-party-accounts', payload)
      .then((r) => r.data),
  update: (id: number, payload: ThirdPartyAccountUpdate) =>
    apiClient
      .patch<ThirdPartyAccountRead>(`/system/third-party-accounts/${id}`, payload)
      .then((r) => r.data),
  remove: (id: number) => apiClient.delete<void>(`/system/third-party-accounts/${id}`),
}
