import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type {
  Page,
  PagedQueryParams,
  PurchaseMaterial,
  PurchasePlanTemplate,
  PurchasePlanTemplateFilterOptions,
  PurchasePlanTemplateUpdate,
  PurchasePlanTemplateWrite,
} from './generated'

/** 周期性计划（申购计划模板）列表查询 */
export interface PurchasePlanTemplateListQuery extends PagedQueryParams {
  name?: string
  model_spec?: string
  actual_demand_person?: string
  purchase_responsible?: string
  category?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export const purchasePlanTemplateApi = {
  templates: (params?: PurchasePlanTemplateListQuery) =>
    apiClient
      .get<Page<PurchasePlanTemplate>>('/procurement/plan-templates', { params })
      .then((r) => r.data),
  templateFilterOptions: () =>
    apiClient
      .get<PurchasePlanTemplateFilterOptions>('/procurement/plan-templates/filter-options')
      .then((r) => r.data),
  template: (id: number) =>
    apiClient.get<PurchasePlanTemplate>(`/procurement/plan-templates/${id}`).then((r) => r.data),
  createTemplate: (payload: PurchasePlanTemplateWrite, config?: AxiosRequestConfig) =>
    apiClient
      .post<PurchasePlanTemplate>('/procurement/plan-templates', payload, config)
      .then((r) => r.data),
  updateTemplate: (id: number, payload: PurchasePlanTemplateUpdate, config?: AxiosRequestConfig) =>
    apiClient
      .patch<PurchasePlanTemplate>(`/procurement/plan-templates/${id}`, payload, config)
      .then((r) => r.data),
  deleteTemplate: (id: number, version: number) =>
    apiClient.delete(`/procurement/plan-templates/${id}`, {
      headers: { 'If-Match': String(version) },
    }),
  /** 把模板完整复制为一条今天的申购计划（plan_date=生成当天），模板本身不删除 */
  generatePurchasePlan: (id: number, config?: AxiosRequestConfig) =>
    apiClient
      .post<PurchaseMaterial>(`/procurement/plan-templates/${id}/generate`, undefined, config)
      .then((r) => r.data),
  /** 批量把选中的模板各生成一条今天的申购计划，落到指定项目 */
  batchGeneratePurchasePlans: (
    templateIds: number[],
    projectId: number,
    config?: AxiosRequestConfig,
  ) =>
    apiClient
      .post<PurchaseMaterial[]>(
        '/procurement/plan-templates/batch-generate',
        { template_ids: templateIds },
        {
          ...config,
          params: {
            ...(config?.params as Record<string, unknown> | undefined),
            project_id: projectId,
          },
        },
      )
      .then((r) => r.data),
}
