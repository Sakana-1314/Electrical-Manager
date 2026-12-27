<script setup lang="ts" generic="T extends DataTableRowData">
import ResponsivePagination from '@/components/ResponsivePagination.vue'
import { computed, h, ref, watch, type VNodeChild } from 'vue'
import {
  NButton,
  NCard,
  NIcon,
  type DataTableBaseColumn,
  type DataTableColumns,
  type DataTableRowData,
} from 'naive-ui'
import { CheckmarkOutline, RemoveOutline } from '@vicons/ionicons5'
import PersistentDataTable from '@/components/PersistentDataTable.vue'
import ExportButton from '@/components/ExportButton.vue'
import BackToTopButton from '@/components/BackToTopButton.vue'
import type { ExportOption } from '@/types/export'
import { useTableMode } from '@/composables/useTableMode'
import { useBackToTop } from '@/composables/useBackToTop'

/**
 * 统一数据表格：列宽持久化、移动端卡片、分页、行点击、多选、全局表格模式（网格 / 紧凑 / 舒适）、
 * 表格内导出与批量操作插槽。
 *
 * 页面只负责列定义、数据和业务动作；工具栏、筛选、批量操作、空态通过插槽组合：
 * - `#toolbar` / `#toolbar-actions`：表格上方左侧 / 右侧（列显隐、刷新等）
 * - `#bulk-actions="{ selected }"`：选中行后的批量操作
 * - `#empty`：空态
 *
 * 首列把「序号 + 勾选框」融合成一个方形勾选框（默认开启行号 `rowNumber`）：
 * - 序号按分页连续编号（`pagination` 自动算偏移，页面自绘分页时传 `rowNumberOffset`）；
 * - 小号序号直接嵌在方形勾选框内部，整格可点（不再只点很小的方框），行不可选 / 不可写时只留序号；
 * - 按住 Shift 点击首尾两行会连选中间所有可勾选行（区间选择）；
 * - `selectable=false` 时只显示行号；页面若仍自带 `type: 'selection'` 列，本组件不重复追加。
 */
export interface TableExportContext<T> {
  key: string
  selectedKeys: Array<string | number>
  selected: T[]
  total: number
  page: number
  pageSize: number
}

const props = withDefaults(
  defineProps<{
    columns: DataTableColumns<T>
    data: T[]
    rowKey: (row: T) => string | number
    /** 页面唯一标识（如 `work/work-tasks`），列宽/密度/视图模式按它持久化。 */
    storageKey: string
    loading?: boolean
    /** 分页信息；false / 不传时不渲染分页。 */
    pagination?:
      | {
          page: number
          pageSize: number
          total: number
          pageSizes?: number[]
        }
      | false
    /** 是否显示多选列（默认 true）。 */
    selectable?: boolean
    /** 单行是否可勾选（例如无写权限的行不可选）。 */
    rowSelectable?: (row: T) => boolean
    /** 是否在首列显示行号并与勾选框融合（默认 true）。 */
    rowNumber?: boolean
    /** 行号偏移（0 开始）；分页未通过 `pagination` 传给本组件时，传 `(page - 1) * pageSize`。 */
    rowNumberOffset?: number
    rowProps?: (row: T) => Record<string, unknown>
    /** 导出选项；传函数时可按当前选中/总数动态生成标签。 */
    exportOptions?:
      ExportOption[] | ((context: Omit<TableExportContext<T>, 'key'>) => ExportOption[])
    exportLoading?: boolean
    emptyText?: string
    /** 表格内容区最大高度（可选）；默认由列表页固定可用高度撑满并在表体内部滚动。 */
    maxHeight?: string | number
    /** 数据（翻页/刷新/筛选）变化时清空选中；跨页选择可设为 false。 */
    clearSelectionOnDataChange?: boolean
    /** 嵌在页面已有卡片里时不再套一层 n-card。 */
    embedded?: boolean
  }>(),
  {
    loading: false,
    selectable: true,
    pagination: false,
    rowSelectable: undefined,
    rowNumber: true,
    rowNumberOffset: 0,
    rowProps: undefined,
    exportOptions: () => [],
    exportLoading: false,
    emptyText: '暂无数据',
    maxHeight: undefined,
    clearSelectionOnDataChange: true,
    embedded: false,
  },
)

