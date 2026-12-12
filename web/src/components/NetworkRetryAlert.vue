<script setup lang="ts">
/**
 * 弱网重试进度条：只读态展示「正在重试 n/5」，可取消（abort 当前逻辑请求）。
 *
 * 数据来自 `api/retry.ts` 的事件：同一时刻可能有多个请求在重试，这里取重试次数最多的一个展示；
 * 全部结束（成功 / 最终失败 / 用户取消）后自动隐藏。
 */
import { computed, onBeforeUnmount, reactive } from 'vue'
import { NButton, NSpin } from 'naive-ui'
import { cancelRetry, subscribeRetry, type RetryStatus } from '@/api/retry'

const active = reactive(new Map<string, RetryStatus>())

const unsubscribe = subscribeRetry((status) => {
  if (status.active) active.set(status.requestId, status)
  else active.delete(status.requestId)
})

onBeforeUnmount(unsubscribe)

const current = computed<RetryStatus | null>(() => {
  let latest: RetryStatus | null = null
  for (const status of active.values()) {
    if (!latest || status.attempt > latest.attempt) latest = status
  }
  return latest
})

function cancel() {
  if (current.value) cancelRetry(current.value.requestId)
}
</script>

<template>
  <transition name="network-retry-fade">
    <div v-if="current" class="network-retry-alert" role="status" aria-live="polite">
      <n-spin :size="14" />
      <span class="network-retry-text">
        网络不稳定，正在重试（{{ current.attempt }}/{{ current.maxRetries }}）
      </span>
      <n-button size="tiny" quaternary @click="cancel">取消</n-button>
    </div>
  </transition>
</template>

<style scoped>
.network-retry-alert {
  position: fixed;
  left: 50%;
  bottom: 18px;
  z-index: 3000;
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: calc(100vw - 32px);
  padding: 8px 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-control);
  background: var(--color-surface);
  box-shadow: var(--shadow-card);
  color: var(--color-text);
  font-size: 12px;
  line-height: 1.5;
  transform: translateX(-50%);
}

.network-retry-text {
  white-space: nowrap;
}

.network-retry-fade-enter-active,
.network-retry-fade-leave-active {
  transition:
    opacity 0.16s ease,
    transform 0.16s ease;
}

.network-retry-fade-enter-from,
.network-retry-fade-leave-to {
  opacity: 0;
  transform: translate(-50%, 8px);
}
</style>
