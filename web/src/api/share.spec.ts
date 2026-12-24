import type { AxiosAdapter, AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import { afterEach, describe, expect, it } from 'vitest'
import { apiClient } from './client'
import { shareApi } from './share'

describe('分享 API', () => {
  const originalAdapter = apiClient.defaults.adapter

  afterEach(() => {
    apiClient.defaults.adapter = originalAdapter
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

  it('mine=true 透传给分享列表，便于「我的分享」只看自己', async () => {
    const requests = captureRequests()
    await shareApi.listShares({ page: 1, page_size: 20, mine: true })
    expect(requests[0].params).toEqual({ page: 1, page_size: 20, mine: true })
  })

  it('小程序码接口请求公开 PNG 二进制', async () => {
    const requests = captureRequests()
    await shareApi.getShareMiniProgramCode('0198f3a7-2c00-7000-8000-000000000001')
    expect(requests[0].url).toBe(
      '/procurement/shares/0198f3a7-2c00-7000-8000-000000000001/mini-program-code',
    )
    expect(requests[0].responseType).toBe('blob')
  })
})
