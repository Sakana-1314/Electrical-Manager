<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { NButton, NPagination } from 'naive-ui'
import { useMediaQuery } from '@vueuse/core'

/**
 * 列表 / 弹窗统一分页器：桌面端沿用 Naive NPagination（页码 + 每页条数），
 * 手机端（≤768px）收成贴合触屏的紧凑分页条：
 * - 只保留大触控区的「上一页 / 下一页」与「第 x / y 页 · 共 N 条」，隐藏密集页码与条数下拉；
 * - 翻页后自动回到列表顶部（桌面表体滚回顶部 / 手机页面滚回列表卡片顶部），避免停留在上一页底部。
 *
 * 用法与 n-pagination 一致（v-model:page / v-model:page-size / item-count / page-sizes / show-size-picker）。
 */
const props = withDefaults(
  defineProps<{
    page: number
    pageSize: number
    itemCount: number
    pageSizes?: number[]
    showSizePicker?: boolean
    simple?: boolean
  }>(),
  {
    pageSizes: undefined,
    showSizePicker: true,
    simple: false,
  },
)

const emit = defineEmits<{
  'update:page': [page: number]
  'update:page-size': [pageSize: number]
}>()

const isMobile = useMediaQuery('(max-width: 768px)')
const rootRef = ref<HTMLElement | null>(null)

const pageCount = computed(() =>
  Math.max(1, Math.ceil(props.itemCount / Math.max(1, props.pageSize))),
)
const currentPage = computed(() => Math.min(Math.max(1, props.page), pageCount.value))
const formattedTotal = computed(() => props.itemCount.toLocaleString('zh-CN'))

function scrollListToTop(): void {
  const root = rootRef.value
  if (!root) return
  const modal = root.closest<HTMLElement>('.n-card.n-modal')
  const scope = modal ?? root.closest<HTMLElement>('.page')
  if (!scope) return
  const tableBody = scope.querySelector<HTMLElement>(
    '.n-data-table-base-table-body .n-scrollbar-container',
  )
  if (tableBody) tableBody.scrollTop = 0
  if (modal) return
  // 手机端页面自然滚动（外层 .app-shell > .n-layout-scroll-container）：翻页后滚回列表卡片顶部
  const shellScroller =
    document.querySelector<HTMLElement>('.app-shell > .n-layout-scroll-container') ??
    document.querySelector<HTMLElement>('.app-content .n-scrollbar-container')
  if (!shellScroller) return
  const card = scope.querySelector<HTMLElement>('.data-card')
  if (!card) {
    shellScroller.scrollTop = 0
    return
  }
  const scrollerTop = shellScroller.getBoundingClientRect().top
  const targetTop = card.getBoundingClientRect().top - scrollerTop + shellScroller.scrollTop - 8
  shellScroller.scrollTop = Math.max(0, targetTop)
}

function goToPage(nextPage: number): void {
  if (nextPage < 1 || nextPage > pageCount.value || nextPage === currentPage.value) return
  emit('update:page', nextPage)
  void nextTick(scrollListToTop)
}
</script>

<template>
  <NPagination
    v-if="!isMobile"
    :page="page"
    :page-size="pageSize"
    :item-count="itemCount"
    :page-sizes="pageSizes"
    :show-size-picker="showSizePicker && !simple"
    :simple="simple"
    @update:page="emit('update:page', $event)"
    @update:page-size="emit('update:page-size', $event)"
  />
  <nav v-else ref="rootRef" class="mobile-pager" aria-label="分页">
    <NButton
      class="mobile-pager__button"
      secondary
      :disabled="currentPage <= 1"
      @click="goToPage(currentPage - 1)"
      >上一页</NButton
    >
    <div class="mobile-pager__info" aria-live="polite">
      <span class="mobile-pager__page">第 {{ currentPage }} / {{ pageCount }} 页</span>
      <span class="mobile-pager__total">共 {{ formattedTotal }} 条</span>
    </div>
    <NButton
      class="mobile-pager__button"
      secondary
      :disabled="currentPage >= pageCount"
      @click="goToPage(currentPage + 1)"
      >下一页</NButton
    >
  </nav>
</template>

<style scoped>
.mobile-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  width: 100%;
  box-sizing: border-box;
}

.mobile-pager__button {
  flex: none;
  min-width: 72px;
  min-height: var(--floating-dock-height, 40px);
  padding: 0 8px;
  font-size: 13px;
}

.mobile-pager__info {
  display: flex;
  flex: 1 1 auto;
  min-width: 0;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 1px;
  color: var(--color-text-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  line-height: 1.25;
  white-space: nowrap;
}

.mobile-pager__page {
  color: var(--color-text-strong);
  font-size: 13px;
  font-weight: 500;
}

.mobile-pager__total {
  overflow: hidden;
  max-width: 100%;
  text-overflow: ellipsis;
}
</style>
