<script setup lang="ts">
/**
 * 台账记录新增 / 编辑弹窗。
 *
 * 与隐患、申购等模块一致：新增与编辑共用同一弹窗，删除入口在页脚左下角，列表行点击进入编辑。
 * 标签是多选（任意层级都可挂），提交时按 id 升序交给后端，后端再规范化为逗号分隔串落库。
 * 单位紧挨数量（与申购计划同一顺序），列表中两者合并成「12 台」展示；子项号可留空。
 */
import { computed, reactive, ref, watch } from 'vue'
import {
  NButton,
  NForm,
  NFormItem,
  NGrid,
  NGridItem,
  NInput,
  NInputNumber,
  NSelect,
  useDialog,
  useMessage,
  type FormInst,
  type FormRules,
  type TreeSelectOption,
} from 'naive-ui'
import { ledgerApi } from '@/api/ledger'
import { submitConfig } from '@/api/idempotency'
import type { FileObject, LedgerItem, LedgerItemWrite, LedgerTag } from '@/api/generated'
import FormSurface from '@/components/FormSurface.vue'
import ImageUploader from '@/components/ImageUploader.vue'
import { displayLedgerModelSpec, tagSelectOptions } from '@/utils/ledger'
import { useFormDiff } from '@/composables/useFormDiff'
import { useMaskCloseGuard } from '@/composables/useMaskCloseGuard'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import { useSubmitKey } from '@/composables/useSubmitKey'
import { useAuthStore } from '@/stores/auth'

const props = withDefaults(
  defineProps<{
    show: boolean
    itemId?: number | null
    /** 新建时预选的所属台账（台账浏览 / 详情弹窗「新增下级」入口）。 */
    defaultParentId?: number | null
    /** 新建时预填的子项号 / 位置（台账浏览当前选中的位置或父台账）。 */
    defaultSubitemNo?: string
  }>(),
  { itemId: null, defaultParentId: null, defaultSubitemNo: '' },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  saved: []
  deleted: []
  'open-item': [id: number]
}>()

const message = useMessage()
const dialog = useDialog()
const auth = useAuthStore()

const isEdit = computed(() => props.itemId !== null && props.itemId !== undefined)

const formRef = ref<FormInst | null>(null)
const loading = ref(false)
const saving = ref(false)
const submitKey = useSubmitKey()
const deleting = ref(false)
const tags = ref<LedgerTag[]>([])
const images = ref<FileObject[]>([])
const parentOptions = ref<{ label: string; value: number }[]>([])
const currentParent = ref<{ id: number; name: string; model_spec: string } | null>(null)
const parentLoading = ref(false)
const children = ref<
  { id: number; name: string; model_spec: string; quantity: number; unit_name: string }[]
>([])
let parentSearchSeq = 0
/** 图片附件是否还有在途上传：有则禁用保存，避免 `image_ids` 漏掉还没传完的图。 */
const imagesUploading = ref(false)

const form = reactive({
  parentId: null as number | null,
  name: '',
  modelSpec: '',
  subitemNo: '',
  quantity: 1,
  unitName: '',
  usage: '',
  maker: '',
  reviewer: '',
  tagIds: [] as number[],
  remark: '',
})

const rules: FormRules = {
  name: { required: true, message: '请输入台账名称', trigger: ['input', 'blur'] },
  modelSpec: { required: true, message: '请输入型号', trigger: ['input', 'blur'] },
  unitName: { required: true, message: '请输入单位', trigger: ['input', 'blur'] },
  usage: { required: true, message: '请输入用途', trigger: ['input', 'blur'] },
}

const {
  changedCount: changedFieldCount,
  isDirty: formDirty,
  markClean: markFormClean,
} = useFormDiff(() => ({
  parent_id: form.parentId,
  name: form.name,
  model_spec: form.modelSpec,
  subitem_no: form.subitemNo,
  quantity: form.quantity,
  unit_name: form.unitName,
  usage: form.usage,
  maker: form.maker,
  reviewer: form.reviewer,
  tag_ids: [...form.tagIds],
  remark: form.remark,
  image_ids: images.value.map((image) => image.id),
}))

