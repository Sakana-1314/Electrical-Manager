<script setup lang="ts">
import { computed } from 'vue'
import { NButton, NDropdown, type DropdownOption } from 'naive-ui'

/**
 * 列表操作行的下拉菜单按钮（导出 / 导入 / 批量等）。
 *
 * - 悬浮即展开，不需要先点击按钮；按钮禁用 / 加载中 / 无选项时菜单不可展开。
 * - 二级样式对应原「导入表格全量更新」等浅色操作按钮；主按钮由调用方按需自行使用。
 */
const props = withDefaults(
  defineProps<{
    label: string
    options: DropdownOption[]
    loading?: boolean
    disabled?: boolean
    /** 浅色次要按钮样式（导入等非主操作） */
    secondary?: boolean
    ariaLabel?: string
    title?: string
  }>(),
  {
    loading: false,
    disabled: false,
    secondary: false,
    ariaLabel: undefined,
    title: undefined,
  },
)

const emit = defineEmits<{
  select: [key: string]
}>()

const menuDisabled = computed(() => props.disabled || props.loading || props.options.length === 0)

function selectOption(key: string | number) {
  emit('select', String(key))
}
</script>

<template>
  <NDropdown
    trigger="hover"
    placement="bottom-end"
    :options="options"
    :disabled="menuDisabled"
    @select="selectOption"
  >
    <NButton
      class="action-menu-button"
      :secondary="secondary"
      :loading="loading"
      :disabled="menuDisabled"
      :aria-label="ariaLabel ?? `打开${label}菜单`"
      :title="title ?? `选择${label}方式`"
    >
      <span>{{ label }}</span>
      <span class="action-menu-button__chevron" aria-hidden="true" />
    </NButton>
  </NDropdown>
</template>

<style scoped>
.action-menu-button {
  min-width: var(--list-action-button-min-width);
}

.action-menu-button__chevron {
  width: 6px;
  height: 6px;
  margin: -3px 0 0 8px;
  border-right: 1.5px solid currentcolor;
  border-bottom: 1.5px solid currentcolor;
  transform: rotate(45deg);
}
</style>
