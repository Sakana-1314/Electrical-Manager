<script setup lang="ts">
/**
 * 检修任务单详情 / 处理弹窗：报修页、接单页、统计页共用。
 *
 * - 待接单：write_all 可接单；报修人本人（repair:write）可编辑 / 撤销自己的报修；
 * - 维修中：write_all 填写检修信息并完成（处理办法必填）；
 * - 待验收：报修人本人（或有 write_all）填写验收结果并关闭；其余角色只读；
 * - 已关闭 / 已取消：全量只读，便于统计页看历史单据。
 */
import { computed, reactive, ref, watch } from 'vue'
import {
  NButton,
  NCheckbox,
  NDatePicker,
  NForm,
  NFormItem,
  NInput,
  NSpin,
  NTag,
  useMessage,
} from 'naive-ui'
import { repairApi } from '@/api/repairs'
import type { FileObject, Repair } from '@/api/generated'
import { submitConfig } from '@/api/idempotency'
import FormSurface from '@/components/FormSurface.vue'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import ImageUploader from '@/components/ImageUploader.vue'
import { useSubmitKey } from '@/composables/useSubmitKey'
import { useAuthStore } from '@/stores/auth'
import { formatShanghaiTime, toIsoWithTimezone } from '@/utils/time'
import { repairStatusType } from '@/utils/repair'

const props = withDefaults(
  defineProps<{
    show: boolean
    repairId?: number | null
  }>(),
  { repairId: null },
)
const emit = defineEmits<{
  'update:show': [value: boolean]
  saved: []
  edit: [repair: Repair]
}>()

const message = useMessage()
const auth = useAuthStore()
const submitKey = useSubmitKey()
const loading = ref(false)
const acting = ref(false)
const repair = ref<Repair | null>(null)
const completionImages = ref<FileObject[]>([])
const completionImagesUploading = ref(false)

const canWriteAll = computed(() => auth.can('repair:write_all'))
const canEdit = computed(() => auth.can('repair:write'))
const isOwner = computed(() => Boolean(repair.value && repair.value.reporter_id === auth.user?.id))
const status = computed(() => repair.value?.status ?? '')

const canAccept = computed(() => canWriteAll.value && status.value === '待接单')
const canComplete = computed(() => canWriteAll.value && status.value === '维修中')
const canVerify = computed(
  () => (isOwner.value || canWriteAll.value) && canEdit.value && status.value === '待验收',
)
const canCancel = computed(
  () => ((isOwner.value && canEdit.value) || canWriteAll.value) && status.value === '待接单',
)
const canEditReport = computed(() => isOwner.value && canEdit.value && status.value === '待接单')

const acceptForm = reactive({
  maintenanceDepartment: '',
  maintenanceWorkshop: '',
  maintenanceLeaderPhone: '',
})

const completeForm = reactive({
  maintenanceDepartment: '',
  maintenanceWorkshop: '',
  maintenanceLeaderPhone: '',
  maintenanceParticipants: '',
  workshopSupport: '',
  faultPhenomenon: '',
  faultCause: '',
  handlingMethod: '',
  maintenanceResult: '',
  faultCategory: '',
  personnelEvacuated: false,
  materialsChecked: false,
  temporaryFacilitiesRemoved: false,
  siteCleaned: false,
  trialRun: false,
  delivered: false,
  leaderSignature: '',
  finishedAt: Date.now() as number | null,
})

const verifyForm = reactive({
  acceptanceResult: '',
  serviceQuality: '',
  acceptorSignature: '',
  verifiedAt: Date.now() as number | null,
})

const cancelReason = ref('')

