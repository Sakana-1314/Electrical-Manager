<script setup lang="ts">
/**
 * 报修登记 / 编辑弹窗（报修页使用）。
 *
 * 报修人取当前登录用户；报修时间默认当前、可回填；报修单位默认当前用户所属组织（可改）。
 * 编辑仅限本人「待接单」的单据（父页面控制入口），提交带 version 乐观锁。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import {
  NForm,
  NFormItem,
  NGrid,
  NGridItem,
  NInput,
  NDatePicker,
  useMessage,
  type FormInst,
  type FormRules,
} from 'naive-ui'
import { repairApi } from '@/api/repairs'
import type { FileObject, Organization, Repair, RepairWrite } from '@/api/generated'
import { organizationApi } from '@/api/organizations'
import { submitConfig } from '@/api/idempotency'
import FormSurface from '@/components/FormSurface.vue'
import ImageUploader from '@/components/ImageUploader.vue'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import { useSubmitKey } from '@/composables/useSubmitKey'
import { useAuthStore } from '@/stores/auth'
import { toIsoWithTimezone } from '@/utils/time'
import { buildOrganizationOptions } from '@/utils/organization'

const props = withDefaults(
  defineProps<{
    show: boolean
    /** 传入表示编辑该单据；为空表示新建 */
    repair?: Repair | null
  }>(),
  { repair: null },
)
const emit = defineEmits<{ 'update:show': [value: boolean]; saved: [] }>()

const message = useMessage()
const auth = useAuthStore()
const submitKey = useSubmitKey()
const formRef = ref<FormInst | null>(null)
const saving = ref(false)
const organizations = ref<Organization[]>([])
const organizationOptions = computed(() => buildOrganizationOptions(organizations.value))
const images = ref<FileObject[]>([])
const imagesUploading = ref(false)

const form = reactive({
  reportedAt: Date.now() as number | null,
  organizationId: null as number | null,
  reportDepartment: '',
  subItemNo: '',
  subItemName: '',
  equipmentNo: '',
  equipmentName: '',
  reporterPhone: '',
  faultDescription: '',
  riskControl: '',
})

const rules: FormRules = {
  organizationId: {
    required: true,
    type: 'number',
    message: '请选择报修车间',
    trigger: ['change', 'blur'],
  },
  equipmentName: {
    required: true,
    message: '请填写设备名称',
    trigger: ['input', 'blur'],
  },
  faultDescription: {
    required: true,
    message: '请填写故障描述',
    trigger: ['input', 'blur'],
  },
}

const isEdit = computed(() => Boolean(props.repair))

function applyRepair(repair: Repair): void {
  form.reportedAt = repair.reported_at ? new Date(repair.reported_at).getTime() : Date.now()
  form.organizationId = repair.organization_id
  form.reportDepartment = repair.report_department ?? ''
  form.subItemNo = repair.sub_item_no ?? ''
  form.subItemName = repair.sub_item_name ?? ''
  form.equipmentNo = repair.equipment_no ?? ''
  form.equipmentName = repair.equipment_name
  form.reporterPhone = repair.reporter_phone ?? ''
  form.faultDescription = repair.fault_description
  form.riskControl = repair.risk_control ?? ''
  images.value = [...repair.report_images]
}

function resetForm(): void {
  const defaultOrganizationID = organizations.value.find((item) => item.is_default)?.id ?? null
  const ownOrganizationID = auth.user?.organization_id ?? null
  Object.assign(form, {
    reportedAt: Date.now(),
    organizationId: ownOrganizationID || defaultOrganizationID,
    reportDepartment: auth.user?.organization_name ?? '',
    subItemNo: '',
    subItemName: '',
    equipmentNo: '',
    equipmentName: '',
    reporterPhone: '',
    faultDescription: '',
    riskControl: '',
  })
  images.value = []
  submitKey.reset()
}

watch(
  () => props.show,
  (show) => {
    if (!show) return
    if (props.repair) applyRepair(props.repair)
    else resetForm()
  },
  { immediate: true },
)

