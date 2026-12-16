<script setup lang="ts">
import { computed, h, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useDialog, useMessage } from 'naive-ui'
import { useRoute, useRouter } from 'vue-router'
import type {
  AgentConversationRead,
  AgentMessageRead,
  AgentRead,
  AgentToolTraceEntry,
} from '@/api/generated'
import { agentApi, streamAgentMessage, type AgentStreamEvent } from '@/api/agent'
import LoadingMask from '@/components/LoadingMask.vue'
import { CURRENT_PROJECT_STORAGE_KEY, useProjectStore } from '@/stores/project'
import { renderMarkdown } from '@/utils/markdown'
import { routeQueryPositiveInteger } from '@/utils/routeQuery'
import { formatShanghaiTime } from '@/utils/time'

type UiMessageStatus = AgentMessageRead['status'] | 'STREAMING'

interface UiMessage {
  id: string
  role: 'user' | 'assistant'
  content: string
  status: UiMessageStatus
  error_message: string | null
  tool_trace: AgentToolTraceEntry[]
  created_at: string
  local?: boolean
}

const message = useMessage()
const dialog = useDialog()
const route = useRoute()
const router = useRouter()
const project = useProjectStore()

/** 助手消息的安全 Markdown 渲染（VNode 直出，不经过 v-html）。 */
const MarkdownContent = (props: { content: string }) =>
  h('div', { class: 'agent-markdown' }, renderMarkdown(props.content))

const loading = ref(true)
const loadError = ref('')
const agents = ref<AgentRead[]>([])
const llmConfigured = ref(true)
const selectedAgentId = ref<string | null>(null)
const conversations = ref<AgentConversationRead[]>([])
const conversationsLoading = ref(false)
const conversationsError = ref('')
const activeConversationId = ref<number | null>(null)
const messages = ref<UiMessage[]>([])
const detailLoading = ref(false)
const input = ref('')
const streaming = ref(false)
const messageListRef = ref<HTMLElement | null>(null)

let abortController: AbortController | null = null
let conversationLoadToken = 0
let scrollScheduled = false

const selectedAgent = computed(
  () => agents.value.find((agent) => agent.id === selectedAgentId.value) ?? null,
)
const projectName = computed(() => project.currentProject?.name || '未选择项目')
const canSend = computed(
  () => Boolean(selectedAgent.value?.available) && llmConfigured.value && !streaming.value,
)

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

function isAbortError(error: unknown): boolean {
  return (error instanceof DOMException || error instanceof Error) && error.name === 'AbortError'
}

function readConversationQuery(): number | null {
  const id = routeQueryPositiveInteger(route.query.conversation, 0)
  return id > 0 ? id : null
}

async function syncConversationQuery(id: number | null): Promise<void> {
  const current = readConversationQuery()
  const hasQuery = route.query.conversation !== undefined && route.query.conversation !== ''
  if (id == null ? !hasQuery : current === id) return
  const query = { ...route.query }
  if (id == null) delete query.conversation
  else query.conversation = String(id)
  try {
    await router.replace({ query })
  } catch {
    // 路由不可用时（如组件已卸载）不影响对话本身
  }
}

function currentProjectId(): number | null {
  if (project.currentProjectId != null && project.currentProjectId > 0) {
    return project.currentProjectId
  }
  const id = Number(localStorage.getItem(CURRENT_PROJECT_STORAGE_KEY))
  return Number.isInteger(id) && id > 0 ? id : null
}

function scheduleScroll(): void {
  if (scrollScheduled) return
  scrollScheduled = true
  void nextTick(() => {
    scrollScheduled = false
    const el = messageListRef.value
    if (el) el.scrollTop = el.scrollHeight
  })
}

function toUiMessage(item: AgentMessageRead): UiMessage {
  return {
    id: String(item.id),
    role: item.role,
    content: item.content,
    status: item.status,
    error_message: item.error_message ?? null,
    tool_trace: (item.tool_trace ?? []).map((entry) => ({ ...entry })),
    created_at: item.created_at,
  }
}