function fillForms(item: Repair): void {
  acceptForm.maintenanceDepartment =
    item.maintenance_department ?? auth.user?.organization_name ?? ''
  acceptForm.maintenanceWorkshop = item.maintenance_workshop ?? ''
  acceptForm.maintenanceLeaderPhone = item.maintenance_leader_phone ?? ''
  Object.assign(completeForm, {
    maintenanceDepartment: item.maintenance_department ?? auth.user?.organization_name ?? '',
    maintenanceWorkshop: item.maintenance_workshop ?? '',
    maintenanceLeaderPhone: item.maintenance_leader_phone ?? '',
    maintenanceParticipants: item.maintenance_participants ?? '',
    workshopSupport: item.workshop_support ?? '',
    faultPhenomenon: item.fault_phenomenon ?? '',
    faultCause: item.fault_cause ?? '',
    handlingMethod: item.handling_method ?? '',
    maintenanceResult: item.maintenance_result ?? '',
    faultCategory: item.fault_category ?? '',
    personnelEvacuated: item.personnel_evacuated,
    materialsChecked: item.materials_checked,
    temporaryFacilitiesRemoved: item.temporary_facilities_removed,
    siteCleaned: item.site_cleaned,
    trialRun: item.trial_run,
    delivered: item.delivered,
    leaderSignature: item.leader_signature ?? '',
    finishedAt: item.finished_at ? new Date(item.finished_at).getTime() : Date.now(),
  })
  completionImages.value = [...item.completion_images]
  verifyForm.acceptanceResult = item.acceptance_result ?? ''
  verifyForm.serviceQuality = item.service_quality ?? ''
  verifyForm.acceptorSignature = item.acceptor_signature ?? auth.user?.display_name ?? ''
  verifyForm.verifiedAt = item.verified_at ? new Date(item.verified_at).getTime() : Date.now()
  cancelReason.value = item.cancel_reason ?? ''
}

async function load(): Promise<void> {
  if (!props.repairId) return
  loading.value = true
  try {
    const item = await repairApi.get(props.repairId)
    repair.value = item
    fillForms(item)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '报修单加载失败')
    close()
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.show, props.repairId],
  ([show]) => {
    if (!show) return
    submitKey.reset()
    void load()
  },
)

function close(): void {
  emit('update:show', false)
}

async function finish(messageText: string): Promise<void> {
  message.success(messageText)
  submitKey.reset()
  emit('saved')
  await load()
}

async function accept(): Promise<void> {
  if (!repair.value) return
  acting.value = true
  try {
    await repairApi.accept(
      repair.value.id,
      {
        maintenance_department: acceptForm.maintenanceDepartment.trim() || null,
        maintenance_workshop: acceptForm.maintenanceWorkshop.trim() || null,
        maintenance_leader_phone: acceptForm.maintenanceLeaderPhone.trim() || null,
        version: repair.value.version,
      },
      submitConfig(submitKey.current()),
    )
    await finish('已接单，任务单进入维修中')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '接单失败')
  } finally {
    acting.value = false
  }
}

async function complete(): Promise<void> {
  if (!repair.value) return
  if (!completeForm.handlingMethod.trim()) {
    message.warning('请填写处理办法')
    return
  }
  acting.value = true
  try {
    await repairApi.complete(
      repair.value.id,
      {
        maintenance_department: completeForm.maintenanceDepartment.trim() || null,
        maintenance_workshop: completeForm.maintenanceWorkshop.trim() || null,
        maintenance_leader_phone: completeForm.maintenanceLeaderPhone.trim() || null,
        maintenance_participants: completeForm.maintenanceParticipants.trim() || null,
        workshop_support: completeForm.workshopSupport.trim() || null,
        fault_phenomenon: completeForm.faultPhenomenon.trim() || null,
        fault_cause: completeForm.faultCause.trim() || null,
        handling_method: completeForm.handlingMethod.trim(),
        maintenance_result: completeForm.maintenanceResult.trim() || null,
        fault_category: completeForm.faultCategory.trim() || null,
        personnel_evacuated: completeForm.personnelEvacuated,
        materials_checked: completeForm.materialsChecked,
        temporary_facilities_removed: completeForm.temporaryFacilitiesRemoved,
        site_cleaned: completeForm.siteCleaned,
        trial_run: completeForm.trialRun,
        delivered: completeForm.delivered,
        leader_signature: completeForm.leaderSignature.trim() || null,
        finished_at: completeForm.finishedAt
          ? toIsoWithTimezone(completeForm.finishedAt)
          : undefined,
        completion_image_ids: completionImages.value.map((file) => file.id),
        version: repair.value.version,
      },
      submitConfig(submitKey.current()),
    )
    await finish('检修已完成，等待报修人验收')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '完成检修失败')
  } finally {
    acting.value = false
  }
}

