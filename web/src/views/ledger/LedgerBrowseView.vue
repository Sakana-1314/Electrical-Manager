<script setup lang="ts">
import { computed, h, onActivated, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NButton,
  NCard,
  NBreadcrumb,
  NBreadcrumbItem,
  NIcon,
  NInput,
  NSkeleton,
  NSpin,
  NTag,
  NTooltip,
  type DataTableColumns,
  type TreeOption,
  type TreeSelectOption,
} from 'naive-ui'
import { CubeOutline, HardwareChipOutline, LocationOutline, SearchOutline } from '@vicons/ionicons5'
import { ledgerApi } from '@/api/ledger'
import type { LedgerItem, LedgerTag, LedgerTree } from '@/api/generated'
import DataTable from '@/components/data/DataTable.vue'
import LedgerItemDetailModal from '@/components/LedgerItemDetailModal.vue'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import { listVersion, markListStale } from '@/composables/useListRefresh'
import { preventTableColumnCompression } from '@/constants/table'
import {
  buildLedgerTree,
  displayLedgerModelSpec,
  formatTagIds,
  ledgerBreadcrumb,
  ledgerItemLabel,
  ledgerExpandedKeysForSelection,
  ledgerItemTreeKey,
  ledgerLocationTreeKey,
  ledgerSelectionFromQuery,
  ledgerSelectionListQuery,
  ledgerSelectionToQuery,
  ledgerTreeFilter,
  resolveLedgerSelection,
  splitLedgerHighlight,
  tagColumnDisplay,
  tagSelectOptions,
  type LedgerBreadcrumbEntry,
  type LedgerBrowseSelection,
  type LedgerTreeModel,
  type LedgerTreeOption,
} from '@/utils/ledger'
import { routeQueryPositiveInteger } from '@/utils/routeQuery'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'

const route = useRoute()
const router = useRouter()

const rawSelection = computed<LedgerBrowseSelection | null>(() =>
  ledgerSelectionFromQuery(route.query as Record<string, unknown>),
)
const tree = ref<LedgerTree | null>(null)
const model = computed<LedgerTreeModel | null>(() =>
  tree.value ? buildLedgerTree(tree.value) : null,
)
const selection = computed<LedgerBrowseSelection | null>(() =>
  model.value ? resolveLedgerSelection(model.value, rawSelection.value) : null,
)
const breadcrumb = computed<LedgerBreadcrumbEntry[]>(() =>
  model.value ? ledgerBreadcrumb(model.value, selection.value) : [],
)
/** 详情弹窗由列表页 `?detail=<id>` 驱动；离开台账浏览路由时自动收起，避免 keep-alive 残留。 */
const detailId = computed<number | null>(() => {
  if (route.name !== 'ledger-browse') return null
  const id = routeQueryPositiveInteger(route.query.detail, 0)
  return id > 0 ? id : null
})

const treeLoading = ref(false)
const treeError = ref<unknown>(null)
const treeVersion = ref(0)
const treeKeyword = ref('')
const expandedKeys = ref<Array<string | number>>([])
const tags = ref<LedgerTag[]>([])
const tagFilterIds = ref<number[]>([])
const tagOptions = computed<TreeSelectOption[]>(
  () => tagSelectOptions(tags.value) as unknown as TreeSelectOption[],
)
const tagFilterKey = computed(() => formatTagIds(tagFilterIds.value))

const items = ref<LedgerItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const pageSizeOptions = [20, 50, 100, 200]
const levelLoading = ref(false)
const levelError = ref<unknown>(null)
let levelRequestSeq = 0
/** 目录尚未返回时表格跟着目录一起转圈，避免先闪一下「暂无台账」空态。 */
const tableLoading = computed(() => (model.value ? levelLoading.value : treeLoading.value))
/** 首次加载 / 目录失败时还没有可翻页的数据，先不显示「共 0 条」分页条。 */
const tablePagination = computed(() =>
  !model.value || (tableLoading.value && !items.value.length)
    ? false
    : {
        page: page.value,
        pageSize: pageSize.value,
        total: total.value,
        pageSizes: pageSizeOptions,
      },
)