const { requestClose } = useMaskCloseGuard({
  isDirty: () => formDirty.value,
  close,
})

/** 标签选择器选项：与标签树同构，任意层级都能选中。 */
const tagOptions = computed<TreeSelectOption[]>(
  () => tagSelectOptions(tags.value) as unknown as TreeSelectOption[],
)

function resetForm(): void {
  Object.assign(form, {
    parentId: props.defaultParentId ?? null,
    name: '',
    modelSpec: '',
    subitemNo: props.defaultSubitemNo ?? '',
    quantity: 1,
    unitName: '',
    usage: '',
    maker: auth.user?.display_name ?? '',
    reviewer: '',
    tagIds: [],
    remark: '',
  })
  images.value = []
  children.value = []
  parentOptions.value = []
  currentParent.value = null
  submitKey.reset()
  markFormClean()
  formRef.value?.restoreValidation()
}

function parentOptionLabel(name: string, modelSpec: string, parentName = ''): string {
  const base = [name, displayLedgerModelSpec(modelSpec)].filter(Boolean).join(' ')
  return parentName ? `${parentName} / ${base}` : base
}

function childLabel(child: { name: string; model_spec: string }): string {
  const model = displayLedgerModelSpec(child.model_spec)
  return model ? `${child.name}（${model}）` : child.name
}

function applyDetail(item: LedgerItem): void {
  Object.assign(form, {
    parentId: item.parent_id ?? null,
    name: item.name,
    modelSpec: item.model_spec,
    subitemNo: item.subitem_no ?? '',
    quantity: item.quantity,
    unitName: item.unit_name,
    usage: item.usage,
    maker: item.maker ?? '',
    reviewer: item.reviewer ?? '',
    tagIds: [...item.tag_ids],
    remark: item.remark ?? '',
  })
  images.value = [...item.images]
  children.value = (item.children ?? []).map((child) => ({
    id: child.id,
    name: child.name,
    model_spec: child.model_spec,
    quantity: child.quantity,
    unit_name: child.unit_name,
  }))
  currentParent.value = item.parent
    ? { id: item.parent.id, name: item.parent.name, model_spec: item.parent.model_spec }
    : null
  parentOptions.value = item.parent
    ? [
        {
          value: item.parent.id,
          label: parentOptionLabel(item.parent.name, item.parent.model_spec),
        },
      ]
    : []
}

/** 快速跳转到上级 / 下级台账；有未保存修改时先确认。 */
function goToItem(id: number): void {
  if (id === props.itemId) return
  if (formDirty.value) {
    dialog.warning({
      title: '放弃未保存的修改？',
      content: '当前有未保存的修改，跳转到其他台账会放弃这些修改。',
      positiveText: '继续跳转',
      negativeText: '取消',
      onPositiveClick: () => emit('open-item', id),
    })
    return
  }
  emit('open-item', id)
}

/** 搜索可选所属台账：全层级查询，排除当前记录自身。 */
async function searchParents(query: string): Promise<void> {
  const seq = ++parentSearchSeq
  parentLoading.value = true
  try {
    const result = await ledgerApi.items({
      keyword: query.trim() || undefined,
      node_scope: 'all',
      page_size: 20,
    })
    if (seq !== parentSearchSeq) return
    const rows = result.items.filter((row) => row.id !== props.itemId)
    const options = rows.map((row) => ({
      value: row.id,
      label: parentOptionLabel(row.name, row.model_spec, row.parent?.name ?? ''),
    }))
    const selected = parentOptions.value.find((option) => option.value === form.parentId)
    if (selected && !options.some((option) => option.value === selected.value)) {
      options.unshift(selected)
    }
    parentOptions.value = options
  } catch {
    // 所属台账候选加载失败不阻塞表单；用户仍可留空或重试搜索。
  } finally {
    if (seq === parentSearchSeq) parentLoading.value = false
  }
}

function handleParentShow(show: boolean): void {
  if (show) void searchParents('')
}

