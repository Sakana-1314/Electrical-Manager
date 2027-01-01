<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NAlert, NButton, NInput, NSpace, NTag, useDialog, useMessage } from 'naive-ui'
import FormSurface from '@/components/FormSurface.vue'
import LoadingMask from '@/components/LoadingMask.vue'
import { agentBotApi, isAgentBotUnsupported } from '@/api/agentBot'
import type { AgentBotBindingRead, AgentBotQrSessionRead } from '@/api/generated'
import { formatShanghaiTime } from '@/utils/time'

/**
 * 微信 ClawBot 绑定弹窗：
 * - 未绑定：自动申请二维码并轮询状态（wait / scaned / need_verifycode / confirmed / expired），
 *   二维码过期或配对数字被封锁时服务端自动换码，响应里的 qrcode_image 直接替换图片；
 * - 已绑定：展示绑定状态、脱敏微信号与微信内命令，支持解绑 / 重新绑定。
 */
const props = defineProps<{ show: boolean }>()
const emit = defineEmits<{
  'update:show': [value: boolean]
  /** 绑定 / 解绑成功后通知父组件刷新状态与会话列表 */
  changed: []
}>()

type Phase =
  | 'loading'
  | 'unbound'
  | 'qr'
  | 'verify'
  | 'confirmed'
  | 'bound'
  | 'expired'
  | 'error'
  | 'unsupported'

const dialog = useDialog()
const message = useMessage()

const phase = ref<Phase>('loading')
const binding = ref<AgentBotBindingRead | null>(null)
const qrSession = ref<AgentBotQrSessionRead | null>(null)
const verifyCode = ref('')
const statusText = ref('等待扫码…')
const errorText = ref('')
const unbinding = ref(false)
const verifying = ref(false)
let generation = 0
let pollAbort: AbortController | null = null

function abortPoll(): void {
  pollAbort?.abort()
  pollAbort = null
}

const isBound = computed(() => Boolean(binding.value?.bound))
const qrImage = computed(() => qrSession.value?.qrcode_image ?? '')
const contentURL = computed(() => qrSession.value?.content_url ?? '')
const boundStatusType = computed(() => (binding.value?.status === 'ACTIVE' ? 'success' : 'warning'))
const boundStatusText = computed(() =>
  binding.value?.status === 'ACTIVE' ? '已绑定' : '凭证已失效',
)

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message) return error.message
  return fallback
}

function close(): void {
  generation += 1
  abortPoll()
  emit('update:show', false)
}

function statusLabel(status: string): string {
  switch (status) {
    case 'wait':
      return '等待微信扫码…'
    case 'scaned':
      return '已扫码，请在手机上确认…'
    case 'need_verifycode':
      return '请输入手机微信上显示的配对数字'
    case 'confirmed':
      return '绑定成功'
    case 'expired':
      return '二维码已过期'
    default:
      return '等待微信扫码…'
  }
}

async function load(): Promise<void> {
  generation += 1
  const current = generation
  phase.value = 'loading'
  errorText.value = ''
  try {
    binding.value = await agentBotApi.get()
    if (current !== generation) return
    if (binding.value.bound) {
      phase.value = 'bound'
    } else {
      await startBind()
    }
  } catch (error) {
    if (current !== generation) return
    if (isAgentBotUnsupported(error)) {
      phase.value = 'unsupported'
      return
    }
    phase.value = 'error'
    errorText.value = errorMessage(error, '读取微信 Bot 绑定失败')
  }
}

async function startBind(): Promise<void> {
  generation += 1
  abortPoll()
  const gen = generation
  phase.value = 'loading'
  errorText.value = ''
  verifyCode.value = ''
  qrSession.value = null
  try {
    qrSession.value = await agentBotApi.createQrSession()
    if (gen !== generation) return
    phase.value = 'qr'
    statusText.value = statusLabel('wait')
    void pollLoop(gen)
  } catch (error) {
    if (gen !== generation) return
    if (isAgentBotUnsupported(error)) {
      phase.value = 'unsupported'
      return
    }
    phase.value = 'error'
    errorText.value = errorMessage(error, '创建绑定二维码失败')
  }
}

