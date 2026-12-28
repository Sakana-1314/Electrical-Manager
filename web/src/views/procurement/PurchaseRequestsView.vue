<script setup lang="ts">
import ResponsivePagination from '@/components/ResponsivePagination.vue'
import DataTable from '@/components/data/DataTable.vue'
import { computed, h, onActivated, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import { NTag, useMessage, type DataTableBaseColumn, type DataTableColumns } from 'naive-ui'
import { useRoute, useRouter } from 'vue-router'
import type {
  PurchaseRecordBatchUpdate,
  PurchaseRecordFilterOptions,
  PurchaseRecordResultExportRequest,
} from '@/api/generated'
import { procurementApi, type PurchaseRecordRow as PurchaseRecord } from '@/api/procurement'
import { AppError } from '@/api/client'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import ActionMenuButton from '@/components/ActionMenuButton.vue'
import ExportLoadingOverlay from '@/components/ExportLoadingOverlay.vue'
import ExportButton from '@/components/ExportButton.vue'
import FilterExpandButton from '@/components/FilterExpandButton.vue'
import ShareLinkDialog from '@/components/ShareLinkDialog.vue'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import PurchaseRecordDetailModal from '@/components/PurchaseRecordDetailModal.vue'
import ReorderDialog from '@/components/ReorderDialog.vue'
import FormSurface from '@/components/FormSurface.vue'
import SortableHeader, { type SortOptionKey } from '@/components/SortableHeader.vue'
import type { ExportOption } from '@/types/export'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import { formatDate, toShanghaiDate } from '@/utils/time'
import { downloadFromUrl, exportDownloadUrl } from '@/utils/download'
import { routeQueryString } from '@/utils/routeQuery'
import { useExportJob } from '@/composables/useExportJob'
import { markListStale } from '@/composables/useListRefresh'
import { usePagedTable } from '@/composables/usePagedTable'
import { useReorderContextMenu } from '@/composables/useReorderContextMenu'
import { useShiftWheelHorizontalScroll } from '@/composables/useShiftWheelHorizontalScroll'
import { renderMaterialCode, renderTwoLineText } from '@/utils/tableText'
import { useAuthStore } from '@/stores/auth'
import { useProjectStore } from '@/stores/project'
import { formatUnitPrice } from '@/utils/purchase'
import PinyinSelect from '@/components/PinyinSelect.vue'
import type { ReorderItem } from '@/types/reorder'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const projectStore = useProjectStore()
const message = useMessage()
const rowClickGuard = createTableRowClickGuard()
/** 详情弹窗的写权限：无写权限时字段禁用、页脚只留「取消」（与原详情页一致）。 */
const canWrite = computed(() => auth.can('purchase:write'))
const filterExpanded = ref(false)
const EMPTY_STATUS_FILTER = '__empty_status__'
const EMPTY_SUBITEM_FILTER = '__empty_subitem_no__'
const projectOptions = computed(() => [
  { label: '全部项目', value: 'all' as const },
  ...projectStore.enabledProjects.map((item) => ({
    label: item.name?.trim() || '未命名项目',
    value: item.id,
  })),
])
function parseProjectFilter(value: Parameters<typeof routeQueryString>[0]): number | 'all' {
  const raw = routeQueryString(value)
  const id = Number(raw)
  return Number.isInteger(id) && id > 0 ? id : 'all'
}
type RecordFilters = {
  project_id: number | 'all'
  name: string
  model_spec: string
  usage: string
  trace_no: string
  purchase_order_no: string
  actual_demand_person: string | null
  purchase_responsible: string | null
  salesperson: string | null
  status: string | null
  subitem_no: string | null
  sort_by: RecordColumnKey | null
  sort_order: 'asc' | 'desc' | null
}
// fromQuery 在 usePagedTable setup 期同步执行，早于 availableColumns 定义，
// 需在 hook 调用前声明运行时值用于校验 URL 恢复的 sort_by 合法性。
const RECORD_SORTABLE_KEYS: readonly RecordColumnKey[] = [
  'plan_date',
  'purchase_date',
  'purchase_order_no',
  'trace_no',
  'contract_no',
  'vessel_no',
  'consolidation_date',
  'consolidation_port',
  'sailing_date',
  'contract_sign_date',
  'category',
  'demand_department',
  'material_name',
  'model_spec',
  'purchase_qty',
  'usage',
  'actual_demand_person',
  'purchase_responsible',
  'salesperson',
  'status',
  'subitem_no',
]
const {
  items,
  total,
  page,
  pageSize,
  loading,
  filters,
  load,
  query,
  changePage,
  changePageSize,
  resetFilters,
} = usePagedTable<PurchaseRecord, RecordFilters>({
  fetch: (f, pager) =>
    procurementApi.records({
      page: pager.page,
      page_size: pager.page_size,
      project_id: f.project_id,
      name: f.name.trim() || undefined,
      model_spec: f.model_spec.trim() || undefined,
      usage: f.usage.trim() || undefined,
      trace_no: f.trace_no.trim() || undefined,
      purchase_order_no: f.purchase_order_no.trim() || undefined,
      actual_demand_person: f.actual_demand_person?.trim() || undefined,
      purchase_responsible: f.purchase_responsible?.trim() || undefined,
      salesperson: f.salesperson?.trim() || undefined,
      status: f.status && f.status !== EMPTY_STATUS_FILTER ? f.status : undefined,
      empty_status: f.status === EMPTY_STATUS_FILTER || undefined,
      subitem_no: f.subitem_no && f.subitem_no !== EMPTY_SUBITEM_FILTER ? f.subitem_no : undefined,
      empty_subitem_no: f.subitem_no === EMPTY_SUBITEM_FILTER || undefined,
      sort_by: f.sort_by || undefined,
      sort_order: f.sort_order || undefined,
    }),
  initialFilters: () => ({
    project_id: 'all',
    name: '',
    model_spec: '',
    usage: '',
    trace_no: '',
    purchase_order_no: '',
    actual_demand_person: null,
    purchase_responsible: null,
    salesperson: null,
    status: null,
    subitem_no: null,
    sort_by: null,
    sort_order: null,
  }),
  onLoaded: () => {
    checkedRowKeys.value = []
  },
  urlSync: {
    routeName: 'purchase-records',
    fromQuery: (route) => {
      const sortBy = routeQueryString(route.query.sort_by)
      const sortOrder = routeQueryString(route.query.sort_order)
      return {
        project_id: parseProjectFilter(route.query.project_id),
        name: routeQueryString(route.query.name),
        model_spec: routeQueryString(route.query.model_spec),
        usage: routeQueryString(route.query.usage),
        trace_no: routeQueryString(route.query.trace_no),
        purchase_order_no: routeQueryString(route.query.purchase_order_no),
        actual_demand_person: routeQueryString(route.query.actual_demand_person) || null,
        purchase_responsible: routeQueryString(route.query.purchase_responsible) || null,
        salesperson: routeQueryString(route.query.salesperson) || null,
        status: routeQueryString(route.query.status) || null,
        subitem_no: routeQueryString(route.query.subitem_no) || null,
        sort_by: RECORD_SORTABLE_KEYS.includes(sortBy as RecordColumnKey)
          ? (sortBy as RecordColumnKey)
          : null,
        sort_order: sortOrder === 'asc' || sortOrder === 'desc' ? sortOrder : null,
      }
    },
    toQuery: (f) => ({
      project_id: f.project_id === 'all' ? undefined : f.project_id,
      name: f.name,
      model_spec: f.model_spec,
      usage: f.usage,
      trace_no: f.trace_no,
      purchase_order_no: f.purchase_order_no,
      actual_demand_person: f.actual_demand_person || undefined,
      purchase_responsible: f.purchase_responsible || undefined,
      salesperson: f.salesperson || undefined,
      status: f.status || undefined,
      subitem_no: f.subitem_no || undefined,
      sort_by: f.sort_by || undefined,
      sort_order: f.sort_order || undefined,
    }),
    // 详情弹窗的 id 不属于筛选状态，翻页/筛选/keepAlive 重新激活时都必须留在 URL 里
    preservedQueryKeys: ['detail'],
  },
  refreshKeys: ['purchase-records'],
})
const batchUpdating = ref(false)
const showBatchEdit = ref(false)
const checkedRowKeys = ref<Array<string | number>>([])
const tableAreaRef = ref<HTMLElement | null>(null)
const exportOptions = computed<ExportOption[]>(() => [
  { label: `导出查询结果（共 ${total.value} 条）`, key: 'results' },
  {
    label: `链接分享（已选 ${selectedRecords.value.length} 条）`,
    key: 'share',
    disabled: !selectedRecords.value.length,
  },
])
const showReorder = ref(false)
const reorderSaving = ref(false)
const canReorder = computed(() => items.value.length > 1 && !loading.value)
const reorderItems = computed<ReorderItem[]>(() =>
  items.value.map((item) => ({
    id: item.line_id,
    title: item.material_name || '未命名申购记录',
    subtitle: [item.model_spec, item.purchase_order_no, item.trace_no].filter(Boolean).join(' · '),
  })),
)
function openReorder() {
  if (filters.sort_by) {
    message.warning('请先将排序恢复为默认后再调整顺序')
    return
  }
  if (items.value.length < 2) return
  showReorder.value = true
}
async function saveReorder(ids: Array<number | string>) {
  reorderSaving.value = true
  try {
    await procurementApi.reorderRecords({ ids: ids.map((id) => Number(id)) }, filters.project_id)
    message.success('申购记录顺序已调整')
    showReorder.value = false
    await load()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '调整顺序失败')
  } finally {
    reorderSaving.value = false
  }
}
useReorderContextMenu({
  canShow: () => canWrite.value && canReorder.value,
  open: openReorder,
  tableArea: tableAreaRef,
})
const showShare = ref(false)
const batchOptions = computed(() => [
  { key: 'edit', label: '批量修改', disabled: !selectedRecords.value.length },
])
function handleBatchSelect(key: string) {
  if (key === 'edit') openBatchEdit()
}
// 异步导出（含图片渲染耗时较长）：提交 202 秒回 → 轮询 → 下载
const { running: resultExporting, run: runResultExport } =
  useExportJob<PurchaseRecordResultExportRequest>({
    start: (payload) => procurementApi.exportRecordResults(payload, filters.project_id),
    poll: procurementApi.excelExportJob,
  })
