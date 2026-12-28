<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useDialog, useMessage, type FormInst, type FormRules } from 'naive-ui'
import { useRouter } from 'vue-router'
import type { FileObject, MaterialCodeLibrary, PurchaseMaterialWrite } from '@/api/generated'
import { procurementApi, type PurchaseMaterialRow, type PurchaseRecordRow } from '@/api/procurement'
import { useProjectStore } from '@/stores/project'
import { submitConfig } from '@/api/idempotency'
import ImageUploader from '@/components/ImageUploader.vue'
import FormSurface from '@/components/FormSurface.vue'
import MaterialCodeSelector from '@/components/MaterialCodeSelector.vue'
import PurchaseRecordHistoryDialog from '@/components/PurchaseRecordHistoryDialog.vue'
import PurchaseRecordDetailModal from '@/components/PurchaseRecordDetailModal.vue'
import QuantityInput from '@/components/QuantityInput.vue'
import {
  defaultDemandDepartment,
  defaultPurchasePlanStatus,
  defaultPurchaseUrgency,
  purchaseCategoryOptions,
  purchasePlanStatusOptions,
  purchaseUrgencyOptions,
} from '@/constants/purchase'
import { useMaskCloseGuard } from '@/composables/useMaskCloseGuard'
import { useSubmitKey } from '@/composables/useSubmitKey'
import { useFormDiff } from '@/composables/useFormDiff'
import { markListStale } from '@/composables/useListRefresh'
import { useAuthStore } from '@/stores/auth'
import {
  defaultPurchaseOrderNo,
  getLastPurchaseResponsible,
  purchaseOrderNoPayload,
  rememberPurchaseResponsible,
} from '@/utils/purchase'
import { dateToTimestamp, formatShanghaiTime, toShanghaiDate } from '@/utils/time'
import PinyinSelect from '@/components/PinyinSelect.vue'

const props = defineProps<{
  show: boolean
  /** 要查看/编辑的计划；传 `null` 表示新建。 */
  plan: PurchaseMaterialRow | null
  /** 列表筛选选项里出现的额外类别（与内置类别合并后作为下拉选项）。 */
  categories?: string[]
  /** 当前列表筛选的项目：新建计划时作为项目下拉的默认值（全部项目时不传）。 */
  defaultProjectId?: number | null
}>()
const emit = defineEmits<{
  'update:show': [value: boolean]
  /** 保存成功（`created` 为 true 表示是新建）。 */
  saved: [created: boolean]
  deleted: []
  /** 已转入申购记录，带回新记录的行 id。 */
  moved: [recordLineId: number]
  /** 「查历史」里的记录转为计划 / 再次申购成功：计划列表多了一条，父级按当前筛选重查。 */
  listChanged: []
}>()

const router = useRouter()
const auth = useAuthStore()
const projectStore = useProjectStore()
const message = useMessage()
const dialog = useDialog()
const canWrite = computed(() => auth.can('purchase:write'))
const editableStatusOptions = computed(() =>
  auth.can('system:admin')
    ? purchasePlanStatusOptions
    : purchasePlanStatusOptions.filter((option) => option.value !== '已归档'),
)
const projectOptions = computed(() => {
  const options = projectStore.enabledProjects.map((item) => ({
    label: item.name?.trim() || '未命名项目',
    value: item.id,
  }))
  // 编辑属于已停用项目的计划时，把当前项目补进选项以便正常显示与回填。
  const currentId = selectedProjectId.value
  if (currentId !== null && !options.some((option) => option.value === currentId)) {
    const current = projectStore.projects.find((item) => item.id === currentId)
    options.unshift({
      label: current?.name?.trim() || `项目 ${currentId}`,
      value: currentId,
    })
  }
  return options
})
const categoryOptions = computed(() => {
  const values = new Set([
    ...purchaseCategoryOptions.map((option) => option.value),
    ...(props.categories ?? []),
  ])
  return [...values].map((value) => ({ label: value, value }))
})

const showModel = computed({
  get: () => props.show,
  set: (value: boolean) => emit('update:show', value),
})

