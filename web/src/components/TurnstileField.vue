<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useThemeStore } from '@/stores/theme'
import { renderTurnstile, turnstileEnabled, type TurnstileWidget } from '@/utils/turnstile'

/**
 * 账号密码登录的 Cloudflare Turnstile 人机验证组件。
 *
 * 由父组件在密码页签激活时用 v-if 挂载，只负责在容器里渲染 widget 并暴露：
 * - `token()` 取当前令牌（未完成挑战时等待，超时 / 失败返回空串）；
 * - `reset()` 一次登录提交结束后换新令牌（Turnstile token 只能消费一次）；
 * - `ready` / `errorMessage` 供父组件实时禁用登录按钮与展示失败原因。
 * 未配置 VITE_TURNSTILE_SITE_KEY 时整块不渲染、所有方法为空操作，登录页保持原样。
 */
const emit = defineEmits<{
  /** 令牌状态变化：拿到 token 为 true，过期 / 失败 / 重置为 false。 */
  'token-change': [ready: boolean]
}>()

const theme = useThemeStore()
const containerRef = ref<HTMLElement | null>(null)
const enabled = turnstileEnabled()
const loadFailed = ref(false)
const errorText = ref('')
let widget: TurnstileWidget | null = null

function widgetTheme(): 'auto' | 'light' | 'dark' {
  return theme.isDark ? 'dark' : 'light'
}

function mountWidget() {
  if (!enabled || widget || !containerRef.value) return
  try {
    widget = renderTurnstile(containerRef.value, widgetTheme(), {
      onToken: (token) => emit('token-change', token !== ''),
      onError: (message) => {
        loadFailed.value = true
        errorText.value = message
        emit('token-change', false)
      },
    })
    loadFailed.value = false
    errorText.value = ''
  } catch {
    loadFailed.value = true
    errorText.value = '人机验证加载失败，请刷新页面后重试'
  }
}

function disposeWidget() {
  widget?.dispose()
  widget = null
}

// 深浅色切换时重建 widget，保持与页面外观一致；重建期间视为未验证。
watch(
  () => theme.isDark,
  () => {
    if (!enabled) return
    disposeWidget()
    emit('token-change', false)
    if (containerRef.value) mountWidget()
  },
)

onMounted(mountWidget)

onBeforeUnmount(disposeWidget)

/** 提交前取令牌：已有直接返回；尚未完成时等待；超时 / 加载失败返回空串由调用方决定提示。 */
async function token(): Promise<string> {
  if (!enabled) return ''
  if (!widget) mountWidget()
  if (!widget) return ''
  return widget.waitForToken()
}

/** 一次登录提交结束（成功或失败）后重置，换一个新的单次令牌。 */
function reset() {
  loadFailed.value = false
  errorText.value = ''
  emit('token-change', false)
  widget?.reset()
}

defineExpose({ token, reset, enabled })
</script>

<template>
  <div v-if="enabled" class="turnstile-field">
    <div ref="containerRef" class="turnstile-field__widget"></div>
    <p v-if="loadFailed" class="turnstile-field__error">
      {{ errorText || '人机验证加载失败，请刷新页面后重试' }}
    </p>
  </div>
</template>

<style scoped>
.turnstile-field {
  display: flex;
  min-height: 65px;
  align-items: center;
  justify-content: center;
  margin-bottom: 14px;
  overflow: hidden;
}
.turnstile-field__widget {
  width: 100%;
  min-width: 300px;
}
.turnstile-field__error {
  margin: 4px 0 0;
  color: var(--color-danger);
  font-size: 12px;
  text-align: center;
}
@media (max-width: 420px) {
  .turnstile-field {
    min-height: 0;
  }
  .turnstile-field__widget {
    min-width: 0;
    transform: scale(0.92);
    transform-origin: center top;
  }
}
</style>