function upsertToolTrace(
  trace: AgentToolTraceEntry[],
  event: Extract<AgentStreamEvent, { type: 'tool' }>,
): void {
  const entry: AgentToolTraceEntry = {
    name: event.name,
    title: event.title,
    status: event.status,
  }
  if (event.id) entry.id = event.id
  if (event.duration_ms !== undefined) entry.duration_ms = event.duration_ms
  if (event.error) entry.error = event.error
  const index = entry.id
    ? trace.findIndex((item) => item.id === entry.id)
    : trace.findIndex((item) => item.name === entry.name && item.status === 'running')
  if (index >= 0) trace.splice(index, 1, { ...trace[index], ...entry })
  else trace.push(entry)
}

function toolStatusText(status: AgentToolTraceEntry['status']): string {
  if (status === 'done') return '完成'
  if (status === 'error') return '失败'
  return '执行中'
}

function toolKey(entry: AgentToolTraceEntry, index: number): string {
  return entry.id || `${entry.name}-${index}`
}

function formatDuration(ms?: number): string {
  if (ms === undefined) return ''
  if (ms < 1000) return `${ms}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

async function loadConversations(): Promise<void> {
  const agentId = selectedAgentId.value
  if (!agentId) {
    conversations.value = []
    return
  }
  conversationsLoading.value = true
  conversationsError.value = ''
  try {
    const page = await agentApi.listConversations({
      agent_id: agentId,
      page: 1,
      page_size: 100,
    })
    if (selectedAgentId.value !== agentId) return
    conversations.value = page.items
  } catch (error) {
    if (selectedAgentId.value !== agentId) return
    conversations.value = []
    conversationsError.value = errorMessage(error, '加载会话列表失败')
  } finally {
    if (selectedAgentId.value === agentId) conversationsLoading.value = false
  }
}

async function loadConversationDetail(id: number): Promise<boolean> {
  detailLoading.value = true
  const token = ++conversationLoadToken
  try {
    const detail = await agentApi.getConversation(id)
    if (token !== conversationLoadToken) return false
    selectedAgentId.value = detail.agent_id
    activeConversationId.value = detail.id
    messages.value = (detail.messages ?? []).map(toUiMessage)
    scheduleScroll()
    return true
  } catch (error) {
    if (token === conversationLoadToken) {
      message.error(errorMessage(error, '加载对话失败'))
    }
    return false
  } finally {
    if (token === conversationLoadToken) detailLoading.value = false
  }
}

async function selectAgent(agentId: string): Promise<void> {
  if (streaming.value) return
  if (agentId === selectedAgentId.value) return
  selectedAgentId.value = agentId
  activeConversationId.value = null
  messages.value = []
  await syncConversationQuery(null)
  await loadConversations()
}

async function openConversation(id: number): Promise<void> {
  activeConversationId.value = id
  messages.value = []
  const ok = await loadConversationDetail(id)
  if (!ok) {
    activeConversationId.value = null
    messages.value = []
    await syncConversationQuery(null)
    return
  }
  await loadConversations()
}

async function selectConversation(conversation: AgentConversationRead): Promise<void> {
  if (streaming.value) return
  if (conversation.id === activeConversationId.value && !detailLoading.value) return
  activeConversationId.value = conversation.id
  messages.value = []
  await syncConversationQuery(conversation.id)
  const ok = await loadConversationDetail(conversation.id)
  if (!ok) {
    activeConversationId.value = null
    messages.value = []
    await syncConversationQuery(null)
  }
}

async function startNewChat(): Promise<void> {
  if (streaming.value) return
  activeConversationId.value = null
  messages.value = []
  input.value = ''
  await syncConversationQuery(null)
}

function confirmDeleteConversation(conversation: AgentConversationRead): void {
  if (streaming.value) return
  const title = conversation.title?.trim() || '新对话'
  dialog.warning({
    title: '删除对话',
    content: `确定删除「${title}」吗？对话中的消息将一并删除，且不可恢复。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await agentApi.deleteConversation(conversation.id)
        conversations.value = conversations.value.filter((item) => item.id !== conversation.id)
        if (activeConversationId.value === conversation.id) {
          activeConversationId.value = null
          messages.value = []
          await syncConversationQuery(null)
        }
        message.success('对话已删除')
      } catch (error) {
        message.error(errorMessage(error, '删除对话失败'))
        return false
      }
    },
  })
}

