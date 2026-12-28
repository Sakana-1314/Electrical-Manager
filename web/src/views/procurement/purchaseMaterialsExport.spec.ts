/**
 * 申购计划导出菜单与跨项目提醒的回归守卫：
 * - 导出菜单顺序固定为 查询结果 / 链接分享 / 申购评审表 / WMS 申购表；
 * - 勾选跨项目的计划导出 WMS 申购表时先弹窗确认，取消不请求，继续才调用导出；
 * - 项目列展示在列表与详情弹窗「更多信息」里。
 */
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import * as naiveUi from 'naive-ui'
import { NButton, NDialogProvider, NMessageProvider, NSelect } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defineComponent, h } from 'vue'
import { procurementApi } from '@/api/procurement'
import ActionMenuButton from '@/components/ActionMenuButton.vue'
import ExportButton from '@/components/ExportButton.vue'
import { useAuthStore } from '@/stores/auth'
import { useProjectStore } from '@/stores/project'
import PurchaseMaterialsView from './PurchaseMaterialsView.vue'

vi.mock('@/api/procurement', () => ({
  procurementApi: {
    materials: vi.fn(),
    material: vi.fn(),
    materialFilterOptions: vi.fn(),
    materialCodeExists: vi.fn(),
    createMaterial: vi.fn(),
    updateMaterial: vi.fn(),
    deleteMaterial: vi.fn(),
    batchUpdateMaterials: vi.fn(),
    copyMaterials: vi.fn(),
    movePlanToRecord: vi.fn(),
    batchMovePlansToRecord: vi.fn(),
    exportPurchaseApplication: vi.fn(),
    exportPurchaseApproval: vi.fn(),
    exportMaterialResults: vi.fn(),
  },
}))

const api = vi.mocked(procurementApi)

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}

globalThis.ResizeObserver = ResizeObserverStub as unknown as typeof ResizeObserver

const naiveComponents = Object.fromEntries(
  Object.entries(naiveUi).filter(([name, value]) => /^N[A-Z]/.test(name) && value !== null),
) as Record<string, never>

const plan = (overrides: Record<string, unknown> = {}) => ({
  id: 1,
  project_id: 1,
  plan_date: '2026-09-25',
  material_code: 'E011-00237',
  category: '备品备件',
  urgency: '一般',
  demand_department: '检修维护部电气自动化车间',
  name: '交流接触器',
  model_spec: 'CJX2-2510 AC220V',
  unit_name: '个',
  actual_demand_person: '李建军',
  purchase_responsible: '吴德海',
  planned_qty: '12',
  usage: '启停控制回路',
  subitem_no: '01-01',
  remark: '',
  status: '正常',
  images: [],
  created_at: '2026-09-25T01:00:00Z',
  updated_at: '2026-09-25T02:00:00Z',
  version: 3,
  ...overrides,
})

const PLAN_FILTER_OPTIONS = {
  actual_demand_persons: [],
  purchase_responsibles: [],
  subitem_nos: [],
  categories: [],
  demand_departments: [],
  usages: [],
  statuses: [],
  salespersons: [],
  projects: [],
}

let wrapper: VueWrapper | null = null

function hostFor() {
  return defineComponent({
    render: () =>
      h(NDialogProvider, null, {
        default: () => h(NMessageProvider, null, { default: () => h(PurchaseMaterialsView) }),
      }),
  })
}

async function mountList(plans: Array<Record<string, unknown>>, path = '/procurement/materials') {
  useAuthStore().user = {
    id: 7,
    username: 'tester',
    permissions: ['purchase:read', 'purchase:write'],
  } as never
  const projectStore = useProjectStore()
  projectStore.projects = [
    { id: 1, name: '一期项目', enabled: true, is_default: true },
    { id: 2, name: '二期项目', enabled: true, is_default: false },
  ] as never
  api.materials.mockResolvedValue({
    items: plans,
    page: 1,
    page_size: 20,
    total: plans.length,
  } as never)
  api.material.mockImplementation(
    async (id: number) => plans.find((item) => Number(item.id) === id) as never,
  )
  api.materialFilterOptions.mockResolvedValue(PLAN_FILTER_OPTIONS as never)
  api.materialCodeExists.mockResolvedValue({ exists: true } as never)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/procurement/materials', name: 'purchase-materials', component: { template: '' } },
      { path: '/procurement/records', name: 'purchase-records', component: { template: '' } },
    ],
  })
  await router.push(path)
  await router.isReady()
  wrapper = mount(hostFor(), {
    attachTo: document.body,
    global: {
      plugins: [router],
      components: naiveComponents,
      stubs: {
        ImageUploader: true,
        MaterialCodeSelector: true,
        MaterialSelector: true,
        ImageThumbnails: true,
        FilterExpandButton: true,
        ColumnVisibilityPicker: true,
        ExportLoadingOverlay: true,
        ShareLinkDialog: true,
        PurchaseRecordHistoryDialog: true,
        SortableHeader: true,
      },
    },
  })
  await flushPromises()
  await flushPromises()
}

