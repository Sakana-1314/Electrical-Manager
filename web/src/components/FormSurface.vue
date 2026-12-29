<script setup lang="ts">
/**
 * 一级编辑表单的统一「表面」：居中弹窗。
 *
 * - 沿用 `preset="card"` 的既有宽度与全局 `--dialog-*` 排版令牌。
 * - 关闭语义不在这里做判断：点遮罩 / ESC / 右上角 × 分别 emit `mask-click` / `esc` / `close`，
 *   由调用方接 `useMaskCloseGuard`（详情弹窗必须拦住误触）。
 * - 二级弹窗（弹窗里再打开的确认、选择器）不使用本组件，继续用 NModal。
 */
import { computed } from 'vue'
import { NButton, NModal } from 'naive-ui'
import { isEscapeHandledByInnerLayer } from '@/utils/escape'

const props = withDefaults(
  defineProps<{
    show: boolean
    title: string
    /** 弹窗宽度（沿用各表单原来的宽度） */
    modalWidth?: string | number
    /** 详情弹窗标记（沿用 data-detail-modal 的测试与关闭接线） */
    detail?: boolean
    draggable?: boolean
  }>(),
  {
    modalWidth: 'min(720px, calc(100vw - 24px))',
    detail: false,
    draggable: true,
  },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  /** 点右上角 ×（调用方接 useMaskCloseGuard） */
  close: []
  /** 点遮罩（调用方接 useMaskCloseGuard） */
  'mask-click': []
  /** 按 ESC（调用方接 useMaskCloseGuard） */
  esc: []
}>()

const detailAttrs = computed(() => (props.detail ? { 'data-detail-modal': '' } : {}))

/**
 * n-modal 的 FocusTrap 在 ESC 时无条件回调 `onEsc`（`close-on-esc` 只控制它自己的关闭），
 * 叠在上层的图片预览 / 下拉面板已经消费这次 ESC 时，编辑弹窗不能跟着一起关。
 */
function handleEsc() {
  if (isEscapeHandledByInnerLayer()) return
  emit('esc')
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :draggable="draggable"
    :closable="false"
    :style="{ width: modalWidth }"
    :mask-closable="false"
    :close-on-esc="false"
    v-bind="detailAttrs"
    @update:show="emit('update:show', $event)"
    @mask-click="emit('mask-click')"
    @esc="handleEsc"
    @close="emit('close')"
  >
    <template #header>
      <div class="form-surface-header">
        <span class="form-surface-title">{{ title }}</span>
        <div class="form-surface-header-extra">
          <slot name="header-extra" />
          <n-button quaternary circle size="tiny" aria-label="关闭" @click="emit('close')">
            ×
          </n-button>
        </div>
      </div>
    </template>
    <slot />
    <template v-if="$slots.footer" #footer>
      <slot name="footer" />
    </template>
  </n-modal>
</template>
