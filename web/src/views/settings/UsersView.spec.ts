/**
 * 管理端用户详情弹窗的字段分组 tabs。
 *
 * 用户详情字段多（基础资料 / 权限矩阵 / 安全与接入），全部堆在一个表单里会很高；
 * 拆成 3 个 tab 后，保存校验发现的缺必填项必须自动切回所在 tab，不能把报错留在隐藏 tab 里。
 */
/* eslint-disable vue/one-component-per-file -- 测试里需要多个内联宿主 / 桩组件 */
import { DOMWrapper, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import * as naiveUi from 'naive-ui'
import { NButton, NDialogProvider, NMessageProvider } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, type PropType } from 'vue'
import type { ManagedUser, PermissionRead } from '@/api/generated'
import { dictionaryApi, permissionApi } from '@/api/dictionaries'
import { organizationApi } from '@/api/organizations'
import { systemSettingsApi } from '@/api/systemSettings'
import UsersView from './UsersView.vue'

vi.mock('@/api/dictionaries', () => ({
  dictionaryApi: {
    users: vi.fn(),
    createUser: vi.fn(),
    updateUser: vi.fn(),
    regenerateUserApiToken: vi.fn(),
    deleteUser: vi.fn(),
    mergeUser: vi.fn(),
  },
  permissionApi: { list: vi.fn() },
}))

vi.mock('@/api/organizations', () => ({
  organizationApi: {
    list: vi.fn(),
  },
}))

vi.mock('@/api/systemSettings', () => ({
  systemSettingsApi: {
    advancedSettings: vi.fn(),
  },
}))

const api = vi.mocked(dictionaryApi)
const permissionsApi = vi.mocked(permissionApi)
const orgApi = vi.mocked(organizationApi)
const settingsApi = vi.mocked(systemSettingsApi)

/** 单测未启用 unplugin-vue-components，模板里的 n-* 需要显式注册。 */
const naiveComponents = Object.fromEntries(
  Object.entries(naiveUi).filter(([name, value]) => /^N[A-Z]/.test(name) && value !== null),
) as Record<string, never>

const PERMISSIONS: PermissionRead[] = [
  {
    key: 'system:admin',
    module: 'system',
    action: 'admin',
    label: '系统管理',
    bit: 1,
    implies: [],
  },
  {
    key: 'purchase:read',
    module: 'purchase',
    action: 'read',
    label: '申购查看',
    bit: 2,
    implies: [],
  },
  {
    key: 'purchase:write',
    module: 'purchase',
    action: 'write',
    label: '申购读写',
    bit: 4,
    implies: ['purchase:read'],
  },
]

const user = (overrides: Partial<ManagedUser> = {}): ManagedUser => ({
  id: 7,
  username: 'tester',
  display_name: '测试用户',
  organization_id: 2,
  organization_name: '检修维护部',
  created_at: '2026-08-14T10:20:00+08:00',
  last_used_at: '2026-09-13T09:12:00+08:00',
  third_party_account_count: 1,
  permissions: ['purchase:read'],
  version: 3,
  api_token: '2b7e9d10-3f4a-4c8b-9e12-6a5d3f1c08b7',
  ...overrides,
})

const DataTableStub = defineComponent({
  name: 'DataTable',
  inheritAttrs: false,
  props: {
    data: { type: Array as PropType<ManagedUser[]>, default: () => [] },
    rowProps: {
      type: Function as PropType<((row: ManagedUser) => { onClick?: () => void }) | undefined>,
      default: undefined,
    },
  },
  setup(props, { slots }) {
    return () =>
      h('div', [
        slots.filters?.(),
        ...props.data.map((row) =>
          h(
            'button',
            {
              class: 'test-user-row',
              'data-user-id': row.id,
              onClick: () => props.rowProps?.(row)?.onClick?.(),
            },
            row.username,
          ),
        ),
      ])
  },
})

