<script setup lang="ts">
import ResponsivePagination from '@/components/ResponsivePagination.vue'
import DataTable from '@/components/data/DataTable.vue'
import { computed, h, ref } from 'vue'
import { type DataTableBaseColumn, type DataTableColumns, useMessage } from 'naive-ui'
import { procurementApi, type PurchaseMaterialRow as PurchaseMaterial } from '@/api/procurement'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import ExportButton from '@/components/ExportButton.vue'
import PurchasePlanDetailModal from '@/components/PurchasePlanDetailModal.vue'
import type { ExportOption } from '@/types/export'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { formatDate, formatShanghaiTime, toShanghaiDate } from '@/utils/time'
import { downloadBlob } from '@/utils/download'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import { defaultPurchasePlanStatus } from '@/constants/purchase'
import { markListStale } from '@/composables/useListRefresh'
import { usePagedTable } from '@/composables/usePagedTable'

const message = useMessage()
const rowClickGuard = createTableRowClickGuard()
const { items, total, page, pageSize, loading, load, changePage, changePageSize } = usePagedTable<
  PurchaseMaterial,
  Record<string, never>
>({
  fetch: (_f, pager) =>
    procurementApi.uncodedMaterials({
      page: pager.page,
      page_size: pager.page_size,
      project_id: 'all',
      status: defaultPurchasePlanStatus,
    }),
  initialFilters: () => ({}),
})
const exporting = ref(false)
// 必须是 computed：普通数组在 setup 求值一次，total 此时为初始 0，
// 数据加载完成后不会重新计算，条数会永远显示 0。
const exportOptions = computed<ExportOption[]>(() => [
  { label: `导出物料编码申请表（共 ${total.value} 条）`, key: 'application' },
])
type UncodedColumnKey = 'plan_date' | 'name' | 'model_spec' | 'unit_name' | 'created_at'

const availableColumns: Array<{
  key: UncodedColumnKey
  label: string
  column: DataTableBaseColumn<PurchaseMaterial>
}> = [
  {
    key: 'plan_date',
    label: '需求日期',
    column: {
      title: '需求日期',
      key: 'plan_date',
      width: tableColumnWidths.date,
      render: (row) => formatDate(row.plan_date),
    },
  },
  {
    key: 'name',
    label: '物资名称',
    column: {
      title: '物资名称',
      key: 'name',
      width: tableColumnWidths.name,
      render: (row) => h('strong', row.name),
    },
  },
  {
    key: 'model_spec',
    label: '型号规格',
    column: {
      title: '型号规格',
      key: 'model_spec',
      width: tableColumnWidths.model,
      ellipsis: { tooltip: true },
    },
  },
  {
    key: 'unit_name',
    label: '计量单位',
    column: { title: '计量单位', key: 'unit_name', width: tableColumnWidths.unit },
  },
  {
    key: 'created_at',
    label: '创建时间',
    column: {
      title: '创建时间',
      key: 'created_at',
      width: tableColumnWidths.datetime,
      render: (row) => formatShanghaiTime(row.created_at),
    },
  },
]
const visibleColumnKeys = ref<UncodedColumnKey[]>(availableColumns.map((item) => item.key))
const fieldOptions = availableColumns.map((item) => ({ label: item.label, value: item.key }))
const columns = computed<DataTableColumns<PurchaseMaterial>>(() =>
  preventTableColumnCompression(
    availableColumns
      .filter((item) => visibleColumnKeys.value.includes(item.key))
      .map((item) => item.column),
  ),
)
function setVisibleColumnKeys(value: string[]) {
  visibleColumnKeys.value = value as UncodedColumnKey[]
}

// 详情弹窗（原点击行跳转申购计划列表再打开，现改为本页直接弹出）
const showDetail = ref(false)
const detailPlan = ref<PurchaseMaterial | null>(null)

function openDetail(row: PurchaseMaterial) {
  detailPlan.value = row
  showDetail.value = true
}

async function handleSaved() {
  await load()
}

async function handleDeleted() {
  // 防空页：删除的是当前页最后一条且非第一页时回退一页
  if (items.value.length === 1 && page.value > 1) page.value -= 1
  await load()
}

/** 转入申购记录只在计划已有编码时可用（未编码物资进不来），保持与申购计划列表一致。 */
function handleMoved() {
  // 只刷新当前列表并标记记录列表失效，不自动跳到申购记录页
  markListStale('purchase-records')
  void load()
}

/** 详情弹窗「查历史」里的记录转为计划 / 再次申购：计划列表多了一条，按原条件重查。 */
function handleListChanged() {
  void load()
}

function rowProps(row: PurchaseMaterial) {
  return {
    style: 'cursor: pointer',
    onMousedown: rowClickGuard.onMouseDown,
    onClick: (event: MouseEvent) => {
      if (rowClickGuard.shouldIgnore(event)) return
      openDetail(row)
    },
  }
}

async function exportExcel() {
  exporting.value = true
  try {
    // 列表固定查询全部项目（project_id: 'all'），导出也显式传 all，
    // 否则请求拦截器会按 localStorage 里的当前项目注入 project_id，导出可能与列表不一致甚至为空。
    const content = await procurementApi.exportUncodedMaterials({ project_id: 'all' })
    const date = toShanghaiDate(Date.now()).replace(/-/g, '')
    downloadBlob(content, `物料编码申请表_${date}.xlsx`)
    message.success('物料编码申请表已导出')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '导出失败')
  } finally {
    exporting.value = false
  }
}

function handleExport(key: string) {
  if (key === 'application') void exportExcel()
}
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div class="page-actions page-actions-start">
        <ColumnVisibilityPicker
          :value="visibleColumnKeys"
          :options="fieldOptions"
          storage-key="procurement.uncoded-materials.visible-columns.v1"
          @update:value="setVisibleColumnKeys"
        />
      </div>
      <div class="page-actions">
        <ExportButton
          :options="exportOptions"
          :loading="exporting"
          :disabled="!total"
          @select="handleExport"
        />
      </div>
    </div>
    <n-card class="data-card">
      <DataTable
        embedded
        storage-key="procurement/uncoded-materials"
        :columns="columns"
        :data="items"
        :loading="loading"
        :row-props="rowProps"
        :row-number-offset="(page - 1) * pageSize"
        :row-key="(row: PurchaseMaterial) => row.id"
      />
      <div class="pagination-bar">
        <ResponsivePagination
          v-model:page="page"
          v-model:page-size="pageSize"
          :item-count="total"
          :page-sizes="[10, 20, 50, 100, 200]"
          show-size-picker
          @update:page="changePage"
          @update:page-size="changePageSize"
        />
      </div>
    </n-card>
    <PurchasePlanDetailModal
      :show="showDetail"
      :plan="detailPlan"
      @update:show="showDetail = $event"
      @saved="handleSaved"
      @deleted="handleDeleted"
      @moved="handleMoved"
      @list-changed="handleListChanged"
    />
  </div>
</template>
