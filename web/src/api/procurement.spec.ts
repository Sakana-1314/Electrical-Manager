import type { AxiosAdapter, AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { apiClient } from './client'
import { procurementApi } from './procurement'

describe('申购导出接口的项目参数', () => {
  const originalAdapter = apiClient.defaults.adapter

  beforeEach(() => {
    localStorage.clear()
    // 旧逻辑会把本地当前项目注入到未显式传 project_id 的申购请求上。
    localStorage.setItem('current_project_id', '12')
  })

  afterEach(() => {
    apiClient.defaults.adapter = originalAdapter
    localStorage.clear()
  })

  function captureRequests(): InternalAxiosRequestConfig[] {
    const requests: InternalAxiosRequestConfig[] = []
    const adapter: AxiosAdapter = (config: InternalAxiosRequestConfig) => {
      requests.push(config)
      return Promise.resolve({
        data: {},
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      } as AxiosResponse)
    }
    apiClient.defaults.adapter = adapter
    return requests
  }

  it('按勾选 id 导出的 WMS 申购表 / 申购评审表显式按全部项目请求，不注入当前项目', async () => {
    const requests = captureRequests()

    await procurementApi.exportPurchaseApplication([1, 2])
    await procurementApi.exportPurchaseApproval([1, 2])

    expect(requests[0].params).toMatchObject({ project_id: 'all' })
    expect(requests[1].params).toMatchObject({ project_id: 'all' })
  })

  it('调整顺序接口按新顺序提交 ids 并透传项目筛选', async () => {
    const requests = captureRequests()

    await procurementApi.reorderMaterials({ ids: [3, 1, 2] }, 2)
    await procurementApi.reorderRecords({ ids: [7, 5] }, 'all')

    expect(requests[0].method).toBe('patch')
    expect(requests[0].url).toBe('/procurement/plans/order')
    expect(requests[0].params).toMatchObject({ project_id: 2 })
    expect(requests[0].data).toBe(JSON.stringify({ ids: [3, 1, 2] }))
    expect(requests[1].url).toBe('/procurement/records/order')
    expect(requests[1].params).toMatchObject({ project_id: 'all' })
    expect(requests[1].data).toBe(JSON.stringify({ ids: [7, 5] }))
  })

  it('复制申购计划提交 material_ids 并透传项目筛选', async () => {
    const requests = captureRequests()

    await procurementApi.copyMaterials([1, 2], 2)
    await procurementApi.copyMaterials([3], 'all')

    expect(requests[0].method).toBe('post')
    expect(requests[0].url).toBe('/procurement/plans/copy')
    expect(requests[0].data).toBe(JSON.stringify({ material_ids: [1, 2] }))
    expect(requests[0].params).toMatchObject({ project_id: 2 })
    expect(requests[1].url).toBe('/procurement/plans/copy')
    expect(requests[1].params).toMatchObject({ project_id: 'all' })
  })

  it('查询结果导出透传列表当前的项目筛选（含全部项目）', async () => {
    const requests = captureRequests()
    const planPayload = {
      columns: ['name' as const],
      sort_order: 'asc' as const,
      empty_actual_demand_person: false,
      empty_subitem_no: false,
    }
    const recordPayload = {
      columns: ['material_name' as const],
      sort_order: 'asc' as const,
      empty_status: false,
      empty_subitem_no: false,
    }

    await procurementApi.exportMaterialResults(planPayload, 'all')
    await procurementApi.exportMaterialResults(planPayload, 2)
    await procurementApi.exportRecordResults(recordPayload, 'all')
    await procurementApi.exportRecordResults(recordPayload, 3)

    expect(requests[0].params).toMatchObject({ project_id: 'all' })
    expect(requests[1].params).toMatchObject({ project_id: 2 })
    expect(requests[2].params).toMatchObject({ project_id: 'all' })
    expect(requests[3].params).toMatchObject({ project_id: 3 })
  })
})