// 单条详情弹窗（点击行打开，与申购计划一致）；详情 id 写成 URL 的 ?detail=
const showEdit = ref(false)
const editing = ref<PurchaseRecord | null>(null)
const detailId = ref<number | null>(null)
const filterOptions = ref<PurchaseRecordFilterOptions>({
  actual_demand_persons: [],
  purchase_responsibles: [],
  subitem_nos: [],
  categories: [],
  salespersons: [],
  statuses: [],
})
const actualDemandPersonOptions = computed(() =>
  filterOptions.value.actual_demand_persons.map((value) => ({ label: value, value })),
)
const purchaseResponsibleOptions = computed(() =>
  filterOptions.value.purchase_responsibles.map((value) => ({ label: value, value })),
)
const salespersonOptions = computed(() =>
  filterOptions.value.salespersons.map((value) => ({ label: value, value })),
)
const statusOptions = computed(() => [
  { label: '空状态', value: EMPTY_STATUS_FILTER },
  ...filterOptions.value.statuses.map((value) => ({ label: value, value })),
])
const subitemOptions = computed(() => [
  { label: '空子项号', value: EMPTY_SUBITEM_FILTER },
  ...filterOptions.value.subitem_nos.map((value) => ({ label: value, value })),
])
const selectedRecords = computed(() => {
  const selected = new Set(checkedRowKeys.value.map(Number))
  return items.value.filter((item) => selected.has(item.line_id))
})
/** 批量操作要求选中行同属一个项目；返回项目 id，混合项目返回 'mixed'。 */
function selectedRecordProjectId(): number | null | 'mixed' {
  const ids = new Set(selectedRecords.value.map((item) => item.project_id ?? null))
  if (ids.size > 1) return 'mixed'
  return [...ids][0] ?? null
}
const batchEditForm = reactive({
  update_plan_date: false,
  plan_date: null as number | null,
  update_purchase_order_no: false,
  purchase_order_no: '',
  update_trace_no: false,
  trace_no: '',
  update_contract_no: false,
  contract_no: '',
  update_vessel_no: false,
  vessel_no: '',
  update_consolidation_date: false,
  consolidation_date: null as number | null,
  update_consolidation_port: false,
  consolidation_port: '',
  update_sailing_date: false,
  sailing_date: null as number | null,
  update_contract_sign_date: false,
  contract_sign_date: null as number | null,
  update_unit_price: false,
  unit_price: null as number | null,
  update_purchase_date: false,
  purchase_date: null as number | null,
  update_actual_demand_person: false,
  actual_demand_person: '',
  update_purchase_responsible: false,
  purchase_responsible: '',
  update_salesperson: false,
  salesperson: '',
  update_status: false,
  status: '',
  update_record_remark: false,
  record_remark: '',
})
/** 批量修改里勾选了几个字段（按钮上的数字）。 */
const batchChangedCount = computed(
  () =>
    Object.entries(batchEditForm).filter(
      ([key, value]) => key.startsWith('update_') && value === true,
    ).length,
)
const activeFilterCount = computed(
  () =>
    [
      filters.project_id === 'all' ? '' : String(filters.project_id),
      filters.name.trim(),
      filters.model_spec.trim(),
      filters.usage.trim(),
      filters.trace_no.trim(),
      filters.purchase_order_no.trim(),
      filters.actual_demand_person,
      filters.purchase_responsible,
      filters.salesperson,
      filters.status,
      filters.subitem_no,
    ].filter(Boolean).length,
)
type RecordColumnKey =
  | 'plan_date'
  | 'purchase_order_no'
  | 'trace_no'
  | 'contract_no'
  | 'vessel_no'
  | 'consolidation_date'
  | 'consolidation_port'
  | 'sailing_date'
  | 'contract_sign_date'
  | 'category'
  | 'demand_department'
  | 'material_name'
  | 'model_spec'
  | 'material_code'
  | 'purchase_qty'
  | 'unit_price'
  | 'usage'
  | 'actual_demand_person'
  | 'purchase_responsible'
  | 'salesperson'
  | 'status'
  | 'purchase_date'
  | 'images'
  | 'subitem_no'

