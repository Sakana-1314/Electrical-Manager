<script setup lang="ts">
import { NIcon } from 'naive-ui'
import { ArrowUpOutline } from '@vicons/ionicons5'

/** 圆形回到顶部按钮：只负责外观与点击事件，位置由外层（独立悬浮或批量条左侧）决定。 */
const emit = defineEmits<{ click: [] }>()
</script>

<template>
  <button
    type="button"
    class="back-to-top-button"
    aria-label="回到顶部"
    title="回到顶部"
    @click="emit('click')"
  >
    <NIcon :size="20"><ArrowUpOutline /></NIcon>
  </button>
</template>

<style scoped>
.back-to-top-button {
  display: grid;
  flex: none;
  width: var(--floating-dock-height, 42px);
  height: var(--floating-dock-height, 42px);
  place-items: center;
  padding: 0;
  border: 1px solid var(--color-glass-border);
  border-radius: 50%;
  background: var(--color-glass-surface);
  color: var(--color-text);
  box-shadow: var(--shadow-card-hover);
  cursor: pointer;
  backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);
  -webkit-backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);
  transition:
    background-color 0.16s ease,
    border-color 0.16s ease,
    color 0.16s ease;
}
.back-to-top-button:hover,
.back-to-top-button:focus-visible {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  color: var(--color-primary);
  outline: none;
}
.back-to-top-button:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}
@media (prefers-reduced-motion: reduce) {
  .back-to-top-button {
    transition: none;
  }
}
</style>