onMounted(async () => {
  try {
    organizations.value = await organizationApi.list()
    if (!props.repair && form.organizationId === null) {
      form.organizationId =
        auth.user?.organization_id ??
        organizations.value.find((item) => item.is_default)?.id ??
        null
    }
  } catch {
    // 组织读取失败时保留输入，由后端兜底默认组织
  }
})

function close(): void {
  emit('update:show', false)
}

async function submit(): Promise<void> {
  try {
    await formRef.value?.validate()
  } catch {
    return
  }
  if (!form.organizationId) {
    message.warning('请选择报修车间')
    return
  }
  saving.value = true
  try {
    const payload: RepairWrite = {
      reported_at: form.reportedAt ? toIsoWithTimezone(form.reportedAt) : undefined,
      organization_id: form.organizationId,
      report_department: form.reportDepartment.trim() || null,
      sub_item_no: form.subItemNo.trim() || null,
      sub_item_name: form.subItemName.trim() || null,
      equipment_no: form.equipmentNo.trim() || null,
      equipment_name: form.equipmentName.trim(),
      reporter_phone: form.reporterPhone.trim() || null,
      fault_description: form.faultDescription.trim(),
      risk_control: form.riskControl.trim() || null,
      report_image_ids: images.value.map((file) => file.id),
    }
    if (props.repair) {
      await repairApi.update(
        props.repair.id,
        { ...payload, version: props.repair.version },
        submitConfig(submitKey.current()),
      )
      message.success('报修信息已保存')
    } else {
      await repairApi.create(payload, submitConfig(submitKey.current()))
      message.success('报修已提交，等待接单')
    }
    submitKey.reset()
    emit('saved')
    close()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <FormSurface
    :show="show"
    :title="isEdit ? '编辑报修' : '报修登记'"
    modal-width="min(860px, calc(100vw - 24px))"
    @update:show="emit('update:show', $event)"
    @close="close"
    @mask-click="close"
    @esc="close"
  >
    <n-form ref="formRef" :model="form" :rules="rules" label-placement="top" size="small">
      <n-grid :cols="2" :x-gap="20" :y-gap="20">
        <n-grid-item>
          <n-form-item label="报修时间" path="reportedAt">
            <n-date-picker
              v-model:value="form.reportedAt"
              type="datetime"
              clearable
              style="width: 100%"
            />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="报修车间" path="organizationId">
            <pinyin-tree-select
              v-model:value="form.organizationId"
              filterable
              clearable
              placeholder="选择组织"
              :options="organizationOptions"
            />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="报送部门">
            <n-input v-model:value="form.reportDepartment" placeholder="默认同报修车间" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="报修人电话">
            <n-input v-model:value="form.reporterPhone" placeholder="可留空" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="子项号">
            <n-input v-model:value="form.subItemNo" placeholder="可留空" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="子项名称">
            <n-input v-model:value="form.subItemName" placeholder="可留空" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="设备位号">
            <n-input v-model:value="form.equipmentNo" placeholder="可留空" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item>
          <n-form-item label="设备名称" path="equipmentName">
            <n-input v-model:value="form.equipmentName" placeholder="如 还原炉电极加热系统" />
          </n-form-item>
        </n-grid-item>
        <n-grid-item :span="2">
          <n-form-item label="故障描述" path="faultDescription">
            <n-input
              v-model:value="form.faultDescription"
              type="textarea"
              :rows="3"
              maxlength="2000"
              show-count
              placeholder="故障现象、发生位置、影响范围"
            />
          </n-form-item>
        </n-grid-item>
        <n-grid-item :span="2">
          <n-form-item label="风险源及控制措施">
            <n-input
              v-model:value="form.riskControl"
              type="textarea"
              :rows="2"
              maxlength="2000"
              show-count
              placeholder="可留空；涉及高风险作业时填写"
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
    <template #footer>
      <div class="modal-footer">
        <div class="modal-footer-left" />
        <div class="modal-footer-right">
          <n-button @click="close">取消</n-button>
          <n-button type="primary" :loading="saving" :disabled="imagesUploading" @click="submit">{{
            isEdit ? '保存修改' : '提交报修'
          }}</n-button>
        </div>
      </div>
    </template>
  </FormSurface>
</template>
