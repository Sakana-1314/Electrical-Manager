<script setup lang="ts">
/**
 * 移动端报修表单（问卷式）：报修页在手机上直接展示本表单，而不是弹窗 + 列表。
 *
 * - 必填问题按顺序编号（设备 / 故障 / 车间 / 时间），选填信息折叠，减少首屏长度；
 * - 报修人自动取当前登录用户；提交成功后清空表单并刷新下方「我的报修记录」；
 * - 传入 repair 表示编辑本人待接单的报修，保存后回到新建状态。
 */
import {
  NButton,
  NCollapse,
  NCollapseItem,
  NDatePicker,
  NForm,
  NFormItem,
  NInput,
  NTag,
  type FormInst,
} from 'naive-ui'
import type { Repair } from '@/api/generated'
import ImageUploader from '@/components/ImageUploader.vue'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import { useRepairReportForm } from '@/composables/useRepairReportForm'
import { ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    /** 传入表示编辑该单据；为空表示新建 */
    repair?: Repair | null
  }>(),
  { repair: null },
)
const emit = defineEmits<{ saved: []; 'cancel-edit': [] }>()

const formRef = ref<FormInst | null>(null)
const {
  auth,
  form,
  rules,
  saving,
  organizationOptions,
  images,
  imagesUploading,
  submit,
  apply,
  reset,
} = useRepairReportForm()

watch(
  () => props.repair?.id ?? null,
  () => {
    if (props.repair) apply(props.repair)
    else reset()
  },
  { immediate: true },
)

async function handleSubmit(): Promise<void> {
  const editing = props.repair
  if (!(await submit(editing, formRef.value))) return
  if (editing) emit('cancel-edit')
  else reset()
  emit('saved')
}
</script>

<template>
  <n-card class="data-card repair-questionnaire" :bordered="false">
    <div class="questionnaire-head">
      <div class="questionnaire-title">{{ repair ? '编辑报修' : '报修登记' }}</div>
      <div class="questionnaire-reporter">
        <span>报修人：{{ auth.user?.display_name || '当前用户' }}</span>
        <n-tag size="tiny" :bordered="false" round>自动带出</n-tag>
      </div>
      <div class="questionnaire-hint">提交后车间接单会联系您，处理进度可在下方记录里查看</div>
    </div>

    <n-form ref="formRef" :model="form" :rules="rules" label-placement="top" size="medium">
      <n-form-item label="1. 报修设备" path="equipmentName">
        <n-input
          v-model:value="form.equipmentName"
          placeholder="填写设备名称，如 还原炉电极加热系统"
          maxlength="128"
        />
      </n-form-item>

      <n-form-item label="2. 故障现象" path="faultDescription">
        <n-input
          v-model:value="form.faultDescription"
          type="textarea"
          :autosize="{ minRows: 4, maxRows: 8 }"
          maxlength="2000"
          show-count
          placeholder="发生了什么？例如：电极不受控制自动下落，影响正常生产"
        />
      </n-form-item>

      <n-form-item label="3. 报修车间" path="organizationId">
        <pinyin-tree-select
          v-model:value="form.organizationId"
          filterable
          clearable
          placeholder="选择报修车间"
          :options="organizationOptions"
        />
      </n-form-item>

      <n-form-item label="4. 报修时间" path="reportedAt">
        <n-date-picker
          v-model:value="form.reportedAt"
          type="datetime"
          clearable
          style="width: 100%"
        />
      </n-form-item>

      <n-collapse class="questionnaire-extra" :default-expanded-names="[]">
        <n-collapse-item title="补充信息（选填）" name="extra">
          <n-form-item label="报送部门">
            <n-input v-model:value="form.reportDepartment" placeholder="默认同报修车间" />
          </n-form-item>
          <n-form-item label="报修人电话">
            <n-input v-model:value="form.reporterPhone" placeholder="方便检修人员联系" />
          </n-form-item>
          <div class="form-grid">
            <n-form-item label="子项号">
              <n-input v-model:value="form.subItemNo" placeholder="可留空" />
            </n-form-item>
            <n-form-item label="子项名称">
              <n-input v-model:value="form.subItemName" placeholder="可留空" />
            </n-form-item>
            <n-form-item label="设备位号">
              <n-input v-model:value="form.equipmentNo" placeholder="可留空" />
            </n-form-item>
          </div>
          <n-form-item label="风险源及控制措施">
            <n-input
              v-model:value="form.riskControl"
              type="textarea"
              :rows="2"
              maxlength="2000"
              show-count
              placeholder="涉及高风险作业时填写"
            />
          </n-form-item>
        </n-collapse-item>
      </n-collapse>

      <n-form-item label="现场照片（选填）">
        <ImageUploader v-model:files="images" v-model:busy="imagesUploading" />
      </n-form-item>

      <div class="questionnaire-actions">
        <n-button
          type="primary"
          size="large"
          block
          :loading="saving"
          :disabled="imagesUploading"
          @click="handleSubmit"
          >{{ repair ? '保存修改' : '提交报修' }}</n-button
        >
        <n-button v-if="repair" block quaternary @click="emit('cancel-edit')">取消编辑</n-button>
      </div>
    </n-form>
  </n-card>
</template>

<style scoped>
.repair-questionnaire {
  display: flex;
  flex-direction: column;
  gap: var(--list-inline-gap);
}
.questionnaire-head {
  display: flex;
  flex-direction: column;
  gap: var(--list-cell-gap);
}
.questionnaire-title {
  color: var(--color-text-strong);
  font-size: 18px;
  font-weight: 600;
  line-height: 1.4;
}
.questionnaire-reporter {
  display: flex;
  align-items: center;
  gap: var(--list-inline-gap);
  color: var(--color-text);
  font-size: var(--list-body-size);
}
.questionnaire-hint {
  color: var(--color-text-muted);
  font-size: var(--list-caption-size);
  line-height: var(--list-caption-line-height);
}
.questionnaire-extra {
  margin-bottom: var(--list-inline-gap);
}
.questionnaire-actions {
  display: flex;
  flex-direction: column;
  gap: var(--list-inline-gap);
  margin-top: var(--list-inline-gap);
}
</style>