async function loadInitial(): Promise<void> {
  loading.value = true
  loadError.value = ''
  try {
    const data = await agentApi.listAgents()
    agents.value = data.items
    llmConfigured.value = data.llm_configured
  } catch (error) {
    agents.value = []
    loadError.value = errorMessage(error, '内置智能体加载失败')
    loading.value = false
    return
  }
  loading.value = false
  const queryConversation = readConversationQuery()
  if (queryConversation != null) await openConversation(queryConversation)
  if (!selectedAgentId.value && agents.value.length > 0) {
    const preferred =
      agents.value.find((agent) => agent.id === 'purchase-assistant') ?? agents.value[0]
    await selectAgent(preferred.id)
  }
}

function stopStreaming(): void {
  abortController?.abort()
}

function onInputKeydown(event: KeyboardEvent): void {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
    event.preventDefault()
    void sendMessage()
  }
}

async function sendMessage(preset?: string): Promise<void> {
  const agent = selectedAgent.value
  if (!agent || streaming.value) return
  if (!llmConfigured.value || !agent.available) return
  const content = (preset ?? input.value).trim()
  if (!content) return
  const projectId = currentProjectId()
  if (!projectId) {
    message.warning('请先选择申购项目后再发送消息')
    return
  }
  if (preset === undefined) input.value = ''

  const clientMessageId = crypto.randomUUID()
  const now = new Date().toISOString()
  const userMessage: UiMessage = {
    id: `local-user-${clientMessageId}`,
    role: 'user',
    content,
    status: 'COMPLETE',
    error_message: null,
    tool_trace: [],
    created_at: now,
    local: true,
  }
  messages.value.push(userMessage, {
    id: `local-assistant-${clientMessageId}`,
    role: 'assistant',
    content: '',
    status: 'STREAMING',
    error_message: null,
    tool_trace: [],
    created_at: now,
    local: true,
  })
  // 取回响应式代理再持续修改，保证流式增量 / 工具轨迹能触发视图更新。
  const assistantDraft = messages.value[messages.value.length - 1]
  scheduleScroll()

  streaming.value = true
  const controller = new AbortController()
  abortController = controller
  let conversationId = activeConversationId.value
  const streamState: {
    error: { code: string; message: string } | null
    doneReceived: boolean
  } = { error: null, doneReceived: false }
  let aborted = false
  let failure: unknown = null

  try {
    try {
      if (conversationId == null) {
        const created = await agentApi.createConversation({ agent_id: agent.id })
        conversationId = created.id
        activeConversationId.value = created.id
        conversations.value = [
          created,
          ...conversations.value.filter((item) => item.id !== created.id),
        ]
        await syncConversationQuery(created.id)
      }
      await streamAgentMessage(
        conversationId,
        { content, client_message_id: clientMessageId },
        {
          projectId,
          signal: controller.signal,
          onEvent: (event) => {
            if (event.type === 'delta') {
              assistantDraft.content += event.text
              scheduleScroll()
            } else if (event.type === 'tool') {
              upsertToolTrace(assistantDraft.tool_trace, event)
              scheduleScroll()
            } else if (event.type === 'error') {
              streamState.error = { code: event.code, message: event.message }
              assistantDraft.error_message = event.message
            } else {
              streamState.doneReceived = true
              assistantDraft.status =
                event.status === 'COMPLETE'
                  ? 'COMPLETE'
                  : event.status === 'INTERRUPTED'
                    ? 'INTERRUPTED'
                    : 'FAILED'
              if (event.status === 'COMPLETE') assistantDraft.error_message = null
            }
          },
        },
      )
    } catch (error) {
      failure = error
      aborted = isAbortError(error)
    }

    if (aborted) {
      assistantDraft.status = 'INTERRUPTED'
      assistantDraft.error_message = '已停止生成'
    } else if (failure) {
      if (conversationId == null) {
        messages.value = messages.value.filter(
          (item) => item.id !== userMessage.id && item.id !== assistantDraft.id,
        )
        message.error(errorMessage(failure, '创建对话失败'))
        if (preset === undefined) input.value = content
      } else {
        const text = streamState.error?.message ?? errorMessage(failure, '生成失败，请稍后重试')
        assistantDraft.status = 'FAILED'
        assistantDraft.error_message = text
        message.error(text)
      }
    } else {
      if (assistantDraft.status === 'STREAMING') {
        if (streamState.error) {
          assistantDraft.status = 'FAILED'
          assistantDraft.error_message = streamState.error.message
        } else {
          assistantDraft.status = 'COMPLETE'
        }
      }
      if (conversationId != null && (streamState.doneReceived || !streamState.error)) {
        await Promise.all([loadConversationDetail(conversationId), loadConversations()])
      }
    }
  } finally {
    streaming.value = false
    abortController = null
  }
}

