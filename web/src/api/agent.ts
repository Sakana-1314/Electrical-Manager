import { activeBackendUrl } from './backend'
import { AppError, apiClient, refreshAccessToken } from './client'
import type {
  AgentConversationDetail,
  AgentConversationPage,
  AgentConversationRead,
  AgentMessageCreate,
  AgentProfileRead,
  AgentPromptRenderRead,
  AgentPromptTemplateCreate,
  AgentPromptTemplateListRead,
  AgentPromptTemplateRead,
  AgentPromptTemplateUpdate,
  AgentResourceCreate,
  AgentResourceListRead,
  AgentResourceRead,
  AgentResourceUpdate,
  AgentToolListRead,
  AgentToolTraceEntry,
  AgentToolUpdateRead,
  AgentToolUpdateRequest,
  ApiError,
} from './generated'
import { SseParser, type SseEvent } from '@/utils/sse'

export interface AgentConversationListQuery {
  page?: number
  page_size?: number
}

export interface AgentProfileResult {
  profile: AgentProfileRead
  /** 仅旧后端需要：创建会话时回传旧版 agent_id。 */
  legacyAgentId?: string
}

interface LegacyAgentRead {
  id: string
  name: string
  description: string
  available: boolean
  unavailable_reason: string
  tool_count: number
}

function isNotFound(error: unknown): boolean {
  return (
    error instanceof AppError &&
    (error.code === 'NOT_FOUND' ||
      error.code === 'ROUTE_NOT_FOUND' ||
      error.message.includes('HTTP 404'))
  )
}

/** 智能体 REST 接口：唯一设定、能力管理、当前用户会话。 */
export const agentApi = {
  listTools: () => apiClient.get<AgentToolListRead>('/agent/tools').then((r) => r.data),
  updateTool: (name: string, payload: AgentToolUpdateRequest) =>
    apiClient
      .patch<AgentToolUpdateRead>(`/agent/tools/${encodeURIComponent(name)}`, payload)
      .then((r) => r.data),
  getProfile: async (): Promise<AgentProfileResult> => {
    try {
      const profile = await apiClient.get<AgentProfileRead>('/agent/profile').then((r) => r.data)
      return { profile }
    } catch (error) {
      if (!isNotFound(error)) throw error
      // 兼容尚未升级的后端：读取旧列表中的唯一智能体。
      const legacy = await apiClient
        .get<{ items: LegacyAgentRead[]; llm_configured: boolean }>('/agent/builtin-agents')
        .then((r) => r.data)
      const item = legacy.items[0]
      if (!item) throw error
      return {
        legacyAgentId: item.id,
        profile: {
          name: item.name,
          description: item.description,
          available: item.available,
          unavailable_reason: item.unavailable_reason,
          tool_count: item.tool_count,
          llm_configured: legacy.llm_configured,
        },
      }
    }
  },
  listResources: () => apiClient.get<AgentResourceListRead>('/agent/resources').then((r) => r.data),
  createResource: (payload: AgentResourceCreate) =>
    apiClient.post<AgentResourceRead>('/agent/resources', payload).then((r) => r.data),
  updateResource: (name: string, payload: AgentResourceUpdate) =>
    apiClient
      .patch<AgentResourceRead>(`/agent/resources/${encodeURIComponent(name)}`, payload)
      .then((r) => r.data),
  deleteResource: (name: string, version: number) =>
    apiClient
      .delete<void>(`/agent/resources/${encodeURIComponent(name)}`, { params: { version } })
      .then(() => undefined),
  listPromptTemplates: () =>
    apiClient.get<AgentPromptTemplateListRead>('/agent/prompt-templates').then((r) => r.data),
  createPromptTemplate: (payload: AgentPromptTemplateCreate) =>
    apiClient.post<AgentPromptTemplateRead>('/agent/prompt-templates', payload).then((r) => r.data),
  updatePromptTemplate: (name: string, payload: AgentPromptTemplateUpdate) =>
    apiClient
      .patch<AgentPromptTemplateRead>(
        `/agent/prompt-templates/${encodeURIComponent(name)}`,
        payload,
      )
      .then((r) => r.data),
  deletePromptTemplate: (name: string, version: number) =>
    apiClient
      .delete<void>(`/agent/prompt-templates/${encodeURIComponent(name)}`, { params: { version } })
      .then(() => undefined),
  renderPromptTemplate: (name: string, args: Record<string, string>) =>
    apiClient
      .post<AgentPromptRenderRead>(`/agent/prompt-templates/${encodeURIComponent(name)}/render`, {
        arguments: args,
      })
      .then((r) => r.data),
  listConversations: (params: AgentConversationListQuery = {}) =>
    apiClient.get<AgentConversationPage>('/agent/conversations', { params }).then((r) => r.data),
  createConversation: (legacyAgentId?: string) =>
    apiClient
      .post<AgentConversationRead>(
        '/agent/conversations',
        legacyAgentId ? { agent_id: legacyAgentId } : undefined,
      )
      .then((r) => r.data),
  getConversation: (id: number) =>
    apiClient.get<AgentConversationDetail>(`/agent/conversations/${id}`).then((r) => r.data),
  deleteConversation: (id: number) =>
    apiClient.delete<void>(`/agent/conversations/${id}`).then(() => undefined),
}

