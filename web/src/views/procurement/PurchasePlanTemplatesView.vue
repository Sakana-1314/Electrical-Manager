<script setup lang="ts">
import ResponsivePagination from '@/components/ResponsivePagination.vue'
import DataTable from '@/components/data/DataTable.vue'
import { computed, h, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  type DataTableBaseColumn,
  type DataTableColumns,
  type FormInst,
  type FormRules,
  useDialog,
  useMessage,
} from 'naive-ui'
import type { FileObject, MaterialCodeLibrary, PurchasePlanTemplate } from '@/api/generated'
import { purchasePlanTemplateApi } from '@/api/purchasePlanTemplates'
import { useAuthStore } from '@/stores/auth'
import { useProjectStore } from '@/stores/project'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import FilterExpandButton from '@/components/FilterExpandButton.vue'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import ImageUploader from '@/components/ImageUploader.vue'
import FormSurface from '@/components/FormSurface.vue'
import MaterialCodeSelector from '@/components/MaterialCodeSelector.vue'
import QuantityInput from '@/components/QuantityInput.vue'
import {
  defaultDemandDepartment,
  defaultPurchaseUrgency,
  purchaseCategoryOptions,
  purchaseUrgencyOptions,
} from '@/constants/purchase'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { usePagedTable } from '@/composables/usePagedTable'
import { useShiftWheelHorizontalScroll } from '@/composables/useShiftWheelHorizontalScroll'
import { useFormDiff } from '@/composables/useFormDiff'
import { useMaskCloseGuard } from '@/composables/useMaskCloseGuard'
import { useSubmitKey } from '@/composables/useSubmitKey'
import { submitConfig } from '@/api/idempotency'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import { renderMaterialCode, renderQuantityWithUnit, renderTwoLineText } from '@/utils/tableText'
import { formatShanghaiTime } from '@/utils/time'
import { routeQueryString } from '@/utils/routeQuery'
import PinyinSelect from '@/components/PinyinSelect.vue'

const auth = useAuthStore()
const projectStore = useProjectStore()
const message = useMessage()
const dialog = useDialog()
const rowClickGuard = createTableRowClickGuard()
const filterExpanded = ref(false)

interface TemplateFilters {
  name: string
  model_spec: string
  actual_demand_person: string | null
  purchase_responsible: string | null
  category: string | null
}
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
} = usePagedTable<PurchasePlanTemplate, TemplateFilters>({
  fetch: (f, pager) =>
    purchasePlanTemplateApi.templates({
      page: pager.page,
      page_size: pager.page_size,
      name: f.name.trim() || undefined,
      model_spec: f.model_spec.trim() || undefined,
      actual_demand_person: f.actual_demand_person?.trim() || undefined,
      purchase_responsible: f.purchase_responsible?.trim() || undefined,
      category: f.category || undefined,
    }),
  initialFilters: () => ({
    name: '',
    model_spec: '',
    actual_demand_person: null,
    purchase_responsible: null,
    category: null,
  }),
  urlSync: {
    routeName: 'purchase-plan-templates',
    fromQuery: (route) => ({
      name: routeQueryString(route.query.name),
      model_spec: routeQueryString(route.query.model_spec),
      actual_demand_person: routeQueryString(route.query.actual_demand_person) || null,
      purchase_responsible: routeQueryString(route.query.purchase_responsible) || null,
      category: routeQueryString(route.query.category) || null,
    }),
    toQuery: (f) => ({
      name: f.name,
      model_spec: f.model_spec,
      actual_demand_person: f.actual_demand_person || undefined,
      purchase_responsible: f.purchase_responsible || undefined,
      category: f.category || undefined,
    }),
  },
})