async function pollLoop(gen: number): Promise<void> {
  while (props.show && gen === generation && qrSession.value) {
    try {
      pollAbort = new AbortController()
      const status = await agentBotApi.pollQrStatus(qrSession.value.session_id, pollAbort.signal)
      pollAbort = null
      if (gen !== generation || !props.show) return
      statusText.value = statusLabel(status.status)
      if (status.qrcode_image) {
        // 二维码过期 / 配对数字被封锁：服务端已自动换码，替换图片后继续轮询（旧后端不返回该字段）。
        qrSession.value = {
          session_id: qrSession.value.session_id,
          qrcode_image: status.qrcode_image,
          content_url: status.content_url ?? '',
          expires_at: status.expires_at,
        }
        phase.value = 'qr'
      }
      if (status.status === 'confirmed') {
        binding.value = status.binding ?? binding.value
        phase.value = 'confirmed'
        emit('changed')
        return
      }
      if (status.status === 'expired') {
        phase.value = 'expired'
        return
      }
      if (status.verify_required) {
        phase.value = 'verify'
        return
      }
    } catch (error) {
      if (gen !== generation || !props.show) return
      phase.value = 'error'
      errorText.value = errorMessage(error, '轮询扫码状态失败')
      return
    }
  }
}

async function submitVerify(): Promise<void> {
  const code = verifyCode.value.trim()
  if (!/^[0-9]{4,8}$/.test(code)) {
    message.warning('配对数字是 4-8 位数字')
    return
  }
  if (!qrSession.value) return
  verifying.value = true
  try {
    await agentBotApi.verifyCode(qrSession.value.session_id, code)
    verifyCode.value = ''
    phase.value = 'qr'
    statusText.value = '已提交配对数字，请在手机上确认…'
    void pollLoop(generation)
  } catch (error) {
    message.error(errorMessage(error, '提交配对数字失败'))
  } finally {
    verifying.value = false
  }
}

function confirmUnbind(): void {
  dialog.warning({
    draggable: true,
    title: '解绑微信 Bot？',
    content: '解绑后将停止接收微信消息，网页端的历史对话仍会保留。',
    positiveText: '解绑',
    negativeText: '取消',
    onPositiveClick: () => {
      void unbind()
      return true
    },
  })
}

async function unbind(): Promise<void> {
  unbinding.value = true
  try {
    await agentBotApi.unbind()
    binding.value = null
    phase.value = 'unbound'
    emit('changed')
    message.success('已解绑微信 Bot')
  } catch (error) {
    message.error(errorMessage(error, '解绑失败'))
  } finally {
    unbinding.value = false
  }
}

watch(
  () => props.show,
  (visible) => {
    if (visible) {
      void load()
    } else {
      generation += 1
      abortPoll()
    }
  },
  { immediate: true },
)
</script>

