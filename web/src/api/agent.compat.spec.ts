import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AppError, apiClient } from './client'
import { agentApi } from './agent'

vi.mock('./client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./client')>()
  return {
    ...actual,
    apiClient: {
      get: vi.fn(),
      post: vi.fn(),
      patch: vi.fn(),
      delete: vi.fn(),
    },
  }
})

const getMock = vi.mocked(apiClient.get) as unknown as ReturnType<typeof vi.fn>

beforeEach(() => {
  vi.clearAllMocks()
})

describe('agentApi 旧后端兼容', () => {
  it('新 profile 接口不存在时回退旧列表并保留创建会话所需 id', async () => {
    getMock
      .mockRejectedValueOnce(
        new AppError({
          code: 'ROUTE_NOT_FOUND',
          message: '接口路径不存在',
          details: {},
          request_id: '',
        }),
      )
      .mockResolvedValueOnce({
        data: {
          items: [
            {
              id: 'purchase-assistant',
              name: '申购助手',
              description: '旧版说明',
              available: true,
              unavailable_reason: '',
              tool_count: 11,
            },
          ],
          llm_configured: true,
        },
      })

    const result = await agentApi.getProfile()
    expect(result.legacyAgentId).toBe('purchase-assistant')
    expect(result.profile.name).toBe('申购助手')
  })

  it('agents 列表接口不存在时回退 profile 概要', async () => {
    getMock
      .mockRejectedValueOnce(
        new AppError({
          code: 'ROUTE_NOT_FOUND',
          message: '接口路径不存在',
          details: {},
          request_id: '',
        }),
      )
      .mockResolvedValueOnce({
        data: {
          name: '申购助手',
          description: '旧版说明',
          available: true,
          unavailable_reason: '',
          tool_count: 13,
          llm_configured: true,
        },
      })

    const result = await agentApi.listAgents()
    expect(result.legacy).toBe(true)
    expect(result.items).toHaveLength(1)
    expect(result.items[0].name).toBe('申购助手')
    expect(result.tool_count).toBe(13)
  })
})
