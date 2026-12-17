<script setup lang="ts" generic="T extends DataTableRowData">
import { computed, watch } from 'vue'
import {
  NButton,
  NCard,
  NPagination,
  type DataTableColumns,
  type DataTableRowData,
  type DataTableSelectionColumn,
} from 'naive-ui'
import PersistentDataTable from '@/components/PersistentDataTable.vue'
import ExportButton from '@/components/ExportButton.vue'
import type { ExportOption } from '@/types/export'
import { useTableMode } from '@/composables/useTableMode'

/**
 * 统一数据表格：列宽持久化、移动端卡片、分页、行点击、多选、全局表格模式（网格 / 紧凑 / 舒适）、
 * 表格内导出与批量操作插槽。
 *
 * 页面只负责列定义、数据和业务动作；工具栏、筛选、批量操作、空态通过插槽组合：
 * - `#toolbar` / `#toolbar-actions`：表格上方左侧 / 右侧（列显隐、刷新等）
 * - `#bulk-actions="{ selected }"`：选中行后的批量操作
 * - `#empty`：空态
 *
 * 多选默认开启；`selectable=false` 时（公共只读表）不渲染选择列。页面若已自带
 * `type: 'selection'` 列，本组件不会重复追加，避免迁移期出现两列复选框。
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
    /** 单行是否可勾选（例如无写权限的行禁用）。 */
    rowSelectable?: (row: T) => boolean
    rowProps?: (row: T) => Record<string, unknown>
    /** 导出选项；传函数时可按当前选中/总数动态生成标签。 */
    exportOptions?:
      ExportOption[] | ((context: Omit<TableExportContext<T>, 'key'>) => ExportOption[])
    exportLoading?: boolean
    emptyText?: string
    /** Excel 网格模式的最大高度（默认 calc(100vh - 320px)），用于粘性表头/纵向滚动。 */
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
/** 表格模式为全局偏好：grid 对应 Excel 网格，其余两个都是列表（密度不同）。 */
const isGrid = computed(() => tableMode.value === 'grid')
const density = computed<'comfortable' | 'compact'>(() =>
  tableMode.value === 'compact' ? 'compact' : 'comfortable',
)

/** 页面自带选择列时不再追加，避免迁移期出现两列复选框。 */
const hasSelectionColumn = computed(() =>
  props.columns.some((column) => 'type' in column && column.type === 'selection'),
)

const selectionColumn = computed<DataTableSelectionColumn<T>>(() => ({
  type: 'selection',
  width: 44,
  fixed: 'left',
  ...(props.rowSelectable ? { disabled: props.rowSelectable } : {}),
}))

const resolvedColumns = computed<DataTableColumns<T>>(() =>
  props.selectable && !hasSelectionColumn.value
    ? [selectionColumn.value, ...props.columns]
    : props.columns,
)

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

const gridMaxHeight = computed(() => {
  if (props.maxHeight !== undefined) return props.maxHeight
  return isGrid.value ? 'calc(100vh - 320px)' : undefined
})

function onCheckedKeys(keys: Array<string | number>) {
  selectedKeys.value = keys
}

function onMobileToggle(key: string | number, checked: boolean) {
  const next = new Set(selectedKeys.value)
  if (checked) next.add(key)
  else next.delete(key)
  selectedKeys.value = Array.from(next)
}

function clearSelection() {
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

    <div v-if="selectable && selected.length" class="data-table-bulk">
      <span class="data-table-bulk-count" aria-live="polite">已选 {{ selected.length }} 项</span>
      <slot name="bulk-actions" :selected="selected" />
      <n-button text size="small" @click="clearSelection">取消选择</n-button>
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
        :selectable="selectable"
        :checked-keys="selectedKeys"
        :on-toggle-check="onMobileToggle"
        :checked-row-keys="selectable ? selectedKeys : undefined"
        :single-line="!isGrid"
        :max-height="gridMaxHeight"
        remote
        :bordered="false"
        @update:checked-row-keys="onCheckedKeys"
      >
        <template #empty>
          <slot name="empty">{{ emptyText }}</slot>
        </template>
      </PersistentDataTable>
    </div>

    <div v-if="pagination" class="pagination-bar">
      <n-pagination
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

/* 选中后的批量操作条固定在视口底部，不占文档流，避免表格与分页被推来推去。 */
.data-table-bulk {
  position: fixed;
  bottom: max(20px, env(safe-area-inset-bottom));
  left: 50%;
  z-index: 100;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: var(--list-inline-gap, 8px);
  max-width: calc(100vw - 32px);
  padding: 8px 14px;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  background: var(--color-surface);
  box-shadow: var(--shadow-card-strong);
  transform: translateX(-50%);
}

.data-table-bulk-count {
  color: var(--color-text-muted, #666);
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
</style>
