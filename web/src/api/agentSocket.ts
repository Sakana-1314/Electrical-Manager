import { activeBackendUrl } from './backend'
import { AppError, refreshAccessToken } from './client'
import type { AgentToolTraceEntry, ApiError } from './generated'

/** 智能体 WebSocket 流式事件：与后端 turn.event 的 event / data 一一对应。 */
export type AgentStreamEvent =
  | { type: 'delta'; text: string }
  | ({ type: 'tool' } & AgentToolTraceEntry)
  | { type: 'done'; conversation_id: number; message_id: number; status: string }
  | { type: 'error'; code: string; message: string }

export interface StreamAgentMessageOptions {
  /** 可选的申购工具项目上下文；省略时后端使用默认项目。 */
  projectId?: number | string | null
  signal?: AbortSignal
  onEvent: (event: AgentStreamEvent) => void
}

interface ServerFrame {
  type?: unknown
  turn_id?: unknown
  event?: unknown
  data?: unknown
  code?: unknown
  message?: unknown
  details?: unknown
  protocol?: unknown
  project_id?: unknown
  ts?: unknown
}

interface TurnHandler {
  turnId: string
  onEvent: (event: AgentStreamEvent) => void
  resolve: () => void
  reject: (error: unknown) => void
  settled: boolean
  signal?: AbortSignal
  abortListener?: () => void
}

interface ReadyWaiter {
  resolve: () => void
  reject: (error: unknown) => void
  timer: ReturnType<typeof setTimeout>
}

function abortError(): Error {
  const error = new Error('The operation was aborted.')
  error.name = 'AbortError'
  return error
}

