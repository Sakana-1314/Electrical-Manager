<script setup lang="ts">
/**
 * 检修作业 · 接单页：全局待接单 / 维修中 / 待验收队列（需要 repair:read_all 才能进入）。
 *
 * - 默认筛选「待接单」，按报修时间正序（最早报修优先）；
 * - 持 repair:write_all 可在行内直接接单，或打开详情填写检修信息、完成检修；
 * - 只读用户（repair:read_all）能看队列但不能操作。
 */
import { computed, h, ref } from 'vue'
import { NButton, NTag, useDialog, useMessage, type DataTableColumns } from 'naive-ui'
import DataTable from '@/components/data/DataTable.vue'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import FilterPanel from '@/components/data/FilterPanel.vue'
import RepairHandleModal from '@/components/RepairHandleModal.vue'
import { repairApi } from '@/api/repairs'
import type { Repair } from '@/api/generated'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { usePagedTable } from '@/composables/usePagedTable'
import { useAuthStore } from '@/stores/auth'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import { formatShanghaiTime } from '@/utils/time'
import {
  repairFiltersFromQuery,
  repairQuery,
  repairStatusFilterOptions,
  repairStatusType,
  type RepairFilters,
  type RepairStatus,
} from '@/utils/repair'

const auth = useAuthStore()
const message = useMessage()
const dialog = useDialog()
const canWriteAll = computed(() => auth.can('repair:write_all'))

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
    repairApi.list({
      page: pager.page,
      page_size: pager.page_size,
      sort_asc: true,
      ...repairQuery(f),
    }),
  initialFilters: () => ({
    status: '待接单' as RepairStatus,
    organization_id: null,
    keyword: '',
    dateRange: null,
  }),
  rollbackEmptyPage: true,
  urlSync: {
    routeName: 'repair-accept',
    fromQuery: (r) => {
      const parsed = repairFiltersFromQuery(r.query)
      // URL 未指定状态时保持默认「待接单」，避免清空后变成全部状态。
      if (r.query.status === undefined) parsed.status = '待接单'
      return parsed
    },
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

const showHandle = ref(false)
const handleRepairId = ref<number | null>(null)
const rowClickGuard = createTableRowClickGuard()

function openHandle(row: Repair): void {
  handleRepairId.value = row.id
  showHandle.value = true
}

function confirmAccept(row: Repair): void {
  dialog.warning({
    draggable: true,
    title: '接单',
    content: `确认接下任务单「${row.order_no}」（${row.equipment_name}）吗？接单后检修负责人记为当前用户。`,
    positiveText: '接单',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await repairApi.accept(row.id, { version: row.version })
        message.success('已接单')
        await query()
      } catch (error) {
        message.error(error instanceof Error ? error.message : '接单失败')
        return false
      }
    },
  })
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
    key: 'accepted_at',
    label: '接修时间',
    column: {
      title: '接修时间',
      key: 'accepted_at',
      width: tableColumnWidths.datetime,
      render: (row) => (row.accepted_at ? formatShanghaiTime(row.accepted_at) : '—'),
    },
  },
  {
    key: 'action',
    label: '操作',
    column: {
      title: '操作',
      key: 'action',
      width: 90,
      render: (row) =>
        canWriteAll.value && row.status === '待接单'
          ? h(
              NButton,
              {
                size: 'small',
                type: 'primary',
                secondary: true,
                onClick: (event: MouseEvent) => {
                  event.stopPropagation()
                  confirmAccept(row)
                },
              },
              { default: () => '接单' },
            )
          : '—',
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
          placeholder="任务单号 / 设备 / 故障描述 / 人员"
          clearable
          @keyup.enter="query"
        />
      </label>
      <template #actions>
        <ColumnVisibilityPicker
          :value="visibleColumnKeys"
          :options="fieldOptions"
          storage-key="repair.accept.visible-columns.v1"
          @update:value="visibleColumnKeys = $event"
        />
      </template>
      <template #buttons>
        <n-button @click="resetFilters">重置</n-button>
        <n-button type="primary" @click="query">查询</n-button>
      </template>
    </FilterPanel>

    <DataTable
      storage-key="repair/repair-accept"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(row: Repair) => row.id"
      :row-props="rowProps"
      :pagination="{ page, pageSize, total, pageSizes: pageSizeOptions }"
      @update:page="changePage"
      @update:page-size="changePageSize"
    />

    <RepairHandleModal v-model:show="showHandle" :repair-id="handleRepairId" @saved="query" />
  </div>
</template>