onMounted(() => {
  void loadInitial()
})

onBeforeUnmount(() => {
  abortController?.abort()
})
</script>

<template>
  <div class="page agent-page">
    <n-card v-if="loadError && !loading" class="agent-unavailable-card">
      <n-empty description="内置智能体暂不可用">
        <template #extra>
          <div class="agent-unavailable-extra">
            <p class="agent-unavailable-reason">{{ loadError }}</p>
            <n-button type="primary" @click="loadInitial">重试</n-button>
          </div>
        </template>
      </n-empty>
    </n-card>

    <n-card v-else class="agent-card" :content-style="{ padding: '0' }">
      <LoadingMask :show="loading" text="加载智能体…" />
      <div class="agent-shell">
        <aside class="agent-aside" aria-label="智能体与对话列表">
          <div class="agent-aside-section">
            <div class="agent-aside-title">内置智能体</div>
            <div class="agent-list" role="list">
              <button
                v-for="agent in agents"
                :key="agent.id"
                type="button"
                class="agent-option"
                :class="{ 'is-active': agent.id === selectedAgentId }"
                :disabled="streaming"
                :title="agent.description"
                @click="selectAgent(agent.id)"
              >
                <span class="agent-option-main">
                  <span class="agent-option-name">{{ agent.name }}</span>
                  <span class="agent-option-meta">{{ agent.tool_count }} 个工具</span>
                </span>
                <span
                  v-if="!agent.available"
                  class="agent-option-status"
                  :title="agent.unavailable_reason || '当前不可用'"
                >
                  不可用
                </span>
              </button>
              <p v-if="!loading && agents.length === 0" class="agent-aside-empty">暂无内置智能体</p>
            </div>
          </div>

          <div class="agent-aside-divider" />

          <div class="agent-aside-section agent-history-section">
            <div class="agent-aside-head">
              <span class="agent-aside-title">对话记录</span>
              <n-button
                size="small"
                type="primary"
                secondary
                :disabled="streaming || !selectedAgent"
                @click="startNewChat"
              >
                新建对话
              </n-button>
            </div>

            <div class="agent-conversations">
              <LoadingMask :show="conversationsLoading" text="加载会话…" />
              <p v-if="conversationsError" class="agent-aside-error">
                {{ conversationsError }}
                <n-button text type="primary" size="tiny" @click="loadConversations">
                  重试
                </n-button>
              </p>
              <p
                v-else-if="!conversationsLoading && conversations.length === 0"
                class="agent-aside-empty"
              >
                暂无历史对话
              </p>
              <ul v-else class="agent-conversation-list">
                <li v-for="conversation in conversations" :key="conversation.id">
                  <div
                    class="agent-conversation-item"
                    :class="{ 'is-active': conversation.id === activeConversationId }"
                  >
                    <button
                      type="button"
                      class="agent-conversation-main"
                      :disabled="streaming"
                      @click="selectConversation(conversation)"
                    >
                      <span class="agent-conversation-title">
                        {{ conversation.title?.trim() || '新对话' }}
                      </span>
                      <span class="agent-conversation-time">
                        {{ formatShanghaiTime(conversation.updated_at) }}
                      </span>
                    </button>
                    <button
                      type="button"
                      class="agent-conversation-delete"
                      :disabled="streaming"
                      aria-label="删除对话"
                      @click.stop="confirmDeleteConversation(conversation)"
                    >
                      删除
                    </button>
                  </div>
                </li>
              </ul>
            </div>
          </div>
        </aside>

        <section class="agent-chat">
          <div class="agent-chat-head">
            <div class="agent-chat-identity">
              <div class="agent-chat-title-row">
                <span class="agent-chat-name">{{ selectedAgent?.name || '内置智能体' }}</span>
                <n-tag size="small" :bordered="false" type="info">
                  当前项目：{{ projectName }}
                </n-tag>
                <n-tag v-if="selectedAgent" size="small" :bordered="false">
                  可用工具 {{ selectedAgent.tool_count }}
                </n-tag>
              </div>
              <p v-if="selectedAgent" class="agent-chat-desc">{{ selectedAgent.description }}</p>
            </div>
          </div>

          <div v-if="!llmConfigured" class="agent-banner">
            <n-alert type="warning" :bordered="false">
              服务端尚未配置模型接口，请联系管理员设置 APP_AGENT_LLM_* 环境变量后再使用内置智能体。
            </n-alert>
          </div>
          <div
            v-if="selectedAgent && !selectedAgent.available && selectedAgent.unavailable_reason"
            class="agent-banner"
          >
            <n-alert type="warning" :bordered="false">
              {{ selectedAgent.unavailable_reason }}
            </n-alert>
          </div>

          <div class="agent-chat-body">
            <LoadingMask :show="detailLoading" text="加载对话…" />
            <div ref="messageListRef" class="agent-messages" role="log" aria-live="polite">
              <div v-if="messages.length === 0 && !detailLoading" class="agent-intro">
                <template v-if="selectedAgent">
                  <h3 class="agent-intro-title">{{ selectedAgent.name }}</h3>
                  <p class="agent-intro-desc">{{ selectedAgent.description }}</p>
                  <p v-if="!selectedAgent.available" class="agent-intro-unavailable">
                    {{ selectedAgent.unavailable_reason || '当前账号暂不可用该智能体' }}
                  </p>
                  <div v-if="selectedAgent.suggested_prompts?.length" class="agent-prompts">
                    <span class="agent-prompts-label">试试这样问</span>
                    <div class="agent-prompts-list">
                      <button
                        v-for="prompt in selectedAgent.suggested_prompts"
                        :key="prompt"
                        type="button"
                        class="agent-prompt"
                        :disabled="!canSend"
                        @click="sendMessage(prompt)"
                      >
                        {{ prompt }}
                      </button>
                    </div>
                  </div>
                </template>
                <n-empty v-else-if="!loading" description="暂无可用智能体" />
              </div>

              <template v-else>
                <div
                  v-for="item in messages"
                  :key="item.id"
                  class="agent-message"
                  :class="`agent-message--${item.role}`"
                >
                  <div class="agent-message-role">
                    {{ item.role === 'user' ? '我' : selectedAgent?.name || '助手' }}
                  </div>
                  <div class="agent-message-bubble">
                    <div
                      v-if="item.role === 'assistant' && item.tool_trace.length > 0"
                      class="agent-tool-trace"
                    >
                      <div
                        v-for="(entry, index) in item.tool_trace"
                        :key="toolKey(entry, index)"
                        class="agent-tool-row"
                        :class="`is-${entry.status}`"
                      >
                        <span class="agent-tool-dot" aria-hidden="true" />
                        <span class="agent-tool-title">{{ entry.title || entry.name }}</span>
                        <code class="agent-tool-name">{{ entry.name }}</code>
                        <span class="agent-tool-status">{{ toolStatusText(entry.status) }}</span>
                        <span v-if="entry.duration_ms !== undefined" class="agent-tool-duration">
                          {{ formatDuration(entry.duration_ms) }}
                        </span>
                        <span v-if="entry.error" class="agent-tool-error">{{ entry.error }}</span>
                      </div>
                    </div>

                    <div v-if="item.role === 'user'" class="agent-user-text">
                      {{ item.content }}
                    </div>
                    <div v-else class="agent-assistant-content">
                      <MarkdownContent v-if="item.content" :content="item.content" />
                      <span
                        v-if="item.status === 'STREAMING' && !item.content"
                        class="agent-typing"
                      >
                        正在思考…
                      </span>
                      <span
                        v-if="item.status === 'STREAMING' && item.content"
                        class="agent-stream-cursor"
                        aria-hidden="true"
                      />
                    </div>

                    <div
                      v-if="item.role === 'assistant' && item.status !== 'COMPLETE'"
                      class="agent-message-status"
                    >
                      <n-tag
                        size="tiny"
                        :bordered="false"
                        :type="
                          item.status === 'STREAMING'
                            ? 'info'
                            : item.status === 'INTERRUPTED'
                              ? 'warning'
                              : 'error'
                        "
                      >
                        {{
                          item.status === 'STREAMING'
                            ? '生成中'
                            : item.status === 'INTERRUPTED'
                              ? '已中断'
                              : '生成失败'
                        }}
                      </n-tag>
                      <span v-if="item.error_message" class="agent-message-error">
                        {{ item.error_message }}
                      </span>
                    </div>
                  </div>
                </div>
              </template>
            </div>
          </div>

          <div class="agent-composer">
            <n-input
              v-model:value="input"
              type="textarea"
              class="agent-input"
              placeholder="输入消息，Enter 发送，Shift+Enter 换行"
              :autosize="{ minRows: 2, maxRows: 6 }"
              :maxlength="8000"
              :disabled="!canSend"
              @keydown="onInputKeydown"
            />
            <div class="agent-composer-actions">
              <span class="agent-composer-hint">
                <template v-if="streaming">正在生成回复…</template>
                <template v-else-if="!llmConfigured">模型接口尚未配置</template>
                <template v-else-if="selectedAgent && !selectedAgent.available">
                  {{ selectedAgent.unavailable_reason || '当前不可用' }}
                </template>
                <template v-else-if="selectedAgent && activeConversationId">
                  正在查看历史对话
                </template>
                <template v-else>新对话</template>
              </span>
              <n-button v-if="streaming" type="error" secondary @click="stopStreaming">
                停止
              </n-button>
              <n-button
                v-else
                type="primary"
                :disabled="!canSend || !input.trim()"
                @click="sendMessage()"
              >
                发送
              </n-button>
            </div>
          </div>
        </section>
      </div>
    </n-card>
  </div>