async function clickCheckbox(index: number) {
  const cells = wrapper!.findAll('.n-data-table-td .row-index-cell')
  await cells[index]!.trigger('click')
  await flushPromises()
}

async function selectBothPlans() {
  await clickCheckbox(0)
  await clickCheckbox(1)
}

async function clickDialogButton(label: string) {
  const button = Array.from(document.body.querySelectorAll('.n-dialog button')).find((item) =>
    item.textContent?.includes(label),
  )
  if (!button) throw new Error(`未找到弹窗按钮「${label}」`)
  ;(button as HTMLButtonElement).click()
  await flushPromises()
}

function emitExport(key: string) {
  wrapper!.findComponent(ExportButton).vm.$emit('select', key)
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  URL.createObjectURL = vi.fn(() => 'blob:test')
  URL.revokeObjectURL = vi.fn()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  localStorage.clear()
})

describe('申购计划导出菜单', () => {
  it('批量操作收进「批量」下拉菜单，未勾选时菜单项禁用、勾选后可打开批量修改', async () => {
    await mountList([plan({ id: 1 }), plan({ id: 2, name: '断路器' })])

    const menu = wrapper!
      .findAllComponents(ActionMenuButton)
      .find((item) => String(item.props('label')).startsWith('批量'))
    expect(menu).toBeTruthy()
    expect(menu!.props('label')).toBe('批量（0）')
    const options = () =>
      menu!.props('options') as Array<{ key: string; label: string; disabled?: boolean }>
    expect(options().map((option) => option.label)).toEqual([
      '批量修改',
      '批量复制',
      '批量转为申购记录',
    ])
    expect(options().every((option) => option.disabled)).toBe(true)

    await selectBothPlans()
    expect(menu!.props('label')).toBe('批量（2）')
    expect(options().every((option) => !option.disabled)).toBe(true)

    menu!.vm.$emit('select', 'edit')
    await flushPromises()
    expect(document.body.textContent).toContain('批量修改申购计划')
  })

  it('批量复制调用复制接口并刷新当前列表', async () => {
    api.copyMaterials.mockResolvedValue([])
    await mountList([plan({ id: 1 }), plan({ id: 2, name: '断路器' })])
    await selectBothPlans()

    const menu = wrapper!
      .findAllComponents(ActionMenuButton)
      .find((item) => String(item.props('label')).startsWith('批量'))
    expect(menu).toBeTruthy()
    api.materials.mockClear()
    menu!.vm.$emit('select', 'copy')
    await flushPromises()
    await flushPromises()

    expect(api.copyMaterials).toHaveBeenCalledWith([1, 2], 'all')
    expect(api.materials).toHaveBeenCalledTimes(1)
  })

  it('详情弹窗支持复制当前申购计划并刷新列表', async () => {
    api.copyMaterials.mockResolvedValue([plan({ id: 2, name: '交流接触器_副本' })] as never)
    await mountList([plan({ id: 1, project_id: 1 })], '/procurement/materials?detail=1')

    const copyButton = wrapper!
      .findAllComponents(NButton)
      .find((item) => item.text().trim() === '复制')
    expect(copyButton).toBeTruthy()
    api.materials.mockClear()
    await copyButton!.trigger('click')
    await flushPromises()
    await flushPromises()

    expect(api.copyMaterials).toHaveBeenCalledWith([1], 1)
    expect(api.materials).toHaveBeenCalledTimes(1)
  })

  it('批量修改支持修改计划数量与清空物料编码', async () => {
    api.batchUpdateMaterials.mockResolvedValue([])
    await mountList([plan({ id: 1 }), plan({ id: 2, name: '断路器' })])
    await selectBothPlans()

    const menu = wrapper!
      .findAllComponents(ActionMenuButton)
      .find((item) => String(item.props('label')).startsWith('批量'))
    menu!.vm.$emit('select', 'edit')
    await flushPromises()

    const clickModalCheckbox = async (label: string) => {
      const checkbox = Array.from(document.body.querySelectorAll<HTMLElement>('.n-checkbox')).find(
        (item) => item.textContent?.includes(label),
      )
      expect(checkbox, `未找到复选框「${label}」`).toBeTruthy()
      checkbox!.click()
      await flushPromises()
    }
    await clickModalCheckbox('修改计划数量')
    await clickModalCheckbox('修改物料编码')

    const quantityInput = document.body.querySelector<HTMLInputElement>(
      'input[placeholder="请输入数量"]',
    )
    expect(quantityInput).toBeTruthy()
    quantityInput!.value = '15.5'
    quantityInput!.dispatchEvent(new Event('input'))
    await flushPromises()

    const saveButton = wrapper!
      .findAllComponents(NButton)
      .find((item) => item.text().startsWith('保存修改'))
    expect(saveButton).toBeTruthy()
    await saveButton!.trigger('click')
    await flushPromises()

    expect(api.batchUpdateMaterials).toHaveBeenCalledWith(
      {
        materials: [
          { id: 1, version: 3 },
          { id: 2, version: 3 },
        ],
        material_code: null,
        planned_qty: '15.5',
      },
      1,
    )
  })

  it('导出菜单按 查询结果 / 链接分享 / 申购评审表 / WMS 申购表 排序', async () => {
    await mountList([plan()])

    const options = wrapper!.findComponent(ExportButton).props('options') as Array<{
      key: string
      label: string
    }>
    expect(options.map((option) => option.key)).toEqual([
      'results',
      'share',
      'purchase-approval',
      'purchase-application',
    ])
    expect(options[3]?.label).toBe('导出 WMS 申购表（已选 0 条）')
    expect(options.some((option) => option.label.includes('采购申请表'))).toBe(false)
  })

  it('跨项目勾选导出 WMS 申购表时先弹窗确认，取消不导出、继续才导出', async () => {
    api.exportPurchaseApplication.mockResolvedValue(new Blob(['xlsx']))
    await mountList([
      plan({ id: 1, project_id: 1 }),
      plan({ id: 2, project_id: 2, name: '断路器' }),
    ])
    await selectBothPlans()

    emitExport('purchase-application')
    await flushPromises()

    expect(document.body.textContent).toContain('跨项目导出')
    expect(document.body.textContent).toContain('一期项目')
    expect(document.body.textContent).toContain('二期项目')
    expect(api.exportPurchaseApplication).not.toHaveBeenCalled()

    await clickDialogButton('取消')
    expect(api.exportPurchaseApplication).not.toHaveBeenCalled()

    emitExport('purchase-application')
    await flushPromises()
    await clickDialogButton('继续导出')
    expect(api.exportPurchaseApplication).toHaveBeenCalledWith([1, 2])
  })

  it('同项目勾选导出 WMS 申购表不弹跨项目确认', async () => {
    api.exportPurchaseApplication.mockResolvedValue(new Blob(['xlsx']))
    await mountList([
      plan({ id: 1, project_id: 1 }),
      plan({ id: 2, project_id: 1, name: '断路器' }),
    ])
    await selectBothPlans()

    emitExport('purchase-application')
    await flushPromises()

    expect(document.body.textContent).not.toContain('跨项目导出')
    expect(api.exportPurchaseApplication).toHaveBeenCalledWith([1, 2])
  })

  it('列表与详情弹窗「更多信息」均显示所属项目', async () => {
    await mountList([plan({ id: 1, project_id: 1 })], '/procurement/materials?detail=1')

    expect(wrapper!.text()).toContain('一期项目')

    const infoTab = Array.from(document.body.querySelectorAll<HTMLElement>('.n-tabs-tab')).find(
      (item) => item.textContent?.trim() === '更多信息',
    )
    infoTab!.click()
    await flushPromises()

    const projectItem = Array.from(
      document.body.querySelectorAll<HTMLElement>('[data-detail-modal] .n-form-item'),
    ).find((item) => item.querySelector('.n-form-item-label__text')?.textContent?.trim() === '项目')
    expect(projectItem?.textContent).toContain('一期项目')
  })

  it('详情弹窗可修改计划所属项目并随保存提交 project_id', async () => {
    api.updateMaterial.mockResolvedValue(plan({ project_id: 2 }) as never)
    await mountList([plan({ id: 1, project_id: 1 })], '/procurement/materials?detail=1')

    const infoTab = Array.from(document.body.querySelectorAll<HTMLElement>('.n-tabs-tab')).find(
      (item) => item.textContent?.trim() === '更多信息',
    )
    infoTab!.click()
    await flushPromises()

    const projectSelect = wrapper!
      .findAllComponents(NSelect)
      .find((item) => item.props('placeholder') === '选择项目')
    expect(projectSelect).toBeTruthy()
    projectSelect!.vm.$emit('update:value', 2)
    await flushPromises()

    const saveButton = wrapper!
      .findAllComponents(NButton)
      .find((item) => item.text().trim().startsWith('保存'))
    expect(saveButton).toBeTruthy()
    await saveButton!.trigger('click')
    await flushPromises()

    expect(api.updateMaterial).toHaveBeenCalledTimes(1)
    const [id, payload, projectId] = api.updateMaterial.mock.calls[0]!
    expect(id).toBe(1)
    expect(payload).toMatchObject({ project_id: 2, version: 3 })
    expect(projectId).toBe(1)
  })
})
