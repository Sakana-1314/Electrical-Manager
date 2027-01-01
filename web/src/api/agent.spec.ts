import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { refreshAccessToken } from './client'
import {
  agentWebSocketUrl,
  closeAgentSocket,
  streamAgentMessage,
  type AgentStreamEvent,
} from './agentSocket'

vi.mock('./client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./client')>()
  return { ...actual, refreshAccessToken: vi.fn() }
})

class FakeWebSocket {
  static readonly CONNECTING = 0
  static readonly OPEN = 1
  static readonly CLOSING = 2
  static readonly CLOSED = 3
  static instances: FakeWebSocket[] = []

  readonly url: string
  readyState = FakeWebSocket.CONNECTING
  sent: Record<string, unknown>[] = []
  onopen: (() => void) | null = null
  onmessage: ((event: { data: string }) => void) | null = null
  onerror: (() => void) | null = null
  onclose: (() => void) | null = null

  constructor(url: string) {
    this.url = url
    FakeWebSocket.instances.push(this)
  }

  send(data: string): void {
    this.sent.push(JSON.parse(data) as Record<string, unknown>)
  }

  close(): void {
    if (this.readyState === FakeWebSocket.CLOSED) return
    this.readyState = FakeWebSocket.CLOSED
    this.onclose?.()
  }

  open(): void {
    this.readyState = FakeWebSocket.OPEN
    this.onopen?.()
  }

  receive(frame: Record<string, unknown>): void {
    this.onmessage?.({ data: JSON.stringify(frame) })
  }

  framesOfType(type: string): Record<string, unknown>[] {
    return this.sent.filter((frame) => frame.type === type)
  }
}

async function waitFor(condition: () => boolean): Promise<void> {
  for (let i = 0; i < 20; i += 1) {
    if (condition()) return
    await Promise.resolve()
  }
  throw new Error('condition not met')
}

function lastSocket(): FakeWebSocket {
  const socket = FakeWebSocket.instances[FakeWebSocket.instances.length - 1]
  if (!socket) throw new Error('no websocket created')
  return socket
}

async function completeReady(socket: FakeWebSocket, token = 'access-1'): Promise<void> {
  socket.open()
  await waitFor(() => socket.framesOfType('auth').length > 0)
  expect(socket.framesOfType('auth')[0]).toEqual({ type: 'auth', token })
  socket.receive({ type: 'ready', protocol: 1, project_id: 3 })
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  localStorage.setItem('access_token', 'access-1')
  FakeWebSocket.instances = []
  vi.stubGlobal('WebSocket', FakeWebSocket)
})

afterEach(() => {
  closeAgentSocket()
  vi.unstubAllGlobals()
})