</template>

<style scoped>
/* 页面高度充满窗口（同备忘录页）：卡片内左侧列表、右侧对话区各自滚动。 */
.agent-page {
  --agent-page-chrome: 56px;
  height: calc(100vh - var(--agent-page-chrome));
  height: calc(100dvh - var(--agent-page-chrome));
  min-height: 520px;
}

.agent-card {
  position: relative;
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-height: 0;
}

.agent-card :deep(.n-card-content) {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-height: 0;
}

.agent-shell {
  display: flex;
  flex: 1 1 auto;
  align-items: stretch;
  min-height: 0;
  overflow: hidden;
  border-radius: var(--radius-card);
}

.agent-aside {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 12px;
  width: 264px;
  padding: 14px 12px;
  overflow: hidden;
  border-right: 1px solid var(--color-border);
  background: var(--color-surface-muted);
}

.agent-aside-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}

.agent-history-section {
  flex: 1 1 auto;
}

.agent-aside-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 0 4px;
}

.agent-aside-title {
  color: var(--color-text-strong);
  font-size: 13px;
  font-weight: 600;
}

.agent-aside-divider {
  height: 1px;
  background: var(--color-border);
}

.agent-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.agent-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  padding: 8px 10px;
  border: 1px solid transparent;
  border-radius: 9px;
  background: transparent;
  color: var(--color-text);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition:
    background 0.15s ease,
    border-color 0.15s ease;
}

