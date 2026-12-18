import { AppError, apiClient } from './client'
import type {
  AgentConversationDetail,
  AgentConversationPage,
  AgentConversationRead,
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
  AgentToolUpdateRead,
  AgentToolUpdateRequest,
} from './generated'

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

export {
  closeAgentSocket,
  streamAgentMessage,
  agentWebSocketUrl,
  type AgentStreamEvent,
  type StreamAgentMessageOptions,
} from './agentSocket'