<template>
  <FormSurface
    :show="show"
    title="微信 Bot"
    modal-width="min(420px, calc(100vw - 24px))"
    @update:show="close"
    @close="close"
    @mask-click="close"
    @esc="close"
  >
    <div class="bot-dialog">
      <LoadingMask :show="phase === 'loading'" text="加载绑定…" />

      <div v-if="phase === 'unbound'" class="bot-dialog-block">
        <n-button type="primary" @click="startBind()">绑定微信 Bot</n-button>
      </div>

      <div v-else-if="phase === 'qr'" class="bot-dialog-block bot-qr-block">
        <img v-if="qrImage" class="bot-qr" :src="qrImage" alt="微信绑定二维码" />
        <p class="bot-dialog-status" role="status">{{ statusText }}</p>
        <n-space justify="center">
          <n-button text @click="startBind()">刷新</n-button>
          <n-button
            v-if="contentURL"
            text
            tag="a"
            :href="contentURL"
            target="_blank"
            rel="noreferrer"
          >
            在浏览器打开
          </n-button>
        </n-space>
      </div>

      <div v-else-if="phase === 'verify'" class="bot-dialog-block">
        <n-input
          v-model:value="verifyCode"
          placeholder="配对数字"
          :maxlength="8"
          :disabled="verifying"
          @keydown.enter="submitVerify"
        />
        <n-button type="primary" block :loading="verifying" @click="submitVerify">确认</n-button>
      </div>

      <div v-else-if="phase === 'confirmed'" class="bot-dialog-block">
        <n-space align="center" :size="8">
          <n-tag size="small" :bordered="false" type="success">已绑定</n-tag>
          <span class="bot-bound-provider">{{ binding?.external_user_id || '' }}</span>
        </n-space>
      </div>

      <div v-else-if="phase === 'bound' && binding" class="bot-dialog-block">
        <div class="bot-bound-head">
          <n-tag size="small" :bordered="false" :type="boundStatusType">
            {{ boundStatusText }}
          </n-tag>
          <span class="bot-bound-provider">{{ binding.provider_label }}</span>
        </div>
        <dl class="bot-bound-list">
          <div class="bot-bound-row">
            <dt>微信号</dt>
            <dd>{{ binding.external_user_id || '—' }}</dd>
          </div>
          <div class="bot-bound-row">
            <dt>Bot</dt>
            <dd>{{ binding.bot_id || '—' }}</dd>
          </div>
          <div class="bot-bound-row">
            <dt>绑定时间</dt>
            <dd>{{ binding.bound_at ? formatShanghaiTime(binding.bound_at) : '—' }}</dd>
          </div>
          <div class="bot-bound-row">
            <dt>最近消息</dt>
            <dd>
              {{ binding.last_active_at ? formatShanghaiTime(binding.last_active_at) : '暂无' }}
            </dd>
          </div>
        </dl>
        <n-alert v-if="binding.last_error" type="warning" :bordered="false">
          {{ binding.last_error }}
        </n-alert>
        <n-alert v-if="!binding.llm_configured" type="warning" :bordered="false">
          模型接口未配置
        </n-alert>
        <n-space v-if="binding.status !== 'ACTIVE'" justify="end">
          <n-button type="primary" @click="startBind()">重新绑定</n-button>
        </n-space>
      </div>

      <div v-else-if="phase === 'expired'" class="bot-dialog-block">
        <p class="bot-dialog-status">二维码已过期</p>
        <n-button type="primary" block @click="startBind()">刷新</n-button>
      </div>

      <div v-else-if="phase === 'unsupported'" class="bot-dialog-block">
        <p class="bot-dialog-status">当前版本不支持微信 Bot 绑定</p>
      </div>

      <div v-else-if="phase === 'error'" class="bot-dialog-block">
        <n-alert type="error" :bordered="false">{{ errorText || '操作失败，请稍后重试' }}</n-alert>
        <n-button block @click="load">重试</n-button>
      </div>
    </div>

    <template #footer>
      <n-space justify="end">
        <n-button
          v-if="isBound && phase === 'bound'"
          type="error"
          secondary
          :loading="unbinding"
          @click="confirmUnbind"
        >
          解绑
        </n-button>
        <n-button @click="close">关闭</n-button>
      </n-space>
    </template>
  </FormSurface>
</template>

<style scoped>
.bot-dialog {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 96px;
}

.bot-dialog-block {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.bot-dialog-status {
  margin: 0;
  text-align: center;
  color: var(--color-text-secondary);
  font-size: 13px;
}

.bot-qr-block {
  align-items: center;
}

.bot-qr {
  width: 200px;
  height: 200px;
  padding: 8px;
  border-radius: var(--radius-card);
  /* 二维码需要固定白底才能被扫描：明暗两档共用 --color-scan-surface */
  background: var(--color-scan-surface);
}

.bot-bound-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.bot-bound-provider {
  font-size: 13px;
  color: var(--color-text-secondary);
}

.bot-bound-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
}

.bot-bound-row {
  display: flex;
  gap: 12px;
  font-size: 13px;
}

.bot-bound-row dt {
  width: 72px;
  flex: none;
  color: var(--color-text-secondary);
}

.bot-bound-row dd {
  margin: 0;
  word-break: break-all;
}
</style>