async function verify(): Promise<void> {
  if (!repair.value) return
  if (!verifyForm.acceptanceResult.trim()) {
    message.warning('请填写验收结果')
    return
  }
  acting.value = true
  try {
    await repairApi.verify(
      repair.value.id,
      {
        acceptance_result: verifyForm.acceptanceResult.trim(),
        service_quality: verifyForm.serviceQuality.trim() || null,
        acceptor_signature: verifyForm.acceptorSignature.trim() || null,
        verified_at: verifyForm.verifiedAt ? toIsoWithTimezone(verifyForm.verifiedAt) : undefined,
        version: repair.value.version,
      },
      submitConfig(submitKey.current()),
    )
    await finish('验收完成，任务单已关闭')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '验收失败')
  } finally {
    acting.value = false
  }
}

async function cancel(): Promise<void> {
  if (!repair.value) return
  if (!cancelReason.value.trim()) {
    message.warning('请填写撤销原因')
    return
  }
  acting.value = true
  try {
    await repairApi.cancel(
      repair.value.id,
      { cancel_reason: cancelReason.value.trim(), version: repair.value.version },
      submitConfig(submitKey.current()),
    )
    await finish('报修已撤销')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '撤销失败')
  } finally {
    acting.value = false
  }
}

function editReport(): void {
  if (!repair.value) return
  emit('edit', repair.value)
  close()
}

function text(value: string | null | undefined): string {
  return value && value.trim() ? value : '—'
}

function check(value: boolean): string {
  return value ? '✓' : '—'
}
</script>

