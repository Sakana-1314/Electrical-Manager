import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { NAlert, NButton, NCard, NEmpty, NInput, NMessageProvider, NSwitch, NTag } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import type { AgentToolListRead, AgentToolRead, User } from '@/api/generated'
import { agentApi } from '@/api/agent'
import { useAuthStore } from '@/stores/auth'
import ToolCapabilitiesView from './ToolCapabilitiesView.vue'

vi.mock('@/api/agent', () => ({
  agentApi: {
    listTools: vi.fn(),
    updateTool: vi.fn(),
  },
}))

const api = vi.mocked(agentApi)

const tool = (overrides: Partial<AgentToolRead> = {}): AgentToolRead => ({
  name: 'purchase_search_plans',
  title: '按阶段查询申购计划',
  description: '按业务阶段查询申购计划',
  module: '申购管理',
  module_key: 'purchase',
  permission: 'purchase:read',
  permission_label: '申购计划 / 申购记录查看',
  requires_project: true,
  read_only: true,
  destructive: false,
  enabled: true,
  allowed: true,
  input_schema: { type: 'object', properties: { keyword: { type: 'string' } } },
  output_schema: { type: 'object', properties: { items: { type: 'array' } } },
  ...overrides,
})

const listPayload = (items: AgentToolRead[] = [tool()], version = 1): AgentToolListRead => ({
  items,
  version,
})

const Host = defineComponent({
  render: () => h(NMessageProvider, null, { default: () => h(ToolCapabilitiesView) }),
})

let wrapper: VueWrapper | null = null

const naiveComponents = {
  NAlert,
  NButton,
  NCard,
  NEmpty,
  NInput,
  NMessageProvider,
  NSwitch,
  NTag,
}

async function mountView(
  permissions: string[] = ['system:admin'],
  payload: AgentToolListRead = listPayload(),
): Promise<VueWrapper> {
  localStorage.setItem('auth_user', JSON.stringify({ id: 1, username: 'tester', permissions }))
  const pinia = createPinia()
  setActivePinia(pinia)
  const auth = useAuthStore()
  auth.user = {
    id: 1,
    username: 'tester',
    display_name: '测试员',
    permissions,
  } as unknown as User
  auth.token = 'token'
  api.listTools.mockResolvedValue(payload)
  wrapper = mount(Host, {
    attachTo: document.body,
    global: {
      plugins: [pinia],
      components: naiveComponents,
    },
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('ToolCapabilitiesView', () => {
  it('系统管理员切换启停：提交当前版本并在成功后更新版本', async () => {
    api.updateTool.mockResolvedValue({
      name: 'purchase_search_plans',
      enabled: false,
      version: 2,
    })
    const view = await mountView(['system:admin'], listPayload([tool()], 1))
    const switches = view.findAllComponents(NSwitch)
    expect(switches).toHaveLength(1)
    expect(switches[0].props('value')).toBe(true)

    switches[0].vm.$emit('update:value', false)
    await flushPromises()

    expect(api.updateTool).toHaveBeenCalledWith('purchase_search_plans', {
      enabled: false,
      version: 1,
    })
    expect(view.findAllComponents(NSwitch)[0].props('value')).toBe(false)
    expect(view.text()).toContain('已停用')

    // 第二次切换应使用更新后的全局版本号 2
    api.updateTool.mockResolvedValue({
      name: 'purchase_search_plans',
      enabled: true,
      version: 3,
    })
    view.findAllComponents(NSwitch)[0].vm.$emit('update:value', true)
    await flushPromises()
    expect(api.updateTool).toHaveBeenLastCalledWith('purchase_search_plans', {
      enabled: true,
      version: 2,
    })
  })

  it('更新失败时回滚开关状态并提示错误', async () => {
    api.updateTool.mockRejectedValue(new Error('数据已被其他用户修改，请刷新后重试'))
    const view = await mountView(['system:admin'], listPayload([tool()], 1))

    view.findAllComponents(NSwitch)[0].vm.$emit('update:value', false)
    await flushPromises()

    expect(view.findAllComponents(NSwitch)[0].props('value')).toBe(true)
    expect(document.body.textContent).toContain('数据已被其他用户修改，请刷新后重试')
  })

  it('非系统管理员看不到开关，看到只读提示与无权限标记', async () => {
    const view = await mountView(['purchase:read'], listPayload([tool({ allowed: false })]))
    expect(view.findAllComponents(NSwitch)).toHaveLength(0)
    expect(view.text()).toContain('仅系统管理员可启用或停用工具能力')
    expect(view.text()).toContain('当前账号无权限')
    expect(view.text()).toContain('只读')
    expect(view.text()).toContain('已启用')
    expect(view.text()).toContain('申购计划 / 申购记录查看')
    expect(view.text()).toContain('需申购项目')
    expect(view.text()).not.toContain('入参 Schema')
    expect(view.text()).not.toContain('出参 Schema')
  })

  it('旧后端或接口失败时展示不可用空态并可重试', async () => {
    api.listTools.mockRejectedValueOnce(new Error('当前后端暂不支持该功能（HTTP 404）'))
    const view = await mountView(['system:admin'])
    expect(view.text()).toContain('工具能力暂不可用')
    expect(view.text()).toContain('当前后端暂不支持该功能（HTTP 404）')

    api.listTools.mockResolvedValueOnce(
      listPayload([tool({ title: '查询申购记录', name: 'purchase_search_records' })]),
    )
    const retry = view.findAllComponents(NButton).find((button) => button.text().includes('重试'))
    expect(retry).toBeTruthy()
    await retry!.trigger('click')
    await flushPromises()
    expect(view.text()).toContain('查询申购记录')
    expect(view.text()).not.toContain('工具能力暂不可用')
  })

  it('按模块分组并支持关键字筛选', async () => {
    const view = await mountView(
      ['system:admin'],
      listPayload([
        tool(),
        tool({
          name: 'list_work_tasks',
          title: '查询工作任务',
          description: '查询工作任务列表',
          module: '工作管理',
          module_key: 'work',
          read_only: true,
          permission: '',
          permission_label: '',
        }),
      ]),
    )
    expect(view.text()).toContain('申购管理（1）')
    expect(view.text()).toContain('工作管理（1）')
    expect(view.text()).toContain('权限：登录即可')

    await view.find('input').setValue('工作任务')
    await flushPromises()
    expect(view.text()).toContain('工作管理（1）')
    expect(view.text()).not.toContain('申购管理（1）')
  })
})
