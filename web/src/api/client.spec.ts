import type { AxiosAdapter, AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { apiClient } from './client'

describe('apiClient 的当前申购项目查询参数', () => {
  const originalAdapter = apiClient.defaults.adapter

  beforeEach(() => {
    localStorage.clear()
  })

  afterEach(() => {
    apiClient.defaults.adapter = originalAdapter
    localStorage.clear()
  })

  /** 替换适配器，记录每次请求实际带上的参数与请求头。 */
  function captureRequests(): InternalAxiosRequestConfig[] {
    const requests: InternalAxiosRequestConfig[] = []
    const adapter: AxiosAdapter = (config: InternalAxiosRequestConfig) => {
      requests.push(config)
      return Promise.resolve({
        data: { ok: true },
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      } as AxiosResponse)
    }
    apiClient.defaults.adapter = adapter
    return requests
  }

  it('申购接口在 localStorage 有 current_project_id 时注入 ?project_id=', async () => {
    localStorage.setItem('current_project_id', '5')
    const requests = captureRequests()

    await apiClient.get('/procurement/plans')

    expect(requests[0].params).toMatchObject({ project_id: '5' })
    expect(requests[0].headers['X-Project-Id']).toBeUndefined()
  })

  it('全局接口不带 project_id，也不带旧项目头', async () => {
    localStorage.setItem('current_project_id', '5')
    const requests = captureRequests()

    await apiClient.get('/warehouse/inventory/balances')

    expect(requests[0].params?.project_id).toBeUndefined()
    expect(requests[0].headers['X-Project-Id']).toBeUndefined()
  })

  it('未选择项目时申购接口不注入 project_id', async () => {
    const requests = captureRequests()

    await apiClient.get('/procurement/plans')

    expect(requests[0].params?.project_id).toBeUndefined()
  })

  it('请求已有的 project_id 不被本地当前项目覆盖', async () => {
    localStorage.setItem('current_project_id', '12')
    const requests = captureRequests()

    await apiClient.get('/procurement/plans', { params: { project_id: 3 } })

    expect(requests[0].params?.project_id).toBe(3)
  })

  it.each(['all', ''])('显式传 project_id=%j 表示全部项目，不再注入本地当前项目', async (value) => {
    localStorage.setItem('current_project_id', '12')
    const requests = captureRequests()

    await apiClient.get('/procurement/plans', { params: { project_id: value } })

    expect(requests[0].params?.project_id).toBe(value)
  })
})