async function prepare(): Promise<void> {
  loading.value = true
  resetForm()
  try {
    tags.value = await ledgerApi.tags()
    if (isEdit.value && props.itemId !== null) {
      applyDetail(await ledgerApi.item(props.itemId))
    } else if (props.defaultParentId) {
      try {
        const parent = await ledgerApi.item(props.defaultParentId)
        currentParent.value = {
          id: parent.id,
          name: parent.name,
          model_spec: parent.model_spec,
        }
        parentOptions.value = [
          { value: parent.id, label: parentOptionLabel(parent.name, parent.model_spec) },
        ]
        if (!form.subitemNo.trim() && parent.subitem_no) form.subitemNo = parent.subitem_no
      } catch {
        form.parentId = null
      }
    }
    markFormClean()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '加载台账信息失败')
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.show, props.itemId] as const,
  ([open]) => {
    if (open) void prepare()
  },
)

function close(): void {
  emit('update:show', false)
}

function payload(): LedgerItemWrite {
  return {
    parent_id: form.parentId,
    name: form.name.trim(),
    model_spec: form.modelSpec.trim(),
    // 可空文本留空时传 null：后端按三态语义清空，不会误改其他字段
    subitem_no: form.subitemNo.trim() || null,
    quantity: form.quantity ?? 0,
    unit_name: form.unitName.trim(),
    usage: form.usage.trim(),
    maker: form.maker.trim() || null,
    reviewer: form.reviewer.trim() || null,
    remark: form.remark.trim() || null,
    // 标签 id 去重升序：与后端存储口径一致，避免提交顺序影响回显
    tag_ids: [...new Set(form.tagIds)].sort((a, b) => a - b),
    image_ids: images.value.map((file) => file.id),
  }
}

async function handleSubmit(): Promise<void> {
  try {
    await formRef.value?.validate()
  } catch {
    return
  }
  saving.value = true
  try {
    const body = payload()
    if (isEdit.value && props.itemId !== null) {
      // 编辑：带上版本号做乐观锁，冲突时后端返回 VERSION_CONFLICT。
      const current = await ledgerApi.item(props.itemId)
      const updateBody = { ...body, version: current.version }
      await ledgerApi.updateItem(
        props.itemId,
        updateBody,
        submitConfig(submitKey.current(updateBody)),
      )
      message.success('保存成功')
    } else {
      await ledgerApi.createItem(body, submitConfig(submitKey.current(body)))
      message.success('新增成功')
    }
    submitKey.reset()
    markFormClean()
    emit('saved')
    close()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally {
    saving.value = false
  }
}

function confirmDelete(): void {
  const itemId = props.itemId
  if (itemId === null || itemId === undefined) return
  dialog.warning({
    draggable: true,
    title: '确认删除台账',
    content: `确定删除“${form.name}”吗？删除后无法恢复。`,
    positiveText: '确认删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      deleting.value = true
      try {
        const current = await ledgerApi.item(itemId)
        await ledgerApi.deleteItem(itemId, current.version)
        message.success('台账已删除')
        emit('deleted')
        close()
      } catch (error) {
        message.error(error instanceof Error ? error.message : '删除失败')
        return false
      } finally {
        deleting.value = false
      }
      return true
    },
  })
}
</script>

