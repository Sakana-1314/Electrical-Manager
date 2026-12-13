import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type { Project, ProjectCreate, ProjectUpdate } from './generated'

/**
 * 项目管理接口：列表对所有登录用户开放（申购页面的项目切换器要用），增删改只允许超级管理员。
 * 项目列表本身不需要 project_id；其余业务请求由 client.ts 的拦截器统一带上当前申购项目。
 */
export const projectApi = {
  list: () => apiClient.get<Project[]>('/projects').then((r) => r.data),
  create: (payload: ProjectCreate, config?: AxiosRequestConfig) =>
    apiClient.post<Project>('/projects', payload, config).then((r) => r.data),
  update: (id: number, payload: ProjectUpdate, config?: AxiosRequestConfig) =>
    apiClient.patch<Project>(`/projects/${id}`, payload, config).then((r) => r.data),
  remove: (id: number, version: number) =>
    apiClient.delete(`/projects/${id}`, { headers: { 'If-Match': String(version) } }),
}
