/**
 * 申购计划详情弹窗「查历史」的回归守卫。
 *
 * 历史申购记录过去点开时会 `router.push` 到申购记录页：当前计划弹窗被停用，正在填写的
 * 计划内容与会话内的历史查询条件都会丢。现在改为在本页上层叠加申购记录详情弹窗，
 * 这里按用户路径跑一遍：打开计划详情 → 查历史 → 点一条记录 → 断言弹窗就地打开且不跳页。
 */
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import * as naiveUi from 'naive-ui'
import { NButton, NDialogProvider, NMessageProvider } from 'naive-ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { defineComponent, h, ref } from 'vue'
import type { PurchaseMaterial, PurchaseRecord } from '@/api/generated'
import { procurementApi } from '@/api/procurement'
import PurchasePlanDetailModal from '@/components/PurchasePlanDetailModal.vue'
import PurchaseRecordDetailModal from '@/components/PurchaseRecordDetailModal.vue'
import PurchaseRecordHistoryDialog from '@/components/PurchaseRecordHistoryDialog.vue'
import { useAuthStore } from '@/stores/auth'

vi.mock('@/api/procurement', () => ({
  procurementApi: {
    records: vi.fn(),
    materialCodeExists: vi.fn(),
    updateMaterial: vi.fn(),
    createMaterial: vi.fn(),
    deleteMaterial: vi.fn(),
    movePlanToRecord: vi.fn(),
    updateRecord: vi.fn(),
    deleteRecord: vi.fn(),
    restoreRecordToPlan: vi.fn(),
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

const plan = (): PurchaseMaterial =>
  ({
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
    subitem_no: '',
    remark: '',
    status: '正常',
    images: [],
    created_at: '2026-09-25T01:00:00Z',
    updated_at: '2026-09-25T02:00:00Z',
    version: 3,
  }) as PurchaseMaterial

const record = (): PurchaseRecord =>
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
  }) as PurchaseRecord

let wrapper: VueWrapper | null = null

async function mountPlanDetail(): Promise<Router> {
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
  await router.push('/procurement/materials')
  await router.isReady()

  const show = ref(true)
  const Host = defineComponent({
    render: () =>
      h(NDialogProvider, null, {
        default: () =>
          h(NMessageProvider, null, {
            default: () =>
              h(PurchasePlanDetailModal, {
                show: show.value,
                plan: plan(),
                'onUpdate:show': (value: boolean) => {
                  show.value = value
                },
              }),
          }),
      }),
  })
  wrapper = mount(Host, {
    attachTo: document.body,
    global: {
      plugins: [router],
      components: naiveComponents,
      stubs: {
        ImageUploader: true,
        MaterialCodeSelector: true,
        QuantityInput: true,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return router
}

async function clickButton(label: string) {
  const button = wrapper!.findAllComponents(NButton).find((item) => item.text().trim() === label)
  if (!button) throw new Error(`按钮「${label}」不存在`)
  await button.trigger('click')
  await flushPromises()
}

async function clickFirstHistoryRow() {
  const row = document.body.querySelector<HTMLElement>(
    '.purchase-record-history-modal .n-data-table-tbody .n-data-table-tr',
  )
  if (!row) throw new Error('历史记录弹窗里没有可点击的记录行')
  row.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
  row.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  await flushPromises()
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  api.records.mockResolvedValue({ items: [record()], page: 1, page_size: 10, total: 1 } as never)
  api.materialCodeExists.mockResolvedValue({ exists: true } as never)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
  localStorage.clear()
})

describe('申购计划详情弹窗内查历史', () => {
  it('点开历史记录时在本页叠加记录详情弹窗，不跳转到申购记录页', async () => {
    const router = await mountPlanDetail()

    await clickButton('查历史')
    expect(wrapper?.findComponent(PurchaseRecordHistoryDialog).props('show')).toBe(true)
    expect(api.records).toHaveBeenCalled()

    await clickFirstHistoryRow()

    const detail = wrapper?.findComponent(PurchaseRecordDetailModal)
    expect(detail?.props('show')).toBe(true)
    expect(detail?.props('record')).toMatchObject({ line_id: 7 })
    // 历史弹窗保持打开：关掉记录详情还能继续看历史
    expect(wrapper?.findComponent(PurchaseRecordHistoryDialog).props('show')).toBe(true)
    // 关键回归：不再把用户带到申购记录页
    expect(router.currentRoute.value.name).toBe('purchase-materials')
    expect(router.currentRoute.value.query.detail).toBeUndefined()
  })

  it('关闭记录详情后仍停留在历史记录弹窗与计划弹窗', async () => {
    await mountPlanDetail()

    await clickButton('查历史')
    await clickFirstHistoryRow()
    wrapper?.findComponent(PurchaseRecordDetailModal)?.vm.$emit('update:show', false)
    await flushPromises()

    expect(wrapper?.findComponent(PurchaseRecordDetailModal).props('show')).toBe(false)
    expect(wrapper?.findComponent(PurchaseRecordHistoryDialog).props('show')).toBe(true)
    expect(wrapper?.findComponent(PurchasePlanDetailModal).props('show')).toBe(true)
  })
})
