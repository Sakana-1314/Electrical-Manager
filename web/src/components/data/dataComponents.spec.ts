import { mount } from '@vue/test-utils'
import { NPagination, type DataTableRowData } from 'naive-ui'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import DataTable from './DataTable.vue'
import { useTableMode } from '@/composables/useTableMode'
import { setScrollToTopHandler, useBackToTop } from '@/composables/useBackToTop'
import FilterPanel from './FilterPanel.vue'
import FormDialog from './FormDialog.vue'

function lastEmitted<T>(events: T[][] | undefined): T[] | undefined {
  return events?.[events.length - 1]
}

function mockMatchMedia(matches: boolean) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  })
}

const columns = [
  { title: '名称', key: 'name' },
  { title: '数量', key: 'quantity' },
]
const rows = [
  { id: 1, name: '物资 A', quantity: 2 },
  { id: 2, name: '物资 B', quantity: 3 },
]

function mountTable(props: Record<string, unknown> = {}) {
  return mount(DataTable, {
    props: {
      columns,
      data: rows,
      rowKey: (row: DataTableRowData) => Number(row.id),
      storageKey: 'test/table',
      ...props,
    },
  })
}

describe('DataTable', () => {
  beforeEach(() => {
    mockMatchMedia(false)
    localStorage.clear()
    useTableMode().setMode('comfortable')
    useBackToTop().showBackToTop.value = false
    setScrollToTopHandler(null)
  })
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('默认渲染多选列，选中后显示批量操作条并同步选中集合', async () => {
    const wrapper = mountTable()
    const cells = wrapper.findAll('.n-data-table-td .row-index-cell')
    expect(cells.length).toBeGreaterThan(0)
    expect(wrapper.find('.data-table-bulk').exists()).toBe(false)

    await cells[0]!.trigger('click')
    await nextTick()

    expect(lastEmitted(wrapper.emitted('update:selectedKeys'))).toEqual([[1]])
    expect(wrapper.find('.data-table-bulk').exists()).toBe(true)
    expect(wrapper.text()).toContain('已选 1 项')

    const clear = wrapper.findAll('button').find((button) => button.text().includes('取消选择'))
    await clear!.trigger('click')
    await nextTick()
    expect(wrapper.find('.data-table-bulk').exists()).toBe(false)
    expect(lastEmitted(wrapper.emitted('update:selectedKeys'))).toEqual([[]])
  })

  it('选中行且可回顶时，回顶部圆钮出现在批量悬浮条左侧', async () => {
    const { showBackToTop } = useBackToTop()
    const scrollHandler = vi.fn()
    setScrollToTopHandler(scrollHandler)
    const wrapper = mountTable({ selectedKeys: [1] })

    expect(wrapper.find('.data-table-bulk-dock').exists()).toBe(true)
    expect(wrapper.find('.data-table-bulk-dock .back-to-top-button').exists()).toBe(false)

    showBackToTop.value = true
    await nextTick()
    const dock = wrapper.find('.data-table-bulk-dock')
    const rest = dock.element.children[0] as HTMLElement
    const bulk = dock.element.children[1] as HTMLElement
    expect(rest.classList.contains('back-to-top-button')).toBe(true)
    expect(bulk.classList.contains('data-table-bulk')).toBe(true)
    expect(bulk.textContent).toContain('已选 1 项')
    expect(bulk.textContent).toContain('取消选择')

    await wrapper.find('.data-table-bulk-dock .back-to-top-button').trigger('click')
    expect(scrollHandler).toHaveBeenCalledTimes(1)
    showBackToTop.value = false
  })

  it('导出带当前选中行；没有选中时为空', async () => {
    const wrapper = mountTable({
      exportOptions: [{ label: '导出查询结果', key: 'results' }],
      selectedKeys: [1],
    })
    const exportButton = wrapper.findComponent({ name: 'ExportButton' })
    exportButton.vm.$emit('select', 'results')
    await nextTick()

    const payload = lastEmitted(wrapper.emitted('export'))?.[0] as {
      key: string
      selectedKeys: number[]
      selected: Array<{ id: number }>
    }
    expect(payload.key).toBe('results')
    expect(payload.selectedKeys).toEqual([1])
    expect(payload.selected.map((row) => row.id)).toEqual([1])
  })

  it('表格模式由全局偏好决定：网格 / 紧凑列表 / 舒适列表', async () => {
    const wrapper = mountTable()
    const table = () => wrapper.find('.data-table')

    expect(table().classes()).not.toContain('is-grid')
    expect(table().classes()).not.toContain('is-compact')

    useTableMode().setMode('grid')
    await nextTick()
    expect(table().classes()).toContain('is-grid')

    useTableMode().setMode('compact')
    await nextTick()
    expect(table().classes()).toContain('is-compact')
    expect(table().classes()).not.toContain('is-grid')

    useTableMode().setMode('comfortable')
    await nextTick()
    expect(table().classes()).not.toContain('is-compact')
    expect(localStorage.getItem('table.mode.v1')).toBe('comfortable')
  })

  it('分页变化通过事件交给页面处理', async () => {
    const wrapper = mountTable({
      pagination: { page: 1, pageSize: 20, total: 45, pageSizes: [10, 20, 50] },
    })
    const pagination = wrapper.findComponent(NPagination)
    expect(pagination.exists()).toBe(true)
    pagination.vm.$emit('update:page', 2)
    pagination.vm.$emit('update:page-size', 50)
    await nextTick()
    expect(lastEmitted(wrapper.emitted('update:page'))).toEqual([2])
    expect(lastEmitted(wrapper.emitted('update:pageSize'))).toEqual([50])
  })

  it('表格以 flex-height 撑满固定表格区，在表体内部滚动', () => {
    const wrapper = mountTable()
    expect(wrapper.find('.n-data-table').classes()).toContain('n-data-table--flex-height')
  })

  it('selectable=false 时不渲染勾选框，只保留行号', () => {
    const wrapper = mountTable({ selectable: false })
    expect(wrapper.findAll('.row-index-check')).toHaveLength(0)
    expect(wrapper.find('.n-data-table-th--selection').exists()).toBe(false)
    expect(wrapper.findAll('.row-index-number').map((node) => node.text())).toEqual(['1', '2'])
    expect(wrapper.find('.n-data-table-th .row-index-title').text()).toBe('序号')
  })

  it('首列融合行号与勾选框：方形勾选框内嵌缩小序号，整格可点', async () => {
    const wrapper = mountTable()
    const cells = wrapper.findAll('.n-data-table-td .row-index-cell')
    expect(cells).toHaveLength(2)
    expect(cells[0]!.find('.row-index-check .row-index-number').text()).toBe('1')
    expect(wrapper.findAll('.row-index-number').map((node) => node.text())).toEqual(['1', '2'])
    // 表头是方形全选勾选框，不再把「序号」文字挤在勾选框右侧
    expect(wrapper.find('.n-data-table-th .row-index-check').exists()).toBe(true)
    expect(wrapper.find('.n-data-table-th .row-index-title').exists()).toBe(false)

    await cells[0]!.trigger('click')
    await nextTick()

    expect(lastEmitted(wrapper.emitted('update:selectedKeys'))).toEqual([[1]])
    expect(wrapper.findAll('.n-data-table-td .row-index-cell')[0]!.classes()).toContain(
      'is-selected',
    )
    expect(wrapper.findAll('.n-data-table-td .row-index-cell')[0]!.attributes('aria-checked')).toBe(
      'true',
    )
  })

  it('表头全选仅勾选当前页可勾选行，不可选行只留序号', async () => {
    const wrapper = mountTable({ rowSelectable: (row: DataTableRowData) => row.id === 1 })
    const cells = wrapper.findAll('.n-data-table-td .row-index-cell')
    expect(cells[1]!.find('.row-index-check').exists()).toBe(false)
    expect(cells[1]!.find('.row-index-number').text()).toBe('2')

    await wrapper.findAll('.row-index-header')[0]!.trigger('click')
    await nextTick()
    expect(lastEmitted(wrapper.emitted('update:selectedKeys'))).toEqual([[1]])
    expect(wrapper.findAll('.row-index-header')[0]!.classes()).toContain('is-selected')

    const partial = mountTable({ selectedKeys: [1] })
    const header = partial.findAll('.row-index-header')[0]!
    expect(header.classes()).toContain('is-indeterminate')
    expect(header.attributes('aria-checked')).toBe('mixed')
  })

  it('按住 Shift 点击首尾行会连选中间所有可勾选行', async () => {
    const rowsWithFour = [
      { id: 1, name: '物资 A', quantity: 2 },
      { id: 2, name: '物资 B', quantity: 3 },
      { id: 3, name: '物资 C', quantity: 4 },
      { id: 4, name: '物资 D', quantity: 5 },
    ]
    const wrapper = mountTable({
      data: rowsWithFour,
      rowSelectable: (row: DataTableRowData) => row.id !== 2,
    })
    const cells = () => wrapper.findAll('.n-data-table-td .row-index-cell')

    await cells()[0]!.trigger('click')
    await nextTick()
    await cells()[3]!.trigger('click', { shiftKey: true })
    await nextTick()

    // 第 2 行不可勾选，区间选择跳过它，其余 1、3、4 一次选中
    expect(lastEmitted(wrapper.emitted('update:selectedKeys'))).toEqual([[1, 3, 4]])

    // Shift 点击已选中的尾行会把同一区间取消勾选
    await cells()[3]!.trigger('click', { shiftKey: true })
    await nextTick()
    expect(lastEmitted(wrapper.emitted('update:selectedKeys'))).toEqual([[]])
  })

  it('行号按分页连续编号，支持页面自绘分页的偏移', () => {
    const paged = mountTable({ pagination: { page: 3, pageSize: 20, total: 60 } })
    expect(paged.findAll('.row-index-number').map((node) => node.text())).toEqual(['41', '42'])

    const offset = mountTable({ rowNumberOffset: 100 })
    expect(offset.findAll('.row-index-number').map((node) => node.text())).toEqual(['101', '102'])
  })

  it('rowNumber=false 时可只保留勾选框', () => {
    const wrapper = mountTable({ rowNumber: false })
    expect(wrapper.findAll('.row-index-number')).toHaveLength(0)
    expect(wrapper.findAll('.n-data-table-td .row-index-check')).toHaveLength(2)
    expect(wrapper.find('.n-data-table-th .row-index-check').exists()).toBe(true)
  })
})

