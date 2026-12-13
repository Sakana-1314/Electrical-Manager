<script setup lang="ts">
import { NButton, NSpace } from 'naive-ui'
import FormSurface from '@/components/FormSurface.vue'

/**
 * 统一直心编辑弹窗：在 FormSurface 之上补齐页脚按钮、提交 loading 与取消语义。
 * 页面把表单字段放进默认插槽，额外的页脚动作放 #footer-extra。
 */
withDefaults(
  defineProps<{
    show: boolean
    title: string
    modalWidth?: string | number
    loading?: boolean
    submitText?: string
    cancelText?: string
    submitDisabled?: boolean
    /** 详情弹窗标记（沿用 data-detail-modal 的测试与关闭接线）。 */
    detail?: boolean
  }>(),
  {
    modalWidth: 'min(720px, calc(100vw - 24px))',
    loading: false,
    submitText: '保存',
    cancelText: '取消',
    submitDisabled: false,
    detail: false,
  },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  submit: []
  cancel: []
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
    :detail="detail"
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
        <n-button @click="emit('cancel')">{{ cancelText }}</n-button>
        <slot name="footer">
          <n-button
            type="primary"
            :loading="loading"
            :disabled="submitDisabled"
            @click="emit('submit')"
          >
            {{ submitText }}
          </n-button>
        </slot>
      </n-space>
    </template>
  </FormSurface>
</template>