describe('streamAgentMessage', () => {
  it('连接 WS、首帧鉴权并按 turn_id 转发流式事件', async () => {
    const events: AgentStreamEvent[] = []
    const promise = streamAgentMessage(
      7,
      { content: '查计划' },
      { projectId: 3, onEvent: (event) => events.push(event) },
    )
    const socket = lastSocket()
    expect(socket.url).toBe(agentWebSocketUrl(3))
    expect(socket.url).toContain('/api/v1/agent/ws?project_id=3')
    expect(socket.url.startsWith('ws://')).toBe(true)

    await completeReady(socket)
    await waitFor(() => socket.framesOfType('turn.start').length > 0)
    const start = socket.framesOfType('turn.start')[0]
    expect(start).toMatchObject({ conversation_id: 7, content: '查计划' })
    expect(typeof start.turn_id).toBe('string')

    socket.receive({
      type: 'turn.event',
      turn_id: start.turn_id,
      conversation_id: 7,
      event: 'delta',
      data: { text: '你好' },
    })
    socket.receive({
      type: 'turn.event',
      turn_id: start.turn_id,
      conversation_id: 7,
      event: 'tool',
      data: {
        id: 'call_1',
        name: 'purchase_search_plans',
        title: '查询申购计划',
        status: 'running',
        error: '参数校验失败：ref 无效',
      },
    })
    socket.receive({
      type: 'turn.event',
      turn_id: start.turn_id,
      conversation_id: 7,
      event: 'done',
      data: { conversation_id: 7, message_id: 9, status: 'COMPLETE' },
    })
    await promise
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

  it('未传项目时连接地址不带 project_id，由后端使用默认项目', async () => {
    const promise = streamAgentMessage(7, { content: 'hi' }, { onEvent: () => {} })
    const socket = lastSocket()
    expect(socket.url).toBe(agentWebSocketUrl())
    expect(socket.url).not.toContain('project_id')
    await completeReady(socket)
    await waitFor(() => socket.framesOfType('turn.start').length > 0)
    const start = socket.framesOfType('turn.start')[0]
    socket.receive({
      type: 'turn.event',
      turn_id: start.turn_id,
      conversation_id: 7,
      event: 'done',
      data: { conversation_id: 7, message_id: 9, status: 'COMPLETE' },
    })
    await promise
  })

  it('首帧鉴权失败时刷新令牌并重连，沿用同一个 turn_id', async () => {
    vi.mocked(refreshAccessToken).mockImplementation(async () => {
      localStorage.setItem('access_token', 'access-2')
      return 'access-2'
    })
    const promise = streamAgentMessage(7, { content: 'hi' }, { projectId: 3, onEvent: () => {} })
    const first = lastSocket()
    first.open()
    await waitFor(() => first.framesOfType('auth').length > 0)
    first.receive({ type: 'error', code: 'INVALID_TOKEN', message: '令牌无效' })

    await waitFor(() => FakeWebSocket.instances.length === 2)
    const second = lastSocket()
    await completeReady(second, 'access-2')
    await waitFor(() => second.framesOfType('turn.start').length > 0)
    const start = second.framesOfType('turn.start')[0]
    expect(typeof start.turn_id).toBe('string')
    expect(vi.mocked(refreshAccessToken)).toHaveBeenCalledTimes(1)

    second.receive({
      type: 'turn.event',
      turn_id: start.turn_id,
      conversation_id: 7,
      event: 'done',
      data: { conversation_id: 7, message_id: 9, status: 'COMPLETE' },
    })
    await promise
  })

  it('turn.rejected 转成带 code / message 的 AppError', async () => {
    const promise = streamAgentMessage(7, { content: 'hi' }, { projectId: 3, onEvent: () => {} })
    const socket = lastSocket()
    await completeReady(socket)
    await waitFor(() => socket.framesOfType('turn.start').length > 0)
    const start = socket.framesOfType('turn.start')[0]
    socket.receive({
      type: 'turn.rejected',
      turn_id: start.turn_id,
      code: 'AGENT_NOT_CONFIGURED',
      message: '内置智能体模型接口尚未配置',
    })
    await expect(promise).rejects.toMatchObject({
      name: 'AppError',
      code: 'AGENT_NOT_CONFIGURED',
      message: '内置智能体模型接口尚未配置',
    })
  })

  it('停止生成发送 turn.cancel 并以 AbortError 结束本轮', async () => {
    const controller = new AbortController()
    const promise = streamAgentMessage(
      7,
      { content: 'hi' },
      { projectId: 3, signal: controller.signal, onEvent: () => {} },
    )
    const socket = lastSocket()
    await completeReady(socket)
    await waitFor(() => socket.framesOfType('turn.start').length > 0)
    const start = socket.framesOfType('turn.start')[0]

    controller.abort()
    await expect(promise).rejects.toMatchObject({ name: 'AbortError' })
    expect(socket.framesOfType('turn.cancel')).toEqual([
      { type: 'turn.cancel', turn_id: start.turn_id },
    ])
  })

  it('连接异常断开时本轮以 NETWORK_ERROR 失败', async () => {
    const promise = streamAgentMessage(7, { content: 'hi' }, { projectId: 3, onEvent: () => {} })
    const socket = lastSocket()
    await completeReady(socket)
    await waitFor(() => socket.framesOfType('turn.start').length > 0)
    socket.close()
    await expect(promise).rejects.toMatchObject({ name: 'AppError', code: 'NETWORK_ERROR' })
  })
})
