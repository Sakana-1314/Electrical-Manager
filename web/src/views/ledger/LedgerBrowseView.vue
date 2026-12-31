<script setup lang="ts">
import { computed, h, onActivated, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  NButton,
  NCard,
  NBreadcrumb,
  NBreadcrumbItem,
  NEmpty,
  NIcon,
  NInput,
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
import LedgerItemFormModal from '@/components/LedgerItemFormModal.vue'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import { listVersion, markListStale } from '@/composables/useListRefresh'
import { preventTableColumnCompression } from '@/constants/table'
import { useAuthStore } from '@/stores/auth'
import {
  buildLedgerTree,
  formatTagIds,
  ledgerBreadcrumb,
  ledgerExpandedKeysForSelection,
  ledgerItemTreeKey,
  ledgerLocationTreeKey,
  ledgerSelectionFromQuery,
  ledgerSelectionListQuery,
  ledgerSelectionToQuery,
  ledgerTreeFilter,
  resolveLedgerSelection,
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
const auth = useAuthStore()
const canWrite = computed(() => auth.can('ledger:write'))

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

const showCreate = ref(false)
const createParentId = ref<number | null>(null)
const createSubitemNo = ref('')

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

function renderTreeLabel({ option }: { option: TreeOption }) {
  const node = optionOf(option)
  if (node.kind === 'location') {
    return h('span', { class: 'ledger-tree-label', title: node.label }, [
      h('span', { class: 'ledger-tree-label__name' }, node.label),
      h('span', { class: 'ledger-tree-label__meta' }, `（${node.rootCount ?? 0} 项）`),
    ])
  }
  if (node.kind === 'item' && node.item) {
    const title = [node.item.name, node.item.model_spec].filter(Boolean).join(' ')
    return h('span', { class: 'ledger-tree-label', title }, [
      h('span', { class: 'ledger-tree-label__name' }, node.item.name),
      h('span', { class: 'ledger-tree-label__meta' }, node.item.model_spec),
    ])
  }
  return h('span', { class: 'ledger-tree-label' }, node.label)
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

function handleDetailShowChange(value: boolean): void {
  if (!value) closeDetail()
}

function handleDetailDeleted(): void {
  closeDetail()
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
      render: (row) =>
        h(
          'div',
          {
            class: 'table-material-summary',
            title: `${row.name}\n${row.model_spec}`,
          },
          [
            h('div', { class: 'table-material-summary__name' }, row.name),
            h('div', { class: 'table-material-summary__meta' }, row.model_spec),
          ],
        ),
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

function openCreate(): void {
  const current = selection.value
  if (current?.kind === 'item') {
    const item = model.value?.itemsById.get(current.itemId)
    createParentId.value = current.itemId
    createSubitemNo.value =
      (item?.subitem_no ?? '').trim() || model.value?.rootLocationByItem.get(current.itemId) || ''
  } else if (current?.kind === 'location') {
    createParentId.value = null
    createSubitemNo.value = current.locationKey
  } else {
    createParentId.value = null
    createSubitemNo.value = ''
  }
  showCreate.value = true
}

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
  void loadTree()
  void loadTags()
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
    <div class="ledger-browse-layout">
      <n-card class="ledger-tree-panel" :bordered="false">
        <div class="ledger-tree-search">
          <n-input v-model:value="treeKeyword" clearable placeholder="搜索位置、设备或元器件">
            <template #prefix>
              <n-icon :size="15"><SearchOutline /></n-icon>
            </template>
          </n-input>
        </div>
        <div class="ledger-tree-body">
          <n-spin :show="treeLoading">
            <div v-if="treeError && !model" class="ledger-tree-state">
              <span>台账目录加载失败</span>
              <n-button size="small" @click="reloadAll">重试</n-button>
            </div>
            <n-tree
              v-else-if="model"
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
            <div v-else class="ledger-tree-state">正在加载…</div>
          </n-spin>
        </div>
      </n-card>

      <div class="ledger-level-panel">
        <n-card class="ledger-browse-bar" :bordered="false">
          <div class="ledger-browse-bar__inner">
            <n-breadcrumb>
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
            <div v-if="model" class="ledger-browse-actions">
              <n-button
                v-if="selectedItemId !== null"
                size="small"
                @click="openDetailById(selectedItemId)"
              >
                查看详情
              </n-button>
              <n-button v-if="canWrite" type="primary" size="small" @click="openCreate">
                新增台账
              </n-button>
            </div>
          </div>
        </n-card>

        <DataTable
          v-if="model"
          class="ledger-level-table"
          storage-key="ledger/ledger-browse"
          :columns="columns"
          :data="items"
          :loading="levelLoading"
          :row-key="(row: LedgerItem) => row.id"
          :row-props="rowProps"
          :selectable="false"
          :pagination="{ page, pageSize, total, pageSizes: pageSizeOptions }"
          :clear-selection-on-data-change="false"
          @update:page="changePage"
          @update:page-size="changePageSize"
        >
          <template #toolbar>
            <pinyin-tree-select
              v-model:value="tagFilterIds"
              :options="tagOptions"
              multiple
              clearable
              filterable
              placeholder="按标签筛选"
              class="ledger-level-tag-filter"
            />
          </template>
          <template #empty>
            <div class="ledger-browse-empty">
              <span>{{
                levelError
                  ? '当前层级加载失败'
                  : tagFilterIds.length
                    ? '当前标签筛选下暂无台账'
                    : '当前层级暂无台账'
              }}</span>
              <n-button v-if="levelError" size="small" @click="loadLevel">重试</n-button>
            </div>
          </template>
        </DataTable>

        <n-card v-else class="ledger-level-fallback" :bordered="false">
          <n-empty :description="treeError ? '台账目录暂不可用' : '正在加载台账目录…'">
            <template v-if="treeError" #extra>
              <n-button size="small" @click="reloadAll">重试</n-button>
            </template>
          </n-empty>
        </n-card>
      </div>
    </div>

    <LedgerItemFormModal
      v-model:show="showCreate"
      :default-parent-id="createParentId"
      :default-subitem-no="createSubitemNo"
      @saved="reloadAfterMutation"
      @deleted="reloadAfterMutation"
    />
    <LedgerItemDetailModal
      :show="detailId !== null"
      :item-id="detailId"
      @update:show="handleDetailShowChange"
      @open-item="openDetailById"
      @saved="reloadAfterMutation"
      @deleted="handleDetailDeleted"
    />
  </div>
</template>

<style scoped>
.ledger-browse-layout {
  display: grid;
  flex: 1 1 0;
  grid-template-columns: 320px minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  gap: var(--page-gap);
  min-height: 0;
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

/* 树节点 label/prefix 由 renderLabel/renderPrefix 的 h() 生成，不带 scoped 属性，需 :deep 命中。 */
:deep(.ledger-tree-prefix) {
  color: var(--color-text-muted);
}

:deep(.ledger-tree-label) {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-width: 0;
}

:deep(.ledger-tree-label__name) {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

:deep(.ledger-tree-label__meta) {
  flex: 0 100 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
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
  padding: 10px 14px;
}

.ledger-browse-bar__inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-width: 0;
}

.ledger-browse-bar :deep(.n-breadcrumb) {
  min-width: 0;
  overflow: hidden;
}

.ledger-browse-actions {
  flex: none;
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

.ledger-level-table :deep(.data-table-toolbar) {
  padding: 8px 12px 0;
  margin-bottom: 4px;
}

.ledger-level-tag-filter {
  width: 240px;
  max-width: 100%;
}

.ledger-level-fallback {
  display: flex;
  flex: 1 1 0;
  align-items: center;
  justify-content: center;
  min-height: 240px;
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

  .ledger-level-table :deep(.data-table-toolbar) {
    padding: 4px 0 0;
  }

  .ledger-level-tag-filter {
    width: 100%;
  }

  .ledger-browse-bar__inner {
    align-items: flex-start;
    flex-wrap: wrap;
  }

  .ledger-browse-bar :deep(.n-breadcrumb) {
    overflow: visible;
  }

  .ledger-crumb-button,
  .ledger-crumb-current {
    max-width: 160px;
  }
}
</style>