.agent-option:hover:not(:disabled) {
  background: var(--color-surface);
}

.agent-option.is-active {
  border-color: var(--color-border);
  border-left: 3px solid var(--color-primary);
  background: var(--color-surface);
  color: var(--color-text-strong);
}

.agent-option:disabled {
  cursor: not-allowed;
  opacity: 0.65;
}

.agent-option-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.agent-option-name {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-option-meta {
  color: var(--color-text-muted);
  font-size: 12px;
}

.agent-option-status {
  flex: none;
  padding: 1px 6px;
  border: 1px solid var(--color-warning);
  border-radius: 99px;
  color: var(--color-warning);
  font-size: 11px;
}

.agent-aside-empty {
  margin: 0;
  padding: 4px 6px;
  color: var(--color-text-muted);
  font-size: 12px;
}

.agent-aside-error {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  margin: 0;
  padding: 4px 6px;
  color: var(--color-danger);
  font-size: 12px;
}

.agent-conversations {
  position: relative;
  flex: 1 1 auto;
  min-height: 80px;
  overflow-y: auto;
}

.agent-conversation-list {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.agent-conversation-item {
  display: flex;
  align-items: stretch;
  border: 1px solid transparent;
  border-radius: 9px;
  background: transparent;
  transition:
    background 0.15s ease,
    border-color 0.15s ease;
}

.agent-conversation-item:hover {
  background: var(--color-surface);
}

.agent-conversation-item.is-active {
  border-color: var(--color-border);
  border-left: 3px solid var(--color-primary);
  background: var(--color-surface);
}

.agent-conversation-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  padding: 8px 6px 8px 10px;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.agent-conversation-main:disabled,
.agent-conversation-delete:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

.agent-conversation-title {
  overflow: hidden;
  color: var(--color-text-strong);
  font-size: 13px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-conversation-time {
  color: var(--color-text-muted);
  font-size: 11px;
}

.agent-conversation-delete {
  flex: none;
  padding: 0 8px;
  border: 0;
  border-radius: 0 8px 8px 0;
  background: transparent;
  color: var(--color-text-muted);
  font: inherit;
  font-size: 11px;
  cursor: pointer;
}

.agent-conversation-delete:hover:not(:disabled) {
  background: var(--color-surface-muted);
  color: var(--color-danger);
}

.agent-chat {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--color-surface);
}

.agent-chat-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--color-border-subtle);
}

