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
 * - 未绑定：自动申请二维码并轮询状态（wait / scaned / need_verifycode / confirmed / expired）；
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
    modal-width="min(520px, calc(100vw - 24px))"
    @update:show="close"
    @close="close"
    @mask-click="close"
    @esc="close"
  >
    <div class="bot-dialog">
      <LoadingMask :show="phase === 'loading'" text="加载绑定…" />

      <div v-if="phase === 'unbound'" class="bot-dialog-block">
        <p class="bot-dialog-desc">
          绑定后可以在微信里直接和智能体对话，对话会出现在本页的对话记录中。
        </p>
        <n-button type="primary" @click="startBind()">绑定微信 Bot</n-button>
      </div>

      <div v-else-if="phase === 'qr'" class="bot-dialog-block bot-qr-block">
        <img v-if="qrImage" class="bot-qr" :src="qrImage" alt="微信绑定二维码" />
        <p class="bot-dialog-desc">打开手机微信扫一扫，按提示完成绑定。</p>
        <p class="bot-dialog-status" role="status">{{ statusText }}</p>
        <n-space justify="center">
          <n-button text type="primary" @click="startBind()">刷新二维码</n-button>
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
        <p class="bot-dialog-desc">手机微信显示了配对数字，请输入以完成绑定：</p>
        <n-input
          v-model:value="verifyCode"
          placeholder="4-8 位数字"
          :maxlength="8"
          :disabled="verifying"
          @keydown.enter="submitVerify"
        />
        <n-space justify="end">
          <n-button type="primary" :loading="verifying" @click="submitVerify">提交</n-button>
        </n-space>
      </div>

      <div v-else-if="phase === 'confirmed'" class="bot-dialog-block">
        <n-alert type="success" :bordered="false">
          绑定成功。在微信里发送 /help 查看可用命令，直接发文字即可对话。
        </n-alert>
        <div v-if="binding" class="bot-bound-info">
          <span class="bot-bound-label">微信号</span>
          <span>{{ binding.external_user_id || '—' }}</span>
        </div>
      </div>

      <div v-else-if="phase === 'bound' && binding" class="bot-dialog-block">
        <div class="bot-bound-head">
          <n-tag size="small" :bordered="false" :type="boundStatusType">
            {{ boundStatusText }}
          </n-tag>
          <span class="bot-bound-provider">{{ binding.provider_label }}</span>
        </div>
        <p v-if="binding.status === 'EXPIRED'" class="bot-dialog-status">
          {{ binding.last_error || '微信 Bot 凭证已失效，请重新绑定。' }}
        </p>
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
        <n-alert v-if="!binding.llm_configured" type="warning" :bordered="false">
          智能体模型接口尚未配置，绑定完成但微信里暂时无法对话。
        </n-alert>
        <n-space v-if="binding.status !== 'ACTIVE'" justify="end">
          <n-button type="primary" @click="startBind()">重新绑定</n-button>
        </n-space>
        <div class="bot-command-list">
          <p class="bot-dialog-subtitle">微信内可用命令</p>
          <ul>
            <li v-for="command in binding.commands" :key="command.name">
              <code>{{ command.usage }}</code>
              <span>{{ command.description }}</span>
            </li>
          </ul>
        </div>
      </div>

      <div v-else-if="phase === 'expired'" class="bot-dialog-block">
        <n-alert type="warning" :bordered="false">二维码已过期，请重新获取。</n-alert>
        <n-space justify="end">
          <n-button type="primary" @click="startBind()">重新获取二维码</n-button>
        </n-space>
      </div>

      <div v-else-if="phase === 'unsupported'" class="bot-dialog-block">
        <n-alert type="info" :bordered="false">
          当前后端版本暂未提供微信 Bot 绑定能力，升级后端后即可使用。
        </n-alert>
      </div>

      <div v-else-if="phase === 'error'" class="bot-dialog-block">
        <n-alert type="error" :bordered="false">{{ errorText || '操作失败，请稍后重试' }}</n-alert>
        <n-space justify="end">
          <n-button @click="load">重试</n-button>
        </n-space>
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
  gap: 12px;
  min-height: 120px;
}

.bot-dialog-block {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.bot-dialog-desc {
  margin: 0;
  color: var(--color-text-secondary);
  line-height: 1.6;
}

.bot-dialog-subtitle {
  margin: 0;
  font-size: 13px;
  color: var(--color-text-secondary);
}

.bot-dialog-status {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: 13px;
}

.bot-qr-block {
  align-items: center;
}

.bot-qr {
  width: 220px;
  height: 220px;
  padding: 8px;
  border-radius: var(--radius-card);
  background: #fff;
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

.bot-bound-info {
  display: flex;
  gap: 12px;
  font-size: 13px;
}

.bot-bound-label {
  color: var(--color-text-secondary);
}

.bot-command-list ul {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 8px 0 0;
  padding: 0;
  list-style: none;
}

.bot-command-list li {
  display: flex;
  gap: 10px;
  font-size: 13px;
  color: var(--color-text-secondary);
}

.bot-command-list code {
  color: var(--color-text-primary);
}
</style>