/** 左侧树首次加载的骨架行：缩进贴近真实位置 / 设备树层级。 */
const TREE_SKELETON_ROWS = [
  { indent: 8, width: 132 },
  { indent: 32, width: 172 },
  { indent: 56, width: 126 },
  { indent: 8, width: 104 },
  { indent: 32, width: 150 },
  { indent: 8, width: 118 },
  { indent: 32, width: 138 },
  { indent: 56, width: 110 },
] as const

const TREE_WIDTH_STORAGE_KEY = 'ledger.browse.tree-width'
const DEFAULT_TREE_WIDTH = 320
const MIN_TREE_WIDTH = 220
const MAX_TREE_WIDTH = 560
const MIN_LEVEL_WIDTH = 360
const RESIZE_HANDLE_WIDTH = 8

const layoutRef = ref<HTMLElement | null>(null)
const resizingTree = ref(false)

function initialTreeWidth(): number {
  if (typeof window === 'undefined') return DEFAULT_TREE_WIDTH
  try {
    const saved = Number(localStorage.getItem(TREE_WIDTH_STORAGE_KEY))
    if (Number.isFinite(saved) && saved > 0) {
      return Math.min(MAX_TREE_WIDTH, Math.max(MIN_TREE_WIDTH, Math.round(saved)))
    }
  } catch {
    // 本地存储不可用时使用默认宽度
  }
  return DEFAULT_TREE_WIDTH
}

const treeWidth = ref(initialTreeWidth())

function clampTreeWidth(value: number): number {
  const containerWidth = layoutRef.value?.clientWidth ?? 0
  const upper =
    containerWidth > 0
      ? Math.max(
          MIN_TREE_WIDTH,
          Math.min(MAX_TREE_WIDTH, containerWidth - MIN_LEVEL_WIDTH - RESIZE_HANDLE_WIDTH),
        )
      : MAX_TREE_WIDTH
  return Math.min(upper, Math.max(MIN_TREE_WIDTH, Math.round(value)))
}

function saveTreeWidth(): void {
  try {
    localStorage.setItem(TREE_WIDTH_STORAGE_KEY, String(treeWidth.value))
  } catch {
    // 持久化失败只影响下次进入，当前宽度已生效
  }
}

function adjustTreeWidth(delta: number): void {
  treeWidth.value = clampTreeWidth(treeWidth.value + delta)
  saveTreeWidth()
}

function resetTreeWidth(): void {
  treeWidth.value = clampTreeWidth(DEFAULT_TREE_WIDTH)
  saveTreeWidth()
}

function startTreeResize(event: PointerEvent): void {
  if (event.button !== 0 || window.innerWidth <= 768) return
  const layout = layoutRef.value
  if (!layout) return
  event.preventDefault()
  const handle = event.currentTarget as HTMLElement
  const pointerId = event.pointerId
  const startX = event.clientX
  const startWidth = treeWidth.value
  resizingTree.value = true
  try {
    handle.setPointerCapture(pointerId)
  } catch {
    // 不支持 pointer capture 时仍通过 window 监听拖动
  }
  const onMove = (moveEvent: PointerEvent) => {
    if (moveEvent.pointerId !== pointerId) return
    treeWidth.value = clampTreeWidth(startWidth + moveEvent.clientX - startX)
  }
  const finish = () => {
    resizingTree.value = false
    window.removeEventListener('pointermove', onMove)
    window.removeEventListener('pointerup', finish)
    window.removeEventListener('pointercancel', finish)
    try {
      handle.releasePointerCapture(pointerId)
    } catch {
      // 忽略已释放的 pointer capture
    }
    saveTreeWidth()
  }
  window.addEventListener('pointermove', onMove)
  window.addEventListener('pointerup', finish)
  window.addEventListener('pointercancel', finish)
}

function onResizeKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    adjustTreeWidth(-16)
  } else if (event.key === 'ArrowRight') {
    event.preventDefault()
    adjustTreeWidth(16)
  }
}

function handleWindowResize(): void {
  if (window.innerWidth > 768) treeWidth.value = clampTreeWidth(treeWidth.value)
}

function optionOf(option: TreeOption): LedgerTreeOption {
  return option as unknown as LedgerTreeOption
}

const selectedTreeKeys = computed<string[]>(() => {
  const current = selection.value
  if (!current) return []
  if (current.kind === 'location') return [ledgerLocationTreeKey(current.locationKey)]
  return [ledgerItemTreeKey(current.itemId)]
})

function selectionKeyOf(current: LedgerBrowseSelection): string {
  if (current.kind === 'location') return `location:${current.locationKey}`
  return `item:${current.itemId}`
}

function ensureExpandedForSelection(current: LedgerBrowseSelection): void {
  if (!model.value) return
  const keys = ledgerExpandedKeysForSelection(model.value, current).map(String)
  expandedKeys.value = [...new Set([...expandedKeys.value.map(String), ...keys])]
}

/** 搜索关键字命中片段标蓝，其余保持原文本。 */
function highlightedText(text: string) {
  return splitLedgerHighlight(text, treeKeyword.value).map((segment, index) =>
    segment.match
      ? h('span', { class: 'ledger-tree-match', key: index }, segment.text)
      : segment.text,
  )
}

function renderTreeLabel({ option }: { option: TreeOption }) {
  const node = optionOf(option)
  if (node.kind === 'location') {
    return h('span', { class: 'ledger-tree-label', title: node.label }, [
      h('span', { class: 'ledger-tree-label__name' }, highlightedText(node.label)),
      h('span', { class: 'ledger-tree-label__meta' }, `（${node.rootCount ?? 0} 项）`),
    ])
  }
  if (node.kind === 'item' && node.item) {
    const model = displayLedgerModelSpec(node.item.model_spec)
    const title = ledgerItemLabel(node.item.name, node.item.model_spec)
    return h('span', { class: 'ledger-tree-label', title }, [
      h('span', { class: 'ledger-tree-label__name' }, highlightedText(node.item.name)),
      model ? h('span', { class: 'ledger-tree-label__meta' }, highlightedText(model)) : null,
    ])
  }
  return h('span', { class: 'ledger-tree-label' }, highlightedText(node.label))
}

function renderTreePrefix({ option }: { option: TreeOption }) {
  const node = optionOf(option)
  const icon =
    node.kind === 'location'
      ? LocationOutline
      : (node.item?.child_count ?? 0) > 0
        ? CubeOutline
        : HardwareChipOutline
  return h(NIcon, { size: 15, class: 'ledger-tree-prefix' }, { default: () => h(icon) })
}

function treeFilter(pattern: string, option: TreeOption): boolean {
  const node = option as unknown as { searchText?: unknown; label?: unknown }
  return ledgerTreeFilter(pattern, {
    searchText: String(node.searchText ?? ''),
    label: String(node.label ?? ''),
  })
}

function onTreeSelect(keys: Array<string | number>): void {
  const key = String(keys[0] ?? '')
  const node = model.value?.nodes.get(key)
  if (!node) return
  if (node.kind === 'location') {
    expandedKeys.value = [...new Set([...expandedKeys.value.map(String), node.key])]
    selectSelection({ kind: 'location', locationKey: node.locationKey ?? '' })
  } else if (node.itemId !== undefined) {
    // 叶子元器件直接打开详情弹窗；有下级的设备选中后展示其直接下级台账。
    if (!node.children?.length) {
      openDetailById(node.itemId)
      return
    }
    expandedKeys.value = [...new Set([...expandedKeys.value.map(String), node.key])]
    selectSelection({ kind: 'item', itemId: node.itemId })
  }
}