const emit = defineEmits<{
  'update:page': [page: number]
  'update:pageSize': [pageSize: number]
  /** 导出：key 为导出选项，selected 为当前选中行（无选中时为空）。 */
  export: [payload: TableExportContext<T>]
}>()

const selectedKeys = defineModel<Array<string | number>>('selectedKeys', {
  default: () => [],
})

const { mode: tableMode } = useTableMode()
const { showBackToTop, scrollToTop } = useBackToTop()
/** 表格模式为全局偏好：grid 对应 Excel 网格，其余两个都是列表（密度不同）。 */
const isGrid = computed(() => tableMode.value === 'grid')
const density = computed<'comfortable' | 'compact'>(() =>
  tableMode.value === 'compact' ? 'compact' : 'comfortable',
)

/** 页面自带选择列时不再追加，避免迁移期出现两列复选框。 */
const hasSelectionColumn = computed(() =>
  props.columns.some((column) => 'type' in column && column.type === 'selection'),
)

/** 首列融合列：方形勾选框内嵌小号行号（序号），整格可点击；Shift 点击可连选区间。 */
const ROW_INDEX_COLUMN_KEY = '__row_index__'
const ROW_INDEX_WIDTH = 44

function isRowSelectable(row: T): boolean {
  return props.rowSelectable ? props.rowSelectable(row) : true
}

/** 当前页可勾选的行键；页面未传数据 / 全部不可选时返回空数组。 */
const selectablePageKeys = computed(() =>
  props.data.filter((row) => isRowSelectable(row)).map((row) => props.rowKey(row)),
)

const selectionEnabled = computed(() => props.selectable && !hasSelectionColumn.value)
const showSelection = computed(() => selectionEnabled.value && selectablePageKeys.value.length > 0)
/** 移动端卡片勾选：沿用页面自带选择列时的旧行为，并排除整页不可选的情况。 */
const mobileSelectable = computed(
  () => props.selectable && (hasSelectionColumn.value || showSelection.value),
)
const showRowNumber = computed(() => props.rowNumber)
const leadingColumnEnabled = computed(
  () => !hasSelectionColumn.value && (showRowNumber.value || showSelection.value),
)

const selectedKeySet = computed(() => new Set(selectedKeys.value))
const allPageSelected = computed(() => {
  const keys = selectablePageKeys.value
  return keys.length > 0 && keys.every((key) => selectedKeySet.value.has(key))
})
const somePageSelected = computed(() =>
  selectablePageKeys.value.some((key) => selectedKeySet.value.has(key)),
)

/** Shift 连选锚点：最近一次普通点击的行在当前页数据里的下标。 */
const lastSelectedIndex = ref<number | null>(null)

const rowNumberStart = computed(() => {
  const raw = props.pagination
    ? (props.pagination.page - 1) * props.pagination.pageSize
    : props.rowNumberOffset
  return Number.isFinite(raw) && raw > 0 ? Math.floor(raw) : 0
})

function setRowSelection(row: T, checked: boolean): void {
  if (!showSelection.value || !isRowSelectable(row)) return
  const key = props.rowKey(row)
  const next = new Set(selectedKeys.value)
  if (checked) next.add(key)
  else next.delete(key)
  selectedKeys.value = Array.from(next)
}

/** 普通点击：切换单行并记录区间锚点。 */
function toggleRowSelection(row: T, index: number): void {
  if (!showSelection.value || !isRowSelectable(row)) return
  const key = props.rowKey(row)
  setRowSelection(row, !selectedKeySet.value.has(key))
  lastSelectedIndex.value = index
}

/** Shift 点击：以最近一次普通点击为锚点，把首尾之间的可勾选行全部设为同一种状态。 */
function selectRangeTo(row: T, index: number): void {
  const anchor = lastSelectedIndex.value
  if (anchor === null || anchor < 0 || anchor >= props.data.length) {
    toggleRowSelection(row, index)
    return
  }
  if (!showSelection.value) return
  const next = new Set(selectedKeys.value)
  const shouldSelect = !next.has(props.rowKey(row))
  const from = Math.min(anchor, index)
  const to = Math.max(anchor, index)
  for (let cursor = from; cursor <= to; cursor += 1) {
    const candidate = props.data[cursor]
    if (!candidate || !isRowSelectable(candidate)) continue
    const key = props.rowKey(candidate)
    if (shouldSelect) next.add(key)
    else next.delete(key)
  }
  selectedKeys.value = Array.from(next)
}

