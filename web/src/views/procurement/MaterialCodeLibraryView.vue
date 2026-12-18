<script setup lang="ts">
import DataTable from '@/components/data/DataTable.vue'
import { computed, h, onMounted, ref } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { useDialog, useMessage } from 'naive-ui'
import { ChevronDownOutline } from '@vicons/ionicons5'
import type { MaterialCodeImportTable, MaterialCodeLibrary } from '@/api/generated'
import { procurementApi } from '@/api/procurement'
import { useAuthStore } from '@/stores/auth'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { useImportConfirm } from '@/composables/useImportConfirm'
import { useImportJob } from '@/composables/useImportJob'
import { usePagedTable } from '@/composables/usePagedTable'
import { formatShanghaiTime } from '@/utils/time'
import FilterExpandButton from '@/components/FilterExpandButton.vue'
import LoadingMask from '@/components/LoadingMask.vue'

const auth = useAuthStore()
const dialog = useDialog()
const message = useMessage()
const fileInput = ref<HTMLInputElement | null>(null)
const filterExpanded = ref(false)
/** 下拉菜单当前选中的导入表格类型：物料表写编码库，价格表写物料价格。 */
const importTable = ref<MaterialCodeImportTable>('material')
const importOptions = [
  { key: 'material', label: '物料表' },
  { key: 'price', label: '价格表' },
]
type CodeLibraryFilters = {
  materialCode: string
  name: string
  modelSpec: string
}
const {
  items,
  total,
  page,
  pageSize,
  loading,
  filters,
  query,
  changePage,
  changePageSize,
  resetFilters,
} = usePagedTable<MaterialCodeLibrary, CodeLibraryFilters>({
  fetch: (f, pager) =>
    procurementApi.materialCodes({
      material_code: f.materialCode.trim() || undefined,
      name: f.name.trim() || undefined,
      model_spec: f.modelSpec.trim() || undefined,
      page: pager.page,
      page_size: pager.page_size,
    }),
  initialFilters: () => ({ materialCode: '', name: '', modelSpec: '' }),
  onError: (error) => message.error(error instanceof Error ? error.message : '加载物料编码库失败'),
  pageSizeOptions: [20, 50, 100, 200],
})
const importJob = useImportJob({
  start: (file) => procurementApi.importMaterialCodes(file, importTable.value),
  poll: (jobId) => procurementApi.materialCodeImportJob(jobId, importTable.value),
})
const importing = computed(() => importJob.running.value)
const confirmImport = useImportConfirm(dialog)
const lastImportAt = ref('')
const priceLastImportAt = ref('')
async function loadLastImportAt(table: MaterialCodeImportTable) {
  try {
    const result = await procurementApi.materialCodeLastImport(table)
    return formatShanghaiTime(result.last_import_at ?? undefined)
  } catch {
    return '—'
  }
}
async function loadLastImport() {
  // 两种表格各自记录上次导入时间，分开展示。
  const [materialAt, priceAt] = await Promise.all([
    loadLastImportAt('material'),
    loadLastImportAt('price'),
  ])
  lastImportAt.value = materialAt
  priceLastImportAt.value = priceAt
}
onMounted(() => void loadLastImport())
const activeFilterCount = computed(
  () =>
    [filters.name.trim(), filters.modelSpec.trim(), filters.materialCode.trim()].filter(Boolean)
      .length,
)

