import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import {
  NAlert,
  NButton,
  NCard,
  NDialogProvider,
  NEmpty,
  NForm,
  NFormItem,
  NInput,
  NMessageProvider,
  NModal,
  NTag,
} from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import type {
  AgentConversationDetail,
  AgentConversationPage,
  AgentConversationRead,
  AgentProfileRead,
  AgentPromptTemplateRead,
} from '@/api/generated'
import { agentApi, streamAgentMessage } from '@/api/agent'
import { CURRENT_PROJECT_STORAGE_KEY, useProjectStore } from '@/stores/project'
import AgentsView from './AgentsView.vue'

vi.mock('@/api/agent', () => ({
  agentApi: {
    getProfile: vi.fn(),
    listPromptTemplates: vi.fn(),
    renderPromptTemplate: vi.fn(),
    listConversations: vi.fn(),
    createConversation: vi.fn(),
    getConversation: vi.fn(),
    deleteConversation: vi.fn(),
  },
  closeAgentSocket: vi.fn(),
  streamAgentMessage: vi.fn(),
}))

const api = vi.mocked(agentApi)

const profile = (overrides: Partial<AgentProfileRead> = {}): AgentProfileRead => ({
  name: '申购助手',
  description: '查询申购计划、申购记录、物料编码与周期性计划。',
  available: true,
  unavailable_reason: '',
  tool_count: 13,
  llm_configured: true,
  ...overrides,
})

const promptTemplate = (
  overrides: Partial<AgentPromptTemplateRead> = {},
): AgentPromptTemplateRead => ({
  name: 'purchase_recent_plans',
  title: '最近申购计划',
  description: '查看最近的申购计划',
  content: '查一下最近的申购计划',
  arguments: [],
  permission: 'purchase:read',
  permission_label: '申购查看',
  enabled: true,
  allowed: true,
  version: 1,
  updated_at: '2026-09-13T10:25:00+08:00',
  ...overrides,
})

const conversation = (overrides: Partial<AgentConversationRead> = {}): AgentConversationRead => ({
  id: 5,
  title: '',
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
  NAlert,
  NButton,
  NCard,
  NDialogProvider,
  NEmpty,
  NForm,
  NFormItem,
  NInput,
  NMessageProvider,
  NModal,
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
  api.getProfile.mockResolvedValue({ profile: profile() })
  api.listPromptTemplates.mockResolvedValue({ items: [promptTemplate()] })
  api.listConversations.mockResolvedValue(conversationPage())
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('AgentsView', () => {
  it('模型接口未配置时展示提示并禁用输入与模板', async () => {
    api.getProfile.mockResolvedValue({
      profile: profile({
        available: false,
        unavailable_reason: '模型接口未配置',
        llm_configured: false,
      }),
    })
    const { view } = await mountView()

    expect(view.text()).toContain('APP_AGENT_LLM_*')
    expect(view.text()).toContain('模型接口未配置')
    expect(view.text()).not.toContain('当前项目：')
    expect((view.find('textarea').element as HTMLTextAreaElement).disabled).toBe(true)
    expect((view.find('.agent-prompt').element as HTMLButtonElement).disabled).toBe(true)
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

  it('只有一个智能体设定，会话列表不再按 agent_id 过滤', async () => {
    const { view } = await mountView()

    expect(view.find('.agent-chat-name').text()).toBe('申购助手')
    expect(api.listConversations).toHaveBeenCalledWith({ page: 1, page_size: 100 })
    expect(view.findAll('.agent-option')).toHaveLength(0)
  })

  it('选择提示词模板只填入输入框，不自动发送或创建会话', async () => {
    const { view } = await mountView()
    await view.find('.agent-prompt').trigger('click')
    expect((view.find('textarea').element as HTMLTextAreaElement).value).toBe(
      '查一下最近的申购计划',
    )
    expect(api.createConversation).not.toHaveBeenCalled()
  })

  it('带参数的模板先渲染，再填入输入框', async () => {
    api.listPromptTemplates.mockResolvedValue({
      items: [
        promptTemplate({
          name: 'by_material',
          title: '按物资查询',
          content: '查一下 {{material_name}}',
          arguments: [{ name: 'material_name', description: '物资名称', required: true }],
        }),
      ],
    })
    api.renderPromptTemplate.mockResolvedValue({
      name: 'by_material',
      content: '查一下 交流接触器',
    })
    const { view } = await mountView()
    await view.find('.agent-prompt').trigger('click')
    expect(document.body.textContent).toContain('按物资查询')

    const input = document.body.querySelector<HTMLInputElement>('input')
    expect(input).toBeTruthy()
    input!.value = '交流接触器'
    input!.dispatchEvent(new Event('input'))
    const apply = wrapper!
      .findAllComponents(NButton)
      .find((item) => item.text().trim() === '填入输入框')
    await apply!.trigger('click')
    await flushPromises()

    expect(api.renderPromptTemplate).toHaveBeenCalledWith('by_material', {
      material_name: '交流接触器',
    })
    expect((view.find('textarea').element as HTMLTextAreaElement).value).toBe('查一下 交流接触器')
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

    expect(api.createConversation).toHaveBeenCalledWith(undefined)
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

  it('旧后端 404 时展示不可用空态并可重试', async () => {
    api.getProfile.mockRejectedValueOnce(new Error('当前后端暂不支持该功能（HTTP 404）'))
    const { view } = await mountView()
    expect(view.text()).toContain('智能体暂不可用')
    clickButton(view, '重试')
    await flushPromises()
    expect(view.find('.agent-chat-name').text()).toBe('申购助手')
  })
})