const availableColumns: Array<{
  key: RecordColumnKey
  label: string
  column: DataTableBaseColumn<PurchaseRecord>
}> = [
  {
    key: 'plan_date',
    label: '需求日期',
    column: {
      title: '需求日期',
      key: 'plan_date',
      width: tableColumnWidths.date,
      render: (row) => formatDate(row.plan_date),
    },
  },
  {
    key: 'purchase_date',
    label: '申购日期',
    column: {
      title: '申购日期',
      key: 'purchase_date',
      width: tableColumnWidths.date,
      render: (row) => (row.purchase_date ? formatDate(row.purchase_date) : '\\'),
    },
  },
  {
    key: 'purchase_order_no',
    label: '申购单号',
    column: {
      title: '申购单号',
      key: 'purchase_order_no',
      width: tableColumnWidths.identifier,
      render: (row) => renderTwoLineText(row.purchase_order_no),
    },
  },
  {
    key: 'trace_no',
    label: '追溯号',
    column: {
      title: '追溯号',
      key: 'trace_no',
      width: tableColumnWidths.identifier,
      render: (row) => renderTwoLineText(row.trace_no),
    },
  },
  {
    key: 'contract_no',
    label: '合同号',
    column: {
      title: '合同号',
      key: 'contract_no',
      width: tableColumnWidths.identifier,
      render: (row) => renderTwoLineText(row.contract_no),
    },
  },
  {
    key: 'vessel_no',
    label: '船号',
    column: {
      title: '船号',
      key: 'vessel_no',
      width: tableColumnWidths.identifier,
      render: (row) => renderTwoLineText(row.vessel_no),
    },
  },
  {
    key: 'consolidation_date',
    label: '集港日期',
    column: {
      title: '集港日期',
      key: 'consolidation_date',
      width: tableColumnWidths.date,
      render: (row) => (row.consolidation_date ? formatDate(row.consolidation_date) : '\\'),
    },
  },
  {
    key: 'consolidation_port',
    label: '集港港口',
    column: {
      title: '集港港口',
      key: 'consolidation_port',
      width: tableColumnWidths.identifier,
      render: (row) => renderTwoLineText(row.consolidation_port),
    },
  },
  {
    key: 'sailing_date',
    label: '发船日期',
    column: {
      title: '发船日期',
      key: 'sailing_date',
      width: tableColumnWidths.date,
      render: (row) => (row.sailing_date ? formatDate(row.sailing_date) : '\\'),
    },
  },
  {
    key: 'contract_sign_date',
    label: '合同签订日期',
    column: {
      title: '合同签订日期',
      key: 'contract_sign_date',
      width: tableColumnWidths.date,
      render: (row) => (row.contract_sign_date ? formatDate(row.contract_sign_date) : '\\'),
    },
  },
  {
    key: 'category',
    label: '类别',
    column: {
      title: '类别',
      key: 'category',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.category),
    },
  },
  {
    key: 'demand_department',
    label: '需求部门',
    column: {
      title: '需求部门',
      key: 'demand_department',
      width: tableColumnWidths.department,
      render: (row) => renderTwoLineText(row.demand_department),
    },
  },
  {
    key: 'material_name',
    label: '名称',
    column: {
      title: '名称',
      key: 'material_name',
      width: tableColumnWidths.name,
      render: (row) => renderTwoLineText(row.material_name),
    },
  },
  {
    key: 'model_spec',
    label: '型号规格',
    column: {
      title: '型号规格',
      key: 'model_spec',
      width: tableColumnWidths.model,
      render: (row) => renderTwoLineText(row.model_spec),
    },
  },
  {
    key: 'material_code',
    label: '物料编码',
    column: {
      title: '物料编码',
      key: 'material_code',
      width: tableColumnWidths.codeNarrow,
      // 与申购计划 / 周期性计划同一渲染：缺编码时统一显示黄色「暂无编码」
      render: (row) => renderMaterialCode(row.material_code),
    },
  },
  {
    key: 'purchase_qty',
    label: '申购数量',
    column: {
      title: '申购数量',
      key: 'purchase_qty',
      width: tableColumnWidths.quantity,
      render: (row) => renderTwoLineText(`${row.purchase_qty} ${row.unit_name}`),
    },
  },
  {
    key: 'unit_price',
    label: '单价',
    column: {
      title: '单价',
      key: 'unit_price',
      width: tableColumnWidths.quantity,
      render: (row) => renderTwoLineText(formatUnitPrice(row.unit_price)),
    },
  },
  {
    key: 'usage',
    label: '用途',
    column: {
      title: '用途',
      key: 'usage',
      width: tableColumnWidths.text,
      render: (row) => renderTwoLineText(row.usage),
    },
  },
  {
    key: 'subitem_no',
    label: '子项号',
    column: {
      title: '子项号',
      key: 'subitem_no',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.subitem_no),
    },
  },
  {
    key: 'actual_demand_person',
    label: '提报员工',
    column: {
      title: '提报员工',
      key: 'actual_demand_person',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.actual_demand_person),
    },
  },
  {
    key: 'purchase_responsible',
    label: '实际需求人',
    column: {
      title: '实际需求人',
      key: 'purchase_responsible',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.purchase_responsible),
    },
  },
  {
    key: 'salesperson',
    label: '业务员',
    column: {
      title: '业务员',
      key: 'salesperson',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.salesperson),
    },
  },
  {
    key: 'status',
    label: '状态',
    column: {
      title: '状态',
      key: 'status',
      width: tableColumnWidths.status,
      render: (row) => h(NTag, null, { default: () => row.status || '\\' }),
    },
  },
  {
    key: 'images',
    label: '图片',
    column: {
      title: '图片',
      key: 'images',
      width: 140,
      render: (row) => h(ImageThumbnails, { images: row.images }),
    },
  },
]
const optionalShippingColumnKeys = new Set<RecordColumnKey>([
  'contract_no',
  'vessel_no',
  'consolidation_date',
  'consolidation_port',
  'sailing_date',
  'contract_sign_date',
])
// 默认隐藏的列：运输信息（按需勾选）与物料编码（名称 / 型号规格已独立两列，编码默认收起）
const defaultHiddenColumnKeys = new Set<RecordColumnKey>([
  ...optionalShippingColumnKeys,
  'material_code',
])
const visibleColumnKeys = ref<RecordColumnKey[]>(
  availableColumns.filter((item) => !defaultHiddenColumnKeys.has(item.key)).map((item) => item.key),
)
const fieldOptions = availableColumns.map((item) => ({ label: item.label, value: item.key }))
const columns = computed<DataTableColumns<PurchaseRecord>>(() => {
  const sortBy = filters.sort_by
  const sortOrder = filters.sort_order
  return preventTableColumnCompression([
    ...availableColumns
      .filter((item) => visibleColumnKeys.value.includes(item.key))
      .map((item): DataTableBaseColumn<PurchaseRecord> & { mobileLabel: string } => ({
        ...item.column,
        // 移动端卡片用纯文本标签（列头已改成渲染函数，不能直接取 title）
        mobileLabel: item.label,
        // 列头改为下拉菜单（默认/升序/降序），不再用 Naive UI 的内置点击循环
        title: () =>
          h(SortableHeader, {
            label: item.label,
            sortByKey: item.key,
            sortBy,
            sortOrder,
            onSelect: (order) => handleSortSelect(item.key, order),
          }),
      })),
  ])
})
function handleSortSelect(key: RecordColumnKey, order: SortOptionKey) {
  if (order === 'default') {
    filters.sort_by = null
    filters.sort_order = null
  } else {
    filters.sort_by = key
    filters.sort_order = order
  }
  void query()
}
useShiftWheelHorizontalScroll(tableAreaRef)
function setVisibleColumnKeys(value: string[]) {
  visibleColumnKeys.value = value as RecordColumnKey[]
}
function rowProps(row: PurchaseRecord) {
  return {
    style: 'cursor: pointer',
    onMousedown: rowClickGuard.onMouseDown,
    onClick: (event: MouseEvent) => {
      if (rowClickGuard.shouldIgnore(event)) return
      // Ctrl/Meta+点击在新标签页打开详情（列表页 + ?detail=）
      if (event.ctrlKey || event.metaKey) {
        const href = router.resolve({
          name: 'purchase-records',
          query: { detail: String(row.line_id) },
        }).href
        window.open(href, '_blank')
        return
      }
      // 点击行直接打开详情弹窗（与申购计划一致）
      openEditRecord(row)
    },
  }
}