function toggleAllPageRows(): void {
  const keys = selectablePageKeys.value
  if (!keys.length) return
  const next = new Set(selectedKeys.value)
  if (allPageSelected.value) {
    for (const key of keys) next.delete(key)
  } else {
    for (const key of keys) next.add(key)
  }
  selectedKeys.value = Array.from(next)
  lastSelectedIndex.value = null
}

function onLeadingCellClick(event: MouseEvent, row: T, index: number): void {
  event.stopPropagation()
  if (!showSelection.value || !isRowSelectable(row)) return
  if (event.shiftKey) {
    selectRangeTo(row, index)
    return
  }
  toggleRowSelection(row, index)
}

function onLeadingCellKeydown(event: KeyboardEvent, row: T, index: number): void {
  if (event.key !== 'Enter' && event.key !== ' ') return
  event.preventDefault()
  event.stopPropagation()
  toggleRowSelection(row, index)
}

function onLeadingHeaderClick(event: MouseEvent): void {
  event.stopPropagation()
  toggleAllPageRows()
}

function onLeadingHeaderKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Enter' && event.key !== ' ') return
  event.preventDefault()
  event.stopPropagation()
  toggleAllPageRows()
}

function renderCheckIcon(type: 'all' | 'partial'): VNodeChild {
  if (type === 'all') {
    return h(NIcon, { size: 12 }, { default: () => h(CheckmarkOutline) })
  }
  return h(NIcon, { size: 12 }, { default: () => h(RemoveOutline) })
}

function renderLeadingHeader(showCheckbox: boolean, showNumber: boolean): VNodeChild {
  if (!showCheckbox) {
    return h('div', { class: ['row-index-cell', 'row-index-header', 'is-number-only'] }, [
      showNumber ? h('span', { class: 'row-index-title' }, '序号') : null,
    ])
  }
  const all = allPageSelected.value
  const partial = somePageSelected.value && !all
  const checkedState = partial ? 'mixed' : all ? 'true' : 'false'
  return h(
    'div',
    {
      class: [
        'row-index-cell',
        'row-index-header',
        'is-selectable',
        ...(all ? ['is-selected'] : []),
        ...(partial ? ['is-indeterminate'] : []),
        ...(showNumber ? [] : ['is-checkbox-only']),
      ],
      role: 'checkbox',
      'aria-checked': checkedState,
      'aria-label': '全选当前页',
      title: '全选当前页',
      tabindex: 0,
      'data-row-click-ignore': '',
      onClick: onLeadingHeaderClick,
      onKeydown: onLeadingHeaderKeydown,
    },
    [
      h(
        'span',
        { class: 'row-index-check', 'aria-hidden': 'true' },
        all ? [renderCheckIcon('all')] : partial ? [renderCheckIcon('partial')] : [],
      ),
    ],
  )
}

function renderLeadingCell(
  row: T,
  index: number,
  showCheckbox: boolean,
  showNumber: boolean,
): VNodeChild {
  const number = rowNumberStart.value + index + 1
  const selectable = showCheckbox && isRowSelectable(row)
  const key = props.rowKey(row)
  const selected = selectable && selectedKeySet.value.has(key)
  const numberNode = showNumber
    ? h(
        'span',
        { class: ['row-index-number', ...(number > 999 ? ['is-wide'] : [])] },
        String(number),
      )
    : null
  if (!selectable) {
    return h(
      'div',
      {
        class: ['row-index-cell', 'is-number-only'],
        'data-row-click-ignore': '',
        onClick: (event: MouseEvent) => event.stopPropagation(),
      },
      [
        showNumber
          ? numberNode
          : showCheckbox
            ? h('span', { class: 'row-index-check-placeholder', 'aria-hidden': 'true' })
            : null,
      ],
    )
  }
  return h(
    'div',
    {
      class: [
        'row-index-cell',
        'is-selectable',
        { 'is-selected': selected, 'is-checkbox-only': !showNumber },
      ],
      role: 'checkbox',
      'aria-checked': selected ? 'true' : 'false',
      'aria-label': `选择第 ${number} 行`,
      tabindex: 0,
      'data-row-click-ignore': '',
      onClick: (event: MouseEvent) => onLeadingCellClick(event, row, index),
      onKeydown: (event: KeyboardEvent) => onLeadingCellKeydown(event, row, index),
    },
    [
      h(
        'span',
        { class: 'row-index-check', 'aria-hidden': 'true' },
        numberNode ?? (selected ? [renderCheckIcon('all')] : []),
      ),
    ],
  )
}

