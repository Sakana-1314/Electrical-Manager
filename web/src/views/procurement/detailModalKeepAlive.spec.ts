/**
 * keep-alive 旧实例不得重复打开详情弹窗的回归守卫。
 *
 * 关闭标签页 / 淘汰标签时缓存键会变，旧键的组件实例仍留在 keep-alive 缓存里，
 * 它的路由 watcher 仍会响应全局导航。若 watcher 只看 route.name 不判断实例是否激活，
 * 点击一次列表行会在旧实例里再查一次详情并叠出第二份弹窗。
 *
 * 这里模拟「关闭标签 → 用新缓存键重新打开 → 点击行」，断言只出现一份弹窗、
 * 不会按 id 回查接口（旧实例没有响应）。
 */
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import * as naiveUi from 'naive-ui'
import { NDialogProvider, NMessageProvider } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { defineComponent, h, KeepAlive, nextTick, ref } from 'vue'
import type { PurchaseMaterial, PurchaseRecord } from '@/api/generated'
import { procurementApi } from '@/api/procurement'
import { useAuthStore } from '@/stores/auth'
import FormSurface from '@/components/FormSurface.vue'
import PurchaseMaterialsView from './PurchaseMaterialsView.vue'
import PurchaseRequestsView from './PurchaseRequestsView.vue'

vi.mock('@/api/procurement', () => ({
  procurementApi: {
    materials: vi.fn(),
    material: vi.fn(),
    materialFilterOptions: vi.fn(),
    materialCodeExists: vi.fn(),
    records: vi.fn(),
    record: vi.fn(),
    recordFilterOptions: vi.fn(),
  },
}))

const api = vi.mocked(procurementApi)

// jsdom 缺少 NDataTable 依赖的观测 API。
class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}

globalThis.ResizeObserver = ResizeObserverStub as unknown as typeof ResizeObserver

/** 单测未启用 unplugin-vue-components，模板里的 n-* 需要显式注册。 */
const naiveComponents = Object.fromEntries(
  Object.entries(naiveUi).filter(([name, value]) => /^N[A-Z]/.test(name) && value !== null),
) as Record<string, never>

const plan = (overrides: Partial<PurchaseMaterial> = {}): PurchaseMaterial =>
  ({
    id: 1,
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
    subitem_no: '',
    remark: '',
    status: '待申购',
    images: [],
    created_at: '2026-09-25T01:00:00Z',
    updated_at: '2026-09-25T02:00:00Z',
    version: 3,
    ...overrides,
  }) as PurchaseMaterial

const record = (overrides: Partial<PurchaseRecord> = {}): PurchaseRecord =>
  ({
    line_id: 7,
    purchase_request_id: 5,
    plan_date: '2026-09-25',
    purchase_order_no: 'SG20260925001',
    trace_no: '',
    contract_no: '',
    vessel_no: '',
    consolidation_date: null,
    consolidation_port: '',
    sailing_date: null,
    contract_sign_date: null,
    purchase_date: '2026-09-26',
    status: '已申购',
    material_code: 'E011-00237',
    category: '备品备件',
    demand_department: '检修维护部电气自动化车间',
    material_name: '交流接触器',
    model_spec: 'CJX2-2510 AC220V',
    unit_name: '个',
    purchase_qty: '12',
    actual_demand_person: '李建军',
    purchase_responsible: '吴德海',
    salesperson: '张三',
    subitem_no: '',
    usage: '启停控制回路',
    plan_remark: '',
    record_remark: '',
    images: [],
    created_at: '2026-09-26T01:00:00Z',
    updated_at: '2026-09-26T02:00:00Z',
    version: 2,
    ...overrides,
  }) as PurchaseRecord

const PLAN_FILTER_OPTIONS = {
  actual_demand_persons: [],
  purchase_responsibles: [],
  subitem_nos: [],
  categories: [],
  demand_departments: [],
  usages: [],
  statuses: [],
  salespersons: [],
}

const RECORD_FILTER_OPTIONS = {
  categories: [],
  demand_departments: [],
  actual_demand_persons: [],
  purchase_responsibles: [],
  salespersons: [],
  statuses: [],
  subitem_nos: [],
  usages: [],
}

let wrapper: VueWrapper | null = null

interface KeptAliveHandle {
  router: Router
  hide: (hidden: boolean) => Promise<void>
  setCacheKey: (key: string) => Promise<void>
}

