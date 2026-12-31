<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import {
  NButton,
  NInput,
  NSelect,
  NTag,
  NTooltip,
  type DataTableColumns,
  type TreeSelectOption,
} from 'naive-ui'
import { ledgerApi } from '@/api/ledger'
import type { LedgerItem, LedgerTag } from '@/api/generated'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import DataTable from '@/components/data/DataTable.vue'
import FilterPanel from '@/components/data/FilterPanel.vue'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import LedgerItemFormModal from '@/components/LedgerItemFormModal.vue'
import ShareLinkDialog from '@/components/ShareLinkDialog.vue'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { usePagedTable } from '@/composables/usePagedTable'
import { useAuthStore } from '@/stores/auth'
import { markListStale } from '@/composables/useListRefresh'
import {
  initialLedgerFilters,
  ledgerFiltersFromQuery,
  displayLedgerModelSpec,
  ledgerItemLabel,
  ledgerNodeScopeOptions,
  ledgerQuery,
  tagColumnDisplay,
  tagSelectOptions,
  type LedgerItemFilters,
} from '@/utils/ledger'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'

const auth = useAuthStore()
const canWrite = computed(() => auth.can('ledger:write'))

const tags = ref<LedgerTag[]>([])
const showModal = ref(false)
const editingId = ref<number | null>(null)
const showShare = ref(false)
const checkedRowKeys = ref<Array<string | number>>([])
const rowClickGuard = createTableRowClickGuard()
const filterExpanded = ref(false)

const {
  items,
  total,
  page,
  pageSize,
  loading,
  filters,
  pageSizeOptions,
  query,
  changePage,
  changePageSize,
  resetFilters,
} = usePagedTable<LedgerItem, LedgerItemFilters>({
  fetch: (f: LedgerItemFilters, pager) =>
    ledgerApi.items({
      page: pager.page,
      page_size: pager.page_size,
      ...ledgerQuery(f),
    }),
  initialFilters: initialLedgerFilters,
  urlSync: {
    routeName: 'ledger-table',
    fromQuery: (route) => ledgerFiltersFromQuery(route.query as Record<string, unknown>),
    toQuery: (f) => ledgerQuery(f),
  },
})

/** 标签筛选/选择器共用同一棵标签树。 */
const tagOptions = computed<TreeSelectOption[]>(
  () => tagSelectOptions(tags.value) as unknown as TreeSelectOption[],
)

/** 已启用的筛选条件数量（筛选卡片标题右侧的徽标）。 */
const activeFilterCount = computed(
  () =>
    [
      filters.keyword.trim() || null,
      filters.tag_ids.length || null,
      filters.node_scope !== 'leaf' ? filters.node_scope : null,
    ].filter(Boolean).length,
)

function parentLabel(row: LedgerItem): string {
  if (!row.parent) return '—'
  return ledgerItemLabel(row.parent.name, row.parent.model_spec)
}