/** 流式事件：delta 文本增量 / tool 工具轨迹 / done 本轮结束 / error 生成失败。 */
export type AgentStreamEvent =
  | { type: 'delta'; text: string }
  | ({ type: 'tool' } & AgentToolTraceEntry)
  | { type: 'done'; conversation_id: number; message_id: number; status: string }
  | { type: 'error'; code: string; message: string }

export interface StreamAgentMessageOptions {
  projectId: number | string
  signal?: AbortSignal
  onEvent: (event: AgentStreamEvent) => void
}

function isAbortError(error: unknown): boolean {
  return (error instanceof DOMException || error instanceof Error) && error.name === 'AbortError'
}

function fallbackMessage(status: number): string {
  if (status === 404) return '当前后端暂不支持该功能（HTTP 404）'
  if (status === 401) return '登录已过期，请重新登录'
  if (status === 403) return '没有执行此操作的权限'
  return `服务请求失败（HTTP ${status}），请稍后重试`
}

async function responseError(response: Response): Promise<AppError> {
  let payload: ApiError | null = null
  try {
    const body = (await response.json()) as Partial<ApiError> | null
    if (body && typeof body.code === 'string' && typeof body.message === 'string') {
      payload = {
        code: body.code,
        message: body.message,
        details: body.details,
        request_id: typeof body.request_id === 'string' ? body.request_id : '',
      }
    }
  } catch {
    // 非 JSON 错误页（如旧后端 / 网关 404）走下面的兜底错误
  }
  if (payload) return new AppError(payload)
  return new AppError({
    code: response.status === 404 ? 'NOT_FOUND' : 'SERVER_ERROR',
    message: fallbackMessage(response.status),
    request_id: '',
  })
}

function parseAgentStreamEvent(raw: SseEvent): AgentStreamEvent | null {
  let payload: unknown
  try {
    payload = JSON.parse(raw.data)
  } catch {
    return null
  }
  if (!payload || typeof payload !== 'object') return null
  const data = payload as Record<string, unknown>
  switch (raw.event) {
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

function streamUrl(conversationId: number, projectId: number | string): string {
  const encodedProject = encodeURIComponent(String(projectId))
  return `${activeBackendUrl()}/agent/conversations/${conversationId}/messages?project_id=${encodedProject}`
}

/**
 * 向智能体会话发送消息并消费 SSE 流。
 *
 * 不走 axios（axios 对 text/event-stream 不提供流式 body），也不做自动重试：
 * 仅 401 时刷新令牌一次并重放；其余错误抛出带 code 的 AppError，由页面展示并允许用户重试。
 */
export async function streamAgentMessage(
  conversationId: number,
  payload: AgentMessageCreate,
  options: StreamAgentMessageOptions,
): Promise<void> {
  const url = streamUrl(conversationId, options.projectId)
  // 流式请求同样使用统一幂等协议：Idempotency-Key 作为本轮消息的 turn_id，刷新令牌重试时复用同一个键。
  const idempotencyKey = crypto.randomUUID()
  const request = (token: string | null) =>
    fetch(url, {
      method: 'POST',
      headers: {
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
        'Idempotency-Key': idempotencyKey,
      },
      body: JSON.stringify(payload),
      signal: options.signal,
    })

  const send = async (token: string | null): Promise<Response> => {
    try {
      return await request(token)
    } catch (error) {
      if (isAbortError(error)) throw error
      throw new AppError({
        code: 'NETWORK_ERROR',
        message: '无法连接服务器，请检查网络后重试',
        request_id: '',
      })
    }
  }

  let response = await send(localStorage.getItem('access_token'))
  if (response.status === 401) {
    let refreshedToken: string
    try {
      refreshedToken = await refreshAccessToken()
    } catch {
      throw await responseError(response)
    }
    try {
      if (response.body && typeof response.body.cancel === 'function') {
        await response.body.cancel()
      }
    } catch {
      // 丢弃旧响应失败不影响重试
    }
    response = await send(refreshedToken)
  }
  if (!response.ok) throw await responseError(response)
  if (!response.body) {
    throw new AppError({
      code: 'NETWORK_ERROR',
      message: '当前浏览器不支持流式响应，请升级浏览器后重试',
      request_id: '',
    })
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8')
  const parser = new SseParser()
  const emit = (events: SseEvent[]) => {
    for (const raw of events) {
      const event = parseAgentStreamEvent(raw)
      if (event) options.onEvent(event)
    }
  }
  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      if (value) emit(parser.feed(decoder.decode(value, { stream: true })))
    }
    const tail = decoder.decode()
    if (tail) emit(parser.feed(tail))
    emit(parser.finish())
  } finally {
    try {
      reader.releaseLock()
    } catch {
      // 流已关闭时 releaseLock 可能抛错，忽略
    }
  }
}