.agent-chat-identity {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.agent-chat-title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.agent-chat-name {
  color: var(--color-text-strong);
  font-size: 15px;
  font-weight: 600;
}

.agent-chat-desc {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.5;
}

.agent-banner {
  padding: 8px 16px 0;
}

.agent-banner :deep(.n-alert-body) {
  padding: 8px 12px;
  font-size: 12px;
}

.agent-chat-body {
  position: relative;
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}

.agent-messages {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: 14px;
  min-height: 0;
  padding: 16px;
  overflow-y: auto;
}

.agent-intro {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  max-width: 640px;
  margin: auto;
  padding: 24px 8px;
  text-align: center;
}

.agent-intro-title {
  margin: 0;
  color: var(--color-text-strong);
  font-size: 16px;
  font-weight: 600;
}

.agent-intro-desc {
  margin: 0;
  color: var(--color-text);
  font-size: 13px;
  line-height: 1.6;
}

.agent-intro-unavailable {
  margin: 0;
  color: var(--color-warning);
  font-size: 12px;
}

.agent-prompts {
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 100%;
  margin-top: 6px;
}

.agent-prompts-label {
  color: var(--color-text-muted);
  font-size: 12px;
}

.agent-prompts-list {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
}

.agent-prompt {
  padding: 7px 12px;
  border: 1px solid var(--color-border);
  border-radius: 99px;
  background: var(--color-surface-soft);
  color: var(--color-text);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
  transition:
    border-color 0.15s ease,
    background 0.15s ease,
    color 0.15s ease;
}

.agent-prompt:hover:not(:disabled) {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-primary-strong-text);
}

.agent-prompt:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.agent-message {
  display: flex;
  flex-direction: column;
  gap: 5px;
  max-width: min(88%, 820px);
}

.agent-message--user {
  align-self: flex-end;
  align-items: flex-end;
}

.agent-message--assistant {
  align-self: flex-start;
  align-items: flex-start;
}

.agent-message-role {
  color: var(--color-text-muted);
  font-size: 11px;
}

.agent-message-bubble {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  padding: 10px 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 12px 12px 12px 4px;
  background: var(--color-surface-soft);
}

.agent-message--user .agent-message-bubble {
  border-color: var(--color-primary-border);
  border-radius: 12px 12px 4px 12px;
  background: var(--color-primary-soft);
  color: var(--color-primary-strong-text);
}

.agent-user-text {
  font-size: 13px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
}

.agent-assistant-content {
  min-width: 0;
  color: var(--color-text);
  font-size: 13px;
  line-height: 1.65;
  word-break: break-word;
}

.agent-typing {
  color: var(--color-text-muted);
  font-size: 12px;
}

.agent-stream-cursor {
  display: inline-block;
  width: 6px;
  height: 14px;
  margin-left: 2px;
  border-radius: 1px;
  background: var(--color-primary);
  vertical-align: text-bottom;
  animation: agent-blink 1s steps(2, start) infinite;
}

@keyframes agent-blink {
  to {
    visibility: hidden;
  }
}

/* Markdown 内容（VNode 动态生成，不在 scoped 样式中带作用域属性，需 :deep） */
.agent-assistant-content :deep(.agent-markdown) {
  min-width: 0;
}

.agent-assistant-content :deep(.agent-markdown > :first-child) {
  margin-top: 0;
}

.agent-assistant-content :deep(.agent-markdown > :last-child) {
  margin-bottom: 0;
}

.agent-assistant-content :deep(.agent-markdown p) {
  margin: 0 0 8px;
}

.agent-assistant-content :deep(.agent-markdown ul),
.agent-assistant-content :deep(.agent-markdown ol) {
  margin: 0 0 8px;
  padding-left: 20px;
}