function networkError(message = '无法连接智能体服务，请检查网络后重试'): AppError {
  return new AppError({ code: 'NETWORK_ERROR', message, request_id: '' })
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function appErrorFromFrame(frame: ServerFrame): AppError {
  const code = typeof frame.code === 'string' && frame.code ? frame.code : 'AGENT_ERROR'
  const message =
    typeof frame.message === 'string' && frame.message ? frame.message : '生成失败，请稍后重试'
  const payload: ApiError = { code, message, request_id: '' }
  if (isRecord(frame.details)) payload.details = frame.details
  return new AppError(payload)
}

function isAuthError(error: unknown): boolean {
  return (
    error instanceof AppError && (error.code === 'INVALID_TOKEN' || error.code === 'UNAUTHORIZED')
  )
}

function parseAgentEvent(event: unknown, rawData: unknown): AgentStreamEvent | null {
  if (typeof event !== 'string' || !isRecord(rawData)) return null
  const data = rawData
  switch (event) {
    case 'delta':
      return typeof data.text === 'string' ? { type: 'delta', text: data.text } : null
    case 'tool': {
      if (typeof data.name !== 'string' || !data.name) return null
      const status =
        data.status === 'running' || data.status === 'done' || data.status === 'error'
          ? data.status
          : 'running'
      const tool: AgentToolTraceEntry = {
        name: data.name,
        title: typeof data.title === 'string' && data.title ? data.title : data.name,
        status,
      }
      if (typeof data.id === 'string' && data.id) tool.id = data.id
      if (typeof data.duration_ms === 'number' && Number.isFinite(data.duration_ms)) {
        tool.duration_ms = data.duration_ms
      }
      if (typeof data.error === 'string' && data.error) tool.error = data.error
      return { type: 'tool', ...tool }
    }
    case 'done':
      return {
        type: 'done',
        conversation_id:
          typeof data.conversation_id === 'number' && Number.isFinite(data.conversation_id)
            ? data.conversation_id
            : 0,
        message_id:
          typeof data.message_id === 'number' && Number.isFinite(data.message_id)
            ? data.message_id
            : 0,
        status: typeof data.status === 'string' && data.status ? data.status : 'COMPLETE',
      }
    case 'error':
      return {
        type: 'error',
        code: typeof data.code === 'string' && data.code ? data.code : 'AGENT_ERROR',
        message:
          typeof data.message === 'string' && data.message ? data.message : '生成失败，请稍后重试',
      }
    default:
      return null
  }
}

/**
 * 当前后端线路 → WebSocket 地址。
 * 相对地址基于页面 origin 解析；http(s) 映射为 ws(s)，避免在 https 页面混用 ws。
 */
export function agentWebSocketUrl(
  projectId?: number | string | null,
  baseUrl: string = activeBackendUrl(),
): string {
  const resolved = new URL(baseUrl, window.location.origin)
  resolved.protocol = resolved.protocol === 'https:' ? 'wss:' : 'ws:'
  const path = resolved.pathname.replace(/\/+$/, '')
  resolved.pathname = `${path}/agent/ws`
  resolved.search = ''
  resolved.hash = ''
  if (projectId !== undefined && projectId !== null && String(projectId).trim() !== '') {
    resolved.searchParams.set('project_id', String(projectId))
  }
  return resolved.toString()
}

const HEARTBEAT_INTERVAL_MS = 20_000
const HEARTBEAT_TIMEOUT_MS = 10_000
const READY_TIMEOUT_MS = 10_000

class AgentSocket {
  readonly url: string
  private ws: WebSocket | null = null
  private ready = false
  private connecting: Promise<void> | null = null
  private readyWaiter: ReadyWaiter | null = null
  private fatalError: AppError | null = null
  private handlers = new Map<string, TurnHandler>()
  private pingTimer: ReturnType<typeof setInterval> | null = null
  private pongTimer: ReturnType<typeof setTimeout> | null = null

  constructor(url: string) {
    this.url = url
  }

  ensureReady(): Promise<void> {
    if (this.ws && this.ws.readyState === WebSocket.OPEN && this.ready) {
      return Promise.resolve()
    }
    if (this.connecting) return this.connecting
    this.connecting = new Promise<void>((resolve, reject) => {
      this.openSocket(resolve, reject)
    }).finally(() => {
      this.connecting = null
    })
    return this.connecting
  }

  private openSocket(resolve: () => void, reject: (error: unknown) => void): void {
    if (typeof WebSocket === 'undefined') {
      reject(networkError('当前环境不支持 WebSocket'))
      return
    }
    this.discardSocket()
    this.ready = false
    this.fatalError = null
    let ws: WebSocket
    try {
      ws = new WebSocket(this.url)
    } catch {
      reject(networkError('无法建立智能体连接，请检查网络后重试'))
      return
    }
    this.ws = ws
    const timer = setTimeout(() => {
      const error = networkError('连接智能体服务超时，请稍后重试')
      this.failReady(error)
      this.abortSocket(ws)
    }, READY_TIMEOUT_MS)
    this.readyWaiter = { resolve, reject, timer }

    ws.onopen = () => {
      if (this.ws !== ws) return
      const token = localStorage.getItem('access_token') || ''
      ws.send(JSON.stringify({ type: 'auth', token }))
    }
    ws.onmessage = (event) => {
      if (this.ws !== ws) return
      this.handleRawMessage(typeof event.data === 'string' ? event.data : '')
    }
    ws.onerror = () => {
      // 浏览器随后会触发 close；统一在 close 中收敛错误并重置连接状态。
    }
    ws.onclose = () => {
      if (this.ws !== ws) return
      this.ws = null
      this.ready = false
      this.stopHeartbeat()
      const error = this.fatalError ?? networkError('智能体连接已断开，请重试')
      this.failReady(error)
      this.rejectAllHandlers(error)
    }
  }

  private failReady(error: unknown): void {
    const waiter = this.readyWaiter
    if (!waiter) return
    this.readyWaiter = null
    clearTimeout(waiter.timer)
    waiter.reject(error)
  }

  private handleRawMessage(raw: string): void {
    let parsed: unknown
    try {
      parsed = JSON.parse(raw)
    } catch {
      return
    }
    if (!isRecord(parsed)) return
    const frame = parsed as ServerFrame
    const type = typeof frame.type === 'string' ? frame.type : ''
    if (type === 'ready') {
      this.ready = true
      const waiter = this.readyWaiter
      if (waiter) {
        this.readyWaiter = null
        clearTimeout(waiter.timer)
        waiter.resolve()
      }
      this.startHeartbeat()
      return
    }
    if (type === 'pong') {
      this.clearPongTimer()
      return
    }
    if (type === 'error') {
      const error = appErrorFromFrame(frame)
      if (!this.ready) {
        this.fatalError = error
        this.failReady(error)
      } else {
        const turnId = typeof frame.turn_id === 'string' ? frame.turn_id : ''
        if (turnId) {
          const handler = this.handlers.get(turnId)
          if (handler) this.finishHandler(handler, error)
        } else {
          this.fatalError = error
          this.rejectAllHandlers(error)
          this.abortSocket(this.ws)
        }
      }
      return
    }
    if (type === 'turn.rejected') {
      const turnId = typeof frame.turn_id === 'string' ? frame.turn_id : ''
      const handler = turnId ? this.handlers.get(turnId) : undefined
      if (handler) this.finishHandler(handler, appErrorFromFrame(frame))
      return
    }
    if (type === 'turn.event') {
      const turnId = typeof frame.turn_id === 'string' ? frame.turn_id : ''
      const handler = turnId ? this.handlers.get(turnId) : undefined
      if (!handler || handler.settled) return
      const event = parseAgentEvent(frame.event, frame.data)
      if (!event) return
      try {
        handler.onEvent(event)
      } catch {
        // 页面回调异常不影响连接与后续事件处理
      }
      if (event.type === 'done') this.finishHandler(handler, undefined)
    }
  }

  private startHeartbeat(): void {
    this.stopHeartbeat()
    this.pingTimer = setInterval(() => {
      const ws = this.ws
      if (!ws || ws.readyState !== WebSocket.OPEN) return
      try {
        ws.send(JSON.stringify({ type: 'ping', ts: Date.now() }))
      } catch {
        return
      }
      if (this.pongTimer) return
      this.pongTimer = setTimeout(() => {
        this.pongTimer = null
        this.abortSocket(this.ws)
      }, HEARTBEAT_TIMEOUT_MS)
    }, HEARTBEAT_INTERVAL_MS)
  }

  private stopHeartbeat(): void {
    if (this.pingTimer) {
      clearInterval(this.pingTimer)
      this.pingTimer = null
    }
    this.clearPongTimer()
  }

  private clearPongTimer(): void {
    if (this.pongTimer) {
      clearTimeout(this.pongTimer)
      this.pongTimer = null
    }
  }

  private abortSocket(ws: WebSocket | null): void {
    if (!ws) return
    try {
      ws.close()
    } catch {
      // 已关闭时忽略
    }
  }

  private finishHandler(handler: TurnHandler, error: unknown): void {
    if (handler.settled) return
    handler.settled = true
    this.handlers.delete(handler.turnId)
    if (handler.signal && handler.abortListener) {
      handler.signal.removeEventListener('abort', handler.abortListener)
    }
    if (error === undefined) handler.resolve()
    else handler.reject(error)
  }

  private rejectAllHandlers(error: unknown): void {
    for (const handler of [...this.handlers.values()]) {
      this.finishHandler(handler, error)
    }
  }

  private discardSocket(): void {
    this.stopHeartbeat()
    const ws = this.ws
    this.ws = null
    this.ready = false
    this.failReady(abortError())
    if (ws) this.abortSocket(ws)
  }

  /** 主动关闭（页面卸载 / 切换项目）：取消进行中的回合并丢弃连接。 */
  close(): void {
    this.discardSocket()
    this.rejectAllHandlers(abortError())
  }

  /** 鉴权失败后强制丢弃旧连接，下一次发送会用刷新后的令牌重新建连。 */
  reset(): void {
    this.discardSocket()
    this.rejectAllHandlers(abortError())
  }

  private sendFrame(frame: Record<string, unknown>): boolean {
    const ws = this.ws
    if (!ws || ws.readyState !== WebSocket.OPEN) return false
    try {
      ws.send(JSON.stringify(frame))
      return true
    } catch {
      return false
    }
  }

  runTurn(
    turnId: string,
    conversationId: number,
    content: string,
    options: StreamAgentMessageOptions,
  ): Promise<void> {
    return new Promise<void>((resolve, reject) => {
      const handler: TurnHandler = {
        turnId,
        onEvent: options.onEvent,
        resolve,
        reject,
        settled: false,
        signal: options.signal,
      }
      if (options.signal) {
        if (options.signal.aborted) {
          reject(abortError())
          return
        }
        const onAbort = () => {
          if (handler.settled) return
          this.sendFrame({ type: 'turn.cancel', turn_id: turnId })
          this.finishHandler(handler, abortError())
        }
        handler.abortListener = onAbort
        options.signal.addEventListener('abort', onAbort, { once: true })
      }
      this.handlers.set(turnId, handler)
      const sent = this.sendFrame({
        type: 'turn.start',
        turn_id: turnId,
        conversation_id: conversationId,
        content,
      })
      if (!sent) {
        this.finishHandler(handler, networkError('智能体连接已断开，请重新发送'))
      }
    })
  }
}

let currentSocket: AgentSocket | null = null

function socketFor(projectId?: number | string | null): AgentSocket {
  const url = agentWebSocketUrl(projectId)
  if (currentSocket && currentSocket.url === url) return currentSocket
  currentSocket?.close()
  currentSocket = new AgentSocket(url)
  return currentSocket
}

/** 关闭当前页面的智能体 WebSocket（页面卸载时调用）。 */
export function closeAgentSocket(): void {
  currentSocket?.close()
  currentSocket = null
}

/**
 * 向智能体会话发送消息，并通过 WebSocket 消费流式事件。
 *
 * 令牌只放在连接后的 auth 首帧；首帧鉴权失败时刷新令牌并重连一次，沿用一个 turn_id 重发。
 * 停止生成通过 turn.cancel 发送，不整条断开连接；连接异常由下一次发送按需重连。
 */
export async function streamAgentMessage(
  conversationId: number,
  payload: { content: string },
  options: StreamAgentMessageOptions,
): Promise<void> {
  if (options.signal?.aborted) throw abortError()
  const turnId = crypto.randomUUID()
  let authRetried = false

  for (;;) {
    const socket = socketFor(options.projectId)
    try {
      await socket.ensureReady()
      await socket.runTurn(turnId, conversationId, payload.content, options)
      return
    } catch (error) {
      if (error instanceof Error && error.name === 'AbortError') throw error
      if (!authRetried && isAuthError(error) && !options.signal?.aborted) {
        authRetried = true
        try {
          await refreshAccessToken()
        } catch {
          throw error
        }
        socket.reset()
        continue
      }
      if (error instanceof AppError) throw error
      throw networkError()
    }
  }
}
