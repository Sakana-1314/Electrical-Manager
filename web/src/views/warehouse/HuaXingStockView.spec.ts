import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import * as naiveUi from 'naive-ui'
import { NDataTable, NDatePicker, NDialogProvider, NMessageProvider } from 'naive-ui'
import { createPinia } from 'pinia'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import type { HuaXingInventory } from '@/api/generated'
import { huaXingInventoryApi } from '@/api/huaXingInventory'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import DataTable from '@/components/data/DataTable.vue'
import ExportButton from '@/components/ExportButton.vue'
import { downloadBlob } from '@/utils/download'
import HuaXingStockView from './HuaXingStockView.vue'

vi.mock('@/utils/download', () => ({
  downloadBlob: vi.fn(),
}))

vi.mock('@/api/huaXingInventory', () => ({
  huaXingInventoryApi: {
    list: vi.fn(),
    filterOptions: vi.fn(),
    lastImport: vi.fn(),
    import: vi.fn(),
    importJob: vi.fn(),
    exportBatchQuery: vi.fn(),
  },
}))

const api = vi.mocked(huaXingInventoryApi)

/** 单测未启用 unplugin-vue-components，模板里的 n-* 需要显式注册。 */
const naiveComponents = Object.fromEntries(
  Object.entries(naiveUi).filter(([name, value]) => /^N[A-Z]/.test(name) && value !== null),
) as Record<string, never>

/** 东八区偏移：日期选择器给的是北京时间当天零点的时间戳。 */
const SHANGHAI_OFFSET = 8 * 60 * 60 * 1000

const row: HuaXingInventory = {
  id: 1,
  first_inbound_date: '2023-05-01',
  warehouse: 'P05综合仓',
  material_code: 'L012-05048',
  name: '内丝三通',
  model_spec: 'DN15',
  quantity: '25',
  unit_name: '个',
  purchaser: '吴冰',
  purchase_department: '生产调度中心',
  subitem_no_name: '201-冶炼主厂房',
}

const rowWithoutCode: HuaXingInventory = {
  ...row,
  id: 2,
  material_code: null,
  name: '临时物资',
}

const Host = defineComponent({
  render: () =>
    h(NDialogProvider, null, {
      default: () => h(NMessageProvider, null, { default: () => h(HuaXingStockView) }),
    }),
})

let wrapper: VueWrapper | null = null
let router: Router

async function mountView(path = '/warehouse/hua-xing-stock'): Promise<void> {
  api.list.mockResolvedValue({ items: [row, rowWithoutCode], page: 1, page_size: 20, total: 2 })
  api.filterOptions.mockResolvedValue({
    purchase_departments: ['生产调度中心'],
    purchasers: ['吴冰'],
  })
  api.lastImport.mockResolvedValue({ last_import_at: '2026-09-01T02:00:00Z' })
  localStorage.setItem(
    'auth_user',
    JSON.stringify({
      id: 7,
      username: 'tester',
      permissions: ['warehouse:read', 'warehouse:write'],
    }),
  )
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/warehouse/hua-xing-stock', name: 'hua-xing-stock', component: { template: '' } },
    ],
  })
  await router.push(path)
  await router.isReady()
  wrapper = mount(Host, {
    attachTo: document.body,
    global: {
      plugins: [createPinia(), router],
      // 单测环境未启用 unplugin-vue-components，需显式注册模板里的 n-* 组件。
      components: { ...naiveComponents },
    },
  })
  await flushPromises()
}

/** 最近一次列表查询参数。 */
function lastListParams(): Record<string, unknown> {
  const calls = api.list.mock.calls
  return (calls[calls.length - 1]?.[0] ?? {}) as Record<string, unknown>
}

/** 按可见文字点按钮。 */
async function clickButton(text: string): Promise<void> {
  const button = [...(wrapper?.element.querySelectorAll('button') ?? [])].find((item) =>
    item.textContent?.trim().includes(text),
  )
  if (!button) throw new Error(`找不到按钮：${text}`)
  button.click()
  await flushPromises()
}

type DateParts = [number, number, number]

/** 模拟日期区间选择：未选的那一端按 naive-ui 的口径传 null。 */
async function pickInboundRange(start: DateParts | null, end: DateParts | null): Promise<void> {
  const picker = wrapper?.findComponent(NDatePicker)
  if (!picker) throw new Error('找不到日期选择器')
  const toTimestamp = (value: DateParts | null) =>
    value ? Date.UTC(value[0], value[1] - 1, value[2]) - SHANGHAI_OFFSET : null
  await picker.vm.$emit('update:value', [toTimestamp(start), toTimestamp(end)])
  await flushPromises()
}

/** 表格当前展示的列 key。 */
function tableColumnKeys(): string[] {
  const table = wrapper?.findComponent(NDataTable)
  if (!table) throw new Error('找不到数据表格')
  const columns = table.props('columns') as { key?: string }[]
  return columns.map((column) => column.key ?? '')
}

/** 点击表格第 index 行（整行点击会先经过 mousedown 守卫）。 */
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  localStorage.clear()
})