/** 筛选下拉选项只是辅助数据：失败时保留上一次的选项，不影响保存 / 删除等主流程的结果提示 */
async function loadFilterOptions() {
  try {
    filterOptions.value = await procurementApi.recordFilterOptions(filters.project_id)
  } catch {
    // 静默：选项沿用上一次结果
  }
}
watch(
  () => filters.project_id,
  () => void loadFilterOptions(),
)

async function exportResults() {
  // 名称 / 型号规格已是独立列，按当前勾选的可见列导出；沿用既有约定：
  // 勾选名称列时自动附带物料编码，避免默认隐藏编码导致导出文件缺少编码。
  const selectedKeys = new Set(
    availableColumns
      .filter((item) => visibleColumnKeys.value.includes(item.key))
      .map((item) => item.key),
  )
  if (selectedKeys.has('material_name')) selectedKeys.add('material_code')
  const exportColumns = availableColumns
    .map((item) => item.key)
    .filter((key) => selectedKeys.has(key))
  if (!exportColumns.length) {
    message.warning('请至少显示一个字段')
    return
  }
  try {
    const job = await runResultExport({
      columns: exportColumns,
      name: filters.name.trim() || undefined,
      model_spec: filters.model_spec.trim() || undefined,
      usage: filters.usage.trim() || undefined,
      trace_no: filters.trace_no.trim() || undefined,
      purchase_order_no: filters.purchase_order_no.trim() || undefined,
      actual_demand_person: filters.actual_demand_person?.trim() || undefined,
      purchase_responsible: filters.purchase_responsible?.trim() || undefined,
      salesperson: filters.salesperson?.trim() || undefined,
      status: filters.status && filters.status !== EMPTY_STATUS_FILTER ? filters.status : undefined,
      empty_status: filters.status === EMPTY_STATUS_FILTER,
      subitem_no:
        filters.subitem_no && filters.subitem_no !== EMPTY_SUBITEM_FILTER
          ? filters.subitem_no
          : undefined,
      empty_subitem_no: filters.subitem_no === EMPTY_SUBITEM_FILTER,
      sort_by: filters.sort_by || undefined,
      sort_order: filters.sort_order || 'asc',
    })
    if (!job.file_uuid) {
      throw new AppError({
        code: 'EXPORT_FILE_EXPIRED',
        message: '导出文件不存在，请重新导出；若仍失败请确认后端服务已更新到最新版本',
        request_id: '',
      })
    }
    const date = toShanghaiDate(Date.now()).replace(/-/g, '')
    const rows = job.result?.rows
    // 下载链接不鉴权：直接以浏览器原生下载方式保存文件（凭接口返回的 file_uuid）。
    downloadFromUrl(
      exportDownloadUrl(job.file_uuid),
      job.download_filename ?? `申购记录导出_${date}.xlsx`,
    )
    message.success(rows != null ? `查询结果已导出（共${rows}条）` : '查询结果已导出')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '导出失败')
  }
}

