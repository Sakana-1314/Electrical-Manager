<script setup lang="ts">
/**
 * 检修作业 · 统计页：日常检修记录台账的全量明细（列与车间 Excel 模板逐列对应）。
 *
 * - 顶部 5 个概览：待接单 / 维修中 / 待验收 / 本月报修 / 本月关闭；
 * - 明细表默认展示模板全部列 + 报修 / 完工图片两列，可用列显隐收起；
 * - 筛选：报修日期、报修单位、任务单状态、关键字；行点击打开只读详情。
 */
import { computed, h, onMounted, ref } from 'vue'
import { NTag, type DataTableColumns } from 'naive-ui'
import DataTable from '@/components/data/DataTable.vue'
import ColumnVisibilityPicker from '@/components/ColumnVisibilityPicker.vue'
import FilterPanel from '@/components/data/FilterPanel.vue'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import RepairHandleModal from '@/components/RepairHandleModal.vue'
import { repairApi } from '@/api/repairs'
import type { Organization, Repair, RepairStats } from '@/api/generated'
import { organizationApi } from '@/api/organizations'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { usePagedTable } from '@/composables/usePagedTable'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import { formatShanghaiTime } from '@/utils/time'
import { buildOrganizationOptions } from '@/utils/organization'
import {
  initialRepairFilters,
  repairFiltersFromQuery,
  repairQuery,
  repairReportDate,
  repairReportTime,
  repairStatusFilterOptions,
  repairStatusType,
  type RepairFilters,
} from '@/utils/repair'

const stats = ref<RepairStats | null>(null)
const organizations = ref<Organization[]>([])
const organizationOptions = computed(() => buildOrganizationOptions(organizations.value))

onMounted(async () => {
  try {
    stats.value = await repairApi.stats()
  } catch {
    stats.value = null
  }
  try {
    organizations.value = await organizationApi.list()
  } catch {
    organizations.value = []
  }
})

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
    repairApi.list({ page: pager.page, page_size: pager.page_size, ...repairQuery(f) }),
  initialFilters: initialRepairFilters,
  rollbackEmptyPage: true,
  urlSync: {
    routeName: 'repair-stats',
    fromQuery: (r) => repairFiltersFromQuery(r.query),
    toQuery: (f) => repairQuery(f),
  },
})