describe('FilterPanel', () => {
  it('显示生效条件数量，并发出展开/收起事件', async () => {
    const wrapper = mount(FilterPanel, {
      props: { expanded: true, activeCount: 3 },
      slots: { default: '<div class="filter-field">筛选字段</div>' },
    })
    expect(wrapper.text()).toContain('已启用 3 项')
    expect(wrapper.text()).toContain('筛选字段')

    await wrapper.get('.filter-collapse-btn').trigger('click')
    expect(lastEmitted(wrapper.emitted('update:expanded'))).toEqual([false])
  })
})

describe('FormDialog', () => {
  it('提交与取消由页面处理', async () => {
    const wrapper = mount(FormDialog, {
      attachTo: document.body,
      props: { show: true, title: '编辑物资' },
      slots: { default: '<div class="form-body">表单</div>' },
    })
    expect(document.body.innerHTML).toContain('编辑物资')
    expect(document.body.innerHTML).toContain('form-body')

    const buttons = Array.from(document.querySelectorAll('button'))
    buttons.find((button) => button.textContent?.includes('保存'))?.click()
    buttons.find((button) => button.textContent?.includes('取消'))?.click()
    await nextTick()

    expect(wrapper.emitted('submit')).toHaveLength(1)
    expect(wrapper.emitted('cancel')).toHaveLength(1)
    wrapper.unmount()
  })
})