function onTreeExpand(keys: Array<string | number>): void {
  expandedKeys.value = keys
}

function selectSelection(next: LedgerBrowseSelection): void {
  const nextQuery = ledgerSelectionToQuery(next)
  const currentQuery = ledgerSelectionToQuery(selection.value)
  if (JSON.stringify(nextQuery) === JSON.stringify(currentQuery)) return
  void router.replace({ name: 'ledger-browse', query: nextQuery })
}

function goBreadcrumb(entry: LedgerBreadcrumbEntry): void {
  if (entry.kind === 'location') {
    selectSelection({ kind: 'location', locationKey: entry.locationKey ?? '' })
  } else if (entry.itemId !== undefined) {
    selectSelection({ kind: 'item', itemId: entry.itemId })
  }
}

async function loadTree(): Promise<void> {
  treeLoading.value = true
  treeError.value = null
  try {
    tree.value = await ledgerApi.tree()
    treeVersion.value += 1
  } catch (error) {
    treeError.value = error
    if (!tree.value) tree.value = null
  } finally {
    treeLoading.value = false
  }
}

async function loadLevel(): Promise<void> {
  const current = selection.value
  if (!model.value || !current) {
    items.value = []
    total.value = 0
    levelLoading.value = false
    return
  }
  const seq = ++levelRequestSeq
  levelLoading.value = true
  levelError.value = null
  try {
    const tagIDs = tagFilterKey.value
    const data = await ledgerApi.items({
      page: page.value,
      page_size: pageSize.value,
      node_scope: 'all',
      ...ledgerSelectionListQuery(current),
      ...(tagIDs ? { tag_ids: tagIDs } : {}),
    })
    if (seq !== levelRequestSeq) return
    items.value = data.items
    total.value = data.total
  } catch (error) {
    if (seq !== levelRequestSeq) return
    levelError.value = error
    items.value = []
    total.value = 0
  } finally {
    if (seq === levelRequestSeq) levelLoading.value = false
  }
}

let lastLevelScopeKey = ''
const levelTrigger = computed(() => {
  if (!model.value || !selection.value) return ''
  return `${treeVersion.value}:${selectionKeyOf(selection.value)}:${tagFilterKey.value}`
})

watch(
  levelTrigger,
  (trigger) => {
    if (!trigger || !model.value || !selection.value) {
      items.value = []
      total.value = 0
      return
    }
    const scopeKey = `${selectionKeyOf(selection.value)}|${tagFilterKey.value}`
    if (lastLevelScopeKey !== scopeKey) {
      lastLevelScopeKey = scopeKey
      page.value = 1
    }
    ensureExpandedForSelection(selection.value)
    void loadLevel()
  },
  { immediate: true },
)

function changePage(nextPage: number): void {
  page.value = nextPage
  void loadLevel()
}

function changePageSize(nextSize: number): void {
  pageSize.value = nextSize
  page.value = 1
  void loadLevel()
}

function reloadAll(): void {
  void loadTree()
}

async function reloadAfterMutation(): Promise<void> {
  markListStale('ledger-table')
  await loadTree()
}

const rowClickGuard = createTableRowClickGuard()

const detailStack = ref<number[]>([])

watch(
  detailId,
  (id) => {
    if (id === null) {
      detailStack.value = []
      return
    }
    if (detailStack.value[0] === id) return
    detailStack.value = [id]
  },
  { immediate: true },
)

function openDetailById(id: number): void {
  void router.replace({
    name: 'ledger-browse',
    query: { ...ledgerSelectionToQuery(selection.value), detail: String(id) },
  })
}

function openDetail(row: LedgerItem): void {
  openDetailById(row.id)
}