<template>
  <FormSurface
    :show="show"
    :title="repair ? `任务单 ${repair.order_no}` : '检修任务单'"
    modal-width="min(920px, calc(100vw - 24px))"
    @update:show="emit('update:show', $event)"
    @close="close"
    @mask-click="close"
    @esc="close"
  >
    <n-spin :show="loading">
      <template v-if="repair">
        <div class="repair-status-row">
          <n-tag :type="repairStatusType(repair.status)" size="small" round>{{
            repair.status
          }}</n-tag>
          <span class="repair-status-hint">
            报修 {{ formatShanghaiTime(repair.reported_at) }} · {{ repair.organization_name }}
          </span>
        </div>

        <div class="repair-section-title">报修信息</div>
        <div class="repair-detail-grid">
          <div>
            <span>报送部门</span><strong>{{ text(repair.report_department) }}</strong>
          </div>
          <div>
            <span>报修人</span><strong>{{ repair.reporter_name }}</strong>
          </div>
          <div>
            <span>报修人电话</span><strong>{{ text(repair.reporter_phone) }}</strong>
          </div>
          <div>
            <span>子项号 / 名称</span
            ><strong>{{ text(repair.sub_item_no) }} / {{ text(repair.sub_item_name) }}</strong>
          </div>
          <div>
            <span>设备位号 / 名称</span
            ><strong>{{ text(repair.equipment_no) }} / {{ repair.equipment_name }}</strong>
          </div>
          <div class="repair-detail-wide">
            <span>故障描述</span><strong>{{ repair.fault_description }}</strong>
          </div>
          <div class="repair-detail-wide">
            <span>风险源及控制措施</span><strong>{{ text(repair.risk_control) }}</strong>
          </div>
        </div>
        <ImageThumbnails v-if="repair.report_images.length" :images="repair.report_images" />

        <template v-if="repair.status !== '待接单'">
          <div class="repair-section-title">检修信息</div>
          <div class="repair-detail-grid">
            <div>
              <span>检修部门 / 车间</span
              ><strong
                >{{ text(repair.maintenance_department) }} /
                {{ text(repair.maintenance_workshop) }}</strong
              >
            </div>
            <div>
              <span>检修负责人</span><strong>{{ text(repair.maintenance_leader_name) }}</strong>
            </div>
            <div>
              <span>负责人电话</span><strong>{{ text(repair.maintenance_leader_phone) }}</strong>
            </div>
            <div>
              <span>接修时间</span
              ><strong>{{
                repair.accepted_at ? formatShanghaiTime(repair.accepted_at) : '—'
              }}</strong>
            </div>
            <div>
              <span>参与维修人员</span><strong>{{ text(repair.maintenance_participants) }}</strong>
            </div>
            <div>
              <span>车间配合人员</span><strong>{{ text(repair.workshop_support) }}</strong>
            </div>
            <div class="repair-detail-wide">
              <span>故障现象</span><strong>{{ text(repair.fault_phenomenon) }}</strong>
            </div>
            <div class="repair-detail-wide">
              <span>故障原因</span><strong>{{ text(repair.fault_cause) }}</strong>
            </div>
            <div class="repair-detail-wide">
              <span>处理办法</span><strong>{{ text(repair.handling_method) }}</strong>
            </div>
            <div>
              <span>检修结果</span><strong>{{ text(repair.maintenance_result) }}</strong>
            </div>
            <div>
              <span>故障分类</span><strong>{{ text(repair.fault_category) }}</strong>
            </div>
            <div>
              <span>检修负责人签字</span><strong>{{ text(repair.leader_signature) }}</strong>
            </div>
            <div>
              <span>检修完成时间</span
              ><strong>{{
                repair.finished_at ? formatShanghaiTime(repair.finished_at) : '—'
              }}</strong>
            </div>
            <div class="repair-detail-wide">
              <span>安全确认</span>
              <strong>
                人员撤离 {{ check(repair.personnel_evacuated) }} · 材料清点
                {{ check(repair.materials_checked) }} · 临时设施拆除
                {{ check(repair.temporary_facilities_removed) }} · 清理现场
                {{ check(repair.site_cleaned) }} · 试车 {{ check(repair.trial_run) }} · 交付使用
                {{ check(repair.delivered) }}
              </strong>
            </div>
          </div>
          <ImageThumbnails
            v-if="repair.completion_images.length"
            :images="repair.completion_images"
          />
        </template>

        <template v-if="repair.status === '待验收' || repair.status === '已关闭'">
          <div class="repair-section-title">验收信息</div>
          <div class="repair-detail-grid">
            <div>
              <span>验收结果</span><strong>{{ text(repair.acceptance_result) }}</strong>
            </div>
            <div>
              <span>服务质量</span><strong>{{ text(repair.service_quality) }}</strong>
            </div>
            <div>
              <span>验收人签字</span><strong>{{ text(repair.acceptor_signature) }}</strong>
            </div>
            <div>
              <span>验收时间</span
              ><strong>{{
                repair.verified_at ? formatShanghaiTime(repair.verified_at) : '—'
              }}</strong>
            </div>
          </div>
        </template>

        <template v-if="repair.status === '已取消'">
          <div class="repair-section-title">撤销信息</div>
          <div class="repair-detail-grid">
            <div class="repair-detail-wide">
              <span>撤销原因</span><strong>{{ text(repair.cancel_reason) }}</strong>
            </div>
            <div>
              <span>撤销时间</span
              ><strong>{{
                repair.cancelled_at ? formatShanghaiTime(repair.cancelled_at) : '—'
              }}</strong>
            </div>
          </div>
        </template>

        <!-- 接单：write_all 且待接单 -->
        <template v-if="canAccept">
          <div class="repair-section-title">接单</div>
          <n-form label-placement="top" size="small" :show-feedback="false">
            <div class="form-grid">
              <n-form-item label="检修部门">
                <n-input
                  v-model:value="acceptForm.maintenanceDepartment"
                  placeholder="默认当前用户所属组织"
                />
              </n-form-item>
              <n-form-item label="检修车间">
                <n-input v-model:value="acceptForm.maintenanceWorkshop" placeholder="可留空" />
              </n-form-item>
              <n-form-item label="检修负责人电话">
                <n-input v-model:value="acceptForm.maintenanceLeaderPhone" placeholder="可留空" />
              </n-form-item>
            </div>
          </n-form>
        </template>

        <!-- 完成：write_all 且维修中 -->
        <template v-if="canComplete">
          <div class="repair-section-title">完成检修</div>
          <n-form label-placement="top" size="small" :show-feedback="false">
            <div class="form-grid">
              <n-form-item label="检修部门">
                <n-input v-model:value="completeForm.maintenanceDepartment" />
              </n-form-item>
              <n-form-item label="检修车间">
                <n-input v-model:value="completeForm.maintenanceWorkshop" placeholder="可留空" />
              </n-form-item>
              <n-form-item label="检修负责人电话">
                <n-input v-model:value="completeForm.maintenanceLeaderPhone" placeholder="可留空" />
              </n-form-item>
              <n-form-item label="参与维修人员">
                <n-input
                  v-model:value="completeForm.maintenanceParticipants"
                  placeholder="多人用顿号分隔"
                />
              </n-form-item>
              <n-form-item label="车间配合人员">
                <n-input v-model:value="completeForm.workshopSupport" placeholder="可留空" />
              </n-form-item>
              <n-form-item label="故障分类">
                <n-input v-model:value="completeForm.faultCategory" placeholder="可留空" />
              </n-form-item>
              <n-form-item label="故障现象" class="repair-form-wide">
                <n-input v-model:value="completeForm.faultPhenomenon" type="textarea" :rows="2" />
              </n-form-item>
              <n-form-item label="故障原因" class="repair-form-wide">
                <n-input v-model:value="completeForm.faultCause" type="textarea" :rows="2" />
              </n-form-item>
              <n-form-item label="处理办法（必填）" class="repair-form-wide">
                <n-input
                  v-model:value="completeForm.handlingMethod"
                  type="textarea"
                  :rows="3"
                  maxlength="2000"
                  show-count
                />
              </n-form-item>
              <n-form-item label="检修结果">
                <n-input
                  v-model:value="completeForm.maintenanceResult"
                  placeholder="如 检修完成，设备恢复正常"
                />
              </n-form-item>
              <n-form-item label="检修负责人签字">
                <n-input
                  v-model:value="completeForm.leaderSignature"
                  placeholder="默认检修负责人"
                />
              </n-form-item>
              <n-form-item label="检修完成时间">
                <n-date-picker
                  v-model:value="completeForm.finishedAt"
                  type="datetime"
                  clearable
                  style="width: 100%"
                />
              </n-form-item>
            </div>
            <n-form-item label="安全确认">
              <div class="repair-checks">
                <n-checkbox v-model:checked="completeForm.personnelEvacuated">人员撤离</n-checkbox>
                <n-checkbox v-model:checked="completeForm.materialsChecked">材料清点</n-checkbox>
                <n-checkbox v-model:checked="completeForm.temporaryFacilitiesRemoved"
                  >临时设施拆除</n-checkbox
                >
                <n-checkbox v-model:checked="completeForm.siteCleaned">清理现场</n-checkbox>
                <n-checkbox v-model:checked="completeForm.trialRun">试车</n-checkbox>
                <n-checkbox v-model:checked="completeForm.delivered">交付使用</n-checkbox>
              </div>
            </n-form-item>
            <n-form-item label="完工图片附件">
              <ImageUploader
                v-model:files="completionImages"
                v-model:busy="completionImagesUploading"
              />
            </n-form-item>
          </n-form>
        </template>

        <!-- 验收：本人或 write_all 且待验收 -->
        <template v-if="canVerify">
          <div class="repair-section-title">验收</div>
          <n-form label-placement="top" size="small" :show-feedback="false">
            <div class="form-grid">
              <n-form-item label="验收结果（必填）">
                <n-input
                  v-model:value="verifyForm.acceptanceResult"
                  placeholder="如 检修完成，验收合格"
                />
              </n-form-item>
              <n-form-item label="服务质量">
                <n-input v-model:value="verifyForm.serviceQuality" placeholder="如 非常满意" />
              </n-form-item>
              <n-form-item label="验收人签字">
                <n-input v-model:value="verifyForm.acceptorSignature" placeholder="默认当前用户" />
              </n-form-item>
              <n-form-item label="验收时间">
                <n-date-picker
                  v-model:value="verifyForm.verifiedAt"
                  type="datetime"
                  clearable
                  style="width: 100%"
                />
              </n-form-item>
            </div>
          </n-form>
        </template>

        <!-- 撤销：本人或 write_all 且待接单 -->
        <template v-if="canCancel">
          <div class="repair-section-title">撤销报修</div>
          <n-form label-placement="top" size="small" :show-feedback="false">
            <n-form-item label="撤销原因（必填）">
              <n-input
                v-model:value="cancelReason"
                type="textarea"
                :rows="2"
                maxlength="255"
                show-count
              />
            </n-form-item>
          </n-form>
        </template>
      </template>
    </n-spin>

    <template #footer>
      <div class="modal-footer">
        <div class="modal-footer-left">
          <n-button v-if="canEditReport" size="small" secondary @click="editReport"
            >编辑报修</n-button
          >
          <n-button
            v-if="canCancel"
            size="small"
            type="error"
            secondary
            :loading="acting"
            @click="cancel"
            >撤销报修</n-button
          >
        </div>
        <div class="modal-footer-right">
          <n-button @click="close">关闭</n-button>
          <n-button v-if="canAccept" type="primary" :loading="acting" @click="accept"
            >接单</n-button
          >
          <n-button
            v-if="canComplete"
            type="primary"
            :loading="acting"
            :disabled="completionImagesUploading"
            @click="complete"
            >完成检修</n-button
          >
          <n-button v-if="canVerify" type="primary" :loading="acting" @click="verify"
            >确认验收</n-button
          >
        </div>
      </div>
    </template>
  </FormSurface>
