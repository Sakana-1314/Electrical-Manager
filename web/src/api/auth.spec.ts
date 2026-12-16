import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { activeBackendUrl } from './backend'
import { AppError } from './client'
import { streamQrSession, type QrLoginEvent } from './auth'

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
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('streamQrSession', () => {
  it('连接 SSE 端点，忽略心跳注释并解析 confirmed 事件', async () => {
    fetchMock.mockResolvedValue(
      sseResponse([
        ': connected\n\n',
        ': heartbeat\n\nevent: confirmed\ndata: {"status":"confirmed","access_token":"access-1","refresh_token":"refresh-1","token_type":"Bearer","user":{"id":1,"username":"admin"}}\n\n',
      ]),
    )
    const events: QrLoginEvent[] = []
    await streamQrSession('session-1', { onEvent: (event) => events.push(event) })

    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe(`${activeBackendUrl()}/auth/qr-sessions/session-1/events`)
    expect(init).toMatchObject({
      headers: { Accept: 'text/event-stream' },
      cache: 'no-store',
    })
    expect(events).toEqual([
      {
        type: 'confirmed',
        access_token: 'access-1',
        refresh_token: 'refresh-1',
        token_type: 'Bearer',
        user: { id: 1, username: 'admin' },
      },
    ])
  })

  it('解析 expired 事件并兼容被分片切开的事件块', async () => {
    fetchMock.mockResolvedValue(
      sseResponse(['event: expir', 'ed\ndata: {"status":"expir', 'ed"}\n\n']),
    )
    const events: QrLoginEvent[] = []
    await streamQrSession('session-2', { onEvent: (event) => events.push(event) })

    expect(events).toEqual([{ type: 'expired' }])
  })

  it('非 2xx 响应抛出带后端 code / message 的 AppError', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(503, {
        code: 'CACHE_UNAVAILABLE',
        message: '缓存服务暂不可用，请稍后重试',
        details: {},
        request_id: 'req-1',
      }),
    )

    await expect(streamQrSession('session-3', { onEvent: () => undefined })).rejects.toMatchObject({
      code: 'CACHE_UNAVAILABLE',
      message: '缓存服务暂不可用，请稍后重试',
    })
    await expect(streamQrSession('session-3', { onEvent: () => undefined })).rejects.toBeInstanceOf(
      AppError,
    )
  })
})