function closeDetail(): void {
  if (detailId.value === null) return
  void router.replace({ name: 'ledger-browse', query: ledgerSelectionToQuery(selection.value) })
}

/** 详情弹窗内点所属 / 下级台账：在当前弹窗之上再叠一个详情弹窗，保留原弹窗。 */
function pushDetail(id: number): void {
  if (detailStack.value[detailStack.value.length - 1] === id) return
  detailStack.value = [...detailStack.value, id]
}

function closeDetailAt(index: number): void {
  if (index <= 0) {
    closeDetail()
    return
  }
  detailStack.value = detailStack.value.filter((_, current) => current !== index)
}

function handleDetailShowChange(index: number, value: boolean): void {
  if (!value) closeDetailAt(index)
}

function handleDetailDeleted(index: number): void {
  if (index <= 0) closeDetail()
  else closeDetailAt(index)
  void reloadAfterMutation()
}

function drillInto(row: LedgerItem): void {
  selectSelection({ kind: 'item', itemId: row.id })
}

function rowProps(row: LedgerItem) {
  return {
    style: 'cursor: pointer',
    onMousedown: rowClickGuard.onMouseDown,
    onClick: (event: MouseEvent) => {
      if (!rowClickGuard.shouldIgnore(event)) openDetail(row)
    },
  }
}

function renderTags(row: LedgerItem) {
  const { visible, extra } = tagColumnDisplay(row.tags)
  if (!visible.length) return '—'
  const chips = visible.map((tag) =>
    h(
      NTag,
      {
        size: 'small',
        bordered: false,
        type: 'info',
        title: tag.path,
        style:
          'max-width: 100%; height: auto; white-space: normal; line-height: 1.4; text-align: left;',
      },
      { default: () => tag.path },
    ),
  )
  if (extra) {
    chips.push(
      h(
        NTooltip,
        { trigger: 'hover' },
        {
          trigger: () =>
            h(NTag, { size: 'small', bordered: false }, { default: () => `+${extra}` }),
          default: () => row.tags.map((tag) => tag.path).join('、'),
        },
      ),
    )
  }
  return h('div', { class: 'action-row ledger-tag-paths' }, chips)
}

const columns = computed<DataTableColumns<LedgerItem>>(() =>
  preventTableColumnCompression<LedgerItem>([
    {
      title: '名称 / 型号',
      key: 'name',
      width: 250,
      render: (row) => {
        const model = displayLedgerModelSpec(row.model_spec)
        return h(
          'div',
          {
            class: 'table-material-summary',
            title: [row.name, model].filter(Boolean).join('\n'),
          },
          [
            h('div', { class: 'table-material-summary__name' }, row.name),
            model ? h('div', { class: 'table-material-summary__meta' }, model) : null,
          ],
        )
      },
    },
    {
      title: '位置',
      key: 'subitem_no',
      width: 104,
      ellipsis: { tooltip: true },
      render: (row) => row.subitem_no || '未设置位置',
    },
    {
      title: '标签',
      key: 'tags',
      width: 160,
      render: (row) => renderTags(row),
    },
    {
      title: '数量',
      key: 'quantity',
      width: 92,
      align: 'right',
      render: (row) => `${row.quantity} ${row.unit_name}`,
    },
    {
      title: '用途',
      key: 'usage',
      minWidth: 150,
      ellipsis: { tooltip: true },
      render: (row) => row.usage || '—',
    },
    {
      title: '下级',
      key: 'child_count',
      width: 88,
      align: 'center',
      render: (row) =>
        (row.child_count ?? 0) > 0
          ? h(
              NButton,
              {
                text: true,
                type: 'primary',
                size: 'small',
                onClick: (event: MouseEvent) => {
                  event.stopPropagation()
                  drillInto(row)
                },
              },
              { default: () => `${row.child_count} 项` },
            )
          : '—',
    },
  ]),
)