function handleExport(key: string) {
  if (key === 'results') void exportResults()
  if (key === 'share') showShare.value = true
}

function openEditRecord(row: PurchaseRecord) {
  editing.value = row
  detailId.value = row.line_id
  void syncDetailQuery(row.line_id)
  showEdit.value = true
}

/** 把当前打开的详情 id 写进 URL（`?detail=`），刷新 / 新标签页 / 收藏都能回到同一条记录。 */
async function syncDetailQuery(id: number | null) {
  const current = routeQueryString(route.query.detail)
  const next = id === null ? undefined : String(id)
  if (current === (next ?? '')) return
  await router.replace({ query: { ...route.query, detail: next } })
}

function closeDetail() {
  showEdit.value = false
  editing.value = null
  detailId.value = null
  return syncDetailQuery(null)
}

/** 按 id 打开详情弹窗（旧详情页链接等都用它）。 */
async function openDetailById(lineId: number) {
  detailId.value = lineId
  const knownProjectId =
    items.value.find((item) => item.line_id === lineId)?.project_id ??
    (filters.project_id === 'all' ? null : filters.project_id)
  try {
    const record =
      knownProjectId !== null
        ? await procurementApi.record(lineId, knownProjectId)
        : await procurementApi.record(lineId)
    openEditRecord(record)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '申购记录加载失败')
    closeDetail()
  }
}

/**
 * 当前标签页实例是否仍处于激活状态。
 * 标签页关闭 / 被淘汰后旧缓存键的实例不会立即卸载，它的路由 watcher 仍会响应全局导航；
 * 不判断激活状态时，同一路由的旧实例会跟着新实例再开一份弹窗（界面一次点出多个弹窗）。
 */
const pageActive = ref(true)
let wasDeactivated = false
onDeactivated(() => {
  pageActive.value = false
  wasDeactivated = true
  // 弹窗内容 teleport 到 body，不会随 keep-alive 停用一起隐藏：停用时收起本地状态，
  // 但不改 URL；重新激活时再按 URL 上的 ?detail= 恢复。
  if (showEdit.value) {
    showEdit.value = false
    editing.value = null
    detailId.value = null
  }
})

function syncDetailFromRoute() {
  // 本页是 keepAlive 页：跳去申购计划时本页只是被停用，watcher 仍会跑。必须只认自己这条路由，
  // 否则会拿计划的 id 去查申购记录（两个 id 空间独立、极易命中别人），
  // 并把计划列表刚写进的 `?detail=` 改写成记录 id。
  if (route.name !== 'purchase-records') return
  const id = Number(routeQueryString(route.query.detail))
  if (!Number.isInteger(id) || id <= 0) return
  if (showEdit.value && detailId.value === id) return
  void openDetailById(id)
}

onActivated(() => {
  pageActive.value = true
  if (!wasDeactivated) return
  wasDeactivated = false
  syncDetailFromRoute()
})

