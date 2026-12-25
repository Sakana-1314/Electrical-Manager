<script setup lang="ts">
import ActionMenuButton from '@/components/ActionMenuButton.vue'
import type { ExportOption } from '@/types/export'

withDefaults(
  defineProps<{
    options: ExportOption[]
    loading?: boolean
    disabled?: boolean
  }>(),
  {
    loading: false,
    disabled: false,
  },
)

const emit = defineEmits<{
  select: [key: string]
}>()
</script>

<template>
  <ActionMenuButton
    label="导出"
    :options="options"
    :loading="loading"
    :disabled="disabled"
    aria-label="打开导出菜单"
    title="选择导出方式"
    @select="emit('select', $event)"
  />
</template>