const selectedItemId = computed<number | null>(() =>
  selection.value?.kind === 'item' ? selection.value.itemId : null,
)

async function loadTags(): Promise<void> {
  try {
    tags.value = await ledgerApi.tags()
  } catch {
    // 标签筛选候选加载失败不阻塞台账浏览
  }
}

let lastRefreshVersion = listVersion('ledger-browse')
let activatedOnce = false

onMounted(() => {
  treeWidth.value = clampTreeWidth(treeWidth.value)
  window.addEventListener('resize', handleWindowResize)
  void loadTree()
  void loadTags()
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleWindowResize)
})

onActivated(() => {
  if (!activatedOnce) {
    activatedOnce = true
    return
  }
  if (listVersion('ledger-browse') !== lastRefreshVersion) {
    lastRefreshVersion = listVersion('ledger-browse')
    void loadTree()
  }
})
</script>

<template>
  <div class="page ledger-browse-page">
    <div
      ref="layoutRef"
      class="ledger-browse-layout"
      :class="{ 'is-resizing': resizingTree }"
      :style="{ '--ledger-tree-width': `${treeWidth}px` }"
    >
      <n-card class="ledger-tree-panel" :bordered="false">
        <div class="ledger-tree-search">
          <n-input v-model:value="treeKeyword" clearable placeholder="搜索位置、设备或元器件">
            <template #prefix>
              <n-icon :size="15"><SearchOutline /></n-icon>
            </template>
          </n-input>
        </div>
        <div class="ledger-tree-body">
          <n-spin v-if="model" :show="treeLoading">
            <n-tree
              class="ledger-tree"
              block-line
              virtual-scroll
              :cancelable="false"
              :data="model.options"
              :selected-keys="selectedTreeKeys"
              :expanded-keys="expandedKeys"
              :pattern="treeKeyword"
              :filter="treeFilter"
              :show-irrelevant-nodes="false"
              :render-label="renderTreeLabel"
              :render-prefix="renderTreePrefix"
              @update:selected-keys="onTreeSelect"
              @update:expanded-keys="onTreeExpand"
            />
          </n-spin>
          <div v-else-if="treeError" class="ledger-tree-state">
            <span>台账目录加载失败</span>
            <n-button size="small" @click="reloadAll">重试</n-button>
          </div>
          <div
            v-else
            class="ledger-tree-skeleton"
            role="status"
            aria-busy="true"
            aria-label="正在加载台账目录"
          >
            <div
              v-for="(row, index) in TREE_SKELETON_ROWS"
              :key="index"
              class="ledger-tree-skeleton__row"
              :style="{ paddingLeft: `${row.indent}px` }"
            >
              <n-skeleton class="ledger-tree-skeleton__icon" :width="15" :height="15" />
              <n-skeleton class="ledger-tree-skeleton__line" :width="row.width" :height="12" />
            </div>
          </div>
        </div>
      </n-card>

      <div
        class="ledger-resize-handle"
        role="separator"
        aria-label="调整台账树宽度"
        aria-orientation="vertical"
        :aria-valuenow="treeWidth"
        tabindex="0"
        title="拖动调整宽度，双击恢复默认"
        @pointerdown="startTreeResize"
        @dblclick="resetTreeWidth"
        @keydown="onResizeKeydown"
      />

      <div class="ledger-level-panel">
        <n-card v-if="model || treeLoading" class="ledger-browse-bar" :bordered="false">
          <div class="ledger-browse-bar__inner">
            <n-breadcrumb v-if="model">
              <n-breadcrumb-item v-for="(entry, index) in breadcrumb" :key="entry.key">
                <button
                  v-if="index < breadcrumb.length - 1"
                  type="button"
                  class="ledger-crumb-button"
                  :title="entry.label"
                  @click="goBreadcrumb(entry)"
                >
                  {{ entry.label }}
                </button>
                <span v-else class="ledger-crumb-current" :title="entry.label">
                  {{ entry.label }}
                </span>
              </n-breadcrumb-item>
            </n-breadcrumb>
            <div v-else class="ledger-browse-bar__loading" aria-hidden="true">
              <n-skeleton class="ledger-browse-bar__crumb" :width="120" :height="14" />
            </div>
            <div v-if="model" class="ledger-browse-filters">
              <pinyin-tree-select
                v-model:value="tagFilterIds"
                :options="tagOptions"
                multiple
                clearable
                filterable
                placeholder="按标签筛选"
                class="ledger-browse-tag-filter"
              />
              <n-button
                v-if="selectedItemId !== null"
                size="small"
                @click="openDetailById(selectedItemId)"
              >
                查看详情
              </n-button>
            </div>
            <div v-else class="ledger-browse-filters" aria-hidden="true">
              <n-skeleton class="ledger-browse-tag-filter" :height="34" />
            </div>
          </div>
        </n-card>

        <DataTable
          class="ledger-level-table"
          storage-key="ledger/ledger-browse"
          :columns="columns"
          :data="items"
          :loading="tableLoading"
          :row-key="(row: LedgerItem) => row.id"
          :row-props="rowProps"
          :selectable="false"
          :pagination="tablePagination"
          :clear-selection-on-data-change="false"
          @update:page="changePage"
          @update:page-size="changePageSize"
        >
          <template #empty>
            <div class="ledger-browse-empty">
              <template v-if="!model && treeError">
                <span>台账目录加载失败</span>
                <n-button size="small" @click="reloadAll">重试</n-button>
              </template>
              <template v-else-if="levelError">
                <span>当前层级加载失败</span>
                <n-button size="small" @click="loadLevel">重试</n-button>
              </template>
              <span v-else-if="tagFilterIds.length">当前标签筛选下暂无台账</span>
              <span v-else>当前层级暂无台账</span>
            </div>
          </template>
        </DataTable>
      </div>
    </div>

    <LedgerItemDetailModal
      v-for="(stackItemId, index) in detailStack"
      :key="index"
      :show="true"
      :item-id="stackItemId"
      @update:show="handleDetailShowChange(index, $event)"
      @open-item="pushDetail"
      @saved="reloadAfterMutation"
      @deleted="handleDetailDeleted(index)"
    />
  </div>