const allColumns: { key: string; label: string; column: DataTableColumns<LedgerItem>[number] }[] = [
  {
    key: 'subitem_no',
    label: '子项号',
    column: {
      title: '子项号',
      key: 'subitem_no',
      width: tableColumnWidths.code,
      ellipsis: { tooltip: true },
      render: (row) => row.subitem_no || '—',
    },
  },
  {
    // 名称与型号合成一列（两行展示），比并排两列省下约 180px 宽度
    key: 'name',
    label: '名称 / 型号',
    column: {
      title: '名称 / 型号',
      key: 'name',
      width: tableColumnWidths.material,
      // 两行都靠 CSS 截断（名称加粗 + 型号灰色小字），完整内容看 title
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
  },
  {
    key: 'parent',
    label: '所属台账',
    column: {
      title: '所属台账',
      key: 'parent',
      width: tableColumnWidths.name,
      ellipsis: { tooltip: true },
      render: (row) => {
        if (row.parent) {
          return h(
            NButton,
            {
              text: true,
              type: 'primary',
              size: 'small',
              title: parentLabel(row),
              onClick: (event: MouseEvent) => {
                event.stopPropagation()
                openItem(row.parent!.id)
              },
            },
            { default: () => parentLabel(row) },
          )
        }
        if ((row.child_count ?? 0) > 0) {
          return h(
            NButton,
            {
              text: true,
              type: 'primary',
              size: 'small',
              onClick: (event: MouseEvent) => {
                event.stopPropagation()
                openEdit(row)
              },
            },
            { default: () => `下级 ${row.child_count ?? 0} 项` },
          )
        }
        return '—'
      },
    },
  },
  {
    key: 'tags',
    label: '标签',
    column: {
      title: '标签',
      key: 'tags',
      width: tableColumnWidths.model,
      render: (row) => {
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
      },
    },
  },
  {
    key: 'quantity',
    label: '数量',
    column: {
      title: '数量',
      key: 'quantity',
      width: tableColumnWidths.quantity,
      align: 'right',
      // 单位与数量一起展示，如「12 台」
      render: (row) => `${row.quantity} ${row.unit_name}`,
    },
  },
  {
    key: 'usage',
    label: '用途',
    column: {
      title: '用途',
      key: 'usage',
      minWidth: tableColumnWidths.text,
      ellipsis: { tooltip: true },
      render: (row) => row.usage || '—',
    },
  },
  {
    key: 'maker',
    label: '制作人',
    column: {
      title: '制作人',
      key: 'maker',
      width: tableColumnWidths.person,
      ellipsis: { tooltip: true },
      render: (row) => row.maker || '—',
    },
  },
  {
    key: 'reviewer',
    label: '审核人',
    column: {
      title: '审核人',
      key: 'reviewer',
      width: tableColumnWidths.person,
      ellipsis: { tooltip: true },
      render: (row) => row.reviewer || '—',
    },
  },
  {
    key: 'remark',
    label: '备注',
    column: {
      title: '备注',
      key: 'remark',
      minWidth: tableColumnWidths.text,
      ellipsis: { tooltip: true },
      render: (row) => row.remark || '—',
    },
  },
  {
    key: 'images',
    label: '图片',
    column: {
      title: '图片',
      key: 'images',
      width: 140,
      render: (row) => h(ImageThumbnails, { images: row.images }),
    },
  },
]

// 列显隐的本地键带版本号：新增 / 合并列导致列集合变化时版本 +1，让旧选择失效，新列默认可见
// （与申购各页一致；本次新增所属台账列，所以 v4 → v5）。
const visibleColumnKeys = ref<string[]>(allColumns.map((item) => item.key))
const fieldOptions = allColumns.map((item) => ({ label: item.label, value: item.key }))
const columns = computed(() =>
  preventTableColumnCompression<LedgerItem>(
    allColumns
      .filter((item) => visibleColumnKeys.value.includes(item.key))
      .map((item) => item.column),
  ),
)

const selectedItems = computed(() => {
  const selected = new Set(checkedRowKeys.value.map(Number))
  return items.value.filter((item) => selected.has(item.id))
})

function openCreate(): void {
  editingId.value = null
  showModal.value = true
}

function openEdit(row: LedgerItem): void {
  editingId.value = row.id
  showModal.value = true
}

function openItem(id: number): void {
  editingId.value = id
  showModal.value = true
}

/** 整行可点击进入编辑（忽略行内链接、图片预览与拖拽选字）。 */
function rowProps(row: LedgerItem) {
  return {
    style: 'cursor: pointer',
    onMousedown: rowClickGuard.onMouseDown,
    onClick: (event: MouseEvent) => {
      if (!rowClickGuard.shouldIgnore(event)) openEdit(row)
    },
  }
}

function handleMutated(): void {
  markListStale('ledger-browse')
  void query()
}

async function loadTags(): Promise<void> {
  try {
    tags.value = await ledgerApi.tags()
  } catch {
    // 标签下拉加载失败不阻塞列表（关键字与分页仍可用）
  }
}

onMounted(loadTags)
</script>

<template>
  <div class="page">
    <FilterPanel v-model:expanded="filterExpanded" :active-count="activeFilterCount">
      <label class="filter-field">
        <span>名称 / 型号 / 人员</span>
        <n-input
          v-model:value="filters.keyword"
          placeholder="名称、型号、子项号、备注、制作人、审核人、所属台账，可用 | 分隔多个关键词"
          clearable
          @keyup.enter="query"
        />
      </label>
      <label class="filter-field">
        <span>台账层级</span>
        <n-select v-model:value="filters.node_scope" :options="ledgerNodeScopeOptions" />
      </label>
      <label class="filter-field">
        <span>标签</span>
        <pinyin-tree-select
          v-model:value="filters.tag_ids"
          :options="tagOptions"
          multiple
          clearable
          filterable
          placeholder="选父标签会一并包含子标签"
        />
      </label>

      <template #actions>
        <ColumnVisibilityPicker
          :value="visibleColumnKeys"
          :options="fieldOptions"
          storage-key="ledger.items.visible-columns.v5"
          @update:value="visibleColumnKeys = $event"
        />
      </template>
      <template #buttons>
        <n-button v-if="canWrite" type="primary" @click="openCreate">新增台账</n-button>
        <n-button :disabled="!selectedItems.length" @click="showShare = true">
          分享（{{ selectedItems.length }}）
        </n-button>
        <n-button @click="resetFilters">重置</n-button>
        <n-button type="primary" @click="query">查询</n-button>
      </template>
    </FilterPanel>

    <DataTable
      v-model:selected-keys="checkedRowKeys"
      storage-key="ledger/ledger-items"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(row) => row.id"
      :row-props="rowProps"
      :row-selectable="() => auth.can('ledger:read')"
      :pagination="{ page, pageSize, total, pageSizes: pageSizeOptions }"
      @update:page="changePage"
      @update:page-size="changePageSize"
    />

    <LedgerItemFormModal
      v-model:show="showModal"
      :item-id="editingId"
      @saved="handleMutated"
      @deleted="handleMutated"
      @open-item="openItem"
    />
    <ShareLinkDialog
      v-model:show="showShare"
      share-type="ledger_item"
      :item-ids="selectedItems.map((item) => item.id)"
      title="台账"
    />
  </div>
</template>

<style scoped>
/* 标签列显示完整层级路径时允许换行，避免长路径撑出列或只能看到截断文本。 */
.ledger-tag-paths {
  flex-wrap: wrap;
  row-gap: 4px;
}
</style>
