import { computed, onMounted, reactive, ref } from 'vue'
import { useMessage, type FormInst, type FormRules } from 'naive-ui'
import { repairApi } from '@/api/repairs'
import { organizationApi } from '@/api/organizations'
import { submitConfig } from '@/api/idempotency'
import type { FileObject, Organization, Repair, RepairWrite } from '@/api/generated'
import { useSubmitKey } from '@/composables/useSubmitKey'
import { useAuthStore } from '@/stores/auth'
import { toIsoWithTimezone } from '@/utils/time'
import { buildOrganizationOptions } from '@/utils/organization'

/**
 * 报修登记 / 编辑的表单状态与提交逻辑（桌面弹窗与移动端问卷共用）。
 *
 * - 报修人取当前登录用户；报修时间默认当前、可回填；报修单位默认当前用户所属组织（可改）；
 * - 编辑仅限本人「待接单」的单据（入口由页面控制），提交带 version 乐观锁；
 * - 每次「打开 → 保存成功」复用同一个幂等键。
 */
export function useRepairReportForm() {
  const message = useMessage()
  const auth = useAuthStore()
  const submitKey = useSubmitKey()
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

  async function loadOrganizations(): Promise<void> {
    try {
      organizations.value = await organizationApi.list()
      if (form.organizationId === null) {
        form.organizationId =
          auth.user?.organization_id ??
          organizations.value.find((item) => item.is_default)?.id ??
          null
      }
    } catch {
      // 组织读取失败时保留输入，由后端兜底默认组织
    }
  }

  /** 填入待编辑的报修单。 */
  function apply(repair: Repair): void {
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
    submitKey.reset()
  }

  /** 清空为新建报修（报修单位默认本人组织）。 */
  function reset(): void {
    const ownOrganizationID = auth.user?.organization_id ?? null
    const defaultOrganizationID = organizations.value.find((item) => item.is_default)?.id ?? null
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

  function buildPayload(): RepairWrite {
    return {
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
  }

  /** 提交；返回 true 表示已落库（调用方负责关闭弹窗 / 清空表单）。 */
  async function submit(repair: Repair | null, formRef: FormInst | null): Promise<boolean> {
    try {
      await formRef?.validate()
    } catch {
      return false
    }
    if (!form.organizationId) {
      message.warning('请选择报修车间')
      return false
    }
    saving.value = true
    try {
      const payload = buildPayload()
      if (repair) {
        await repairApi.update(
          repair.id,
          { ...payload, version: repair.version },
          submitConfig(submitKey.current()),
        )
        message.success('报修信息已保存')
      } else {
        await repairApi.create(payload, submitConfig(submitKey.current()))
        message.success('报修已提交，等待接单')
      }
      submitKey.reset()
      return true
    } catch (error) {
      message.error(error instanceof Error ? error.message : '保存失败')
      return false
    } finally {
      saving.value = false
    }
  }

  onMounted(loadOrganizations)

  return {
    auth,
    form,
    rules,
    saving,
    organizations,
    organizationOptions,
    images,
    imagesUploading,
    submit,
    apply,
    reset,
    loadOrganizations,
  }
}