const leadingColumn = computed<DataTableBaseColumn<T> | null>(() => {
  if (!leadingColumnEnabled.value) return null
  const showCheckbox = showSelection.value
  const showNumber = showRowNumber.value
  return {
    key: ROW_INDEX_COLUMN_KEY,
    className: 'row-index-col',
    width: ROW_INDEX_WIDTH,
    fixed: 'left',
    align: 'center',
    // 融合列固定宽度，不参与拖动列宽（PersistentDataTable 会跳过 resizable=false 的列）。
    resizable: false,
    title: () => renderLeadingHeader(showCheckbox, showNumber),
    render: (row, index) => renderLeadingCell(row, index, showCheckbox, showNumber),
  }
})

const resolvedColumns = computed<DataTableColumns<T>>(() => {
  if (hasSelectionColumn.value) return props.columns
  const leading = leadingColumn.value
  return leading ? [leading, ...props.columns] : props.columns
})

const selected = computed(() => {
  const keys = new Set(selectedKeys.value)
  return props.data.filter((row) => keys.has(props.rowKey(row)))
})

const page = computed(() => (props.pagination ? props.pagination.page : 1))
const pageSize = computed(() => (props.pagination ? props.pagination.pageSize : props.data.length))
const total = computed(() => (props.pagination ? props.pagination.total : props.data.length))

watch(
  () => props.data,
  () => {
    lastSelectedIndex.value = null
    if (props.clearSelectionOnDataChange && selectedKeys.value.length) selectedKeys.value = []
  },
)

const exportContext = computed<Omit<TableExportContext<T>, 'key'>>(() => ({
  selectedKeys: selectedKeys.value,
  selected: selected.value,
  total: total.value,
  page: page.value,
  pageSize: pageSize.value,
}))

const resolvedExportOptions = computed<ExportOption[]>(() => {
  if (typeof props.exportOptions === 'function') return props.exportOptions(exportContext.value)
  return props.exportOptions
})

const resolvedMaxHeight = computed(() => props.maxHeight)

function onMobileToggle(key: string | number, checked: boolean) {
  const row = props.data.find((item) => props.rowKey(item) === key)
  if (row && !isRowSelectable(row)) return
  const next = new Set(selectedKeys.value)
  if (checked) next.add(key)
  else next.delete(key)
  selectedKeys.value = Array.from(next)
}

function clearSelection() {
  lastSelectedIndex.value = null
  selectedKeys.value = []
}

function onExport(key: string) {
  emit('export', { key, ...exportContext.value })
}
</script>

<template>
  <component :is="embedded ? 'div' : NCard" class="data-card data-table-card" :bordered="false">
    <div
      v-if="$slots.toolbar || $slots['toolbar-actions'] || resolvedExportOptions.length"
      class="data-table-toolbar"
    >
      <div class="data-table-toolbar-main">
        <slot name="toolbar" />
      </div>
      <div class="data-table-toolbar-actions">
        <slot name="toolbar-actions" :selected="selected" />
        <ExportButton
          v-if="resolvedExportOptions.length"
          :options="resolvedExportOptions"
          :loading="exportLoading"
          @select="onExport"
        />
      </div>
    </div>

    <div v-if="$slots.filters" class="data-table-filters">
      <slot name="filters" />
    </div>

    <div v-if="selectable && selected.length" class="data-table-bulk-dock">
      <!-- 回顶部圆钮在左、批量条在右，组成横向感叹号；未选中时由 AppLayout 单独渲染圆钮 -->
      <BackToTopButton v-if="showBackToTop" class="data-table-bulk-top" @click="scrollToTop" />
      <div class="data-table-bulk">
        <span class="data-table-bulk-count" aria-live="polite">已选 {{ selected.length }} 项</span>
        <slot name="bulk-actions" :selected="selected" />
        <n-button text size="small" @click="clearSelection">取消选择</n-button>
      </div>
    </div>

    <div class="data-table" :class="{ 'is-compact': density === 'compact', 'is-grid': isGrid }">
      <PersistentDataTable
        :storage-key="storageKey"
        :columns="resolvedColumns"
        :data="data"
        :loading="loading"
        :row-key="rowKey"
        :row-props="rowProps"
        :density="density"
        :selectable="mobileSelectable"
        :checked-keys="selectedKeys"
        :on-toggle-check="onMobileToggle"
        :single-line="!isGrid"
        flex-height
        :max-height="resolvedMaxHeight"
        remote
        :bordered="false"
      >
        <template #empty>
          <slot name="empty">{{ emptyText }}</slot>
        </template>
      </PersistentDataTable>
    </div>

    <div v-if="pagination" class="pagination-bar">
      <ResponsivePagination
        :page="pagination.page"
        :page-size="pagination.pageSize"
        :item-count="pagination.total"
        :page-sizes="pagination.pageSizes"
        show-size-picker
        @update:page="emit('update:page', $event)"
        @update:page-size="emit('update:pageSize', $event)"
      />
    </div>
  </component>
