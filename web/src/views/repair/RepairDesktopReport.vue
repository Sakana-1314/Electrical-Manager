<script setup lang="ts">
/**
 * 检修作业 · 报修页（桌面端）：只列「我提交的」报修单（全部工单在接单 / 统计页）。
 *
 * - 新建报修需要 repair:create；编辑自己的单据需要 repair:write；行点击打开详情，可在弹窗里接单 / 完成 / 验收 / 撤销（按权限）；
 * - 报修人本人待接单时可在详情里进入「编辑报修」；
 * - 筛选 / 分页 / 列显隐与 URL 同步。
 */
import { computed, h, ref } from 'vue'
import { NButton, NTag, type DataTableColumns } from 'naive-ui'
import DataTable from '@/components/data/DataTable.vue'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import FilterPanel from '@/components/data/FilterPanel.vue'
import RepairFormModal from '@/components/RepairFormModal.vue'
import RepairHandleModal from '@/components/RepairHandleModal.vue'
import { repairApi } from '@/api/repairs'
import type { Repair } from '@/api/generated'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { usePagedTable } from '@/composables/usePagedTable'
import { useAuthStore } from '@/stores/auth'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import { formatShanghaiTime } from '@/utils/time'
import {
  initialRepairFilters,
  repairFiltersFromQuery,
  repairQuery,
  repairStatusFilterOptions,
  repairStatusType,
  type RepairFilters,
} from '@/utils/repair'

const auth = useAuthStore()
const canCreate = computed(() => auth.can('repair:create'))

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
} = usePagedTable<Repair, RepairFilters>({
  fetch: (f, pager) =>
    // 报修页固定只看自己提交的单（read_all 账号也一样，全部工单在接单 / 统计页）
    repairApi.list({ page: pager.page, page_size: pager.page_size, mine: true, ...repairQuery(f) }),
  initialFilters: initialRepairFilters,
  rollbackEmptyPage: true,
  urlSync: {
    routeName: 'repair-report',
    fromQuery: (r) => repairFiltersFromQuery(r.query),
    toQuery: (f) => repairQuery(f),
  },
})

const filterExpanded = ref(false)
const activeFilterCount = computed(() => {
  let count = 0
  if (filters.status) count++
  if (filters.keyword.trim()) count++
  if (filters.dateRange) count++
  return count
})

const showForm = ref(false)
const editingRepair = ref<Repair | null>(null)
const showHandle = ref(false)
const handleRepairId = ref<number | null>(null)

const rowClickGuard = createTableRowClickGuard()

function openHandle(row: Repair): void {
  handleRepairId.value = row.id
  showHandle.value = true
}

function openCreate(): void {
  editingRepair.value = null
  showForm.value = true
}

function openEdit(repair: Repair): void {
  editingRepair.value = repair
  showForm.value = true
}

const allColumns: { key: string; label: string; column: DataTableColumns<Repair>[number] }[] = [
  {
    key: 'reported_at',
    label: '报修时间',
    column: {
      title: '报修时间',
      key: 'reported_at',
      width: tableColumnWidths.datetime,
      render: (row) => formatShanghaiTime(row.reported_at),
    },
  },
  {
    key: 'organization_name',
    label: '报修车间',
    column: {
      title: '报修车间',
      key: 'organization_name',
      width: 130,
      ellipsis: { tooltip: true },
    },
  },
  {
    key: 'equipment_name',
    label: '设备名称',
    column: {
      title: '设备名称',
      key: 'equipment_name',
      minWidth: tableColumnWidths.material,
      ellipsis: { tooltip: true },
    },
  },
  {
    key: 'fault_description',
    label: '故障描述',
    column: {
      title: '故障描述',
      key: 'fault_description',
      minWidth: tableColumnWidths.text,
      ellipsis: { tooltip: true },
    },
  },
  {
    key: 'status',
    label: '任务单状态',
    column: {
      title: '任务单状态',
      key: 'status',
      width: 110,
      render: (row) =>
        h(
          NTag,
          { size: 'small', type: repairStatusType(row.status), bordered: false, round: true },
          { default: () => row.status },
        ),
    },
  },
  {
    key: 'maintenance_leader_name',
    label: '检修负责人',
    column: {
      title: '检修负责人',
      key: 'maintenance_leader_name',
      width: 120,
      render: (row) => row.maintenance_leader_name || '—',
    },
  },
  {
    key: 'finished_at',
    label: '检修完成时间',
    column: {
      title: '检修完成时间',
      key: 'finished_at',
      width: tableColumnWidths.datetime,
      render: (row) => (row.finished_at ? formatShanghaiTime(row.finished_at) : '—'),
    },
  },
]

const visibleColumnKeys = ref<string[]>(allColumns.map((item) => item.key))
const fieldOptions = allColumns.map((item) => ({ label: item.label, value: item.key }))
const columns = computed(() =>
  preventTableColumnCompression<Repair>(
    allColumns
      .filter((item) => visibleColumnKeys.value.includes(item.key))
      .map((item) => item.column),
  ),
)

function rowProps(row: Repair) {
  return {
    style: 'cursor: pointer',
    onMousedown: rowClickGuard.onMouseDown,
    onClick: (event: MouseEvent) => {
      if (!rowClickGuard.shouldIgnore(event)) openHandle(row)
    },
  }
}
</script>

<template>
  <div class="page">
    <FilterPanel v-model:expanded="filterExpanded" :active-count="activeFilterCount">
      <label class="filter-field">
        <span>任务单状态</span>
        <n-select
          v-model:value="filters.status"
          :options="repairStatusFilterOptions()"
          placeholder="不限"
          clearable
        />
      </label>
      <label class="filter-field">
        <span>报修日期</span>
        <n-date-picker
          v-model:value="filters.dateRange"
          type="daterange"
          clearable
          style="width: 100%"
        />
      </label>
      <label class="filter-field">
        <span>关键字</span>
        <n-input
          v-model:value="filters.keyword"
          placeholder="任务单号 / 设备 / 故障描述"
          clearable
          @keyup.enter="query"
        />
      </label>
      <template #actions>
        <ColumnVisibilityPicker
          :value="visibleColumnKeys"
          :options="fieldOptions"
          storage-key="repair.report.visible-columns.v1"
          @update:value="visibleColumnKeys = $event"
        />
      </template>
      <template #buttons>
        <n-button v-if="canCreate" type="primary" @click="openCreate">报修登记</n-button>
        <n-button @click="resetFilters">重置</n-button>
        <n-button type="primary" @click="query">查询</n-button>
      </template>
    </FilterPanel>

    <DataTable
      storage-key="repair/repair-report"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(row: Repair) => row.id"
      :row-props="rowProps"
      :pagination="{ page, pageSize, total, pageSizes: pageSizeOptions }"
      @update:page="changePage"
      @update:page-size="changePageSize"
    />

    <RepairFormModal v-model:show="showForm" :repair="editingRepair" @saved="query" />
    <RepairHandleModal
      v-model:show="showHandle"
      :repair-id="handleRepairId"
      @saved="query"
      @edit="openEdit"
    />
  </div>
</template>