</template>

<style scoped>
.repair-status-row {
  display: flex;
  align-items: center;
  gap: var(--dialog-footer-gap);
  margin-bottom: var(--dialog-block-gap);
  flex-wrap: wrap;
}
.repair-status-hint {
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size);
  line-height: var(--dialog-caption-line-height);
}
.repair-section-title {
  margin: var(--dialog-block-gap) 0 var(--dialog-label-gap);
  padding-top: var(--dialog-label-gap);
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-text-strong);
  font-size: var(--dialog-label-size);
  font-weight: var(--dialog-title-weight);
  line-height: var(--dialog-label-line-height);
}
.repair-detail-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--dialog-label-gap) var(--dialog-block-gap);
}
.repair-detail-grid > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.repair-detail-grid span {
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size);
  line-height: var(--dialog-caption-line-height);
}
.repair-detail-grid strong {
  color: var(--color-text);
  font-size: var(--dialog-body-size);
  font-weight: 400;
  line-height: var(--dialog-body-line-height);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.repair-detail-wide {
  grid-column: 1 / -1;
}
.repair-form-wide {
  grid-column: 1 / -1;
}
.repair-checks {
  display: flex;
  flex-wrap: wrap;
  gap: var(--dialog-footer-gap) var(--dialog-block-gap);
}
@media (max-width: 560px) {
  .repair-detail-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