// URL → 弹窗的唯一入口：用 watch 而不是 onMounted，keepAlive / 同页导航都能生效
watch(
  () => routeQueryString(route.query.detail),
  () => {
    if (!pageActive.value) return
    syncDetailFromRoute()
  },
  { immediate: true },
)

function onDetailShow(value: boolean) {
  if (!value) void closeDetail()
}

function onRecordSaved() {
  void load()
}

async function onRecordDeleted() {
  if (items.value.length === 1 && page.value > 1) page.value -= 1
  await Promise.all([load(), loadFilterOptions()])
}

async function onRecordRestored() {
  // 转为申购计划 / 再次申购成功后只关闭弹窗并刷新当前记录列表；计划列表靠失效标记在切换
  // 过去时自动刷新，不自动跳页打断当前核对流程。
  markListStale('purchase-plans')
  await closeDetail()
  await Promise.all([load(), loadFilterOptions()])
}

async function onReapplyCreated() {
  markListStale('purchase-plans')
  await closeDetail()
  await Promise.all([load(), loadFilterOptions()])
}

function openBatchEdit() {
  if (!selectedRecords.value.length) {
    message.warning('请先选择至少一条申购记录')
    return
  }
  if (selectedRecordProjectId() === 'mixed') {
    message.warning('请选择同一项目的申购记录后再批量修改')
    return
  }
  Object.assign(batchEditForm, {
    update_plan_date: false,
    plan_date: null,
    update_purchase_order_no: false,
    purchase_order_no: '',
    update_trace_no: false,
    trace_no: '',
    update_contract_no: false,
    contract_no: '',
    update_vessel_no: false,
    vessel_no: '',
    update_consolidation_date: false,
    consolidation_date: null,
    update_consolidation_port: false,
    consolidation_port: '',
    update_sailing_date: false,
    sailing_date: null,
    update_contract_sign_date: false,
    contract_sign_date: null,
    update_unit_price: false,
    unit_price: null,
    update_purchase_date: false,
    purchase_date: null,
    update_actual_demand_person: false,
    actual_demand_person: '',
    update_purchase_responsible: false,
    purchase_responsible: '',
    update_salesperson: false,
    salesperson: '',
    update_status: false,
    status: '',
    update_record_remark: false,
    record_remark: '',
  })
  showBatchEdit.value = true
}

async function batchUpdate() {
  const payload: PurchaseRecordBatchUpdate = {
    records: selectedRecords.value.map((item) => ({
      line_id: item.line_id,
      version: item.version,
    })),
  }
  if (batchEditForm.update_plan_date) {
    if (!batchEditForm.plan_date) {
      message.error('请选择需求日期')
      return
    }
    payload.plan_date = toShanghaiDate(batchEditForm.plan_date)
  }
  if (batchEditForm.update_purchase_order_no) {
    payload.purchase_order_no = batchEditForm.purchase_order_no.trim() || null
  }
  if (batchEditForm.update_trace_no) {
    payload.trace_no = batchEditForm.trace_no.trim() || null
  }
  if (batchEditForm.update_contract_no) {
    payload.contract_no = batchEditForm.contract_no.trim() || null
  }
  if (batchEditForm.update_vessel_no) {
    payload.vessel_no = batchEditForm.vessel_no.trim() || null
  }
  if (batchEditForm.update_consolidation_date) {
    payload.consolidation_date = batchEditForm.consolidation_date
      ? toShanghaiDate(batchEditForm.consolidation_date)
      : null
  }
  if (batchEditForm.update_consolidation_port) {
    payload.consolidation_port = batchEditForm.consolidation_port.trim() || null
  }
  if (batchEditForm.update_sailing_date) {
    payload.sailing_date = batchEditForm.sailing_date
      ? toShanghaiDate(batchEditForm.sailing_date)
      : null
  }
  if (batchEditForm.update_contract_sign_date) {
    payload.contract_sign_date = batchEditForm.contract_sign_date
      ? toShanghaiDate(batchEditForm.contract_sign_date)
      : null
  }
  if (batchEditForm.update_unit_price) {
    // 勾选「修改单价」但留空 = 批量清空单价；填了值则统一两位小数提交。
    payload.unit_price =
      batchEditForm.unit_price === null ? null : batchEditForm.unit_price.toFixed(2)
  }
  if (batchEditForm.update_purchase_date) {
    payload.purchase_date = batchEditForm.purchase_date
      ? toShanghaiDate(batchEditForm.purchase_date)
      : null
  }
  if (batchEditForm.update_actual_demand_person) {
    const value = batchEditForm.actual_demand_person.trim()
    if (!value) {
      message.error('请选择或输入提报员工')
      return
    }
    payload.actual_demand_person = value
  }
  if (batchEditForm.update_purchase_responsible) {
    const value = batchEditForm.purchase_responsible.trim()
    if (!value) {
      message.error('请选择或输入实际需求人')
      return
    }
    payload.purchase_responsible = value
  }
  if (batchEditForm.update_salesperson) {
    payload.salesperson = batchEditForm.salesperson.trim() || null
  }
  if (batchEditForm.update_status) {
    const value = batchEditForm.status.trim()
    if (!value) {
      message.error('请输入申购状态')
      return
    }
    payload.status = value
  }
  if (batchEditForm.update_record_remark) {
    payload.record_remark = batchEditForm.record_remark.trim() || null
  }
  if (Object.keys(payload).length === 1) {
    message.warning('请至少勾选一个需要修改的字段')
    return
  }

  const updatedCount = selectedRecords.value.length
  const projectId = selectedRecordProjectId()
  if (projectId === 'mixed') {
    message.warning('请选择同一项目的申购记录后再批量修改')
    return
  }
  batchUpdating.value = true
  try {
    await procurementApi.batchUpdateRecords(payload, projectId)
    message.success(`已批量修改 ${updatedCount} 条申购记录`)
    showBatchEdit.value = false
    checkedRowKeys.value = []
    await Promise.all([load(), loadFilterOptions()])
  } catch (error) {
    message.error(error instanceof Error ? error.message : '批量修改失败')
  } finally {
    batchUpdating.value = false
  }
}

