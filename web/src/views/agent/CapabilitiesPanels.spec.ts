import { flushPromises, mount } from '@vue/test-utils'
import { NAlert, NButton, NCard, NEmpty, NInput, NMessageProvider, NSwitch, NTag } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import type { AgentPromptTemplateRead, AgentResourceRead } from '@/api/generated'
import { agentApi } from '@/api/agent'
import { permissionApi } from '@/api/dictionaries'
import { useAuthStore } from '@/stores/auth'
import ResourceCapabilitiesPanel from './ResourceCapabilitiesPanel.vue'
import PromptTemplatesPanel from './PromptTemplatesPanel.vue'

vi.mock('@/api/agent', () => ({
  agentApi: {
    listResources: vi.fn(),
    updateResource: vi.fn(),
    listPromptTemplates: vi.fn(),
    updatePromptTemplate: vi.fn(),
  },
}))
vi.mock('@/api/dictionaries', () => ({
  permissionApi: { list: vi.fn() },
}))

const api = vi.mocked(agentApi)

const resource = (overrides: Partial<AgentResourceRead> = {}): AgentResourceRead => ({
  name: 'purchase_guide',
  title: '申购流程说明',
  description: '流程与注意事项',
  content: '转记录前检查物料编码',
  mime_type: 'text/markdown',
  permission: '',
  permission_label: '',
  enabled: true,
  allowed: true,
  version: 1,
  updated_at: '2026-09-13T10:30:00+08:00',
  ...overrides,
})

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
      components: { NAlert, NButton, NCard, NEmpty, NInput, NSwitch, NTag },
    },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(permissionApi.list).mockResolvedValue([])
})

describe('资源能力面板', () => {
  it('管理员可启停资源并提交当前版本', async () => {
    api.listResources.mockResolvedValue({ items: [resource()] })
    api.updateResource.mockResolvedValue(resource({ enabled: false, version: 2 }))
    const wrapper = mountWithAuth(ResourceCapabilitiesPanel)
    await flushPromises()
    const toggle = wrapper.findComponent(NSwitch)
    toggle.vm.$emit('update:value', false)
    await flushPromises()
    expect(api.updateResource).toHaveBeenCalledWith('purchase_guide', {
      enabled: false,
      version: 1,
    })
    expect(wrapper.text()).toContain('已停用')
  })

  it('非管理员只读且不显示启停开关', async () => {
    api.listResources.mockResolvedValue({ items: [resource()] })
    const wrapper = mountWithAuth(ResourceCapabilitiesPanel, ['purchase:read'])
    await flushPromises()
    expect(wrapper.findAll('.capability-switch')).toHaveLength(0)
    expect(wrapper.text()).toContain('只读查看')
  })
})

describe('提示词模板面板', () => {
  it('展示参数定义并支持管理员启停', async () => {
    api.listPromptTemplates.mockResolvedValue({ items: [template()] })
    api.updatePromptTemplate.mockResolvedValue(template({ enabled: false, version: 2 }))
    const wrapper = mountWithAuth(PromptTemplatesPanel)
    await flushPromises()
    expect(wrapper.text()).toContain('material_name（必填）')
    const toggle = wrapper.findComponent(NSwitch)
    toggle.vm.$emit('update:value', false)
    await flushPromises()
    expect(api.updatePromptTemplate).toHaveBeenCalledWith('by_material', {
      enabled: false,
      version: 1,
    })
  })
})