<template>
  <FormSurface
    :show="show"
    :title="isEdit ? '编辑台账' : '新增台账'"
    modal-width="min(720px, calc(100vw - 24px))"
    @update:show="close"
    @close="requestClose"
    @mask-click="requestClose"
    @esc="requestClose"
  >
    <n-form
      ref="formRef"
      :model="form"
      :rules="rules"
      label-placement="top"
      size="small"
      :disabled="loading"
    >
      <n-grid :cols="2" :x-gap="20" :y-gap="20">
        <n-grid-item>
          <n-form-item label="名称" path="name">
            <n-input v-model:value="form.name" placeholder="如：低压抽屉柜" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="型号" path="modelSpec">
            <n-input v-model:value="form.modelSpec" placeholder="如：MNS-400 8E/2" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="子项号">
            <n-input
              v-model:value="form.subitemNo"
              maxlength="64"
              placeholder="可留空，如 TG-2026-018"
            />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="用途" path="usage">
            <n-input
              v-model:value="form.usage"
              maxlength="500"
              placeholder="如：窑尾收尘系统配套"
            />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="数量" path="unitName">
            <div class="quantity-row">
              <n-input-number
                v-model:value="form.quantity"
                :min="0"
                :precision="0"
                class="quantity-input"
                placeholder="按台 / 套 / 件统计"
              />
              <n-input
                v-model:value="form.unitName"
                maxlength="32"
                class="unit-input"
                placeholder="单位，如 台"
              />
            </div>
          </n-form-item>
        </n-grid-item>
        <n-grid-item :span="2">
          <n-form-item label="所属台账">
            <n-select
              v-model:value="form.parentId"
              :options="parentOptions"
              :loading="parentLoading"
              filterable
              remote
              clearable
              placeholder="不选即为顶层台账；输入名称或型号搜索"
              @search="searchParents"
              @update:show="handleParentShow"
            />
            <n-button
              v-if="currentParent && form.parentId === currentParent.id"
              text
              type="primary"
              size="small"
              class="ledger-parent-link"
              @click="goToItem(currentParent.id)"
            >
              查看所属台账：{{ parentOptionLabel(currentParent.name, currentParent.model_spec) }}
            </n-button>
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="标签">
            <pinyin-tree-select
              v-model:value="form.tagIds"
              :options="tagOptions"
              multiple
              clearable
              filterable
              placeholder="可多选，含子标签"
            />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="制作人">
            <n-input v-model:value="form.maker" maxlength="64" placeholder="可留空" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="审核人">
            <n-input v-model:value="form.reviewer" maxlength="64" placeholder="可留空" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item :span="2">
          <n-form-item label="备注">
            <n-input
              v-model:value="form.remark"
              type="textarea"
              :autosize="{ minRows: 2, maxRows: 5 }"
              placeholder="安装位置、检修记录等"
            />
          </n-form-item>
        </n-grid-item>
        <n-grid-item :span="2">
          <n-form-item label="图片附件">
            <ImageUploader v-model:files="images" v-model:busy="imagesUploading" />
          </n-form-item>
        </n-grid-item>
      </n-grid>
    </n-form>
    <div v-if="isEdit && children.length" class="ledger-children">
      <div class="ledger-children__title">下级台账（{{ children.length }}）</div>
      <div class="ledger-children__list">
        <button
          v-for="child in children"
          :key="child.id"
          type="button"
          class="ledger-children__item"
          @click="goToItem(child.id)"
        >
          {{ childLabel(child) }}
        </button>
      </div>
    </div>
    <template #footer>
      <div class="modal-footer">
        <div class="modal-footer-left">
          <n-button v-if="isEdit" type="error" ghost :loading="deleting" @click="confirmDelete">
            删除
          </n-button>
        </div>
        <div class="modal-footer-right">
          <n-button @click="close">取消</n-button>
          <n-button
            type="primary"
            :loading="saving"
            :disabled="imagesUploading"
            @click="handleSubmit"
            >{{ isEdit ? `保存修改（${changedFieldCount} 项）` : '保存' }}</n-button
          >
        </div>
      </div>
    </template>
  </FormSurface>
</template>

<style scoped>
.ledger-children {
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px solid var(--n-border-color, #efeff5);
}

.ledger-children__title {
  margin-bottom: 8px;
  font-weight: 500;
}

.ledger-children__list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.ledger-children__item {
  padding: 2px 8px;
  border: 0;
  border-radius: 4px;
  background: var(--n-merged-th-color, #f5f5f5);
  color: var(--color-primary);
  font-size: 12px;
  cursor: pointer;
}

.ledger-children__item:hover,
.ledger-parent-link:hover {
  text-decoration: underline;
}

.ledger-parent-link {
  margin-top: 6px;
  align-self: flex-start;
}

/* 数量与单位同一行：列表里两者也是合并展示的（「12 台」） */
.quantity-row {
  display: flex;
  gap: 8px;
  width: 100%;
}

.quantity-input {
  flex: 1 1 auto;
  min-width: 0;
}

.unit-input {
  flex: 0 0 var(--control-width-unit-small);
}
</style>