</template>

<style scoped>
.ledger-browse-layout {
  display: grid;
  flex: 1 1 0;
  grid-template-columns: var(--ledger-tree-width, 320px) 8px minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  gap: 0;
  min-height: 0;
}

.ledger-browse-layout.is-resizing {
  cursor: col-resize;
  user-select: none;
}

.ledger-resize-handle {
  position: relative;
  width: 8px;
  cursor: col-resize;
  touch-action: none;
  outline: none;
}

.ledger-resize-handle::before {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 2px;
  height: 36px;
  border-radius: 999px;
  background: var(--color-border-subtle);
  content: '';
  transform: translate(-50%, -50%);
  transition:
    height 0.15s ease,
    background-color 0.15s ease;
}

.ledger-resize-handle:hover::before,
.ledger-resize-handle:focus-visible::before,
.ledger-browse-layout.is-resizing .ledger-resize-handle::before {
  height: 64px;
  background: var(--color-primary);
}

.ledger-tree-panel {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}

.ledger-tree-panel :deep(.n-card-content) {
  display: flex;
  flex: 1 1 0;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  padding: 12px;
  overflow: hidden;
}

.ledger-tree-search {
  flex: none;
}

.ledger-tree-body {
  position: relative;
  flex: 1 1 0;
  min-height: 0;
  overflow: hidden;
}

.ledger-tree-body :deep(.n-spin-container),
.ledger-tree-body :deep(.n-spin-content) {
  height: 100%;
}

.ledger-tree {
  height: 100%;
}

.ledger-tree-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  height: 100%;
  color: var(--color-text-muted);
}