</template>

<style scoped>
.data-table-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--list-inline-gap, 8px);
  margin-bottom: 8px;
}

.data-table-toolbar-main,
.data-table-toolbar-actions {
  display: flex;
  align-items: center;
  gap: var(--list-inline-gap, 8px);
  flex-wrap: wrap;
}

.data-table-toolbar-actions {
  justify-content: flex-end;
}

.data-table-filters {
  margin-bottom: 8px;
}

/* 底部悬浮操作区：固定在视口底部居中，不占文档流，避免表格与分页被推来推去。
 * 选中后容器里是「回顶部圆钮 + 批量条」，圆钮与批量条等高（--floating-dock-height），
 * 视觉上组成横向感叹号；未选中时圆钮由 AppLayout 单独居中显示。 */
.data-table-bulk-dock {
  position: fixed;
  bottom: var(--floating-dock-bottom, max(20px, env(safe-area-inset-bottom)));
  left: 50%;
  z-index: 100;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: var(--list-inline-gap, 8px);
  max-width: calc(100vw - 32px);
  transform: translateX(-50%);
}

.data-table-bulk {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--list-inline-gap, 8px);
  box-sizing: border-box;
  min-height: var(--floating-dock-height, 42px);
  max-width: 100%;
  padding: 0 16px;
  border: 1px solid var(--color-glass-border);
  border-radius: 999px;
  background: var(--color-glass-surface);
  box-shadow: var(--shadow-floating);
  backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);
  -webkit-backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);
}

.data-table-bulk-count {
  color: var(--color-text-muted, #6e6e73);
  font-size: var(--list-caption-size, 12px);
  font-variant-numeric: tabular-nums;
}

/* 紧凑模式：降低行列内边距，保持可读性。 */
.data-table.is-compact :deep(.n-data-table-th),
.data-table.is-compact :deep(.n-data-table-td) {
  padding: var(--table-compact-cell-padding-y) var(--table-compact-cell-padding-x);
  font-size: var(--table-compact-font-size);
  line-height: var(--table-compact-line-height);
}

.data-table.is-compact :deep(.n-data-table-tbody .n-data-table-tr) {
  height: var(--table-compact-row-height);
}

/* Excel 网格视图：密集网格线、粘性表头、最小装饰，牺牲美观换显示效率。 */
.data-table.is-grid :deep(.n-data-table) {
  border: 1px solid var(--color-border);
  border-radius: 0;
}

.data-table.is-grid :deep(.n-data-table-th),
.data-table.is-grid :deep(.n-data-table-td) {
  padding: var(--table-grid-cell-padding-y) var(--table-grid-cell-padding-x);
  border-right: 1px solid var(--color-border);
  border-bottom: 1px solid var(--color-border);
  font-size: var(--table-grid-font-size);
  line-height: var(--table-grid-line-height);
}

.data-table.is-grid :deep(.n-data-table-th) {
  position: sticky;
  top: 0;
  z-index: 2;
  background: var(--color-table-header);
}

.data-table.is-grid :deep(.n-data-table-tbody .n-data-table-tr) {
  height: var(--table-grid-row-height);
}

.data-table.is-grid :deep(.n-data-table-tr:hover .n-data-table-td) {
  background: var(--color-table-row-hover);
}

/* 首列「序号 + 勾选」融合列：方形勾选框内嵌缩小序号，整格可点，避免只能点到很小的勾选框。 */
.data-table :deep(.n-data-table-th.row-index-col),
.data-table :deep(.n-data-table-td.row-index-col) {
  padding: 0;
  text-align: center;
  vertical-align: middle;
}

.data-table :deep(.row-index-cell) {
  display: flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  width: 100%;
  padding: 0 4px;
  line-height: 1;
  cursor: default;
  user-select: none;
}

.data-table :deep(.row-index-cell.is-selectable) {
  cursor: pointer;
}

/* 整格点击热区：铺满单元格（sticky 单元格作为定位上下文），不改变视觉。 */
.data-table :deep(.row-index-cell::after) {
  content: '';
  position: absolute;
  inset: 0;
}

.data-table :deep(.row-index-cell:focus-visible) {
  outline: none;
}

.data-table :deep(.row-index-check) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  width: 24px;
  height: 24px;
  border: 1px solid var(--color-border);
  border-radius: 4px;
  background: var(--color-surface);
  color: var(--color-text-muted);
  font-size: 10px;
  font-variant-numeric: tabular-nums;
  font-weight: 500;
  line-height: 1;
  transition:
    background-color 0.15s ease,
    border-color 0.15s ease,
    color 0.15s ease;
}

