import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type { Organization, OrganizationCreate, OrganizationUpdate } from './generated'

/**
 * 组织架构接口：列表对所有登录用户开放（用户管理 / 报修表单要选组织），增删改只允许系统管理员。
 * 组织是全局数据，不需要 project_id。
 */
export const organizationApi = {
  list: () => apiClient.get<Organization[]>('/organizations').then((r) => r.data),
  create: (payload: OrganizationCreate, config?: AxiosRequestConfig) =>
    apiClient.post<Organization>('/organizations', payload, config).then((r) => r.data),
  update: (id: number, payload: OrganizationUpdate, config?: AxiosRequestConfig) =>
    apiClient.patch<Organization>(`/organizations/${id}`, payload, config).then((r) => r.data),
  remove: (id: number, version: number) =>
    apiClient.delete(`/organizations/${id}`, { headers: { 'If-Match': String(version) } }),
}
