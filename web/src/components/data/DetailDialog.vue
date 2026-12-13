<script setup lang="ts">
import { NButton, NSpace } from 'naive-ui'
import FormSurface from '@/components/FormSurface.vue'

/**
 * 统一详情弹窗：只读内容 + 关闭按钮，沿用 FormSurface 的宽度与 data-detail-modal 标记。
 * 页面把详情内容放进默认插槽，额外的页脚动作放 #footer-extra。
 */
withDefaults(
  defineProps<{
    show: boolean
    title: string
    modalWidth?: string | number
    closeText?: string
  }>(),
  {
    modalWidth: 'min(880px, calc(100vw - 24px))',
    closeText: '关闭',
  },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  close: []
  'mask-click': []
  esc: []
}>()
</script>

<template>
  <FormSurface
    :show="show"
    :title="title"
    :modal-width="modalWidth"
    detail
    @update:show="emit('update:show', $event)"
    @close="emit('close')"
    @mask-click="emit('mask-click')"
    @esc="emit('esc')"
  >
    <template v-if="$slots['header-extra']" #header-extra>
      <slot name="header-extra" />
    </template>
    <slot />
    <template #footer>
      <n-space justify="end">
        <slot name="footer-extra" />
        <n-button @click="emit('close')">{{ closeText }}</n-button>
      </n-space>
    </template>
  </FormSurface>
</template>
