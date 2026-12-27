<script setup lang="ts">
import type { ShareColumnOption } from '@/constants/shareColumns'

const props = withDefaults(
  defineProps<{
    modelValue: string[]
    options: ShareColumnOption[]
    /** 至少保留 1 列：只剩最后一列时该列按钮不可取消。 */
    minSelected?: number
  }>(),
  { minSelected: 1 },
)

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
}>()

function toggleColumn(key: string) {
  const selected = props.modelValue
  if (selected.includes(key)) {
    if (selected.length <= props.minSelected) return
    emit(
      'update:modelValue',
      selected.filter((current) => current !== key),
    )
    return
  }
  emit('update:modelValue', [...selected, key])
}
</script>

<template>
  <div class="column-card-grid">
    <button
      v-for="option in options"
      :key="option.key"
      type="button"
      class="column-card"
      :class="{ selected: modelValue.includes(option.key) }"
      :disabled="modelValue.length <= minSelected && modelValue.includes(option.key)"
      :aria-pressed="modelValue.includes(option.key)"
      @click="toggleColumn(option.key)"
    >
      <span class="column-card-check">
        <span v-if="modelValue.includes(option.key)" class="column-card-check-icon" />
      </span>
      <span class="column-card-label">{{ option.label }}</span>
    </button>
  </div>
</template>

<style scoped>
.column-card-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.column-card {
  display: flex;
  align-items: center;
  gap: var(--dialog-footer-gap);
  min-height: 46px;
  padding: 10px 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--dialog-block-radius);
  background: var(--color-surface-soft);
  color: var(--color-text);
  font-size: var(--dialog-body-size);
  line-height: var(--dialog-body-line-height);
  cursor: pointer;
  text-align: left;
  transition:
    border-color 0.15s ease,
    background-color 0.15s ease,
    box-shadow 0.15s ease;
}

.column-card:hover:not(:disabled) {
  border-color: var(--color-primary);
  background: var(--color-primary-soft);
}

.column-card:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 1px;
}

.column-card.selected {
  border-color: var(--color-primary);
  background: var(--color-primary-soft);
  box-shadow: 0 0 0 1px var(--color-primary) inset;
  color: var(--color-primary);
  font-weight: 600;
}

.column-card:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.column-card-check {
  display: grid;
  width: 20px;
  height: 20px;
  flex: none;
  place-items: center;
  border: 1.5px solid var(--color-border);
  border-radius: 6px;
  background: var(--color-surface);
}

.column-card.selected .column-card-check {
  border-color: var(--color-primary-solid);
  background: var(--color-primary-solid);
}

.column-card-check-icon {
  width: 10px;
  height: 6px;
  /* 勾选态底色是主色，勾选记号固定用白色，深色下同样清晰 */
  border-left: 2px solid #fff;
  border-bottom: 2px solid #fff;
  transform: rotate(-45deg) translateY(-1px);
}

.column-card-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 640px) {
  .column-card-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