onMounted(() => {
  void loadFilterOptions()
  // 列表首载由 usePagedTable（immediate）触发
})
</script>

<template>
  <div class="page purchase-records-page">
    <ExportLoadingOverlay :show="resultExporting" />
    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <div class="filter-grid" :class="{ 'is-collapsed': !filterExpanded }">
          <label class="filter-field">
            <span>物资名称</span>
            <n-input
              v-model:value="filters.name"
              placeholder="输入物资名称"
              clearable
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>型号规格</span>
            <n-input
              v-model:value="filters.model_spec"
              placeholder="输入型号规格"
              clearable
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>追溯号</span>
            <n-input
              v-model:value="filters.trace_no"
              placeholder="输入追溯号"
              clearable
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>申购单号</span>
            <n-input
              v-model:value="filters.purchase_order_no"
              placeholder="输入申购单号"
              clearable
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>提报员工</span>
            <pinyin-select
              v-model:value="filters.actual_demand_person"
              :options="actualDemandPersonOptions"
              placeholder="选择或搜索提报员工"
              filterable
              clearable
            />
          </label>
          <label class="filter-field">
            <span>实际需求人</span>
            <pinyin-select
              v-model:value="filters.purchase_responsible"
              :options="purchaseResponsibleOptions"
              placeholder="选择或搜索实际需求人"
              filterable
              clearable
            />
          </label>
          <label class="filter-field">
            <span>业务员</span>
            <pinyin-select
              v-model:value="filters.salesperson"
              :options="salespersonOptions"
              placeholder="选择或搜索业务员"
              filterable
              clearable
            />
          </label>
          <label class="filter-field">
            <span>申购状态</span>
            <pinyin-select
              v-model:value="filters.status"
              :options="statusOptions"
              clearable
              filterable
              placeholder="选择或搜索状态"
            />
          </label>
          <label class="filter-field">
            <span>子项号</span>
            <pinyin-select
              v-model:value="filters.subitem_no"
              :options="subitemOptions"
              clearable
              filterable
              placeholder="选择或搜索子项号"
            />
          </label>
          <label class="filter-field">
            <span>用途</span>
            <n-input
              v-model:value="filters.usage"
              placeholder="输入用途关键字"
              clearable
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>项目</span>
            <n-select v-model:value="filters.project_id" :options="projectOptions" />
          </label>
        </div>
        <div class="filter-extras-actions">
          <div class="filter-actions">
            <span v-if="activeFilterCount" class="filter-count">
              已启用 {{ activeFilterCount }} 项
            </span>
            <FilterExpandButton v-model:expanded="filterExpanded" />
            <ColumnVisibilityPicker
              :value="visibleColumnKeys"
              :options="fieldOptions"
              storage-key="procurement.purchase-records.visible-columns.v5"
              @update:value="setVisibleColumnKeys"
            />
            <div class="filter-action-buttons">
              <n-space align="center">
                <ActionMenuButton
                  v-if="canWrite"
                  :label="`批量（${selectedRecords.length}）`"
                  aria-label="打开批量操作菜单"
                  :options="batchOptions"
                  @select="handleBatchSelect"
                />
                <n-button v-if="canWrite" secondary :disabled="!canReorder" @click="openReorder"
                  >调整顺序</n-button
                >
                <n-tag :bordered="false" round type="info">共 {{ total }} 条记录</n-tag>
                <ExportButton
                  :options="exportOptions"
                  :loading="resultExporting"
                  @select="handleExport"
                />
              </n-space>

              <n-button @click="resetFilters">重置</n-button>
              <n-button type="primary" @click="query">查询</n-button>
            </div>
          </div>
        </div>
      </div>
    </n-card>
    <div ref="tableAreaRef">
      <n-card class="records-card data-card" :bordered="false">
        <DataTable
          v-model:selected-keys="checkedRowKeys"
          embedded
          storage-key="procurement/purchase-requests"
          :columns="columns"
          :data="items"
          :loading="loading"
          :remote="true"
          :row-props="rowProps"
          :row-selectable="() => auth.can('purchase:write')"
          :row-number-offset="(page - 1) * pageSize"
          :row-key="(row: PurchaseRecord) => row.line_id"
        />
        <div class="pagination-bar">
          <ResponsivePagination
            v-model:page="page"
            v-model:page-size="pageSize"
            :item-count="total"
            :page-sizes="[10, 20, 50, 100, 200]"
            show-size-picker
            @update:page="changePage"
            @update:page-size="changePageSize"
          />
        </div>
      </n-card>
    </div>
    <FormSurface
      :show="showBatchEdit"
      title="批量修改申购记录"
      modal-width="min(760px, calc(100vw - 32px))"
      @update:show="showBatchEdit = $event"
      @close="showBatchEdit = false"
      @mask-click="showBatchEdit = false"
      @esc="showBatchEdit = false"
    >
      <n-alert type="info">
        已选择 {{ selectedRecords.length }}
        条记录。仅勾选的字段会被统一修改；单据共享字段会同步影响同一申购单下的其他物资。
      </n-alert>
      <n-scrollbar
        style="max-height: var(--dialog-body-max-height)"
        content-style="padding-right: var(--dialog-scroll-gutter)"
      >
        <n-form label-placement="top" size="small" :show-feedback="false">
          <div class="form-grid batch-edit-grid">
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_plan_date">
                  修改需求日期
                </n-checkbox>
              </template>
              <n-date-picker
                v-model:value="batchEditForm.plan_date"
                type="date"
                class="full-width"
                :disabled="!batchEditForm.update_plan_date"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_purchase_order_no">
                  修改申购单号
                </n-checkbox>
              </template>
              <n-input
                v-model:value="batchEditForm.purchase_order_no"
                maxlength="128"
                placeholder="留空将清除申购单号"
                :disabled="!batchEditForm.update_purchase_order_no"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_trace_no">修改追溯号</n-checkbox>
              </template>
              <n-input
                v-model:value="batchEditForm.trace_no"
                maxlength="128"
                placeholder="留空将清除追溯号"
                :disabled="!batchEditForm.update_trace_no"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_contract_no"
                  >修改合同号</n-checkbox
                >
              </template>
              <n-input
                v-model:value="batchEditForm.contract_no"
                maxlength="128"
                placeholder="留空将清除合同号"
                :disabled="!batchEditForm.update_contract_no"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_vessel_no">修改船号</n-checkbox>
              </template>
              <n-input
                v-model:value="batchEditForm.vessel_no"
                maxlength="128"
                placeholder="留空将清除船号"
                :disabled="!batchEditForm.update_vessel_no"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_consolidation_date">
                  修改集港日期
                </n-checkbox>
              </template>
              <n-date-picker
                v-model:value="batchEditForm.consolidation_date"
                type="date"
                class="full-width"
                clearable
                :disabled="!batchEditForm.update_consolidation_date"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_consolidation_port">
                  修改集港港口
                </n-checkbox>
              </template>
              <n-input
                v-model:value="batchEditForm.consolidation_port"
                maxlength="128"
                placeholder="留空将清除集港港口"
                :disabled="!batchEditForm.update_consolidation_port"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_sailing_date">
                  修改发船日期
                </n-checkbox>
              </template>
              <n-date-picker
                v-model:value="batchEditForm.sailing_date"
                type="date"
                class="full-width"
                clearable
                :disabled="!batchEditForm.update_sailing_date"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_contract_sign_date">
                  修改合同签订日期
                </n-checkbox>
              </template>
              <n-date-picker
                v-model:value="batchEditForm.contract_sign_date"
                type="date"
                class="full-width"
                clearable
                :disabled="!batchEditForm.update_contract_sign_date"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_unit_price">
                  修改单价
                </n-checkbox>
              </template>
              <n-input-number
                v-model:value="batchEditForm.unit_price"
                class="full-width"
                :min="0"
                :precision="2"
                placeholder="留空表示清空单价"
                :disabled="!batchEditForm.update_unit_price"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_purchase_date">
                  修改申购日期
                </n-checkbox>
              </template>
              <n-date-picker
                v-model:value="batchEditForm.purchase_date"
                type="date"
                class="full-width"
                clearable
                :disabled="!batchEditForm.update_purchase_date"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_actual_demand_person">
                  修改提报员工
                </n-checkbox>
              </template>
              <pinyin-select
                v-model:value="batchEditForm.actual_demand_person"
                :options="actualDemandPersonOptions"
                filterable
                tag
                placeholder="选择或输入提报员工"
                :disabled="!batchEditForm.update_actual_demand_person"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_purchase_responsible">
                  修改实际需求人
                </n-checkbox>
              </template>
              <pinyin-select
                v-model:value="batchEditForm.purchase_responsible"
                :options="purchaseResponsibleOptions"
                filterable
                tag
                placeholder="选择或输入实际需求人"
                :disabled="!batchEditForm.update_purchase_responsible"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_salesperson"
                  >修改业务员</n-checkbox
                >
              </template>
              <pinyin-select
                v-model:value="batchEditForm.salesperson"
                :options="salespersonOptions"
                filterable
                tag
                clearable
                placeholder="留空将清除业务员"
                :disabled="!batchEditForm.update_salesperson"
              />
            </n-form-item>
            <n-form-item>
              <template #label>
                <n-checkbox v-model:checked="batchEditForm.update_status">修改申购状态</n-checkbox>
              </template>
              <n-input
                v-model:value="batchEditForm.status"
                maxlength="128"
                placeholder="输入申购状态"
                :disabled="!batchEditForm.update_status"
              />
            </n-form-item>
          </div>
          <n-form-item>
            <template #label>
              <n-checkbox v-model:checked="batchEditForm.update_record_remark">
                修改申购记录备注
              </n-checkbox>
            </template>
            <n-input
              v-model:value="batchEditForm.record_remark"
              type="textarea"
              maxlength="1000"
              show-count
              placeholder="留空将清除申购记录备注"
              :disabled="!batchEditForm.update_record_remark"
            />
          </n-form-item>
        </n-form>
      </n-scrollbar>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showBatchEdit = false">取消</n-button>
          <n-button
            type="primary"
            :loading="batchUpdating"
            :disabled="batchChangedCount === 0"
            @click="batchUpdate"
          >
            保存修改（{{ batchChangedCount }} 项）
          </n-button>
        </n-space>
      </template>
    </FormSurface>
    <PurchaseRecordDetailModal
      :show="showEdit"
      :record="editing"
      @update:show="onDetailShow"
      @saved="onRecordSaved"
      @deleted="onRecordDeleted"
      @restored="onRecordRestored"
      @reapply-created="onReapplyCreated"
    />
    <ReorderDialog
      v-model:show="showReorder"
      title="调整申购记录顺序"
      :items="reorderItems"
      :loading="reorderSaving"
      @save="saveReorder"
    />
    <ShareLinkDialog
      v-model:show="showShare"
      share-type="purchase_record"
      :item-ids="selectedRecords.map((item) => item.line_id)"
      title="申购记录"
    />
  </div>
</template>

<style scoped></style>
