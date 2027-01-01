import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { NButton, NCard, NDialogProvider, NEmpty, NInput, NMessageProvider, NTag } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import type {
  AgentBotBindingRead,
  AgentConversationDetail,
  AgentConversationPage,
  AgentConversationRead,
  AgentRead,
} from '@/api/generated'
import { agentApi, streamAgentMessage } from '@/api/agent'
import { agentBotApi } from '@/api/agentBot'
import { AppError } from '@/api/client'
import { CURRENT_PROJECT_STORAGE_KEY, useProjectStore } from '@/stores/project'
import AgentsView from './AgentsView.vue'

vi.mock('@/api/agent', () => ({
  agentApi: {
    listAgents: vi.fn(),
    getProfile: vi.fn(),
    listConversations: vi.fn(),
    createConversation: vi.fn(),
    getConversation: vi.fn(),
    updateConversation: vi.fn(),
    deleteConversation: vi.fn(),
  },
  closeAgentSocket: vi.fn(),
  streamAgentMessage: vi.fn(),
}))

vi.mock('@/api/agentBot', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/agentBot')>()
  return {
    ...actual,
    agentBotApi: {
      get: vi.fn(),
      createQrSession: vi.fn(),
      pollQrStatus: vi.fn(),
      verifyCode: vi.fn(),
      unbind: vi.fn(),
    },
  }
})

const api = vi.mocked(agentApi)
const botApi = vi.mocked(agentBotApi)

const botBinding = (overrides: Partial<AgentBotBindingRead> = {}): AgentBotBindingRead => ({
  provider: 'wechat_clawbot',
  provider_label: '微信 ClawBot',
  bound: true,
  status: 'ACTIVE',
  bot_id: 'ilink-bot-7f3a1c',
  external_user_id: 'o9cq80***chat',
  bound_at: '2026-09-13T10:25:00+08:00',
  last_active_at: null,
  last_error: null,
  llm_configured: true,
  commands: [{ name: 'help', usage: '/help', description: '查看可用命令' }],
  ...overrides,
})

const agent = (overrides: Partial<AgentRead> = {}): AgentRead => ({
  id: 1,
  name: '申购助手',
  description: '查询申购计划、申购记录、物料编码与周期性计划。',
  system_prompt: '',
  tools_enabled: true,
  tool_count: 11,
  enabled: true,
  usable: true,
  version: 1,
  updated_at: '2026-09-13T10:25:00+08:00',
  ...overrides,
})

const conversation = (overrides: Partial<AgentConversationRead> = {}): AgentConversationRead => ({
  id: 5,
  agent_id: 1,
  agent_name: '申购助手',
  title: '',
  archived_at: null,
  created_at: '2026-09-13T10:25:00+08:00',
  updated_at: '2026-09-13T10:25:00+08:00',
  ...overrides,
})

const conversationPage = (items: AgentConversationRead[] = []): AgentConversationPage => ({
  items,
  page: 1,
  page_size: 100,
  total: items.length,
})

const Host = defineComponent({
  render: () =>
    h(NDialogProvider, null, {
      default: () => h(NMessageProvider, null, { default: () => h(AgentsView) }),
    }),
})

const naiveComponents = {
  NButton,
  NCard,
  NDialogProvider,
  NEmpty,
  NInput,
  NMessageProvider,
  NTag,
}

let wrapper: VueWrapper | null = null

async function mountView(initialPath = '/agents'): Promise<{ view: VueWrapper; router: Router }> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/agents', name: 'agents', component: { render: () => null } }],
  })
  await router.push(initialPath)
  await router.isReady()

  const pinia = createPinia()
  setActivePinia(pinia)
  const project = useProjectStore()
  project.projects = [
    {
      id: 1,
      name: '一号项目',
      enabled: true,
      is_default: true,
      remark: null,
      created_at: '2026-09-01T00:00:00+08:00',
      updated_at: '2026-09-01T00:00:00+08:00',
      version: 1,
    },
  ]
  project.currentProjectId = 1
  localStorage.setItem(CURRENT_PROJECT_STORAGE_KEY, '1')
  localStorage.setItem('access_token', 'token')

  wrapper = mount(Host, {
    attachTo: document.body,
    global: { plugins: [pinia, router], components: naiveComponents },
  })
  await flushPromises()
  return { view: wrapper, router }
}