/* 首次加载目录时的树形骨架：行高与缩进对齐真实树节点，避免先出现空白或文字占位。 */
.ledger-tree-skeleton {
  display: flex;
  flex-direction: column;
  padding: 4px 0;
}

.ledger-tree-skeleton__row {
  display: flex;
  align-items: center;
  gap: 8px;
  box-sizing: border-box;
  height: 32px;
  min-width: 0;
  padding-right: 8px;
}

.ledger-tree-skeleton__icon,
.ledger-tree-skeleton__line {
  flex: 0 0 auto;
  border-radius: 4px;
}

.ledger-tree-skeleton__line {
  flex: 0 1 auto;
  min-width: 0;
}

/* 树节点 label/prefix 由 renderLabel/renderPrefix 的 h() 生成，不带 scoped 属性，需 :deep 命中。 */
:deep(.ledger-tree-prefix) {
  color: var(--color-text-muted);
}

:deep(.ledger-tree-label) {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-width: 0;
}

:deep(.ledger-tree-label__name) {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-strong);
  font-size: 13px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

:deep(.ledger-tree-label__meta) {
  flex: 0 100 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 11px;
  font-weight: 400;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 树搜索命中关键字标蓝（名称 / 型号 / 位置）。 */
:deep(.ledger-tree-match) {
  color: var(--color-primary);
  font-weight: 600;
}

.ledger-level-panel {
  display: flex;
  flex-direction: column;
  gap: var(--page-gap);
  min-width: 0;
  min-height: 0;
  height: 100%;
}

.ledger-browse-bar {
  flex: none;
}

.ledger-browse-bar :deep(.n-card-content) {
  padding: 8px 12px;
}

.ledger-browse-bar__inner {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.ledger-browse-bar__loading {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  min-width: 0;
}

.ledger-browse-bar__crumb {
  border-radius: 4px;
}

.ledger-browse-tag-filter.n-skeleton {
  border-radius: var(--radius-control);
}

.ledger-browse-bar :deep(.n-breadcrumb) {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
}

.ledger-browse-filters {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.ledger-browse-tag-filter {
  width: 220px;
  max-width: 100%;
}

.ledger-crumb-button,
.ledger-crumb-current {
  display: inline-block;
  max-width: 240px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}

.ledger-crumb-button {
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font: inherit;
  cursor: pointer;
}

.ledger-crumb-button:hover {
  text-decoration: underline;
}

.ledger-crumb-current {
  color: var(--color-text-strong);
  font-weight: 500;
}

.ledger-level-table {
  flex: 1 1 0;
  min-height: 180px;
}

.ledger-browse-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--color-text-muted);
}

/* 标签列显示完整层级路径时允许换行，避免长路径撑出列或只能看到截断文本。 */
:deep(.ledger-tag-paths) {
  flex-wrap: wrap;
  row-gap: 4px;
}

@media (max-width: 768px) {
  .ledger-browse-layout {
    display: flex;
    flex: none;
    flex-direction: column;
    gap: var(--page-gap);
  }

  .ledger-resize-handle {
    display: none;
  }

  .ledger-tree-panel {
    flex: none;
    height: 260px;
  }

  .ledger-level-panel {
    height: auto;
    min-height: 0;
  }

  .ledger-level-table {
    min-height: 0;
  }

  .ledger-browse-bar__inner {
    align-items: flex-start;
    flex-wrap: wrap;
  }

  .ledger-browse-bar :deep(.n-breadcrumb) {
    flex: 1 1 100%;
    overflow: visible;
  }

  .ledger-browse-filters {
    flex: 1 1 100%;
    min-width: 0;
  }

  .ledger-browse-tag-filter {
    flex: 1 1 auto;
    width: auto;
    min-width: 0;
  }

  .ledger-crumb-button,
  .ledger-crumb-current {
    max-width: 160px;
  }
}
</style>
