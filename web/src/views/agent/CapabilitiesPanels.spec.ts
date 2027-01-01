import { flushPromises, mount } from '@vue/test-utils'
import { NButton, NCard, NEmpty, NInput, NMessageProvider, NSwitch, NTag } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import type { AgentPromptTemplateRead, AgentRead } from '@/api/generated'
import { agentApi } from '@/api/agent'
import { useAuthStore } from '@/stores/auth'
import AgentsPanel from './AgentsPanel.vue'
import PromptTemplatesPanel from './PromptTemplatesPanel.vue'

vi.mock('@/api/agent', () => ({
  agentApi: {
    listAgents: vi.fn(),
    toggleAgent: vi.fn(),
    listPromptTemplates: vi.fn(),
    togglePromptTemplate: vi.fn(),
  },
}))

const api = vi.mocked(agentApi)

const template = (overrides: Partial<AgentPromptTemplateRead> = {}): AgentPromptTemplateRead => ({
  name: 'by_material',
  title: '按物资查询',
  description: '按物资查询申购计划',
  content: '查一下 {{material_name}}',
  arguments: [{ name: 'material_name', description: '物资名称', required: true }],
  permission: '',
  permission_label: '',
  enabled: true,
  allowed: true,
  version: 1,
  updated_at: '2026-09-13T10:30:00+08:00',
  ...overrides,
})

const agent = (overrides: Partial<AgentRead> = {}): AgentRead => ({
  id: 1,
  name: '申购助手',
  description: '查询申购计划与记录',
  system_prompt: '你是智能助手',
  tools_enabled: true,
  tool_count: 11,
  enabled: true,
  usable: true,
  version: 1,
  updated_at: '2026-09-13T10:30:00+08:00',
  ...overrides,
})

function mountWithAuth(component: object, permissions: string[] = ['system:admin']) {
  const pinia = createPinia()
  setActivePinia(pinia)
  useAuthStore().user = {
    id: 1,
    username: 'admin',
    display_name: '管理员',
    permissions,
  } as never
  const Host = defineComponent({
    render: () => h(NMessageProvider, null, { default: () => h(component) }),
  })
  return mount(Host, {
    global: {
      plugins: [pinia],
      components: { NButton, NCard, NEmpty, NInput, NSwitch, NTag },
    },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('提示词模板面板', () => {
  it('展示参数定义并支持管理员启停（只提交启停）', async () => {
    api.listPromptTemplates.mockResolvedValue({ items: [template()] })
    api.togglePromptTemplate.mockResolvedValue({
      name: 'by_material',
      enabled: false,
      version: 2,
    })
    const wrapper = mountWithAuth(PromptTemplatesPanel)
    await flushPromises()
    expect(wrapper.text()).toContain('material_name（必填）')
    expect(wrapper.text()).not.toContain('新建模板')
    expect(wrapper.text()).not.toContain('编辑')
    const toggle = wrapper.findComponent(NSwitch)
    toggle.vm.$emit('update:value', false)
    await flushPromises()
    expect(api.togglePromptTemplate).toHaveBeenCalledWith('by_material', {
      enabled: false,
      version: 1,
    })
  })

  it('模板正文默认折叠、点击后展开', async () => {
    api.listPromptTemplates.mockResolvedValue({ items: [template()] })
    const wrapper = mountWithAuth(PromptTemplatesPanel)
    await flushPromises()
    expect(wrapper.text()).not.toContain('查一下 {{material_name}}')
    await wrapper.find('.capability-tags button').trigger('click')
    expect(wrapper.text()).toContain('查一下 {{material_name}}')
  })
})

describe('智能体配置面板', () => {
  it('管理员可启停智能体且不提供编辑 / 删除按钮', async () => {
    api.listAgents.mockResolvedValue({
      items: [agent()],
      llm_configured: true,
      tool_count: 11,
      legacy: false,
    })
    api.toggleAgent.mockResolvedValue({
      ...agent(),
      enabled: false,
      usable: false,
      version: 2,
    })
    const wrapper = mountWithAuth(AgentsPanel)
    await flushPromises()
    expect(wrapper.text()).toContain('申购助手')
    expect(wrapper.text()).toContain('绑定工具 11 个')
    expect(wrapper.text()).not.toContain('新建智能体')
    expect(wrapper.text()).not.toContain('编辑')
    const toggle = wrapper.findComponent(NSwitch)
    toggle.vm.$emit('update:value', false)
    await flushPromises()
    expect(api.toggleAgent).toHaveBeenCalledWith(1, { enabled: false, version: 1 })
  })

  it('提示词默认折叠、仅管理员可展开查看', async () => {
    api.listAgents.mockResolvedValue({
      items: [agent()],
      llm_configured: true,
      tool_count: 11,
      legacy: false,
    })
    const adminView = mountWithAuth(AgentsPanel, ['system:admin'])
    await flushPromises()
    expect(adminView.text()).not.toContain('你是智能助手')
    const expand = adminView.findAllComponents(NButton).find((b) => b.text().includes('查看提示词'))
    expect(expand).toBeTruthy()
    await expand!.trigger('click')
    expect(adminView.text()).toContain('你是智能助手')

    const readonlyView = mountWithAuth(AgentsPanel, ['ai:use'])
    await flushPromises()
    expect(readonlyView.findAllComponents(NSwitch)).toHaveLength(0)
    expect(readonlyView.text()).not.toContain('查看提示词')
  })

  it('无工具智能体只显示一个无工具标记', async () => {
    api.listAgents.mockResolvedValue({
      items: [agent({ id: 2, name: '聊天小伙伴', tools_enabled: false, tool_count: 0 })],
      llm_configured: true,
      tool_count: 11,
      legacy: false,
    })
    const wrapper = mountWithAuth(AgentsPanel)
    await flushPromises()
    expect(wrapper.text().match(/无工具/g)).toHaveLength(1)
  })
})
