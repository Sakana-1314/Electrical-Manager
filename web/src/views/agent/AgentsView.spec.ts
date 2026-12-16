import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import {
  NAlert,
  NButton,
  NCard,
  NDialogProvider,
  NEmpty,
  NInput,
  NMessageProvider,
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
  AgentListRead,
  AgentRead,
} from '@/api/generated'
import { agentApi, streamAgentMessage } from '@/api/agent'
import { CURRENT_PROJECT_STORAGE_KEY, useProjectStore } from '@/stores/project'
import AgentsView from './AgentsView.vue'

vi.mock('@/api/agent', () => ({
  agentApi: {
    listTools: vi.fn(),
    updateTool: vi.fn(),
    listAgents: vi.fn(),
    listConversations: vi.fn(),
    createConversation: vi.fn(),
    getConversation: vi.fn(),
    deleteConversation: vi.fn(),
  },
  streamAgentMessage: vi.fn(),
}))

const api = vi.mocked(agentApi)

const agent = (overrides: Partial<AgentRead> = {}): AgentRead => ({
  id: 'purchase-assistant',
  name: '申购助手',
  description: '查询申购计划、申购记录、物料编码与周期性计划。',
  suggested_prompts: ['查一下最近未转入申购记录的计划', '有哪些还没有物料编码的物资？'],
  permission: 'purchase:read',
  permission_label: '申购计划 / 申购记录查看',
  available: true,
  unavailable_reason: '',
  tool_count: 13,
  ...overrides,
})

const agentList = (items: AgentRead[] = [agent()], llmConfigured = true): AgentListRead => ({
  items,
  llm_configured: llmConfigured,
})

const conversation = (overrides: Partial<AgentConversationRead> = {}): AgentConversationRead => ({
  id: 5,
  agent_id: 'purchase-assistant',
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
  api.listConversations.mockResolvedValue(conversationPage())
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('AgentsView', () => {
  it('模型接口未配置时展示 APP_AGENT_LLM_* 提示并禁用输入与建议问题', async () => {
    api.listAgents.mockResolvedValue(
      agentList(
        [
          agent({
            available: false,
            unavailable_reason: '模型接口未配置',
          }),
        ],
        false,
      ),
    )
    const { view } = await mountView()

    expect(view.text()).toContain('APP_AGENT_LLM_*')
    expect(view.text()).toContain('模型接口未配置')
    expect(view.text()).toContain('当前项目：一号项目')
    const textarea = view.find('textarea').element as HTMLTextAreaElement
    expect(textarea.disabled).toBe(true)
    const prompt = view.find('.agent-prompt').element as HTMLButtonElement
    expect(prompt.disabled).toBe(true)
  })

  it('默认选中申购助手，并加载该智能体的会话列表', async () => {
    api.listAgents.mockResolvedValue(
      agentList([
        agent({ id: 'other-agent', name: '其他智能体' }),
        agent({ id: 'purchase-assistant', name: '申购助手' }),
      ]),
    )
    const { view } = await mountView()

    expect(api.listConversations).toHaveBeenCalledWith({
      agent_id: 'purchase-assistant',
      page: 1,
      page_size: 100,
    })
    expect(view.find('.agent-chat-name').text()).toBe('申购助手')
  })

  it('新建对话只开启草稿，不创建空会话', async () => {
    api.listAgents.mockResolvedValue(agentList())
    const { view } = await mountView()
    clickButton(view, '新建对话')
    await flushPromises()
    expect(api.createConversation).not.toHaveBeenCalled()
    expect(view.text()).toContain('查一下最近未转入申购记录的计划')
  })

  it('首次发送先创建会话、流式更新并回写路由 query，结束后加载持久化详情', async () => {
    api.listAgents.mockResolvedValue(agentList())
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
          tool_trace: [
            {
              id: 'call_1',
              name: 'search_purchase_plans',
              title: '查询申购计划',
              status: 'done',
              duration_ms: 86,
            },
          ],
          created_at: '2026-09-13T10:25:04+08:00',
        },
      ],
    }
    api.getConversation.mockResolvedValue(detail)
    vi.mocked(streamAgentMessage).mockImplementation(async (_id, _payload, options) => {
      options.onEvent({ type: 'delta', text: '最近有 ' })
      options.onEvent({ type: 'delta', text: '4 条计划' })
      options.onEvent({
        type: 'tool',
        id: 'call_1',
        name: 'search_purchase_plans',
        title: '查询申购计划',
        status: 'running',
      })
      options.onEvent({
        type: 'tool',
        id: 'call_1',
        name: 'search_purchase_plans',
        title: '查询申购计划',
        status: 'done',
        duration_ms: 86,
      })
      options.onEvent({
        type: 'done',
        conversation_id: 5,
        message_id: 2,
        status: 'COMPLETE',
      })
    })

    const { view, router } = await mountView()
    await view.find('textarea').setValue('查一下计划')
    clickButton(view, '发送')
    await flushPromises()
    await flushPromises()

    expect(api.createConversation).toHaveBeenCalledWith({ agent_id: 'purchase-assistant' })
    expect(streamAgentMessage).toHaveBeenCalledTimes(1)
    const [, payload, options] = vi.mocked(streamAgentMessage).mock.calls[0]
    expect(payload).toMatchObject({ content: '查一下计划' })
    expect(payload.client_message_id).toBeTruthy()
    expect(options.projectId).toBe(1)
    expect(router.currentRoute.value.query.conversation).toBe('5')
    expect(api.getConversation).toHaveBeenCalledWith(5)
    expect(view.text()).toContain('最近有 4 条计划')
    expect(view.text()).toContain('查询申购计划')
    expect(view.text()).toContain('完成')
  })

  it('流式过程中点击停止会标记已中断并恢复可发送状态', async () => {
    api.listAgents.mockResolvedValue(agentList())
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
    expect(view.text()).toContain('部分回答')
    clickButton(view, '停止')
    await flushPromises()

    expect(view.text()).toContain('已中断')
    expect(view.text()).toContain('已停止生成')
    const textarea = view.find('textarea').element as HTMLTextAreaElement
    expect(textarea.disabled).toBe(false)
    expect(view.findAllComponents(NButton).some((button) => button.text().trim() === '发送')).toBe(
      true,
    )
  })

  it('旧后端 404 时展示不可用空态并可重试', async () => {
    api.listAgents.mockRejectedValueOnce(new Error('当前后端暂不支持该功能（HTTP 404）'))
    const { view } = await mountView()
    expect(view.text()).toContain('内置智能体暂不可用')
    expect(view.text()).toContain('当前后端暂不支持该功能（HTTP 404）')

    api.listAgents.mockResolvedValue(agentList())
    clickButton(view, '重试')
    await flushPromises()
    expect(view.text()).not.toContain('内置智能体暂不可用')
    expect(view.find('.agent-chat-name').text()).toBe('申购助手')
  })
})