async function mountKeptAlive(view: unknown, path: string): Promise<KeptAliveHandle> {
  useAuthStore().user = {
    id: 7,
    username: 'tester',
    permissions: ['purchase:read', 'purchase:write'],
  } as never
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/procurement/materials', name: 'purchase-materials', component: { template: '' } },
      { path: '/procurement/records', name: 'purchase-records', component: { template: '' } },
    ],
  })
  await router.push(path)
  await router.isReady()

  const visible = ref(true)
  const cacheKey = ref('a')
  const Harness = defineComponent({
    setup() {
      return () =>
        h(NDialogProvider, null, {
          default: () =>
            h(NMessageProvider, null, {
              default: () =>
                h(
                  KeepAlive,
                  { max: 8 },
                  {
                    default: () =>
                      visible.value
                        ? h(view as never, { key: cacheKey.value })
                        : h('div', '其它页面'),
                  },
                ),
            }),
        })
    },
  })
  wrapper = mount(Harness, {
    attachTo: document.body,
    global: {
      plugins: [router],
      components: naiveComponents,
      stubs: {
        ImageUploader: true,
        MaterialCodeSelector: true,
        MaterialSelector: true,
        QuantityInput: true,
        ImageThumbnails: true,
        ExportButton: true,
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
  return {
    router,
    async hide(hidden: boolean) {
      visible.value = !hidden
      await nextTick()
      await flushPromises()
    },
    async setCacheKey(key: string) {
      cacheKey.value = key
      await nextTick()
      await flushPromises()
    },
  }
}

function visibleDetailSurfaceCount(): number {
  return wrapper!.findAllComponents(FormSurface).filter((item) => item.props('show') === true)
    .length
}

async function clickFirstRow() {
  const row = document.body.querySelector<HTMLElement>('.n-data-table-tbody .n-data-table-tr')
  expect(row).not.toBeNull()
  row!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
  row!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  await flushPromises()
  await flushPromises()
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  api.materials.mockResolvedValue({
    items: [plan()],
    page: 1,
    page_size: 20,
    total: 1,
  } as never)
  api.materialFilterOptions.mockResolvedValue(PLAN_FILTER_OPTIONS as never)
  api.material.mockResolvedValue(plan() as never)
  api.materialCodeExists.mockResolvedValue({ exists: true } as never)
  api.records.mockResolvedValue({
    items: [record()],
    page: 1,
    page_size: 20,
    total: 1,
  } as never)
  api.recordFilterOptions.mockResolvedValue(RECORD_FILTER_OPTIONS as never)
  api.record.mockResolvedValue(record() as never)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  localStorage.clear()
})

describe('keep-alive 旧缓存实例不重复弹出详情弹窗', () => {
  it('申购计划：关闭标签后重新打开，点击一行只弹一个详情弹窗', async () => {
    const handle = await mountKeptAlive(PurchaseMaterialsView, '/procurement/materials')
    // 模拟关闭标签（旧实例留在 keep-alive 缓存）
    await handle.hide(true)
    // 重新打开：缓存键 +1，新实例挂载，旧实例仍在缓存中
    await handle.setCacheKey('b')
    await handle.hide(false)

    await clickFirstRow()

    expect(visibleDetailSurfaceCount()).toBe(1)
    // 新实例直接用列表行数据打开详情，不该再按 id 回查（旧实例若响应会多发一次请求）
    expect(api.material).not.toHaveBeenCalled()
  })

  it('申购记录：关闭标签后重新打开，点击一行只弹一个详情弹窗', async () => {
    const handle = await mountKeptAlive(PurchaseRequestsView, '/procurement/records')
    await handle.hide(true)
    await handle.setCacheKey('b')
    await handle.hide(false)

    await clickFirstRow()

    expect(visibleDetailSurfaceCount()).toBe(1)
    expect(api.record).not.toHaveBeenCalled()
  })

  it('申购计划：旧缓存实例不响应 ?create=1 快捷入口', async () => {
    const handle = await mountKeptAlive(PurchaseMaterialsView, '/procurement/materials')
    await handle.hide(true)
    await handle.setCacheKey('b')
    await handle.hide(false)

    await handle.router.replace({ name: 'purchase-materials', query: { create: '1' } })
    await flushPromises()
    await flushPromises()

    expect(visibleDetailSurfaceCount()).toBe(1)
    expect(document.body.textContent).toContain('新建申购计划')
  })
})
