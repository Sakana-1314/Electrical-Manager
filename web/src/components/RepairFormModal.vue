<script setup lang="ts">
/**
 * 报修登记 / 编辑弹窗（桌面报修页使用；移动端使用表单页 RepairQuestionnaire）。
 */
import { computed, ref, watch } from 'vue'
import { NDatePicker, NForm, NFormItem, NGrid, NGridItem, NInput, type FormInst } from 'naive-ui'
import type { Repair } from '@/api/generated'
import FormSurface from '@/components/FormSurface.vue'
import ImageUploader from '@/components/ImageUploader.vue'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import { useRepairReportForm } from '@/composables/useRepairReportForm'

const props = withDefaults(
  defineProps<{
    show: boolean
    /** 传入表示编辑该单据；为空表示新建 */
    repair?: Repair | null
  }>(),
  { repair: null },
)
const emit = defineEmits<{ 'update:show': [value: boolean]; saved: [] }>()

const formRef = ref<FormInst | null>(null)
const { form, rules, saving, organizationOptions, images, imagesUploading, submit, apply, reset } =
  useRepairReportForm()

const isEdit = computed(() => Boolean(props.repair))

watch(
  () => props.show,
  (show) => {
    if (!show) return
    if (props.repair) apply(props.repair)
    else reset()
  },
  { immediate: true },
)

function close(): void {
  emit('update:show', false)
}

async function handleSubmit(): Promise<void> {
  if (!(await submit(props.repair, formRef.value))) return
  emit('saved')
  close()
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
          <n-button
            type="primary"
            :loading="saving"
            :disabled="imagesUploading"
            @click="handleSubmit"
            >{{ isEdit ? '保存修改' : '提交报修' }}</n-button
          >
        </div>
      </div>
    </template>
  </FormSurface>
</template>