const filterOptions = ref<{
  actual_demand_persons: string[]
  purchase_responsibles: string[]
  categories: string[]
}>({ actual_demand_persons: [], purchase_responsibles: [], categories: [] })
const actualDemandPersonOptions = computed(() =>
  filterOptions.value.actual_demand_persons.map((value) => ({ label: value, value })),
)
const purchaseResponsibleOptions = computed(() =>
  filterOptions.value.purchase_responsibles.map((value) => ({ label: value, value })),
)
const categoryOptions = computed(() => {
  const values = new Set([
    ...purchaseCategoryOptions.map((option) => option.value),
    ...filterOptions.value.categories,
  ])
  return [...values].map((value) => ({ label: value, value }))
})
const activeFilterCount = computed(
  () =>
    [
      filters.name.trim(),
      filters.model_spec.trim(),
      filters.actual_demand_person,
      filters.purchase_responsible,
      filters.category,
    ].filter(Boolean).length,
)

async function loadFilterOptions() {
  try {
    filterOptions.value = await purchasePlanTemplateApi.templateFilterOptions()
  } catch {
    // 筛选下拉加载失败不阻断页面
  }
}

const show = ref(false)
const editing = ref<PurchasePlanTemplate | null>(null)
const saving = ref(false)
const deleting = ref(false)
const generating = ref(false)
const checkedRowKeys = ref<Array<string | number>>([])
const showBatchGenerate = ref(false)
const batchGenerating = ref(false)
const batchProjectId = ref<number | null>(null)
const batchSubmitKey = useSubmitKey()
const selectedTemplateIds = computed(() =>
  checkedRowKeys.value.map(Number).filter((id) => Number.isInteger(id) && id > 0),
)
const batchProjectOptions = computed(() =>
  projectStore.enabledProjects.map((item) => ({ label: item.name, value: item.id })),
)
watch(items, () => {
  checkedRowKeys.value = []
})
const tableAreaRef = ref<HTMLElement | null>(null)
const isTableFullscreen = ref(false)
const formRef = ref<FormInst | null>(null)
const images = ref<FileObject[]>([])
/** 图片附件是否还有在途上传：有则禁用保存，避免 `image_ids` 漏掉还没传完的图。 */
const imagesUploading = ref(false)
const createAdvancedSections = ref<string[]>([])

const form = reactive({
  material_code: '',
  category: '',
  urgency: defaultPurchaseUrgency,
  demand_department: defaultDemandDepartment,
  name: '',
  model_spec: '',
  unit_name: '',
  actual_demand_person: '',
  purchase_responsible: '',
  planned_qty: '',
  usage: '',
  subitem_no: '',
  remark: '',
})
const rules: FormRules = {
  name: { required: true, message: '请输入名称' },
  model_spec: { required: true, message: '请输入型号规格' },
  actual_demand_person: { required: true, message: '请输入提报员工' },
  purchase_responsible: { required: true, message: '请输入实际需求人' },
  planned_qty: [
    { required: true, message: '请输入计划数量' },
    {
      validator: () => Boolean(form.unit_name.trim()),
      message: '请输入计量单位',
      trigger: ['blur', 'change'],
    },
  ],
  usage: { required: true, message: '请输入用途' },
}

const {
  changedCount: changedFieldCount,
  isDirty: formDirty,
  markClean: markFormClean,
} = useFormDiff(() => ({
  ...form,
  image_ids: images.value.map((image) => image.id),
}))

const { requestClose } = useMaskCloseGuard({
  isDirty: () => formDirty.value,
  close: () => {
    show.value = false
  },
})

useShiftWheelHorizontalScroll(tableAreaRef)

type TemplateColumnKey =
  | 'material_code'
  | 'category'
  | 'urgency'
  | 'demand_department'
  | 'name'
  | 'model_spec'
  | 'planned_qty'
  | 'unit_name'
  | 'actual_demand_person'
  | 'purchase_responsible'
  | 'subitem_no'
  | 'usage'
  | 'images'
  | 'remark'
  | 'created_at'