const editing = ref<PurchaseMaterialRow | null>(null)
const selectedProjectId = ref<number | null>(null)
const formRef = ref<FormInst | null>(null)
const saving = ref(false)
const submitKey = useSubmitKey()
const deleting = ref(false)
const copying = ref(false)
const showHistory = ref(false)
/** 历史记录点开的详情弹窗：与历史弹窗叠加显示，不跳转到申购记录页。 */
const showHistoryRecord = ref(false)
const historyRecord = ref<PurchaseRecordRow | null>(null)
/** 记录详情保存 / 删除后自增，触发历史列表按原条件重查。 */
const historyReloadToken = ref(0)
const images = ref<FileObject[]>([])
/** 图片附件是否还有在途上传：有则禁用保存，避免 `image_ids` 漏掉还没传完的图。 */
const imagesUploading = ref(false)
// 打开新建/编辑时由 resetCreateForm（默认今天）/syncEditForm（取记录值）赋值，避免组件挂载即固定日期。
const createPlanDate = ref<number | null>(null)
/**
 * 详情弹窗内的字段分组：字段多、一屏铺开会显拥挤，按业务域拆成 3 个 tab。
 * 保存校验失败时自动切到缺必填项的 tab（见 `firstIncompleteDetailTab`），
 * 否则隐藏 tab 上的报错用户看不到。
 */