function clickButton(view: VueWrapper, text: string): void {
  const button = view.findAllComponents(NButton).find((item) => item.text().trim() === text)
  expect(button, `未找到按钮：${text}`).toBeTruthy()
  void button!.trigger('click')
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  api.listAgents.mockResolvedValue({
    items: [agent()],
    llm_configured: true,
    tool_count: 11,
    legacy: false,
  })
  api.listConversations.mockResolvedValue(conversationPage())
  botApi.get.mockResolvedValue(
    botBinding({ bound: false, status: '', bot_id: '', external_user_id: '', bound_at: null }),
  )
  botApi.createQrSession.mockResolvedValue({
    session_id: '0f8fad5b-d9cb-469f-a165-70867728950e',
    qrcode_image: 'data:image/png;base64,AAAA',
    content_url: 'https://liteapp.weixin.qq.com/q/test',
    expires_at: '2026-09-13T10:35:00+08:00',
  })
  botApi.pollQrStatus.mockReturnValue(new Promise(() => {}))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('AgentsView', () => {
  it('界面不展示提示文案与提示词模板，模型未配置时禁用输入', async () => {
    api.listAgents.mockResolvedValue({
      items: [agent()],
      llm_configured: false,
      tool_count: 0,
      legacy: false,
    })
    const { view } = await mountView()

    expect(view.text()).not.toContain('APP_AGENT_LLM_*')
    expect(view.text()).not.toContain('模型接口未配置')
    expect(view.text()).not.toContain('当前项目：')
    expect(view.text()).not.toContain('提示词模板')
    expect(view.find('.agent-banner').exists()).toBe(false)
    expect(view.find('.agent-template-bar').exists()).toBe(false)
    expect(view.find('.agent-composer-hint').exists()).toBe(false)
    expect((view.find('textarea').element as HTMLTextAreaElement).disabled).toBe(true)
  })

  it('未选择申购项目时仍可发送，项目上下文留空由后端回退默认项目', async () => {
    api.createConversation.mockResolvedValue(conversation({ id: 5 }))
    vi.mocked(streamAgentMessage).mockResolvedValue(undefined)
    const { view } = await mountView()
    const projectStore = useProjectStore()
    projectStore.currentProjectId = null
    localStorage.removeItem(CURRENT_PROJECT_STORAGE_KEY)
    await view.find('textarea').setValue('查一下计划')
    clickButton(view, '发送')
    await flushPromises()
    expect(streamAgentMessage).toHaveBeenCalledTimes(1)
    expect(vi.mocked(streamAgentMessage).mock.calls[0][2].projectId).toBeUndefined()
  })

  it('展示管理端配置的可用智能体列表，仅列出可用项', async () => {
    api.listAgents.mockResolvedValue({
      items: [
        agent(),
        agent({ id: 2, name: '停用的助手', enabled: false, usable: false }),
        agent({ id: 3, name: '空提示词', system_prompt: '', usable: false }),
      ],
      llm_configured: true,
      tool_count: 11,
      legacy: false,
    })
    const { view } = await mountView()

    expect(view.find('.agent-chat-name').text()).toBe('申购助手')
    expect(api.listConversations).toHaveBeenCalledWith({
      page: 1,
      page_size: 100,
      archived: false,
    })
    expect(view.findAll('.agent-option')).toHaveLength(1)
    expect(view.text()).not.toContain('停用的助手')
  })

  it('可切换智能体并在新建会话时携带所选 agent_id', async () => {
    api.listAgents.mockResolvedValue({
      items: [agent(), agent({ id: 2, name: '采购分析助手', description: '梳理采购进度' })],
      llm_configured: true,
      tool_count: 11,
      legacy: false,
    })
    api.createConversation.mockResolvedValue(
      conversation({ id: 7, agent_id: 2, agent_name: '采购分析助手' }),
    )
    vi.mocked(streamAgentMessage).mockResolvedValue(undefined)
    const { view } = await mountView()
    const options = view.findAll('.agent-option')
    expect(options).toHaveLength(2)
    await options[1].find('.agent-option-main').trigger('click')
    expect(view.find('.agent-chat-name').text()).toBe('采购分析助手')
    await view.find('textarea').setValue('查一下计划')
    clickButton(view, '发送')
    await flushPromises()
    expect(api.createConversation).toHaveBeenCalledWith(2)
  })

  it('首次发送创建会话、流式更新并回写路由 query', async () => {
    api.createConversation.mockResolvedValue(conversation({ id: 5 }))
    const detail: AgentConversationDetail = {
      ...conversation({
        id: 5,
        title: '查一下计划',
        updated_at: '2026-09-13T10:25:04+08:00',
      }),
      messages: [
        {
          id: 1,
          role: 'user',
          content: '查一下计划',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:00+08:00',
        },
        {
          id: 2,
          role: 'assistant',
          content: '最近有 4 条计划',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:04+08:00',
        },
      ],
    }
    api.getConversation.mockResolvedValue(detail)
    vi.mocked(streamAgentMessage).mockImplementation(async (_id, _payload, options) => {
      options.onEvent({ type: 'delta', text: '最近有 4 条计划' })
      options.onEvent({ type: 'done', conversation_id: 5, message_id: 2, status: 'COMPLETE' })
    })

    const { view, router } = await mountView()
    await view.find('textarea').setValue('查一下计划')
    clickButton(view, '发送')
    await flushPromises()
    await flushPromises()

    expect(api.createConversation).toHaveBeenCalledWith(1)
    expect(streamAgentMessage).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.query.conversation).toBe('5')
    expect(view.text()).toContain('最近有 4 条计划')
  })

  it('流式过程中停止后恢复可发送状态', async () => {
    api.createConversation.mockResolvedValue(conversation({ id: 5 }))
    vi.mocked(streamAgentMessage).mockImplementation(async (_id, _payload, options) => {
      options.onEvent({ type: 'delta', text: '部分回答' })
      await new Promise<void>((_resolve, reject) => {
        const abort = () => {
          const error = new Error('Aborted')
          error.name = 'AbortError'
          reject(error)
        }
        if (options.signal?.aborted) abort()
        else options.signal?.addEventListener('abort', abort, { once: true })
      })
    })

    const { view } = await mountView()
    await view.find('textarea').setValue('查一下计划')
    clickButton(view, '发送')
    await flushPromises()
    clickButton(view, '停止')
    await flushPromises()

    expect(view.text()).toContain('已中断')
    expect((view.find('textarea').element as HTMLTextAreaElement).disabled).toBe(false)
  })

  it('流式回答未完成时自动展开思考过程，完成后自动收起', async () => {
    api.createConversation.mockResolvedValue(conversation({ id: 5 }))
    const detail: AgentConversationDetail = {
      ...conversation({ id: 5, title: '查一下计划' }),
      messages: [
        {
          id: 1,
          role: 'user',
          content: '查一下计划',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:00+08:00',
        },
        {
          id: 2,
          role: 'assistant',
          content: '<think>正在推理</think>查询完成',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:04+08:00',
        },
      ],
    }
    api.getConversation.mockResolvedValue(detail)
    let onEvent: Parameters<typeof streamAgentMessage>[2]['onEvent'] | null = null
    let resolveStream: (() => void) | null = null
    vi.mocked(streamAgentMessage).mockImplementation((_id, _payload, options) => {
      onEvent = options.onEvent
      return new Promise<void>((resolve) => {
        resolveStream = resolve
      })
    })

    const { view } = await mountView()
    await view.find('textarea').setValue('查一下计划')
    clickButton(view, '发送')
    await flushPromises()

    onEvent!({
      type: 'tool',
      id: 'call_1',
      name: 'purchase_search_plans',
      title: '按阶段查询申购计划',
      status: 'running',
    })
    onEvent!({ type: 'delta', text: '<think>正在推理</think>部分回答' })
    await flushPromises()
    expect(view.find('.agent-thinking-toggle').attributes('aria-expanded')).toBe('true')
    expect(view.find('.agent-thinking-body').exists()).toBe(true)
    expect(view.text()).toContain('正在推理')
    expect(view.find('.agent-tool-trace').exists()).toBe(true)

    await view.find('.agent-thinking-toggle').trigger('click')
    expect(view.find('.agent-thinking-body').exists()).toBe(false)
    await view.find('.agent-thinking-toggle').trigger('click')
    expect(view.find('.agent-thinking-body').exists()).toBe(true)

    onEvent!({ type: 'done', conversation_id: 5, message_id: 2, status: 'COMPLETE' })
    await flushPromises()
    expect(view.find('.agent-thinking-toggle').attributes('aria-expanded')).toBe('false')
    expect(view.find('.agent-thinking-body').exists()).toBe(false)

    resolveStream!()
    await flushPromises()
    await flushPromises()
    expect(view.find('.agent-thinking-body').exists()).toBe(false)
  })

  it('只自动展开正在生成的最后一条回复，历史消息保持折叠', async () => {
    api.listConversations.mockResolvedValue(
      conversationPage([conversation({ id: 5, title: '旧对话' })]),
    )
    api.getConversation.mockResolvedValue({
      ...conversation({ id: 5, title: '旧对话' }),
      messages: [
        {
          id: 1,
          role: 'user',
          content: '之前的问题',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:00+08:00',
        },
        {
          id: 2,
          role: 'assistant',
          content: '<think>旧的思考</think>旧的回答',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:04+08:00',
        },
      ],
    })
    let onEvent: Parameters<typeof streamAgentMessage>[2]['onEvent'] | null = null
    vi.mocked(streamAgentMessage).mockImplementation((_id, _payload, options) => {
      onEvent = options.onEvent
      return new Promise<void>((_resolve, reject) => {
        const abort = () => {
          const error = new Error('Aborted')
          error.name = 'AbortError'
          reject(error)
        }
        if (options.signal?.aborted) abort()
        else options.signal?.addEventListener('abort', abort, { once: true })
      })
    })

    const { view } = await mountView()
    await view.find('.agent-conversation-main').trigger('click')
    await flushPromises()
    expect(view.text()).toContain('旧的回答')
    expect(view.text()).not.toContain('旧的思考')
    expect(view.findAll('.agent-thinking-toggle')).toHaveLength(1)
    expect(view.find('.agent-thinking-toggle').attributes('aria-expanded')).toBe('false')

    await view.find('textarea').setValue('新的问题')
    clickButton(view, '发送')
    await flushPromises()
    onEvent!({ type: 'delta', text: '<think>新的思考</think>新的回答' })
    await flushPromises()
    const toggles = view.findAll('.agent-thinking-toggle')
    expect(toggles).toHaveLength(2)
    expect(toggles[0].attributes('aria-expanded')).toBe('false')
    expect(toggles[1].attributes('aria-expanded')).toBe('true')
    expect(view.text()).toContain('新的思考')
    expect(view.text()).not.toContain('旧的思考')

    clickButton(view, '停止')
    await flushPromises()
    expect(view.findAll('.agent-thinking-toggle')[1].attributes('aria-expanded')).toBe('false')
  })

  it('流式输出中的 <think> 折叠且不显示标签，展开后可见思考内容', async () => {
    api.createConversation.mockResolvedValue(conversation({ id: 5 }))
    const detail: AgentConversationDetail = {
      ...conversation({ id: 5, title: '查一下计划' }),
      messages: [
        {
          id: 1,
          role: 'user',
          content: '查一下计划',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:00+08:00',
        },
        {
          id: 2,
          role: 'assistant',
          content: '<think>正在推理<think>继续推理</think>最终回答',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: '2026-09-13T10:25:04+08:00',
        },
      ],
    }
    api.getConversation.mockResolvedValue(detail)
    vi.mocked(streamAgentMessage).mockImplementation(async (_id, _payload, options) => {
      options.onEvent({ type: 'delta', text: '<think>正在推理' })
      options.onEvent({ type: 'delta', text: '<think>继续推理</think>最终回答' })
      options.onEvent({ type: 'done', conversation_id: 5, message_id: 2, status: 'COMPLETE' })
    })

    const { view } = await mountView()
    await view.find('textarea').setValue('查一下计划')
    clickButton(view, '发送')
    await flushPromises()
    await flushPromises()

    expect(view.text()).toContain('最终回答')
    expect(view.text()).not.toContain('正在推理')
    expect(view.find('.agent-thinking-toggle').exists()).toBe(true)
    await view.find('.agent-thinking-toggle').trigger('click')
    expect(view.text()).toContain('正在推理继续推理')
  })

  it('旧后端 404 时展示不可用空态并可重试', async () => {
    api.listAgents.mockRejectedValueOnce(new Error('当前后端暂不支持该功能（HTTP 404）'))
    const { view } = await mountView()
    expect(view.text()).toContain('智能体暂不可用')
    clickButton(view, '重试')
    await flushPromises()
    expect(view.find('.agent-chat-name').text()).toBe('申购助手')
  })

  it('最近会话可手动归档，归档后当前对话变为只读', async () => {
    api.listConversations.mockResolvedValue(
      conversationPage([conversation({ id: 5, title: '旧对话' })]),
    )
    api.updateConversation.mockResolvedValue(
      conversation({ id: 5, title: '旧对话', archived_at: '2026-09-16T01:00:00+08:00' }),
    )
    api.getConversation.mockResolvedValue({
      ...conversation({ id: 5, title: '旧对话' }),
      messages: [],
    })
    const { view } = await mountView()
    await view.find('.agent-conversation-main').trigger('click')
    await flushPromises()
    await view.find('.agent-conversation-action[aria-label="归档对话"]').trigger('click')
    await flushPromises()
    expect(api.updateConversation).toHaveBeenCalledWith(5, true)
    expect(view.find('.agent-chat-archived').text()).toContain('已归档')
    expect((view.find('textarea').element as HTMLTextAreaElement).disabled).toBe(true)
  })

  it('归档列表可查看已归档会话，并可恢复后继续对话', async () => {
    const archived = conversation({
      id: 6,
      title: '归档对话',
      archived_at: '2026-09-16T01:00:00+08:00',
    })
    api.listConversations.mockImplementation(async (params = {}) =>
      params.archived ? conversationPage([archived]) : conversationPage([]),
    )
    api.getConversation.mockResolvedValue({
      ...archived,
      messages: [],
    })
    api.updateConversation.mockResolvedValue({ ...archived, archived_at: null })
    const { view } = await mountView()
    const archivedTab = view
      .findAll('.agent-history-tab')
      .find((button) => button.text().trim() === '归档')
    expect(archivedTab).toBeTruthy()
    await archivedTab!.trigger('click')
    await flushPromises()
    expect(api.listConversations).toHaveBeenCalledWith({
      page: 1,
      page_size: 100,
      archived: true,
    })
    await view.find('.agent-conversation-main').trigger('click')
    await flushPromises()
    expect(view.find('.agent-chat-archived').exists()).toBe(true)
    clickButton(view, '恢复会话')
    await flushPromises()
    expect(api.updateConversation).toHaveBeenCalledWith(6, false)
    expect(view.find('.agent-chat-archived').exists()).toBe(false)
  })

  it('未绑定时显示微信 Bot 入口，点击后展示绑定二维码', async () => {
    const { view } = await mountView()
    clickButton(view, '绑定')
    await flushPromises()
    expect(botApi.get).toHaveBeenCalled()
    expect(botApi.createQrSession).toHaveBeenCalled()
    const qr = document.body.querySelector('.bot-qr') as HTMLImageElement | null
    expect(qr).toBeTruthy()
    expect(qr!.getAttribute('src')).toBe('data:image/png;base64,AAAA')
    expect(document.body.textContent).toContain('等待微信扫码')
  })

  it('已绑定时入口显示已绑定，弹窗内可解绑', async () => {
    botApi.get.mockResolvedValue(botBinding())
    const { view } = await mountView()
    clickButton(view, '已绑定')
    await flushPromises()
    expect(document.body.textContent).toContain('微信 ClawBot')
    expect(document.body.textContent).toContain('微信号')
    expect(document.body.textContent).toContain('解绑')
  })

  it('旧后端返回 404 时隐藏微信 Bot 入口', async () => {
    botApi.get.mockRejectedValue(
      new AppError({ code: 'NOT_FOUND', message: 'HTTP 404', details: {}, request_id: 'x' }),
    )
    const { view } = await mountView()
    const labels = view.findAllComponents(NButton).map((button) => button.text().trim())
    expect(labels).not.toContain('绑定')
    expect(labels).not.toContain('已绑定')
  })
})