.agent-assistant-content :deep(.agent-markdown li + li) {
  margin-top: 2px;
}

.agent-assistant-content :deep(.agent-markdown h1),
.agent-assistant-content :deep(.agent-markdown h2),
.agent-assistant-content :deep(.agent-markdown h3),
.agent-assistant-content :deep(.agent-markdown h4),
.agent-assistant-content :deep(.agent-markdown h5),
.agent-assistant-content :deep(.agent-markdown h6) {
  margin: 10px 0 6px;
  color: var(--color-text-strong);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
}

.agent-assistant-content :deep(.agent-markdown h1) {
  font-size: 16px;
}

.agent-assistant-content :deep(.agent-markdown h2) {
  font-size: 15px;
}

.agent-assistant-content :deep(.agent-markdown a) {
  color: var(--color-primary-strong-text);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.agent-assistant-content :deep(.agent-markdown code) {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--color-panel);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}

.agent-assistant-content :deep(.agent-markdown pre) {
  margin: 0 0 8px;
  padding: 10px 12px;
  overflow-x: auto;
  border-radius: 8px;
  background: var(--color-panel);
}

.agent-assistant-content :deep(.agent-markdown pre code) {
  padding: 0;
  background: transparent;
  white-space: pre;
}

.agent-assistant-content :deep(.agent-markdown blockquote) {
  margin: 0 0 8px;
  padding: 4px 10px;
  border-left: 3px solid var(--color-primary-border);
  color: var(--color-text-muted);
}

.agent-assistant-content :deep(.agent-markdown table) {
  display: block;
  max-width: 100%;
  margin: 0 0 8px;
  overflow-x: auto;
  border-collapse: collapse;
}

.agent-assistant-content :deep(.agent-markdown th),
.agent-assistant-content :deep(.agent-markdown td) {
  padding: 5px 8px;
  border: 1px solid var(--color-border);
  font-size: 12px;
  text-align: left;
}

.agent-assistant-content :deep(.agent-markdown th) {
  background: var(--color-table-header);
  color: var(--color-table-header-text);
  font-weight: 600;
}

.agent-assistant-content :deep(.agent-markdown hr) {
  margin: 10px 0;
  border: 0;
  border-top: 1px solid var(--color-border);
}

.agent-assistant-content :deep(.agent-markdown img) {
  max-width: 100%;
  border-radius: 6px;
}

.agent-tool-trace {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.agent-tool-row {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  padding: 3px 8px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 99px;
  background: var(--color-panel);
  color: var(--color-text-muted);
  font-size: 11px;
  line-height: 1.4;
}

.agent-tool-dot {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--color-text-muted);
}

.agent-tool-row.is-running .agent-tool-dot {
  background: var(--color-primary);
  animation: agent-pulse 1.1s ease-in-out infinite;
}

.agent-tool-row.is-done .agent-tool-dot {
  background: var(--color-success);
}

.agent-tool-row.is-error .agent-tool-dot {
  background: var(--color-danger);
}

@keyframes agent-pulse {
  50% {
    opacity: 0.35;
  }
}

.agent-tool-title {
  color: var(--color-text);
  font-weight: 500;
}

.agent-tool-name {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}

.agent-tool-row.is-error .agent-tool-status,
.agent-tool-row.is-error .agent-tool-error {
  color: var(--color-danger);
}

.agent-tool-duration {
  font-variant-numeric: tabular-nums;
}

.agent-message-status {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.agent-message-error {
  color: var(--color-danger);
  font-size: 12px;
  line-height: 1.5;
}

.agent-composer {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 16px 14px;
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-surface);
}

.agent-composer-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.agent-composer-hint {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-unavailable-card {
  position: relative;
}

.agent-unavailable-extra {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.agent-unavailable-reason {
  max-width: 520px;
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
  text-align: center;
}

@media (max-width: 768px) {
  .agent-page {
    --agent-page-chrome: 96px;
    height: auto;
    min-height: calc(100dvh - var(--agent-page-chrome));
  }

  .agent-shell {
    flex-direction: column;
  }

  .agent-aside {
    width: 100%;
    max-height: 34vh;
    border-right: none;
    border-bottom: 1px solid var(--color-border);
  }

  .agent-chat {
    min-height: 420px;
  }

  .agent-message {
    max-width: 96%;
  }

  .agent-composer-actions {
    align-items: flex-end;
  }
}
</style>