.data-table :deep(.row-index-check-placeholder) {
  width: 24px;
  height: 24px;
}

.data-table :deep(.row-index-cell.is-selectable:hover .row-index-check) {
  border-color: var(--color-primary);
  background: var(--color-primary-soft);
  color: var(--color-primary);
}

.data-table :deep(.row-index-cell.is-selectable:focus-visible .row-index-check) {
  outline: 2px solid var(--color-primary);
  outline-offset: 1px;
}

.data-table :deep(.row-index-cell.is-selected .row-index-check),
.data-table :deep(.row-index-cell.is-indeterminate .row-index-check) {
  /* 勾选块承载白色标记：用实底主色（--color-primary 是浅底上的强调色，深色档更亮） */
  border-color: var(--color-primary-solid);
  background: var(--color-primary-solid);
  color: #fff;
}

.data-table :deep(.row-index-cell.is-selected:hover .row-index-check) {
  border-color: var(--color-primary-solid-hover);
  background: var(--color-primary-solid-hover);
  color: #fff;
}

.data-table :deep(.row-index-title) {
  overflow: hidden;
  color: inherit;
  font-size: inherit;
  font-weight: inherit;
  line-height: inherit;
  text-align: center;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.data-table :deep(.row-index-number) {
  overflow: hidden;
  min-width: 0;
  color: inherit;
  font-size: 10px;
  font-variant-numeric: tabular-nums;
  font-weight: 500;
  line-height: 1;
  text-align: center;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.data-table :deep(.row-index-number.is-wide) {
  font-size: 8px;
  letter-spacing: -0.04em;
}

.data-table :deep(.row-index-cell.is-number-only .row-index-number) {
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 400;
}

.data-table.is-compact :deep(.n-data-table-th.row-index-col),
.data-table.is-compact :deep(.n-data-table-td.row-index-col),
.data-table.is-grid :deep(.n-data-table-th.row-index-col),
.data-table.is-grid :deep(.n-data-table-td.row-index-col) {
  padding: 0;
}

.data-table.is-compact :deep(.row-index-cell),
.data-table.is-grid :deep(.row-index-cell) {
  padding: 0 2px;
}

.data-table.is-compact :deep(.row-index-check),
.data-table.is-compact :deep(.row-index-check-placeholder),
.data-table.is-grid :deep(.row-index-check),
.data-table.is-grid :deep(.row-index-check-placeholder) {
  width: 20px;
  height: 20px;
}

.data-table.is-compact :deep(.row-index-check),
.data-table.is-grid :deep(.row-index-check) {
  font-size: 9px;
}

.data-table.is-compact :deep(.row-index-check .row-index-number),
.data-table.is-grid :deep(.row-index-check .row-index-number) {
  font-size: 9px;
}

.data-table.is-compact :deep(.row-index-check .row-index-number.is-wide),
.data-table.is-grid :deep(.row-index-check .row-index-number.is-wide) {
  font-size: 7px;
}
</style>