const columns: DataTableColumns<MaterialCodeLibrary> = preventTableColumnCompression([
  {
    title: '物料编码',
    key: 'material_code',
    width: tableColumnWidths.code,
    render: (row) => h('strong', row.material_code),
  },
  {
    title: '名称',
    key: 'name',
    width: tableColumnWidths.name,
    ellipsis: { tooltip: true },
    render: (row) => row.name || '—',
  },
  {
    title: '型号',
    key: 'model_spec',
    width: tableColumnWidths.model,
    ellipsis: { tooltip: true },
    render: (row) => row.model_spec || '—',
  },
  { title: '计量单位', key: 'unit_name', width: tableColumnWidths.unit },
  {
    // 「价格表」导入的全成本单价-人民币，按物料编码匹配；该编码不在价格表里显示「—」。
    title: '全成本单价（元）',
    key: 'unit_price',
    width: tableColumnWidths.quantity,
    render: (row) => (row.unit_price ? `${row.unit_price} 元` : '—'),
  },
  {
    // 「物料表」导入时同步的参考美元单价；0.00 / 空值跳过，没有价格时显示「—」。
    title: '参考美元单价（美元）',
    key: 'reference_usd_price',
    width: tableColumnWidths.quantity,
    render: (row) => (row.reference_usd_price ? `${row.reference_usd_price} 美元` : '—'),
  },
])

function openFilePicker() {
  fileInput.value?.click()
}

function showImportSummary(result: Record<string, unknown> | null, table: MaterialCodeImportTable) {
  const importedCount = Number(result?.imported_count ?? 0)
  if (table === 'price') {
    // 价格表只取「货品编码 + 全成本单价-人民币」两列；缺货品编码、或单价不是数值的行跳过并回报条数。
    const skippedMissingCode = Number(result?.skipped_missing_code ?? 0)
    const skippedMissingPrice = Number(result?.skipped_missing_price ?? 0)
    const notes = [
      `已全量更新 ${importedCount.toLocaleString()} 条物料价格。`,
      skippedMissingCode ? `${skippedMissingCode.toLocaleString()} 行没有货品编码，已跳过。` : '',
      skippedMissingPrice ? `${skippedMissingPrice.toLocaleString()} 行没有价格，已跳过。` : '',
    ].filter(Boolean)
    dialog.success({
      draggable: true,
      title: '导入完成',
      content: notes.join('\n'),
      positiveText: '知道了',
      positiveButtonProps: { type: 'primary' },
    })
    return
  }
  const blankNameCount = Number(result?.blank_name_count ?? 0)
  const blankModelCount = Number(result?.blank_model_spec_count ?? 0)
  const truncatedModelCount = Number(result?.truncated_model_spec_count ?? 0)
  const excludedStoppedCount = Number(result?.excluded_stopped_count ?? 0)
  const usdImportedCount = Number(result?.reference_usd_price_imported_count ?? 0)
  const usdSkippedCount = Number(result?.reference_usd_price_skipped_count ?? 0)
  const notes = [
    `已全量更新 ${importedCount.toLocaleString()} 条物料编码。`,
    usdImportedCount ? `已写入或更新 ${usdImportedCount.toLocaleString()} 条参考美元单价。` : '',
    usdSkippedCount
      ? `${usdSkippedCount.toLocaleString()} 条参考美元单价为 0.00 或空值，已跳过（已有价格保留）。`
      : '',
    blankNameCount ? `${blankNameCount.toLocaleString()} 条名称为空。` : '',
    blankModelCount ? `${blankModelCount.toLocaleString()} 条型号为空。` : '',
    truncatedModelCount
      ? `${truncatedModelCount.toLocaleString()} 条型号超过 255 个字符，已截断保存。`
      : '',
    excludedStoppedCount
      ? `${excludedStoppedCount.toLocaleString()} 条名称以“(停)”结尾，已自动排除。`
      : '',
  ].filter(Boolean)
  dialog.success({
    draggable: true,
    title: '导入完成',
    content: notes.join('\n'),
    positiveText: '知道了',
    positiveButtonProps: { type: 'primary' },
  })
}

async function importFile(file: File, table: MaterialCodeImportTable) {
  const result = await importJob.run(file)
  showImportSummary(result, table)
  filters.materialCode = ''
  filters.name = ''
  filters.modelSpec = ''
  page.value = 1
  await query()
  await loadLastImport()
}

