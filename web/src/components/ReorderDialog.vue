<script lang="ts">
import type { ReorderItem } from '@/types/reorder'

export type { ReorderItem }
</script>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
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

/** 拖拽开始前的按下状态：移动超过阈值才进入真正的拖拽，避免误触。 */
interface PendingDrag {
  id: string
  pointerId: number
  startX: number
  startY: number
  itemEl: HTMLElement
  captureEl: HTMLElement | null
}

/** 进行中的拖拽：原位列表项变占位槽，克隆体固定定位跟随指针。 */
interface DragSession {
  id: string
  pointerId: number
  startX: number
  startY: number
  pointerX: number
  pointerY: number
  originX: number
  originY: number
  ghost: HTMLElement
  scroller: HTMLElement | null
  frame: number
}

const draft = ref<ReorderItem[]>([])
const initialIds = ref<string[]>([])
const listRef = ref<HTMLElement | null>(null)
const dragId = ref<string | null>(null)

let pending: PendingDrag | null = null
let session: DragSession | null = null
let bodyStyleChanged = false
let previousBodyCursor = ''
let previousBodyUserSelect = ''

const DRAG_THRESHOLD = 4
const AUTO_SCROLL_EDGE = 56
const AUTO_SCROLL_MAX_STEP = 16
const FLIP_DURATION = 180
const flipAnimations = new Map<HTMLElement, Animation>()

function keyOf(id: ReorderItem['id']): string {
  return String(id)
}

function resetDraft() {
  cancelDrag()
  draft.value = props.items.map((item) => ({ ...item }))
  initialIds.value = props.items.map((item) => String(item.id))
}

watch(
  () => props.show,
  (show) => {
    if (show) resetDraft()
    else cancelDrag()
  },
  { immediate: true },
)

onBeforeUnmount(cancelDrag)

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

function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

function scheduleFrame(callback: () => void): number {
  if (typeof requestAnimationFrame === 'function') return requestAnimationFrame(callback)
  return window.setTimeout(callback, 16)
}

function cancelFrame(id: number) {
  if (typeof cancelAnimationFrame === 'function') cancelAnimationFrame(id)
  else window.clearTimeout(id)
}

/** 列表实际在滚动的祖先：桌面端是 n-scrollbar 内层容器，手机端弹窗是 n-card-content。 */
function findScrollContainer(): HTMLElement | null {
  let element = listRef.value?.parentElement ?? null
  while (element) {
    const matchesKnown =
      element.classList.contains('n-scrollbar-container') ||
      element.classList.contains('n-card-content')
    const overflowY =
      typeof window !== 'undefined' && typeof window.getComputedStyle === 'function'
        ? window.getComputedStyle(element).overflowY
        : ''
    const canScroll = matchesKnown || overflowY === 'auto' || overflowY === 'scroll'
    if (canScroll && element.scrollHeight > element.clientHeight + 1) return element
    element = element.parentElement
  }
  return null
}

function updateGhostPosition() {
  if (!session) return
  const dx = session.pointerX - session.startX
  const dy = session.pointerY - session.startY
  session.ghost.style.transform = `translate3d(${session.originX + dx}px, ${session.originY + dy}px, 0)`
}