describe('HuaXingStockView', () => {
  it('按首次入库日期区间查询时把两端折算成上海日期传给接口', async () => {
    await mountView()

    await pickInboundRange([2023, 5, 1], [2023, 6, 30])
    await clickButton('查询')

    expect(lastListParams()).toMatchObject({ date_from: '2023-05-01', date_to: '2023-06-30' })
    expect(router.currentRoute.value.query).toMatchObject({
      date_from: '2023-05-01',
      date_to: '2023-06-30',
    })
  })

  it('从 URL 恢复筛选条件与分页', async () => {
    await mountView(
      '/warehouse/hua-xing-stock?material_code=L012-05048&name=内丝&purchase_department=生产调度中心%7C设备管理部&purchaser=吴冰&date_from=2023-05-01&date_to=2023-06-30&page=2&page_size=50',
    )

    expect(lastListParams()).toMatchObject({
      material_code: 'L012-05048',
      name: '内丝',
      purchase_department: '生产调度中心|设备管理部',
      purchaser: '吴冰',
      date_from: '2023-05-01',
      date_to: '2023-06-30',
      page: 2,
      page_size: 50,
    })
  })

  it('未选日期时不传区间参数；只填一端时只传对应那一端', async () => {
    await mountView()

    await clickButton('查询')
    expect(lastListParams().date_from).toBeUndefined()
    expect(lastListParams().date_to).toBeUndefined()

    await pickInboundRange([2024, 1, 1], null)
    await clickButton('查询')
    expect(lastListParams().date_from).toBe('2024-01-01')
    expect(lastListParams().date_to).toBeUndefined()

    await pickInboundRange(null, [2024, 12, 31])
    await clickButton('查询')
    expect(lastListParams().date_from).toBeUndefined()
    expect(lastListParams().date_to).toBe('2024-12-31')
  })

  it('重置后区间筛选与「已启用」计数一起清空', async () => {
    await mountView()

    await pickInboundRange([2023, 5, 1], [2023, 6, 30])
    expect(wrapper?.text()).toContain('已启用 1 项')

    await clickButton('重置')

    expect(wrapper?.text()).not.toContain('已启用')
    expect(lastListParams().date_from).toBeUndefined()
    expect(lastListParams().date_to).toBeUndefined()
  })

  it('字段选择只保留勾选的列，默认展示全部 10 列', async () => {
    await mountView()

    expect(tableColumnKeys()).toHaveLength(10)

    const picker = wrapper?.findComponent(ColumnVisibilityPicker)
    if (!picker) throw new Error('找不到字段选择控件')
    await picker.vm.$emit('update:value', ['name', 'quantity'])
    await flushPromises()

    expect(tableColumnKeys()).toEqual(['name', 'quantity'])
  })

  it('勾选行后导出批量查询表，只提交勾选行的 id', async () => {
    await mountView()
    const exportButton = wrapper?.findComponent(ExportButton)
    const table = wrapper?.findComponent(DataTable) as unknown as VueWrapper | undefined
    if (!exportButton || !table) throw new Error('找不到导出按钮或数据表格')

    const option = () => {
      const options = exportButton.props('options') as { label: string; disabled?: boolean }[]
      return options[0]
    }
    expect(option().label).toBe('导出批量查询表（已选 0 条）')
    expect(option().disabled).toBe(true)

    table.vm.$emit('update:selectedKeys', [1])
    await flushPromises()
    expect(option().label).toBe('导出批量查询表（已选 1 条）')
    expect(option().disabled).toBe(false)

    const blob = new Blob(['xlsx'])
    api.exportBatchQuery.mockResolvedValue(blob)
    exportButton.vm.$emit('select', 'batch-query')
    await flushPromises()

    expect(api.exportBatchQuery).toHaveBeenCalledWith([1])
    expect(downloadBlob).toHaveBeenCalledTimes(1)
    const [content, filename] = vi.mocked(downloadBlob).mock.calls[0]
    expect(content).toBe(blob)
    expect(filename).toMatch(/^批量查询表_\d{8}\.xlsx$/)
  })

  it('未勾选任何行时导出选项保持禁用', async () => {
    await mountView()
    const exportButton = wrapper?.findComponent(ExportButton)
    const table = wrapper?.findComponent(DataTable) as unknown as VueWrapper | undefined
    if (!exportButton || !table) throw new Error('找不到导出按钮或数据表格')

    table.vm.$emit('update:selectedKeys', [1])
    await flushPromises()
    table.vm.$emit('update:selectedKeys', [])
    await flushPromises()

    const options = exportButton.props('options') as { disabled?: boolean }[]
    expect(options[0].disabled).toBe(true)
    expect(api.exportBatchQuery).not.toHaveBeenCalled()
  })

  it('折叠开关切换筛选网格的 is-collapsed（可见数量由全局样式按断点决定）', async () => {
    await mountView()

    const grid = () => wrapper?.element.querySelector('.filter-grid')
    expect(grid()?.classList.contains('is-collapsed')).toBe(true)

    await clickButton('更多筛选')
    expect(grid()?.classList.contains('is-collapsed')).toBe(false)

    await clickButton('收起筛选')
    expect(grid()?.classList.contains('is-collapsed')).toBe(true)
  })
})