const PinyinSelectStub = defineComponent({
  name: 'PinyinSelect',
  inheritAttrs: false,
  props: {
    value: { type: [String, Number, null] as PropType<string | number | null>, default: null },
  },
  setup(props) {
    return () => h('select', { 'data-value': props.value })
  },
})

const PinyinTreeSelectStub = defineComponent({
  name: 'PinyinTreeSelect',
  inheritAttrs: false,
  props: {
    value: { type: [String, Number, null] as PropType<string | number | null>, default: null },
  },
  setup(props) {
    return () => h('select', { 'data-value': props.value })
  },
})

let wrapper: VueWrapper | null = null

const Host = defineComponent({
  render: () =>
    h(NDialogProvider, null, {
      default: () => h(NMessageProvider, null, { default: () => h(UsersView) }),
    }),
})

async function mountView(items: ManagedUser[]): Promise<VueWrapper> {
  api.users.mockResolvedValue({ items, page: 1, page_size: 200, total: items.length })
  permissionsApi.list.mockResolvedValue(PERMISSIONS)
  orgApi.list.mockResolvedValue([])
  settingsApi.advancedSettings.mockResolvedValue({
    mini_program_registration_enabled: true,
    default_permissions: ['purchase:read'],
    updated_at: '2026-09-13T10:30:00+08:00',
    version: 1,
  })
  wrapper = mount(Host, {
    attachTo: document.body,
    global: {
      components: naiveComponents,
      stubs: {
        DataTable: DataTableStub,
        PinyinSelect: PinyinSelectStub,
        PinyinTreeSelect: PinyinTreeSelectStub,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

function tabLabels(): string[] {
  return Array.from(document.body.querySelectorAll('.n-tabs-tab')).map(
    (item) => item.textContent?.trim() ?? '',
  )
}

function activeTabLabel(): string {
  return document.body.querySelector('.n-tabs-tab--active')?.textContent?.trim() ?? ''
}

function visiblePane(): HTMLElement | null {
  const panes = Array.from(document.body.querySelectorAll<HTMLElement>('.n-tab-pane'))
  return panes.find((item) => item.style.display !== 'none') ?? null
}

function activePaneFieldLabels(): string[] {
  const pane = visiblePane()
  if (!pane) return []
  return Array.from(pane.querySelectorAll('.n-form-item-label__text')).map(
    (item) => item.textContent?.trim() ?? '',
  )
}

async function clickTab(label: string) {
  const tab = Array.from(document.body.querySelectorAll<HTMLElement>('.n-tabs-tab')).find(
    (item) => item.textContent?.trim() === label,
  )
  if (!tab) throw new Error(`未找到 tab「${label}」，当前：${tabLabels().join(' / ')}`)
  tab.click()
  await flushPromises()
}

async function clickButton(prefix: string) {
  const button = wrapper!
    .findAllComponents(NButton)
    .find((item) => item.text().trim().startsWith(prefix))
  if (!button) throw new Error(`按钮「${prefix}」不存在`)
  await button.trigger('click')
  await flushPromises()
}

async function openFirstUser() {
  const row = document.body.querySelector<HTMLButtonElement>('.test-user-row')
  if (!row) throw new Error('用户列表没有渲染行')
  row.click()
  await flushPromises()
  await flushPromises()
}

/** 在当前激活 tab 面板里依次填写文本输入框（用户名 / 显示名称等）。 */
async function fillVisiblePaneInputs(values: string[]) {
  const pane = visiblePane()
  if (!pane) throw new Error('没有可见的 tab 面板')
  const inputs = Array.from(pane.querySelectorAll<HTMLInputElement>('input'))
  if (inputs.length < values.length) {
    throw new Error(`只有 ${inputs.length} 个输入框，无法填写 ${values.length} 个值`)
  }
  for (let i = 0; i < values.length; i++) {
    await new DOMWrapper(inputs[i]).setValue(values[i])
  }
  await flushPromises()
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  localStorage.clear()
})

describe('用户详情弹窗的字段分组', () => {
  it('编辑用户按 基本信息 / 权限 / 安全与接入 分 3 个 tab', async () => {
    await mountView([user()])
    await openFirstUser()

    expect(tabLabels()).toEqual(['基本信息', '权限', '安全与接入'])
    expect(activeTabLabel()).toBe('基本信息')
    expect(activePaneFieldLabels()).toEqual(['用户名', '显示名称', '所属组织'])
  })

  it('权限 tab 渲染权限矩阵，安全与接入 tab 放重置密码 / 接口令牌 / MCP 地址', async () => {
    await mountView([user()])
    await openFirstUser()

    await clickTab('权限')
    expect(activeTabLabel()).toBe('权限')
    expect(visiblePane()?.querySelector('.permission-matrix')).not.toBeNull()
    expect(visiblePane()?.textContent).toContain('已选 1 / 3 项')

    await clickTab('安全与接入')
    expect(activeTabLabel()).toBe('安全与接入')
    expect(activePaneFieldLabels()).toEqual(['重置密码', '接口令牌', 'MCP 地址'])
    expect(visiblePane()?.textContent).toContain('复制地址')
    expect(visiblePane()?.textContent).toContain('复制 JSON')
  })

  it('新建用户同样分 3 个 tab，初始密码在「安全与接入」', async () => {
    await mountView([])
    await clickButton('新建用户')

    expect(tabLabels()).toEqual(['基本信息', '权限', '安全与接入'])
    expect(activePaneFieldLabels()).toEqual(['用户名', '显示名称', '所属组织'])

    await clickTab('安全与接入')
    expect(activePaneFieldLabels()).toEqual(['初始密码'])
  })

  it('重新打开弹窗回到第一个 tab', async () => {
    await mountView([user()])
    await openFirstUser()
    await clickTab('权限')
    expect(activeTabLabel()).toBe('权限')

    await clickButton('取消')
    await openFirstUser()
    expect(activeTabLabel()).toBe('基本信息')
    expect(tabLabels()).toEqual(['基本信息', '权限', '安全与接入'])
  })
})

describe('用户列表筛选区布局', () => {
  it('组织筛选、统计标签与新建用户独立放在筛选卡片，不再贴进表格卡片', async () => {
    await mountView([user()])
    const filterCard = wrapper!.find('.filter-card')
    expect(filterCard.exists()).toBe(true)
    expect(filterCard.find('.filter-field').text()).toContain('组织')
    expect(filterCard.find('.filter-action-buttons').text()).toContain('新建用户')
    expect(filterCard.text()).toContain('1 位')
    expect(filterCard.text()).toContain('已绑定小程序 1 位')
    expect(wrapper!.find('.test-user-row').exists()).toBe(true)
  })
})

describe('用户详情弹窗的保存校验', () => {
  it('缺用户名 / 显示名称时自动切回「基本信息」并提示，不调保存接口', async () => {
    await mountView([user({ display_name: '' })])
    await openFirstUser()

    await clickTab('安全与接入')
    expect(activeTabLabel()).toBe('安全与接入')

    await clickButton('保存修改')

    expect(activeTabLabel()).toBe('基本信息')
    expect(document.body.textContent).toContain('请完整填写用户名和显示名称')
    expect(api.updateUser).not.toHaveBeenCalled()
  })

  it('新建用户缺初始密码时自动切到「安全与接入」并提示，不调保存接口', async () => {
    await mountView([])
    await clickButton('新建用户')
    await fillVisiblePaneInputs(['newuser', '新用户'])

    await clickTab('权限')
    expect(activeTabLabel()).toBe('权限')

    await clickButton('保存')

    expect(activeTabLabel()).toBe('安全与接入')
    expect(document.body.textContent).toContain('请设置初始密码')
    expect(api.createUser).not.toHaveBeenCalled()
  })
})