function animateVerticalShift(element: HTMLElement, delta: number) {
  const running = flipAnimations.get(element)
  running?.cancel()
  flipAnimations.delete(element)
  if (prefersReducedMotion() || typeof element.animate !== 'function') return
  const animation = element.animate(
    [{ transform: `translateY(${delta}px)` }, { transform: 'translateY(0)' }],
    { duration: FLIP_DURATION, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' },
  )
  flipAnimations.set(element, animation)
  const cleanup = () => {
    if (flipAnimations.get(element) === animation) flipAnimations.delete(element)
  }
  animation.addEventListener('finish', cleanup)
  animation.addEventListener('cancel', cleanup)
}

/** 重排列表并做 FLIP：先记旧位置，DOM 更新后把其它行从旧位移回新位，形成平滑跟手动效。 */
function reorderWithFlip(from: number, to: number) {
  const list = listRef.value
  const previousTops = new Map<string, number>()
  if (list) {
    for (const element of list.querySelectorAll<HTMLElement>('.reorder-item')) {
      const id = element.dataset.reorderId
      if (id) previousTops.set(id, element.offsetTop)
    }
  }
  moveItem(from, to)
  if (!list) return
  const draggingId = session?.id ?? null
  void nextTick(() => {
    if (!list.isConnected) return
    for (const element of list.querySelectorAll<HTMLElement>('.reorder-item')) {
      const id = element.dataset.reorderId
      if (!id || id === draggingId) continue
      const before = previousTops.get(id)
      if (before == null) continue
      const delta = before - element.offsetTop
      if (delta !== 0) animateVerticalShift(element, delta)
    }
  })
}

/** 指针跨过其它行中线时实时换位；拖动项自己在列表中的占位槽不算中线。 */
function updateTarget() {
  if (!session || !listRef.value) return
  const list = listRef.value
  const listTop = list.getBoundingClientRect().top
  const others = Array.from(list.querySelectorAll<HTMLElement>('.reorder-item')).filter(
    (element) => element.dataset.reorderId !== session?.id,
  )
  let target = others.length
  for (let index = 0; index < others.length; index += 1) {
    const element = others[index]
    const center = listTop + element.offsetTop + element.offsetHeight / 2
    if (session.pointerY < center) {
      target = index
      break
    }
  }
  const from = draft.value.findIndex((item) => keyOf(item.id) === session?.id)
  if (from >= 0 && from !== target) reorderWithFlip(from, target)
}

function updatePointer(clientX: number, clientY: number) {
  if (!session) return
  session.pointerX = clientX
  session.pointerY = clientY
  updateGhostPosition()
  updateTarget()
}

function autoScrollStep() {
  if (!session) return
  const scroller = session.scroller
  if (!scroller) return
  const maxScroll = scroller.scrollHeight - scroller.clientHeight
  if (maxScroll <= 0) return
  const rect = scroller.getBoundingClientRect()
  const edge = Math.min(AUTO_SCROLL_EDGE, Math.max(24, rect.height / 3))
  let delta = 0
  if (session.pointerY < rect.top + edge) {
    const ratio = Math.min(1, (rect.top + edge - session.pointerY) / edge)
    delta = -Math.max(1, Math.round(ratio * AUTO_SCROLL_MAX_STEP))
  } else if (session.pointerY > rect.bottom - edge) {
    const ratio = Math.min(1, (session.pointerY - (rect.bottom - edge)) / edge)
    delta = Math.max(1, Math.round(ratio * AUTO_SCROLL_MAX_STEP))
  }
  if (delta === 0) return
  const next = Math.max(0, Math.min(maxScroll, scroller.scrollTop + delta))
  if (next === scroller.scrollTop) return
  scroller.scrollTop = next
  updateTarget()
}

function startAutoScroll() {
  if (!session || session.frame) return
  const tick = () => {
    if (!session) return
    autoScrollStep()
    session.frame = scheduleFrame(tick)
  }
  session.frame = scheduleFrame(tick)
}

function onScrollerScroll() {
  if (session) updateTarget()
}

function capturePointer(event: PointerEvent, target: HTMLElement | null): HTMLElement | null {
  if (!target || typeof target.setPointerCapture !== 'function') return null
  if (!Number.isFinite(event.pointerId)) return null
  try {
    target.setPointerCapture(event.pointerId)
    return target
  } catch {
    return null
  }
}

function createGhost(itemEl: HTMLElement, rect: DOMRect): HTMLElement {
  const ghost = document.createElement('div')
  ghost.className = 'reorder-ghost'
  Object.assign(ghost.style, {
    position: 'fixed',
    left: '0',
    top: '0',
    width: `${rect.width}px`,
    height: `${rect.height}px`,
    zIndex: '2600',
    pointerEvents: 'none',
    willChange: 'transform',
    transform: `translate3d(${rect.left}px, ${rect.top}px, 0)`,
  })
  const clone = itemEl.cloneNode(true) as HTMLElement
  clone.removeAttribute('data-reorder-id')
  clone.classList.remove('reorder-item--placeholder')
  clone.classList.add('reorder-item--ghost')
  clone.querySelectorAll('[id]').forEach((node) => node.removeAttribute('id'))
  clone.querySelectorAll<HTMLElement>('button').forEach((button) => {
    button.tabIndex = -1
  })
  clone.style.width = '100%'
  clone.style.height = '100%'
  ghost.appendChild(clone)
  document.body.appendChild(ghost)
  return ghost
}

function beginDrag(event: PointerEvent) {
  if (!pending) return
  const itemEl = pending.itemEl
  const rect = itemEl.getBoundingClientRect()
  const ghost = createGhost(itemEl, rect)
  const scroller = findScrollContainer()
  scroller?.addEventListener('scroll', onScrollerScroll, { passive: true })
  if (typeof document !== 'undefined') {
    previousBodyCursor = document.body.style.cursor
    previousBodyUserSelect = document.body.style.userSelect
    document.body.style.cursor = 'grabbing'
    document.body.style.userSelect = 'none'
    bodyStyleChanged = true
  }
  dragId.value = pending.id
  session = {
    id: pending.id,
    pointerId: pending.pointerId,
    startX: pending.startX,
    startY: pending.startY,
    pointerX: pending.startX,
    pointerY: pending.startY,
    originX: rect.left,
    originY: rect.top,
    ghost,
    scroller,
    frame: 0,
  }
  updatePointer(event.clientX, event.clientY)
  startAutoScroll()
}

function finishDrag() {
  if (!pending) return
  const { captureEl, pointerId } = pending
  if (captureEl && Number.isFinite(pointerId)) {
    try {
      if (captureEl.hasPointerCapture?.(pointerId)) captureEl.releasePointerCapture(pointerId)
    } catch {
      // 指针捕获可能已被浏览器释放（例如窗口失焦），忽略即可
    }
  }
  if (session) {
    cancelFrame(session.frame)
    session.scroller?.removeEventListener('scroll', onScrollerScroll)
    session.ghost.remove()
  }
  if (bodyStyleChanged && typeof document !== 'undefined') {
    document.body.style.cursor = previousBodyCursor
    document.body.style.userSelect = previousBodyUserSelect
    bodyStyleChanged = false
  }
  session = null
  pending = null
  dragId.value = null
  window.removeEventListener('pointermove', onWindowPointerMove)
  window.removeEventListener('pointerup', onWindowPointerUp)
  window.removeEventListener('pointercancel', onWindowPointerCancel)
  window.removeEventListener('blur', onWindowBlur)
}

function cancelDrag() {
  finishDrag()
}

function onWindowPointerMove(event: PointerEvent) {
  if (!pending || event.pointerId !== pending.pointerId) return
  if (!session) {
    const distance = Math.hypot(event.clientX - pending.startX, event.clientY - pending.startY)
    if (distance < DRAG_THRESHOLD) return
    beginDrag(event)
  }
  if (!session) return
  event.preventDefault()
  updatePointer(event.clientX, event.clientY)
}

function onWindowPointerUp(event: PointerEvent) {
  if (!pending || event.pointerId !== pending.pointerId) return
  finishDrag()
}

function onWindowPointerCancel(event: PointerEvent) {
  if (!pending || event.pointerId !== pending.pointerId) return
  finishDrag()
}

function onWindowBlur() {
  finishDrag()
}

function onPointerDown(event: PointerEvent, item: ReorderItem) {
  if (props.loading || draft.value.length < 2 || pending || session) return
  if (event.button !== 0) return
  const target = event.target as HTMLElement | null
  if (!target || target.closest('button')) return
  const pointerType = event.pointerType || 'mouse'
  // 触屏 / 手写笔只允许从把手开始拖动，避免与列表滑动滚动手势冲突
  if (pointerType !== 'mouse' && !target.closest('.reorder-handle')) return
  const itemEl = event.currentTarget as HTMLElement
  event.preventDefault()
  const captureEl = capturePointer(event, findScrollContainer())
  pending = {
    id: keyOf(item.id),
    pointerId: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    itemEl,
    captureEl,
  }
  window.addEventListener('pointermove', onWindowPointerMove, { passive: false })
  window.addEventListener('pointerup', onWindowPointerUp)
  window.addEventListener('pointercancel', onWindowPointerCancel)
  window.addEventListener('blur', onWindowBlur)
}

function isDraggingItem(id: ReorderItem['id']): boolean {
  return dragId.value === keyOf(id)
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
      <div ref="listRef" class="reorder-list">
        <div
          v-for="(item, index) in draft"
          :key="item.id"
          class="reorder-item"
          :class="{ 'reorder-item--placeholder': isDraggingItem(item.id) }"
          :data-reorder-id="keyOf(item.id)"
          @pointerdown="onPointerDown($event, item)"
        >
          <span class="reorder-handle" title="拖动调整顺序" aria-hidden="true">⠿</span>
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
  position: relative;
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
  transition:
    border-color 0.14s ease,
    background-color 0.14s ease;
}

.reorder-item--placeholder {
  border-style: dashed;
  border-color: var(--color-primary);
  background: var(--color-primary-soft);
}

.reorder-item--placeholder > * {
  visibility: hidden;
}

/* 拖拽时跟随指针的克隆行：浮在弹窗之上，带抬升阴影与轻微放大 */
.reorder-item--ghost {
  height: 100%;
  border-color: var(--color-border);
  background: var(--color-surface);
  box-shadow: var(--shadow-card-strong);
  cursor: grabbing;
  pointer-events: none;
  transform: scale(1.02);
  animation: reorder-lift 0.16s ease-out;
}

@keyframes reorder-lift {
  from {
    transform: scale(0.98);
  }

  to {
    transform: scale(1.02);
  }
}

.reorder-handle {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  padding: 6px 2px;
  color: var(--color-text-muted);
  cursor: grab;
  touch-action: none;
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

@media (prefers-reduced-motion: reduce) {
  .reorder-item {
    transition: none;
  }

  .reorder-item--ghost {
    animation: none;
    transform: none;
  }
}
</style>