function onImportSelect(key: string) {
  importTable.value = key as MaterialCodeImportTable
  openFilePicker()
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  const table = importTable.value
  const replacing = table === 'price' ? '物料价格' : '物料编码库'
  const extra =
    table === 'price'
      ? '只取「货品编码 + 全成本单价-人民币」两列；货品编码为「没有货品编码」或单价不是数值的行会跳过。'
      : '支持旧模板「编码 / 名称 / 型号 / 记账单位名称」与仓储导出的「物料编码 / 物料名称 / 型号 / 单位」两种表头；若含「参考美元单价」列，非零价格会同步到价格库，0.00 或空值跳过并保留已有价格；超过 255 个字符的型号会截断保存，名称以 (停) 结尾的停用编码会自动排除。'
  confirmImport({
    title: `全量更新${replacing}`,
    content: `确认导入“${file.name}”吗？现有${replacing}将被全部删除，并由该文件完整替换。${extra}`,
    runningText: '正在导入并全量更新，请勿重复提交，完成后自动刷新列表…',
    run: () => importFile(file, table),
    onError: (error) => message.error(error instanceof Error ? error.message : '导入失败'),
  })
}
</script>

<template>
  <div class="page">
    <input
      ref="fileInput"
      class="hidden-file-input"
      type="file"
      accept=".xls,.xlsx,.xlsm,.csv,application/vnd.ms-excel,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv"
      @change="onFileChange"
    />

    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <div class="filter-grid" :class="{ 'is-collapsed': !filterExpanded }">
          <label class="filter-field">
            <span>物资名称</span>
            <n-input
              v-model:value="filters.name"
              clearable
              placeholder="输入物资名称"
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>型号规格</span>
            <n-input
              v-model:value="filters.modelSpec"
              clearable
              placeholder="输入型号规格"
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>物料编码</span>
            <n-input
              v-model:value="filters.materialCode"
              clearable
              placeholder="输入物料编码"
              @keyup.enter="query"
            />
          </label>
        </div>
        <div class="filter-extras-actions">
          <div class="filter-actions">
            <span v-if="activeFilterCount" class="filter-count">
              已启用 {{ activeFilterCount }} 项
            </span>
            <FilterExpandButton v-model:expanded="filterExpanded" />
            <span class="muted"
              >共 {{ total.toLocaleString() }} 条 · 物料表导入：{{ lastImportAt || '—' }} ·
              价格表导入：{{ priceLastImportAt || '—' }}</span
            >
            <div class="filter-action-buttons">
              <n-dropdown
                v-if="auth.can('purchase:write')"
                trigger="click"
                :options="importOptions"
                :disabled="importing"
                @select="onImportSelect"
              >
                <n-button secondary :loading="importing" :disabled="importing">
                  导入表格全量更新
                  <n-icon class="import-caret" :component="ChevronDownOutline" />
                </n-button>
              </n-dropdown>

              <n-button @click="resetFilters">重置</n-button>
              <n-button type="primary" :loading="loading" @click="query">查询</n-button>
            </div>
          </div>
        </div>
      </div>
    </n-card>

    <n-card class="data-card">
      <LoadingMask :show="importing" text="正在导入并全量更新，请勿重复提交…" />
      <DataTable
        embedded
        storage-key="procurement/material-code-library"
        remote
        :columns="columns"
        :data="items"
        :loading="loading"
        :row-key="(row: MaterialCodeLibrary) => row.id"
      />
      <div class="pagination-bar">
        <n-pagination
          v-model:page="page"
          v-model:page-size="pageSize"
          :item-count="total"
          show-size-picker
          :page-sizes="[20, 50, 100, 200]"
          @update:page="changePage"
          @update:page-size="changePageSize"
        />
      </div>
    </n-card>
  </div>
</template>

<style scoped>
.hidden-file-input {
  display: none;
}

/* 下拉菜单触发按钮的展开指示：贴在文字右侧。 */
.import-caret {
  margin-left: var(--list-filter-label-gap);
  font-size: var(--list-split-icon-size);
}
</style>
