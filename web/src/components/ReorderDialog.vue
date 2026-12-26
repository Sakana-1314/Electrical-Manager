<script lang="ts">
import type { ReorderItem } from '@/types/reorder'

export type { ReorderItem }
</script>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NScrollbar, NSpace } from 'naive-ui'
import FormSurface from '@/components/FormSurface.vue'

const props = withDefaults(
  defineProps<{
    show: boolean
    title: string
    items: ReorderItem[]
    loading?: boolean
    modalWidth?: string
  }>(),
  {
    loading: false,
    modalWidth: 'min(560px, calc(100vw - 24px))',
  },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  save: [ids: ReorderItem['id'][]]
}>()

const draft = ref<ReorderItem[]>([])
const initialIds = ref<string[]>([])
const dragIndex = ref<number | null>(null)
const overIndex = ref<number | null>(null)

function resetDraft() {
  draft.value = props.items.map((item) => ({ ...item }))
  initialIds.value = props.items.map((item) => String(item.id))
  dragIndex.value = null
  overIndex.value = null
}

watch(
  () => props.show,
  (show) => {
    if (show) resetDraft()
  },
  { immediate: true },
)

const changed = computed(
  () =>
    draft.value.length !== initialIds.value.length ||
    draft.value.some((item, index) => String(item.id) !== initialIds.value[index]),
)
const canSave = computed(() => changed.value && draft.value.length > 1 && !props.loading)

function moveItem(from: number, to: number) {
  if (from === to || to < 0 || to >= draft.value.length) return
  const next = [...draft.value]
  const [item] = next.splice(from, 1)
  if (!item) return
  next.splice(to, 0, item)
  draft.value = next
}

function resetDrag() {
  dragIndex.value = null
  overIndex.value = null
}

function onDragStart(index: number, event: DragEvent) {
  if (props.loading) return
  dragIndex.value = index
  overIndex.value = index
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', String(index))
  }
}

function onDragOver(index: number, event: DragEvent) {
  if (dragIndex.value === null) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
  overIndex.value = index
}

function onDrop(index: number, event: DragEvent) {
  const from = dragIndex.value
  if (from === null) return
  event.preventDefault()
  moveItem(from, index)
  resetDrag()
}

function close() {
  emit('update:show', false)
}

function save() {
  if (!canSave.value) return
  emit(
    'save',
    draft.value.map((item) => item.id),
  )
}
</script>

<template>
  <FormSurface
    :show="show"
    :title="title"
    :modal-width="modalWidth"
    @update:show="emit('update:show', $event)"
    @close="close"
    @mask-click="close"
    @esc="close"
  >
    <n-scrollbar
      style="max-height: var(--dialog-body-max-height)"
      content-style="padding-right: var(--dialog-scroll-gutter)"
    >
      <div class="reorder-list">
        <div
          v-for="(item, index) in draft"
          :key="item.id"
          class="reorder-item"
          :class="{
            'reorder-item--dragging': dragIndex === index,
            'reorder-item--over': dragIndex !== null && dragIndex !== index && overIndex === index,
          }"
          @dragover="onDragOver(index, $event)"
          @drop="onDrop(index, $event)"
        >
          <span
            class="reorder-handle"
            draggable="true"
            title="拖动调整顺序"
            aria-hidden="true"
            @dragstart="onDragStart(index, $event)"
            @dragend="resetDrag"
            >⠿</span
          >
          <span class="reorder-index" aria-hidden="true">{{ index + 1 }}</span>
          <div class="reorder-text">
            <span class="reorder-title">{{ item.title }}</span>
            <span v-if="item.subtitle" class="reorder-subtitle">{{ item.subtitle }}</span>
          </div>
          <div class="reorder-actions">
            <n-button
              size="small"
              secondary
              :disabled="loading || index === 0"
              :aria-label="`上移 ${item.title}`"
              @click="moveItem(index, index - 1)"
              >上移</n-button
            >
            <n-button
              size="small"
              secondary
              :disabled="loading || index === draft.length - 1"
              :aria-label="`下移 ${item.title}`"
              @click="moveItem(index, index + 1)"
              >下移</n-button
            >
          </div>
        </div>
      </div>
    </n-scrollbar>
    <template #footer>
      <n-space justify="end">
        <n-button @click="close">取消</n-button>
        <n-button type="primary" :loading="loading" :disabled="!canSave" @click="save"
          >保存顺序</n-button
        >
      </n-space>
    </template>
  </FormSurface>
</template>

<style scoped>
.reorder-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.reorder-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-control);
  background: var(--color-surface);
  font-size: var(--dialog-body-size);
  line-height: var(--dialog-body-line-height);
}

.reorder-item--dragging {
  opacity: 0.55;
}

.reorder-item--over {
  border-color: var(--color-primary);
  background: var(--color-primary-soft);
}

.reorder-handle {
  flex-shrink: 0;
  padding: 2px 1px;
  color: var(--color-text-muted);
  cursor: grab;
  user-select: none;
}

.reorder-handle:active {
  cursor: grabbing;
}

.reorder-index {
  flex-shrink: 0;
  min-width: 22px;
  color: var(--color-text-muted);
  font-variant-numeric: tabular-nums;
  text-align: right;
}

.reorder-text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.reorder-title {
  overflow: hidden;
  color: var(--color-text-strong);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.reorder-subtitle {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size);
  line-height: var(--dialog-caption-line-height);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.reorder-actions {
  display: flex;
  flex-shrink: 0;
  gap: 6px;
}

@media (max-width: 480px) {
  .reorder-item {
    gap: 6px;
    padding: 8px;
  }

  .reorder-actions {
    flex-direction: column;
    gap: 4px;
  }
}
</style>