const filterExpanded = ref(false)
const activeFilterCount = computed(() => {
  let count = 0
  if (filters.status) count++
  if (filters.organization_id) count++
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

function text(value: string | null | undefined): string {
  return value && value.trim() ? value : '—'
}

function check(value: boolean): string {
  return value ? '✓' : '—'
}

const metrics = computed(() => [
  { label: '待接单', value: stats.value?.pending ?? 0, tone: 'warning' },
  { label: '维修中', value: stats.value?.processing ?? 0, tone: 'info' },
  { label: '待验收', value: stats.value?.pending_acceptance ?? 0, tone: 'warning' },
  { label: '本月报修', value: stats.value?.month_reported ?? 0, tone: 'default' },
  { label: '本月关闭', value: stats.value?.month_closed ?? 0, tone: 'success' },
])

/** 模板列（与《日常检修记录台账》表头顺序一致）。 */
const allColumns: { key: string; label: string; column: DataTableColumns<Repair>[number] }[] = [
  {
    key: 'order_no',
    label: '任务单号',
    column: { title: '任务单号', key: 'order_no', width: 140 },
  },
  {
    key: 'sub_item_no',
    label: '子项号',
    column: {
      title: '子项号',
      key: 'sub_item_no',
      width: 100,
      render: (row) => text(row.sub_item_no),
    },
  },
  {
    key: 'sub_item_name',
    label: '子项名称',
    column: {
      title: '子项名称',
      key: 'sub_item_name',
      width: 120,
      render: (row) => text(row.sub_item_name),
    },
  },
  {
    key: 'equipment_no',
    label: '设备位号',
    column: {
      title: '设备位号',
      key: 'equipment_no',
      width: 110,
      render: (row) => text(row.equipment_no),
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
    key: 'organization_name',
    label: '报修车间',
    column: {
      title: '报修车间',
      key: 'organization_name',
      width: 120,
      ellipsis: { tooltip: true },
    },
  },
  {
    key: 'reporter_name',
    label: '报修人',
    column: { title: '报修人', key: 'reporter_name', width: 100 },
  },
  {
    key: 'reporter_phone',
    label: '报修人电话',
    column: {
      title: '报修人电话',
      key: 'reporter_phone',
      width: 120,
      render: (row) => text(row.reporter_phone),
    },
  },
  {
    key: 'report_department',
    label: '报送部门',
    column: {
      title: '报送部门',
      key: 'report_department',
      width: 120,
      render: (row) => text(row.report_department),
    },
  },
  {
    key: 'reported_date',
    label: '报修日期',
    column: {
      title: '报修日期',
      key: 'reported_date',
      width: tableColumnWidths.date,
      render: (row) => repairReportDate(row.reported_at),
    },
  },
  {
    key: 'reported_time',
    label: '报修时间',
    column: {
      title: '报修时间',
      key: 'reported_time',
      width: 100,
      render: (row) => repairReportTime(row.reported_at),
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
    key: 'risk_control',
    label: '风险源及控制措施',
    column: {
      title: '风险源及控制措施',
      key: 'risk_control',
      minWidth: tableColumnWidths.text,
      ellipsis: { tooltip: true },
      render: (row) => text(row.risk_control),
    },
  },
  {
    key: 'maintenance_department',
    label: '检修部门',
    column: {
      title: '检修部门',
      key: 'maintenance_department',
      width: 120,
      render: (row) => text(row.maintenance_department),
    },
  },
  {
    key: 'maintenance_workshop',
    label: '检修车间',
    column: {
      title: '检修车间',
      key: 'maintenance_workshop',
      width: 110,
      render: (row) => text(row.maintenance_workshop),
    },
  },
  {
    key: 'maintenance_leader_name',
    label: '检修负责人',
    column: {
      title: '检修负责人',
      key: 'maintenance_leader_name',
      width: 110,
      render: (row) => text(row.maintenance_leader_name),
    },
  },
  {
    key: 'maintenance_leader_phone',
    label: '检修负责人电话',
    column: {
      title: '检修负责人电话',
      key: 'maintenance_leader_phone',
      width: 130,
      render: (row) => text(row.maintenance_leader_phone),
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
    key: 'maintenance_participants',
    label: '参与维修人员',
    column: {
      title: '参与维修人员',
      key: 'maintenance_participants',
      minWidth: 140,
      ellipsis: { tooltip: true },
      render: (row) => text(row.maintenance_participants),
    },
  },
  {
    key: 'workshop_support',
    label: '车间配合人员',
    column: {
      title: '车间配合人员',
      key: 'workshop_support',
      minWidth: 120,
      ellipsis: { tooltip: true },
      render: (row) => text(row.workshop_support),
    },
  },
  {
    key: 'fault_phenomenon',
    label: '故障现象',
    column: {
      title: '故障现象',
      key: 'fault_phenomenon',
      minWidth: tableColumnWidths.text,
      ellipsis: { tooltip: true },
      render: (row) => text(row.fault_phenomenon),
    },
  },
  {
    key: 'fault_cause',
    label: '故障原因',
    column: {
      title: '故障原因',
      key: 'fault_cause',
      minWidth: tableColumnWidths.text,
      ellipsis: { tooltip: true },
      render: (row) => text(row.fault_cause),
    },
  },
  {
    key: 'handling_method',
    label: '处理办法',
    column: {
      title: '处理办法',
      key: 'handling_method',
      minWidth: tableColumnWidths.text,
      ellipsis: { tooltip: true },
      render: (row) => text(row.handling_method),
    },
  },
  {
    key: 'maintenance_result',
    label: '检修结果',
    column: {
      title: '检修结果',
      key: 'maintenance_result',
      minWidth: 140,
      ellipsis: { tooltip: true },
      render: (row) => text(row.maintenance_result),
    },
  },
  {
    key: 'fault_category',
    label: '故障分类',
    column: {
      title: '故障分类',
      key: 'fault_category',
      width: 110,
      render: (row) => text(row.fault_category),
    },
  },
  {
    key: 'personnel_evacuated',
    label: '人员撤离',
    column: {
      title: '人员撤离',
      key: 'personnel_evacuated',
      width: 90,
      render: (row) => check(row.personnel_evacuated),
    },
  },
  {
    key: 'materials_checked',
    label: '材料清点',
    column: {
      title: '材料清点',
      key: 'materials_checked',
      width: 90,
      render: (row) => check(row.materials_checked),
    },
  },
  {
    key: 'temporary_facilities_removed',
    label: '临时设施拆除',
    column: {
      title: '临时设施拆除',
      key: 'temporary_facilities_removed',
      width: 110,
      render: (row) => check(row.temporary_facilities_removed),
    },
  },
  {
    key: 'site_cleaned',
    label: '清理现场',
    column: {
      title: '清理现场',
      key: 'site_cleaned',
      width: 90,
      render: (row) => check(row.site_cleaned),
    },
  },
  {
    key: 'trial_run',
    label: '试车',
    column: { title: '试车', key: 'trial_run', width: 80, render: (row) => check(row.trial_run) },
  },
  {
    key: 'delivered',
    label: '交付使用',
    column: {
      title: '交付使用',
      key: 'delivered',
      width: 90,
      render: (row) => check(row.delivered),
    },
  },
  {
    key: 'leader_signature',
    label: '检修负责人签字',
    column: {
      title: '检修负责人签字',
      key: 'leader_signature',
      width: 130,
      render: (row) => text(row.leader_signature),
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
  {
    key: 'acceptance_result',
    label: '验收结果',
    column: {
      title: '验收结果',
      key: 'acceptance_result',
      minWidth: 130,
      ellipsis: { tooltip: true },
      render: (row) => text(row.acceptance_result),
    },
  },
  {
    key: 'service_quality',
    label: '服务质量',
    column: {
      title: '服务质量',
      key: 'service_quality',
      width: 110,
      render: (row) => text(row.service_quality),
    },
  },
  {
    key: 'acceptor_signature',
    label: '验收人签字',
    column: {
      title: '验收人签字',
      key: 'acceptor_signature',
      width: 110,
      render: (row) => text(row.acceptor_signature),
    },
  },
  {
    key: 'verified_at',
    label: '验收时间',
    column: {
      title: '验收时间',
      key: 'verified_at',
      width: tableColumnWidths.datetime,
      render: (row) => (row.verified_at ? formatShanghaiTime(row.verified_at) : '—'),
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
    key: 'report_images',
    label: '报修图片',
    column: {
      title: '报修图片',
      key: 'report_images',
      width: 120,
      render: (row) => h(ImageThumbnails, { images: row.report_images }),
    },
  },
  {
    key: 'completion_images',
    label: '完工图片',
    column: {
      title: '完工图片',
      key: 'completion_images',
      width: 120,
      render: (row) => h(ImageThumbnails, { images: row.completion_images }),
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
    <div class="repair-metrics">
      <div
        v-for="metric in metrics"
        :key="metric.label"
        class="repair-metric"
        :class="`repair-metric--${metric.tone}`"
      >
        <span class="repair-metric__label">{{ metric.label }}</span>
        <strong class="repair-metric__value">{{ metric.value }}</strong>
      </div>
    </div>

    <FilterPanel v-model:expanded="filterExpanded" :active-count="activeFilterCount">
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
        <span>报修单位</span>
        <pinyin-tree-select
          v-model:value="filters.organization_id"
          filterable
          clearable
          placeholder="不限"
          :options="organizationOptions"
        />
      </label>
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
        <span>关键字</span>
        <n-input
          v-model:value="filters.keyword"
          placeholder="任务单号 / 设备 / 故障 / 人员"
          clearable
          @keyup.enter="query"
        />
      </label>
      <template #actions>
        <ColumnVisibilityPicker
          :value="visibleColumnKeys"
          :options="fieldOptions"
          storage-key="repair.stats.visible-columns.v1"
          @update:value="visibleColumnKeys = $event"
        />
      </template>
      <template #buttons>
        <n-button @click="resetFilters">重置</n-button>
        <n-button type="primary" @click="query">查询</n-button>
      </template>
    </FilterPanel>

    <DataTable
      storage-key="repair/repair-stats"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(row: Repair) => row.id"
      :row-props="rowProps"
      :pagination="{ page, pageSize, total, pageSizes: pageSizeOptions }"
      @update:page="changePage"
      @update:page-size="changePageSize"
    />

    <RepairHandleModal v-model:show="showHandle" :repair-id="handleRepairId" />
  </div>
</template>

<style scoped>
.repair-metrics {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: var(--list-inline-gap);
}
.repair-metric {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: var(--list-card-padding, 14px 16px);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card, 14px);
  background: var(--color-card, #fff);
}
.repair-metric__label {
  color: var(--color-text-muted);
  font-size: var(--list-caption-size);
  line-height: var(--list-caption-line-height);
}
.repair-metric__value {
  color: var(--color-text-strong);
  font-size: 22px;
  line-height: 1.2;
}
.repair-metric--warning .repair-metric__value {
  color: var(--color-warning);
}
.repair-metric--info .repair-metric__value {
  color: var(--color-primary);
}
.repair-metric--success .repair-metric__value {
  color: var(--color-success);
}
@media (max-width: 768px) {
  .repair-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
