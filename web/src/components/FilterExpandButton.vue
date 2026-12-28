<script setup lang="ts">
import { getCurrentInstance, onBeforeUnmount, onMounted, ref } from 'vue'
import { NButton } from 'naive-ui'
import {
  computeFilterCollapse,
  FILTER_COMPACT_MAX_WIDTH,
  FILTER_FOLDED_CLASS,
  FILTER_WIDE_MAX_WIDTH,
  resolveFilterColumns,
} from '@/utils/filterCollapse'

/**
 * 筛选区折叠开关（按实际布局决定是否需要折叠）。
 * - 筛选项排得下一排（无需换行）时：不折叠，按钮隐藏、所有筛选项照常展示；
 * - 会换行时：显示「更多筛选 / 收起筛选」，折叠态只保留第一排（手机端至少 2 项），
 *   超出的项由本组件标记 `.filter-field--folded`，样式在 `.filter-grid.is-collapsed` 里隐藏。
 * - 页面只负责把 `is-collapsed`（即 `!filterExpanded`）绑到 `.filter-grid` 上；
 *   本组件通过容器 / 子项变化监听重新测量，窗口缩放与 keep-alive 重新显示后都会重算。
 */
defineProps<{ expanded: boolean }>()
const emit = defineEmits<{ 'update:expanded': [value: boolean] }>()

const instance = getCurrentInstance()
const canCollapse = ref(true)
let grid: HTMLElement | null = null
let resizeObserver: ResizeObserver | null = null
let mutationObserver: MutationObserver | null = null

function rootElement(): HTMLElement | null {
  const el = instance?.proxy?.$el
  return el && typeof (el as HTMLElement).closest === 'function' ? (el as HTMLElement) : null
}

function findGrid(): HTMLElement | null {
  const root = rootElement()
  const card = root?.closest('.filter-card')
  return card?.querySelector<HTMLElement>('.filter-grid') ?? null
}

function disconnectObservers() {
  resizeObserver?.disconnect()
  resizeObserver = null
  mutationObserver?.disconnect()
  mutationObserver = null
}

function bindGrid(next: HTMLElement | null) {
  disconnectObservers()
  grid = next
  if (!grid) return
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => updateLayout())
    resizeObserver.observe(grid)
  }
  if (typeof MutationObserver !== 'undefined') {
    mutationObserver = new MutationObserver(() => updateLayout())
    mutationObserver.observe(grid, { childList: true })
  }
}

function updateLayout() {
  const next = findGrid()
  if (next !== grid) bindGrid(next)
  if (!grid) {
    canCollapse.value = true
    return
  }
  const children = Array.from(grid.children).filter(
    (el): el is HTMLElement => el instanceof HTMLElement && el.classList.contains('filter-field'),
  )
  if (!children.length) {
    canCollapse.value = false
    return
  }
  const columns = resolveFilterColumns(grid)
  // 元素尚未布局（keep-alive 停用 / 容器隐藏）时量不到列数：保留上次结果，等可见后再算。
  if (columns <= 0) return
  const compact = window.innerWidth <= FILTER_COMPACT_MAX_WIDTH
  const wideEnabled = window.innerWidth > FILTER_WIDE_MAX_WIDTH
  const { visibleCount, hasOverflow } = computeFilterCollapse(
    children,
    columns,
    compact,
    wideEnabled,
  )
  canCollapse.value = hasOverflow
  children.forEach((child, index) => {
    child.classList.toggle(FILTER_FOLDED_CLASS, hasOverflow && index >= visibleCount)
  })
}

onMounted(() => {
  updateLayout()
  window.addEventListener('resize', updateLayout)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', updateLayout)
  disconnectObservers()
})
</script>

<template>
  <NButton
    v-show="canCollapse"
    size="small"
    quaternary
    class="filter-collapse-btn"
    :aria-expanded="expanded"
    @click="emit('update:expanded', !expanded)"
  >
    <template #icon>
      <svg
        class="filter-collapse-chevron"
        :class="{ 'is-expanded': expanded }"
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M6 9l6 6 6-6" />
      </svg>
    </template>
    {{ expanded ? '收起筛选' : '更多筛选' }}
  </NButton>
</template>

<style scoped>
.filter-collapse-chevron {
  transition: transform 0.2s ease;
}
.filter-collapse-chevron.is-expanded {
  transform: rotate(180deg);
}
</style>
