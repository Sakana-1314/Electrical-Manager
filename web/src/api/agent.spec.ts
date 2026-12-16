import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { activeBackendUrl } from './backend'
import { AppError, refreshAccessToken } from './client'
import type { AgentStreamEvent } from './agent'

vi.mock('./client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./client')>()
  return { ...actual, refreshAccessToken: vi.fn() }
})

import { streamAgentMessage } from './agent'

function sseResponse(chunks: string[]): Response {
  const encoder = new TextEncoder()
  let index = 0
  return {
    ok: true,
    status: 200,
    body: {
      getReader: () => ({
        read: async () => {
          if (index >= chunks.length) return { done: true, value: undefined }
          return { done: false, value: encoder.encode(chunks[index++]) }
        },
        releaseLock: () => undefined,
      }),
    },
  } as unknown as Response
}

function jsonResponse(status: number, payload: unknown): Response {
  return {
    ok: false,
    status,
    body: null,
    json: async () => payload,
  } as unknown as Response
}

const fetchMock = vi.fn()

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  localStorage.setItem('access_token', 'access-1')
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('streamAgentMessage', () => {
  it('按契约拼接 URL、携带鉴权头，并把分片 SSE 转为页面事件', async () => {
    fetchMock.mockResolvedValue(
      sseResponse([
        'event: delta\ndata: {"text":"你',
        '好"}\n\nevent: tool\ndata: {"id":"call_1","name":"purchase_search_plans","title":"查询申购计划","status":"running"}\n\n',
        'event: done\ndata: {"conversation_id":7,"message_id":9,"status":"COMPLETE"}\n\n',
      ]),
    )
    const events: AgentStreamEvent[] = []
    await streamAgentMessage(
      7,
      { content: '查计划' },
      { projectId: 3, onEvent: (event) => events.push(event) },
    )

    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe(`${activeBackendUrl()}/agent/conversations/7/messages?project_id=3`)
    expect(init).toMatchObject({
      method: 'POST',
      headers: {
        Authorization: 'Bearer access-1',
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        'Idempotency-Key': expect.any(String),
      },
      body: JSON.stringify({ content: '查计划' }),
    })
    expect(events).toEqual([
      { type: 'delta', text: '你好' },
      {
        type: 'tool',
        id: 'call_1',
        name: 'purchase_search_plans',
        title: '查询申购计划',
        status: 'running',
      },
      { type: 'done', conversation_id: 7, message_id: 9, status: 'COMPLETE' },
    ])
  })

  it('401 时刷新令牌并重试一次', async () => {
    vi.mocked(refreshAccessToken).mockResolvedValue('access-2')
    fetchMock
      .mockResolvedValueOnce(
        jsonResponse(401, {
          code: 'INVALID_TOKEN',
          message: '令牌无效',
          details: {},
          request_id: 'req-1',
        }),
      )
      .mockResolvedValueOnce(
        sseResponse([
          'event: delta\ndata: {"text":"ok"}\n\nevent: done\ndata: {"conversation_id":7,"message_id":9,"status":"COMPLETE"}\n\n',
        ]),
      )

    const events: AgentStreamEvent[] = []
    await streamAgentMessage(
      7,
      { content: 'hi' },
      { projectId: 3, onEvent: (event) => events.push(event) },
    )

    expect(refreshAccessToken).toHaveBeenCalledTimes(1)
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(fetchMock.mock.calls[1][1].headers.Authorization).toBe('Bearer access-2')
    expect(fetchMock.mock.calls[1][1].headers['Idempotency-Key']).toBe(
      fetchMock.mock.calls[0][1].headers['Idempotency-Key'],
    )
    expect(fetchMock.mock.calls[0][1].headers['Idempotency-Key']).toEqual(expect.any(String))
    expect(events.map((event) => event.type)).toEqual(['delta', 'done'])
  })

  it('非 2xx JSON 错误抛出带 code / message 的 AppError', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(503, {
        code: 'AGENT_NOT_CONFIGURED',
        message: '内置智能体模型接口尚未配置',
        details: {},
        request_id: 'req-2',
      }),
    )

    await expect(
      streamAgentMessage(7, { content: 'hi' }, { projectId: 3, onEvent: () => undefined }),
    ).rejects.toBeInstanceOf(AppError)
    const error = await streamAgentMessage(
      7,
      { content: 'hi' },
      { projectId: 3, onEvent: () => undefined },
    ).then(
      () => null,
      (caught: unknown) => caught,
    )
    expect(error).toBeInstanceOf(AppError)
    expect((error as AppError).code).toBe('AGENT_NOT_CONFIGURED')
    expect((error as AppError).message).toBe('内置智能体模型接口尚未配置')
  })
})