const availableColumns: Array<{
  key: TemplateColumnKey
  label: string
  /** 不在列表与列显隐里出现的列（如并入「数量」的计量单位）。 */
  hidden?: boolean
  column: DataTableBaseColumn<PurchasePlanTemplate>
}> = [
  {
    key: 'material_code',
    label: '物料编码',
    column: {
      title: '物料编码',
      key: 'material_code',
      width: tableColumnWidths.codeNarrow,
      render: (row) => renderMaterialCode(row.material_code),
    },
  },
  {
    key: 'category',
    label: '类别',
    column: {
      title: '类别',
      key: 'category',
      width: tableColumnWidths.status,
      render: (row) => renderTwoLineText(row.category, '-'),
    },
  },
  {
    key: 'urgency',
    label: '紧急程度',
    column: {
      title: '紧急程度',
      key: 'urgency',
      width: tableColumnWidths.status,
      render: (row) => renderTwoLineText(row.urgency, '-'),
    },
  },
  {
    key: 'demand_department',
    label: '需求部门',
    column: {
      title: '需求部门',
      key: 'demand_department',
      width: tableColumnWidths.department,
      render: (row) => renderTwoLineText(row.demand_department, '-'),
    },
  },
  {
    key: 'name',
    label: '名称',
    column: {
      title: '名称',
      key: 'name',
      width: tableColumnWidths.name,
      render: (row) => renderTwoLineText(row.name),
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
    key: 'planned_qty',
    label: '数量',
    // 列表把「计划数量 + 计量单位」合成一列展示（如「12 个」）：单看数量没有参照。
    // 列键仍是 planned_qty（后端排序白名单以此为准）。
    column: {
      title: '数量',
      key: 'planned_qty',
      width: tableColumnWidths.quantityWithUnit,
      render: (row) => renderQuantityWithUnit(row.planned_qty, row.unit_name, '-'),
    },
  },
  {
    key: 'unit_name',
    label: '计量单位',
    // 列表不单独显示（并入上面的「数量」）。
    hidden: true,
    column: {
      title: '计量单位',
      key: 'unit_name',
      width: tableColumnWidths.unit,
      render: (row) => renderTwoLineText(row.unit_name, '-'),
    },
  },
  {
    key: 'actual_demand_person',
    label: '提报员工',
    column: {
      title: '提报员工',
      key: 'actual_demand_person',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.actual_demand_person, '-'),
    },
  },
  {
    key: 'purchase_responsible',
    label: '实际需求人',
    column: {
      title: '实际需求人',
      key: 'purchase_responsible',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.purchase_responsible, '-'),
    },
  },
  {
    key: 'subitem_no',
    label: '子项号',
    column: {
      title: '子项号',
      key: 'subitem_no',
      width: tableColumnWidths.person,
      render: (row) => renderTwoLineText(row.subitem_no, '-'),
    },
  },
  {
    key: 'usage',
    label: '用途',
    column: {
      title: '用途',
      key: 'usage',
      width: tableColumnWidths.text,
      render: (row) => renderTwoLineText(row.usage, '-'),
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
  {
    key: 'remark',
    label: '备注',
    column: {
      title: '备注',
      key: 'remark',
      width: tableColumnWidths.text,
      render: (row) => renderTwoLineText(row.remark, '-'),
    },
  },
  {
    key: 'created_at',
    label: '创建时间',
    column: {
      title: '创建时间',
      key: 'created_at',
      width: tableColumnWidths.datetime,
      render: (row) => formatShanghaiTime(row.created_at),
    },
  },
]
/** 列表里真正可显示 / 可勾选的列（hidden 的并入其它列，不出现）。 */
const displayColumns = availableColumns.filter((item) => !item.hidden)
const visibleColumnKeys = ref<TemplateColumnKey[]>(displayColumns.map((item) => item.key))
const fieldOptions = displayColumns.map((item) => ({ label: item.label, value: item.key }))
const columns = computed<DataTableColumns<PurchasePlanTemplate>>(() =>
  preventTableColumnCompression([
    ...displayColumns
      .filter((item) => visibleColumnKeys.value.includes(item.key))
      .map((item) => item.column),
  ]),
)
function setVisibleColumnKeys(value: string[]) {
  visibleColumnKeys.value = value as TemplateColumnKey[]
}

function rowProps(row: PurchasePlanTemplate) {
  const interactive = auth.can('purchase:write')
  return {
    style: interactive ? 'cursor: pointer' : undefined,
    onMousedown: rowClickGuard.onMouseDown,
    onClick: (event: MouseEvent) => {
      if (!interactive) return
      if (rowClickGuard.shouldIgnore(event)) return
      openEdit(row)
    },
  }
}
function syncTableFullscreen() {
  isTableFullscreen.value = document.fullscreenElement === tableAreaRef.value
}
async function toggleTableFullscreen() {
  const tableArea = tableAreaRef.value
  if (!tableArea?.requestFullscreen) {
    message.warning('当前浏览器不支持全屏显示')
    return
  }
  try {
    if (document.fullscreenElement === tableArea) await document.exitFullscreen()
    else await tableArea.requestFullscreen()
  } catch {
    message.error('切换全屏失败')
  }
}

function openCreate() {
  editing.value = null
  Object.assign(form, {
    material_code: '',
    category: '',
    urgency: defaultPurchaseUrgency,
    demand_department: defaultDemandDepartment,
    name: '',
    model_spec: '',
    unit_name: '',
    actual_demand_person: '',
    purchase_responsible: '',
    planned_qty: '',
    usage: '',
    subitem_no: '',
    remark: '',
  })
  images.value = []
  createAdvancedSections.value = []
  show.value = true
  markFormClean()
}
function openEdit(row: PurchasePlanTemplate) {
  editing.value = row
  Object.assign(form, {
    material_code: row.material_code || '',
    category: row.category || '',
    urgency: row.urgency,
    demand_department: row.demand_department,
    name: row.name,
    model_spec: row.model_spec,
    unit_name: row.unit_name,
    actual_demand_person: row.actual_demand_person,
    purchase_responsible: row.purchase_responsible,
    planned_qty: row.planned_qty,
    usage: row.usage,
    subitem_no: row.subitem_no || '',
    remark: row.remark || '',
  })
  images.value = [...row.images]
  createAdvancedSections.value = []
  show.value = true
  markFormClean()
}
function applyMaterialCode(item: MaterialCodeLibrary) {
  form.material_code = item.material_code
  if (item.name?.trim()) form.name = item.name
  if (item.model_spec?.trim()) form.model_spec = item.model_spec
  form.unit_name = item.unit_name
}
async function save() {
  await formRef.value?.validate()
  saving.value = true
  try {
    const payload = {
      ...form,
      subitem_no: form.subitem_no?.trim() || undefined,
      image_ids: images.value.map((image) => image.id),
    }
    if (editing.value) {
      await purchasePlanTemplateApi.updateTemplate(editing.value.id, {
        ...payload,
        version: editing.value.version,
      })
      message.success('周期性计划已保存')
    } else {
      await purchasePlanTemplateApi.createTemplate(payload)
      message.success('周期性计划已创建')
    }
    show.value = false
    markFormClean()
    editing.value = null
    page.value = 1
    await Promise.all([load(), loadFilterOptions()])
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally {
    saving.value = false
  }
}
async function deleteTemplate() {
  const target = editing.value
  if (!target) return
  deleting.value = true
  try {
    await purchasePlanTemplateApi.deleteTemplate(target.id, target.version)
    message.success('周期性计划已删除')
    show.value = false
    markFormClean()
    editing.value = null
    if (items.value.length === 1 && page.value > 1) page.value -= 1
    await Promise.all([load(), loadFilterOptions()])
  } catch (error) {
    message.error(error instanceof Error ? error.message : '删除失败')
  } finally {
    deleting.value = false
  }
}
function confirmDelete(row: PurchasePlanTemplate) {
  dialog.warning({
    draggable: true,
    title: '删除周期性计划',
    content: `确认删除“${row.name}”这条周期性计划吗？删除后不可恢复（不影响已生成的申购计划）。`,
    positiveText: '确认删除',
    negativeText: '取消',
    onPositiveClick: () => {
      editing.value = row
      void deleteTemplate()
    },
  })
}
async function generatePlan(row: PurchasePlanTemplate) {
  generating.value = true
  try {
    const material = await purchasePlanTemplateApi.generatePurchasePlan(row.id)
    message.success(`已生成申购计划「${material.name}」，需求日期为今天`)
    await Promise.all([load(), loadFilterOptions()])
  } catch (error) {
    message.error(error instanceof Error ? error.message : '生成失败')
  } finally {
    generating.value = false
  }
}
function confirmGenerate(row: PurchasePlanTemplate) {
  dialog.info({
    draggable: true,
    title: '生成申购计划',
    content: `将按“${row.name}”模板生成一条需求日期为今天的申购计划（模板本身不会被删除或修改）。确定继续吗？`,
    positiveText: '生成',
    negativeText: '取消',
    onPositiveClick: () => void generatePlan(row),
  })
}
function resolveDefaultBatchProjectId(): number | null {
  const enabled = projectStore.enabledProjects
  const current = projectStore.currentProjectId
  if (current !== null && enabled.some((item) => item.id === current)) return current
  return (enabled.find((item) => item.is_default) ?? enabled[0])?.id ?? null
}
function openBatchGenerate() {
  if (!selectedTemplateIds.value.length) {
    message.warning('请先选择至少一条周期性计划')
    return
  }
  batchProjectId.value = resolveDefaultBatchProjectId()
  batchSubmitKey.reset()
  showBatchGenerate.value = true
}
async function submitBatchGenerate() {
  const projectId = batchProjectId.value
  if (projectId === null) {
    message.error('请选择目标项目')
    return
  }
  if (!selectedTemplateIds.value.length) {
    message.warning('请先选择至少一条周期性计划')
    return
  }
  batchGenerating.value = true
  try {
    const created = await purchasePlanTemplateApi.batchGeneratePurchasePlans(
      selectedTemplateIds.value,
      projectId,
      submitConfig(batchSubmitKey.current({ template_ids: selectedTemplateIds.value, projectId })),
    )
    message.success(`已生成 ${created.length} 条申购计划（需求日期为今天）`)
    showBatchGenerate.value = false
    batchSubmitKey.reset()
    checkedRowKeys.value = []
  } catch (error) {
    message.error(error instanceof Error ? error.message : '添加失败')
  } finally {
    batchGenerating.value = false
  }
}
onMounted(() => {
  document.addEventListener('fullscreenchange', syncTableFullscreen)
  void loadFilterOptions()
})
onBeforeUnmount(() => {
  document.removeEventListener('fullscreenchange', syncTableFullscreen)
})
</script>

<template>
  <div class="page">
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
            <span>类别</span>
            <pinyin-select
              v-model:value="filters.category"
              :options="categoryOptions"
              placeholder="选择类别"
              filterable
              clearable
            />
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
              storage-key="procurement.purchase-plan-templates.visible-columns.v1"
              @update:value="setVisibleColumnKeys"
            />
            <div class="filter-action-buttons">
              <n-space>
                <n-button v-if="auth.can('purchase:write')" type="primary" @click="openCreate">
                  新建周期性计划
                </n-button>
                <n-button
                  v-if="auth.can('purchase:write')"
                  type="primary"
                  secondary
                  :disabled="selectedTemplateIds.length === 0"
                  @click="openBatchGenerate"
                >
                  添加到计划{{
                    selectedTemplateIds.length ? `（${selectedTemplateIds.length}）` : ''
                  }}
                </n-button>
              </n-space>

              <n-button @click="resetFilters">重置</n-button>
              <n-button type="primary" @click="query">查询</n-button>
            </div>
          </div>
        </div>
      </div>
    </n-card>
    <div ref="tableAreaRef" class="purchase-plan-table-area">
      <n-button
        class="table-fullscreen-toggle"
        :class="{ 'is-fullscreen': isTableFullscreen }"
        quaternary
        circle
        size="small"
        :title="isTableFullscreen ? '退出表格全屏' : '表格全屏'"
        :aria-label="isTableFullscreen ? '退出表格全屏' : '表格全屏'"
        @click="toggleTableFullscreen"
      />
      <n-card class="data-card">
        <DataTable
          v-model:selected-keys="checkedRowKeys"
          embedded
          storage-key="procurement/purchase-plan-templates"
          :columns="columns"
          :data="items"
          :loading="loading"
          :remote="true"
          :row-props="rowProps"
          :row-selectable="() => auth.can('purchase:write')"
          :row-number-offset="(page - 1) * pageSize"
          :row-key="(row: PurchasePlanTemplate) => row.id"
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
      :show="show"
      :title="editing ? '编辑周期性计划' : '新建周期性计划'"
      modal-width="min(680px, calc(100vw - 24px))"
      @update:show="show = $event"
      @close="requestClose"
      @mask-click="requestClose"
      @esc="requestClose"
    >
      <n-form ref="formRef" :model="form" :rules="rules" label-placement="top" size="small">
        <div class="form-grid">
          <n-form-item label="物料编码">
            <MaterialCodeSelector
              :model-value="form.material_code || ''"
              :default-name="form.name"
              :default-model-spec="form.model_spec"
              @update:model-value="form.material_code = $event"
              @select="applyMaterialCode"
            />
          </n-form-item>
          <n-form-item label="名称" path="name">
            <n-input v-model:value="form.name" maxlength="128" />
          </n-form-item>
          <n-form-item label="型号规格" path="model_spec">
            <n-input v-model:value="form.model_spec" maxlength="255" />
          </n-form-item>
          <n-form-item label="紧急程度">
            <n-select v-model:value="form.urgency" :options="purchaseUrgencyOptions" />
          </n-form-item>
          <n-form-item label="计划数量 / 计量单位" path="planned_qty">
            <n-input-group>
              <QuantityInput
                v-model:value="form.planned_qty"
                :decimal-places="1"
                class="quantity-input"
              />
              <n-input
                v-model:value="form.unit_name"
                maxlength="32"
                placeholder="计量单位"
                class="quantity-unit-select"
              />
            </n-input-group>
          </n-form-item>
          <n-form-item label="提报员工" path="actual_demand_person">
            <n-input
              v-model:value="form.actual_demand_person"
              maxlength="128"
              placeholder="填写提出需求的员工"
            />
          </n-form-item>
          <n-form-item label="实际需求人" path="purchase_responsible">
            <n-input
              v-model:value="form.purchase_responsible"
              maxlength="128"
              placeholder="填写作为实际需求人的车间负责人"
            />
          </n-form-item>
          <n-form-item label="子项号">
            <n-input v-model:value="form.subitem_no" maxlength="64" placeholder="选填" />
          </n-form-item>
          <n-form-item label="用途" path="usage">
            <n-input v-model:value="form.usage" maxlength="500" />
          </n-form-item>
        </div>
        <n-collapse v-model:expanded-names="createAdvancedSections" class="create-advanced-fields">
          <n-collapse-item name="advanced">
            <template #header>
              <span class="advanced-header">更多设置</span>
            </template>
            <div class="form-grid">
              <n-form-item label="类别">
                <pinyin-select
                  v-model:value="form.category"
                  :options="categoryOptions"
                  filterable
                  clearable
                  placeholder="选择类别"
                />
              </n-form-item>
              <n-form-item label="需求部门">
                <n-input v-model:value="form.demand_department" maxlength="128" />
              </n-form-item>
            </div>
          </n-collapse-item>
        </n-collapse>
        <n-form-item label="备注"
          ><n-input v-model:value="form.remark" type="textarea" maxlength="1000" show-count
        /></n-form-item>
        <n-form-item label="图片附件"
          ><ImageUploader v-model:files="images" v-model:busy="imagesUploading"
        /></n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="space-between">
          <n-space justify="start">
            <n-button
              v-if="editing && auth.can('purchase:write')"
              type="primary"
              secondary
              :loading="generating"
              @click="confirmGenerate(editing)"
            >
              生成申购计划
            </n-button>
            <n-button
              v-if="editing && auth.can('purchase:write')"
              type="error"
              ghost
              :loading="deleting"
              @click="confirmDelete(editing)"
            >
              删除
            </n-button>
          </n-space>
          <n-space justify="end">
            <n-button @click="requestClose">取消</n-button>
            <n-button type="primary" :loading="saving" :disabled="imagesUploading" @click="save">{{
              editing ? `保存修改（${changedFieldCount} 项）` : '保存'
            }}</n-button>
          </n-space>
        </n-space>
      </template>
    </FormSurface>
    <n-modal
      v-model:show="showBatchGenerate"
      preset="card"
      draggable
      title="添加到申购计划"
      style="width: min(460px, calc(100vw - 24px))"
      :mask-closable="false"
    >
      <n-alert type="info" style="margin-bottom: 12px">
        已选择
        {{ selectedTemplateIds.length }}
        条周期性计划，将各生成一条需求日期为今天的申购计划（模板本身不变）。
      </n-alert>
      <n-form label-placement="top" size="small">
        <n-form-item label="目标项目" required>
          <n-select
            v-model:value="batchProjectId"
            :options="batchProjectOptions"
            placeholder="选择项目"
          />
        </n-form-item>
      </n-form>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showBatchGenerate = false">取消</n-button>
          <n-button
            type="primary"
            :loading="batchGenerating"
            :disabled="batchProjectId === null || selectedTemplateIds.length === 0"
            @click="submitBatchGenerate"
          >
            添加到计划
          </n-button>
        </n-space>
      </template>
    </n-modal>
  </div>
</template>

<style scoped>
.quantity-input {
  flex: 1;
}

.quantity-unit-select {
  width: var(--control-width-unit);
}

.create-advanced-fields {
  margin-bottom: var(--dialog-field-gap);
  overflow: hidden;
  border-radius: var(--dialog-block-radius);
  background: var(--color-panel);
}

.create-advanced-fields :deep(.n-collapse-item) {
  border-radius: var(--dialog-block-radius);
}

.create-advanced-fields :deep(.n-collapse-item__header) {
  padding: 10px 12px;
  transition: background-color 0.2s ease;
}

.create-advanced-fields :deep(.n-collapse-item__header:hover) {
  background: var(--color-panel-hover);
}

.create-advanced-fields :deep(.n-collapse-item__content-inner) {
  padding: 12px;
}

.advanced-header {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 500;
  color: var(--color-text);
}

.purchase-plan-table-area {
  position: relative;
}

.table-fullscreen-toggle {
  position: absolute;
  z-index: 2;
  top: 6px;
  right: 6px;
  width: 28px;
  height: 28px;
  color: var(--color-status-icon);
}

.table-fullscreen-toggle::before {
  width: 13px;
  height: 13px;
  border-top: 2px solid currentcolor;
  border-right: 2px solid currentcolor;
  border-top-right-radius: 1px;
  content: '';
  transition:
    color 0.18s ease,
    transform 0.18s ease;
}

.table-fullscreen-toggle.is-fullscreen::before {
  transform: rotate(180deg);
}

.table-fullscreen-toggle:hover {
  background: var(--color-status-icon-hover-bg);
  color: var(--color-status-icon-hover);
}

.purchase-plan-table-area:fullscreen {
  overflow: auto;
  padding: var(--page-gap);
  background: var(--color-bg);
}

.purchase-plan-table-area:fullscreen :deep(.n-card) {
  min-height: 100%;
}
</style>