type PlanDetailTab = 'material' | 'info' | 'notes'
const detailTab = ref<PlanDetailTab>('material')
const form = reactive<PurchaseMaterialWrite>({
  status: defaultPurchasePlanStatus,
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
  image_ids: [],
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

// 物料编码软校验：编码已存在于编码库时提示“已收录”，否则仅提示未收录，不阻断保存。
const materialCodeKnown = ref<boolean | null>(null)
let materialCodeCheckTimer: ReturnType<typeof setTimeout> | null = null
watch(
  () => form.material_code,
  (value) => {
    if (materialCodeCheckTimer) clearTimeout(materialCodeCheckTimer)
    if (!props.show) {
      materialCodeKnown.value = null
      return
    }
    const code = value?.trim() ?? ''
    if (!code) {
      materialCodeKnown.value = null
      return
    }
    materialCodeCheckTimer = setTimeout(async () => {
      try {
        const result = await procurementApi.materialCodeExists(code)
        materialCodeKnown.value = result.exists
      } catch {
        materialCodeKnown.value = null
      }
    }, 400)
  },
)
onBeforeUnmount(() => {
  if (materialCodeCheckTimer) clearTimeout(materialCodeCheckTimer)
})

/**
 * 未保存修改的脏判定：与打开时的快照比对。用快照而不是 `watch(deep)`，
 * 避免回填表单时被 watcher 的刷新时序误判成用户改动。
 */
const {
  changedCount: changedFieldCount,
  isDirty: formDirty,
  markClean: markFormClean,
} = useFormDiff(
  () => ({
    ...form,
    plan_date: createPlanDate.value,
    image_ids: images.value.map((image) => image.id),
    project_id: selectedProjectId.value,
  }),
  { ignore: ['version'] },
)
function isEditDirty(): boolean {
  return formDirty.value
}

function syncEditForm(row: PurchaseMaterialRow) {
  editing.value = row
  selectedProjectId.value = row.project_id ?? null
  Object.assign(form, {
    status: row.status,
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
    image_ids: row.images.map((image) => image.id),
    version: row.version,
  })
  images.value = [...row.images]
  createPlanDate.value = dateToTimestamp(row.plan_date)
  // 每次打开都回到第一个 tab：上次停在「备注与附件」不该让这次也先看到它
  detailTab.value = 'material'
  markFormClean()
  submitKey.reset()
}

/** 新建计划默认项目：列表筛选了具体项目就用它，否则用默认项目（无默认标记时取第一个启用项目）。 */
function resolveDefaultCreateProjectId(): number | null {
  const enabled = projectStore.enabledProjects
  const filterId = props.defaultProjectId ?? null
  if (filterId !== null && (enabled.length === 0 || enabled.some((item) => item.id === filterId)))
    return filterId
  const preferred = enabled.find((item) => item.is_default) ?? enabled[0]
  return preferred?.id ?? projectStore.currentProjectId ?? null
}

function resetCreateForm() {
  editing.value = null
  selectedProjectId.value = resolveDefaultCreateProjectId()
  Object.assign(form, {
    status: defaultPurchasePlanStatus,
    material_code: '',
    category: '',
    urgency: defaultPurchaseUrgency,
    demand_department: defaultDemandDepartment,
    name: '',
    model_spec: '',
    unit_name: '',
    actual_demand_person: '',
    purchase_responsible: getLastPurchaseResponsible(),
    planned_qty: '',
    usage: '',
    subitem_no: '',
    remark: '',
    image_ids: [],
    version: undefined,
  })
  images.value = []
  createPlanDate.value = Date.now()
  // 新建从第一个 tab 开始填
  detailTab.value = 'material'
  // 新建也要刷新脏基准：否则会拿上一条计划的基准去比，刚打开就判成「有未保存修改」
  markFormClean()
  submitKey.reset()
}

// 打开方式只由 props 决定：`plan` 有值即查看/编辑详情，`null` 即新建。
watch(
  () => [props.show, props.plan] as const,
  ([show, plan]) => {
    if (!show) return
    if (plan) syncEditForm(plan)
    else resetCreateForm()
  },
  { immediate: true },
)

function closeDetail() {
  showModel.value = false
}

const { requestClose: requestCloseDetail } = useMaskCloseGuard({
  isDirty: () => isEditDirty(),
  close: () => closeDetail(),
})

/** `@close` 必须返回 false，否则 naive-ui 自己会把 show 置 false，拦不住「继续编辑」。 */
function handleCloseClick(): false {
  requestCloseDetail()
  return false
}

function applyMaterialCode(item: MaterialCodeLibrary) {
  form.material_code = item.material_code
  if (item.name?.trim()) form.name = item.name
  if (item.model_spec?.trim()) form.model_spec = item.model_spec
  form.unit_name = item.unit_name
}

/** 缺必填项时返回所在 tab（含提示文案）：保存前先切过去，避免报错藏在别的 tab 里看不见。 */
function firstIncompleteDetailTab(): { tab: PlanDetailTab; message: string } | null {
  if (
    !form.name.trim() ||
    !form.model_spec.trim() ||
    !form.planned_qty ||
    !form.unit_name.trim() ||
    !form.usage.trim() ||
    !(form.actual_demand_person ?? '').trim() ||
    !(form.purchase_responsible ?? '').trim()
  ) {
    return {
      tab: 'material',
      message: '请完整填写物资申购：名称、型号规格、计划数量、计量单位、用途、提报员工、实际需求人',
    }
  }
  return null
}

async function save() {
  const projectId = selectedProjectId.value
  if (projectId === null) {
    detailTab.value = 'info'
    message.error('请选择项目')
    return
  }
  const planDate = createPlanDate.value
  if (!planDate) {
    detailTab.value = 'info'
    message.error('请选择需求日期')
    return
  }
  const incomplete = firstIncompleteDetailTab()
  if (incomplete) {
    detailTab.value = incomplete.tab
    message.error(incomplete.message)
    return
  }
  // 必填项已逐 tab 检查过；保留表单校验兜住规则变化（如数量格式），内联报错仍可见
  try {
    await formRef.value?.validate()
  } catch {
    return
  }
  saving.value = true
  try {
    form.image_ids = images.value.map((x) => x.id)
    const payload = {
      ...form,
      plan_date: toShanghaiDate(planDate),
      subitem_no: form.subitem_no?.trim() || undefined,
    }
    const created = !editing.value
    if (editing.value) {
      // 只在项目确实变化时携带 project_id；不变时不传，兼容仅接受旧字段的部署。
      const updatePayload =
        projectId !== editing.value.project_id ? { ...payload, project_id: projectId } : payload
      const config = submitConfig(submitKey.current(updatePayload))
      await procurementApi.updateMaterial(
        editing.value.id,
        updatePayload,
        editing.value.project_id,
        config,
      )
      message.success('申购计划已保存')
    } else {
      const config = submitConfig(submitKey.current(payload))
      await procurementApi.createMaterial(payload, projectId, config)
      rememberPurchaseResponsible(form.purchase_responsible || '')
      message.success('申购计划已创建')
    }
    submitKey.reset()
    markFormClean()
    closeDetail()
    emit('saved', created)
  } catch (e) {
    message.error(e instanceof Error ? e.message : '保存失败')
  } finally {
    saving.value = false
  }
}

function openInNewPage() {
  const target = editing.value
  if (!target) return
  // 详情页已移除：新标签页打开列表页并由 ?detail= 自动弹开同一条计划的详情弹窗
  const href = router.resolve({
    name: 'purchase-materials',
    query: { detail: String(target.id) },
  }).href
  window.open(href, '_blank')
}

async function copyPlan() {
  const target = editing.value
  if (!target) return
  copying.value = true
  try {
    await procurementApi.copyMaterials([target.id], target.project_id)
    message.success('申购计划已复制')
    closeDetail()
    emit('saved', true)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '复制失败')
  } finally {
    copying.value = false
  }
}

async function deletePlan() {
  const target = editing.value
  if (!target) return
  deleting.value = true
  try {
    await procurementApi.deleteMaterial(target.id, target.version, target.project_id)
    message.success('申购计划已删除')
    closeDetail()
    emit('deleted')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '删除失败')
  } finally {
    deleting.value = false
  }
}

function confirmDelete() {
  const target = editing.value
  if (!target) return
  dialog.warning({
    draggable: true,
    title: '删除申购计划',
    content: `确认删除“${target.name}”的这条申购计划吗？删除后不可恢复。`,
    positiveText: '确认删除',
    negativeText: '取消',
    onPositiveClick: deletePlan,
  })
}

/** 单条「转入申购记录」（计划必须已有物料编码）。 */
const showMove = ref(false)
const moving = ref(false)
const moveForm = reactive({
  purchase_order_no: defaultPurchaseOrderNo(),
  trace_no: '',
  contract_no: '',
  vessel_no: '',
  consolidation_date: null as number | null,
  consolidation_port: '',
  sailing_date: null as number | null,
  contract_sign_date: null as number | null,
  purchase_date: Date.now(),
  salesperson: '',
  status: '已申购',
  record_remark: '',
})

function openMove() {
  const target = editing.value
  if (!target) return
  if (!target.material_code) {
    message.warning('该计划还没有物料编码，请先补充后再转入申购记录')
    return
  }
  Object.assign(moveForm, {
    purchase_order_no: defaultPurchaseOrderNo(),
    trace_no: '',
    contract_no: '',
    vessel_no: '',
    consolidation_date: null,
    consolidation_port: '',
    sailing_date: null,
    contract_sign_date: null,
    purchase_date: Date.now(),
    salesperson: '',
    status: '已申购',
    record_remark: '',
  })
  showMove.value = true
}

async function moveToRecord() {
  const target = editing.value
  if (!target || !moveForm.purchase_date) {
    message.error('请选择申购日期')
    return
  }
  moving.value = true
  try {
    const record = await procurementApi.movePlanToRecord(
      target.id,
      {
        purchase_order_no: purchaseOrderNoPayload(moveForm.purchase_order_no),
        trace_no: moveForm.trace_no.trim() || null,
        contract_no: moveForm.contract_no.trim() || null,
        vessel_no: moveForm.vessel_no.trim() || null,
        consolidation_date: moveForm.consolidation_date
          ? toShanghaiDate(moveForm.consolidation_date)
          : undefined,
        consolidation_port: moveForm.consolidation_port.trim() || null,
        sailing_date: moveForm.sailing_date ? toShanghaiDate(moveForm.sailing_date) : undefined,
        contract_sign_date: moveForm.contract_sign_date
          ? toShanghaiDate(moveForm.contract_sign_date)
          : undefined,
        purchase_date: toShanghaiDate(moveForm.purchase_date),
        salesperson: moveForm.salesperson.trim() || undefined,
        status: moveForm.status.trim(),
        record_remark: moveForm.record_remark.trim() || undefined,
      },
      target.project_id,
    )
    message.success('已转入申购记录')
    showMove.value = false
    closeDetail()
    emit('moved', record.line_id)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '转入失败')
  } finally {
    moving.value = false
  }
}

/**
 * 历史申购记录点某条：在本页上层叠加申购记录详情弹窗。
 * 不能跳转到申购记录页——跳页会停用当前计划弹窗，正在填写的计划内容与历史查询条件都会丢。
 */
function openHistoryRecord(record: PurchaseRecordRow) {
  historyRecord.value = record
  showHistoryRecord.value = true
}

function handleHistoryRecordShow(value: boolean) {
  showHistoryRecord.value = value
  if (!value) historyRecord.value = null
}

function handleHistoryRecordSaved() {
  // 状态 / 单号等可能已改：历史列表按当前搜索条件重查，不重新打开计划弹窗
  historyReloadToken.value += 1
}

function handleHistoryRecordDeleted() {
  handleHistoryRecordShow(false)
  historyReloadToken.value += 1
  markListStale('purchase-records')
}

/** 转为申购计划 / 再次申购：历史记录消失、计划列表多一条，收起记录详情并让父级重查。 */
function handleHistoryRecordPlanCreated() {
  handleHistoryRecordShow(false)
  historyReloadToken.value += 1
  markListStale('purchase-records')
  emit('listChanged')
}
</script>

<template>
  <FormSurface
    :show="showModel"
    detail
    :title="editing ? '申购计划详情' : '新建申购计划'"
    modal-width="min(680px, calc(100vw - 24px))"
    @update:show="showModel = $event"
    @mask-click="requestCloseDetail"
    @esc="requestCloseDetail"
    @close="handleCloseClick"
  >
    <!-- 最后更新时间放标题右侧：不占页脚空间，也不与左侧的操作按钮挤在一行 -->
    <template v-if="editing?.updated_at" #header-extra>
      <span class="card-header-time">{{ formatShanghaiTime(editing.updated_at) }}</span>
    </template>
    <n-form
      ref="formRef"
      :model="form"
      :rules="rules"
      label-placement="top"
      size="small"
      :disabled="!canWrite"
    >
      <!-- 字段按业务域分 tab：一屏铺开会显拥挤；display-directive="show" 让未激活的
             tab 也保持挂载，切回来时输入内容 / 上传进度不会丢，表单校验也能覆盖全部字段 -->
      <n-tabs
        v-model:value="detailTab"
        type="line"
        size="small"
        class="detail-form-tabs equal-height-tabs"
      >
        <n-tab-pane
          name="material"
          tab="物资申购"
          display-directive="show"
          :class="{ 'equal-height-tabs__pane--inactive': detailTab !== 'material' }"
        >
          <div class="form-grid">
            <n-form-item label="物料编码">
              <div class="material-code-field">
                <MaterialCodeSelector
                  :model-value="form.material_code || ''"
                  :default-name="form.name"
                  :default-model-spec="form.model_spec"
                  :disabled="!canWrite"
                  @update:model-value="form.material_code = $event"
                  @select="applyMaterialCode"
                />
                <n-tag
                  v-if="materialCodeKnown === true"
                  type="success"
                  :bordered="false"
                  size="small"
                >
                  已在编码库
                </n-tag>
                <n-tag
                  v-else-if="materialCodeKnown === false"
                  type="warning"
                  :bordered="false"
                  size="small"
                >
                  编码未收录
                </n-tag>
              </div>
            </n-form-item>
            <n-form-item label="计划数量 / 计量单位" path="planned_qty">
              <n-input-group>
                <QuantityInput
                  v-model:value="form.planned_qty"
                  :decimal-places="1"
                  :disabled="!canWrite"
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
            <n-form-item label="名称" path="name">
              <n-input v-model:value="form.name" maxlength="128">
                <template #suffix>
                  <n-button text type="primary" size="tiny" @click="showHistory = true"
                    >查历史</n-button
                  >
                </template>
              </n-input>
            </n-form-item>
            <n-form-item label="型号规格" path="model_spec">
              <n-input v-model:value="form.model_spec" maxlength="255" />
            </n-form-item>
            <n-form-item label="子项号">
              <n-input v-model:value="form.subitem_no" maxlength="64" placeholder="选填" />
            </n-form-item>
            <n-form-item label="用途" path="usage">
              <n-input v-model:value="form.usage" maxlength="500" />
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
          </div>
        </n-tab-pane>
        <n-tab-pane
          name="info"
          tab="更多信息"
          display-directive="show"
          :class="{ 'equal-height-tabs__pane--inactive': detailTab !== 'info' }"
        >
          <div class="form-grid">
            <n-form-item label="项目" required>
              <n-select
                v-model:value="selectedProjectId"
                :options="projectOptions"
                placeholder="选择项目"
              />
            </n-form-item>
            <n-form-item label="需求日期" required>
              <n-date-picker v-model:value="createPlanDate" type="date" class="full-width" />
            </n-form-item>
            <n-form-item label="紧急程度">
              <n-select v-model:value="form.urgency" :options="purchaseUrgencyOptions" />
            </n-form-item>
            <n-form-item label="状态" required>
              <n-select v-model:value="form.status" :options="editableStatusOptions" />
            </n-form-item>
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
        </n-tab-pane>
        <n-tab-pane
          name="notes"
          tab="备注与附件"
          display-directive="show"
          :class="{ 'equal-height-tabs__pane--inactive': detailTab !== 'notes' }"
        >
          <n-form-item label="备注">
            <n-input v-model:value="form.remark" type="textarea" maxlength="1000" show-count />
          </n-form-item>
          <n-form-item label="图片附件">
            <ImageUploader
              v-model:files="images"
              v-model:busy="imagesUploading"
              :disabled="!canWrite"
            />
          </n-form-item>
        </n-tab-pane>
      </n-tabs>
    </n-form>
    <template #footer>
      <n-space justify="space-between"
        ><template v-if="editing"
          ><n-space justify="start" align="center"
            ><n-button v-if="canWrite" type="error" ghost :loading="deleting" @click="confirmDelete"
              >删除</n-button
            ><n-button v-if="canWrite" type="primary" secondary :loading="copying" @click="copyPlan"
              >复制</n-button
            ><n-button
              v-if="canWrite && editing.material_code"
              type="primary"
              secondary
              @click="openMove"
              >转入申购记录</n-button
            ><n-button type="primary" secondary class="open-new-page-btn" @click="openInNewPage"
              >在新页面打开</n-button
            ></n-space
          ></template
        ><span v-else></span
        ><n-space justify="end"
          ><n-button @click="requestCloseDetail">取消</n-button
          ><n-button
            v-if="canWrite"
            type="primary"
            :loading="saving"
            :disabled="imagesUploading"
            @click="save"
            >{{ editing ? `保存修改（${changedFieldCount} 项）` : '保存' }}</n-button
          ></n-space
        ></n-space
      ></template
    ></FormSurface
  >
  <n-modal
    v-model:show="showMove"
    preset="card"
    draggable
    title="转入申购记录"
    style="width: min(560px, calc(100vw - 24px))"
    :mask-closable="false"
  >
    <n-form label-placement="top" size="small" :show-feedback="false">
      <div class="form-grid">
        <n-form-item label="申购单号">
          <n-input
            v-model:value="moveForm.purchase_order_no"
            maxlength="128"
            placeholder="可留空"
          />
        </n-form-item>
        <n-form-item label="追溯号">
          <n-input v-model:value="moveForm.trace_no" maxlength="128" placeholder="可留空" />
        </n-form-item>
        <n-form-item label="合同号">
          <n-input v-model:value="moveForm.contract_no" maxlength="128" placeholder="可留空" />
        </n-form-item>
        <n-form-item label="船号">
          <n-input v-model:value="moveForm.vessel_no" maxlength="128" placeholder="可留空" />
        </n-form-item>
        <n-form-item label="集港日期">
          <n-date-picker
            v-model:value="moveForm.consolidation_date"
            type="date"
            class="full-width"
            clearable
          />
        </n-form-item>
        <n-form-item label="集港港口">
          <n-input
            v-model:value="moveForm.consolidation_port"
            maxlength="128"
            placeholder="可留空"
          />
        </n-form-item>
        <n-form-item label="发船日期">
          <n-date-picker
            v-model:value="moveForm.sailing_date"
            type="date"
            class="full-width"
            clearable
          />
        </n-form-item>
        <n-form-item label="合同签订日期">
          <n-date-picker
            v-model:value="moveForm.contract_sign_date"
            type="date"
            class="full-width"
            clearable
          />
        </n-form-item>
        <n-form-item label="申购日期" required>
          <n-date-picker v-model:value="moveForm.purchase_date" type="date" class="full-width" />
        </n-form-item>
        <n-form-item label="业务员">
          <n-input v-model:value="moveForm.salesperson" maxlength="128" />
        </n-form-item>
        <n-form-item label="状态" required>
          <n-input v-model:value="moveForm.status" maxlength="128" />
        </n-form-item>
      </div>
      <n-form-item label="记录备注">
        <n-input
          v-model:value="moveForm.record_remark"
          type="textarea"
          maxlength="1000"
          show-count
        />
      </n-form-item>
    </n-form>
    <template #footer>
      <n-space justify="end">
        <n-button @click="showMove = false">取消</n-button>
        <n-button type="primary" :loading="moving" @click="moveToRecord">确认转入</n-button>
      </n-space>
    </template>
  </n-modal>
  <PurchaseRecordHistoryDialog
    v-model:show="showHistory"
    :initial-name="form.name"
    :reload-token="historyReloadToken"
    @select="openHistoryRecord"
  />
  <PurchaseRecordDetailModal
    :show="showHistoryRecord"
    :record="historyRecord"
    @update:show="handleHistoryRecordShow"
    @saved="handleHistoryRecordSaved"
    @deleted="handleHistoryRecordDeleted"
    @restored="handleHistoryRecordPlanCreated"
    @reapply-created="handleHistoryRecordPlanCreated"
  />
</template>

<style scoped>
.material-code-field {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}

.material-code-field :deep(.n-input) {
  flex: 1;
}

.material-code-field :deep(.n-tag) {
  flex-shrink: 0;
}

.quantity-input {
  flex: 1;
}

.quantity-unit-select {
  width: var(--control-width-unit);
}

.open-new-page-btn {
  align-self: center;
}
</style>
