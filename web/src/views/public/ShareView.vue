<script setup lang="ts">
import PersistentDataTable from '@/components/PersistentDataTable.vue'
import { computed, h, onMounted, ref, type VNodeChild } from 'vue'
import { useRoute } from 'vue-router'
import { NTag, type DataTableColumns } from 'naive-ui'
import type { FileObject, SharePublicView } from '@/api/generated'
import { shareApi } from '@/api/share'
import { AppError } from '@/api/client'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import LoadingMask from '@/components/LoadingMask.vue'
import ShareImageExportDialog from '@/components/ShareImageExportDialog.vue'
import { defaultShareColumnKeys } from '@/constants/shareColumns'
import { formatDate, formatShanghaiTime } from '@/utils/time'

const route = useRoute()

const loading = ref(true)
const error = ref('')
const data = ref<SharePublicView | null>(null)
const showImageExport = ref(false)
const token = computed(() => String(route.params.token ?? ''))

const isRecord = computed(() => data.value?.share_type === 'purchase_record')
const isLedger = computed(() => data.value?.share_type === 'ledger_item')
const shareType = computed(() => data.value?.share_type ?? 'purchase_plan')
const title = computed(
  () =>
    ({ purchase_plan: '申购计划', purchase_record: '申购记录', ledger_item: '台账' })[
      shareType.value
    ] ?? '分享',
)
const createdLabel = computed(() => (data.value ? formatShanghaiTime(data.value.created_at) : '—'))

/** 匿名分享行：列配置时为仅含所选列（+行身份键）的字典。 */
type ShareRow = Record<string, unknown>

function renderStatus(value: unknown) {
  const status = value == null ? '' : String(value)
  const typeMap: Record<string, 'success' | 'warning' | 'info' | 'default'> = {
    正常: 'success',
    已申购: 'info',
    暂不申购: 'warning',
    已归档: 'default',
  }
  return h(
    NTag,
    { size: 'small', bordered: false, round: true, type: typeMap[status] ?? 'default' },
    { default: () => status },
  )
}

const renderName = (value: unknown) => h('span', { class: 'cell-name' }, String(value ?? ''))

const renderTags = (value: unknown) => {
  const tags = Array.isArray(value) ? value.map((tag) => String(tag)) : []
  if (!tags.length) return '—'
  return h(
    'div',
    { style: 'display:flex;flex-wrap:wrap;gap:4px' },
    tags.map((tag) =>
      h(NTag, { size: 'small', bordered: false, type: 'info' }, { default: () => tag }),
    ),
  )
}

const renderQuantity = (value: unknown, unit: unknown) => {
  if (value == null || value === '') return '—'
  return `${value}${unit ?? ''}`
}

interface ShareColumnDef {
  key: string
  title: string
  width: number
  align?: 'left' | 'right'
  ellipsis?: { tooltip: true }
  render?: (row: ShareRow) => VNodeChild
}

const planColumnDefs: ShareColumnDef[] = [
  {
    key: 'plan_date',
    title: '需求日期',
    width: 110,
    render: (row) => formatDate(String(row.plan_date)),
  },
  {
    key: 'material_code',
    title: '物料编码',
    width: 130,
    render: (row) => String(row.material_code ?? '—'),
  },
  { key: 'category', title: '类别', width: 100, render: (row) => String(row.category ?? '—') },
  { key: 'urgency', title: '紧急程度', width: 90, render: (row) => String(row.urgency ?? '') },
  {
    key: 'demand_department',
    title: '需求部门',
    width: 150,
    ellipsis: { tooltip: true },
    render: (row) => String(row.demand_department ?? ''),
  },
  { key: 'name', title: '名称', width: 170, render: (row) => renderName(row.name) },
  {
    key: 'model_spec',
    title: '型号规格',
    width: 190,
    ellipsis: { tooltip: true },
    render: (row) => String(row.model_spec ?? ''),
  },
  {
    key: 'planned_qty',
    title: '数量',
    width: 110,
    align: 'right',
    render: (row) => renderQuantity(row.planned_qty, row.unit_name),
  },
  {
    key: 'actual_demand_person',
    title: '提报员工',
    width: 120,
    ellipsis: { tooltip: true },
    render: (row) => String(row.actual_demand_person ?? ''),
  },
  {
    key: 'purchase_responsible',
    title: '实际需求人',
    width: 120,
    ellipsis: { tooltip: true },
    render: (row) => String(row.purchase_responsible ?? ''),
  },
  { key: 'subitem_no', title: '子项号', width: 90, render: (row) => String(row.subitem_no ?? '—') },
  {
    key: 'usage',
    title: '用途',
    width: 210,
    ellipsis: { tooltip: true },
    render: (row) => String(row.usage ?? ''),
  },
  { key: 'status', title: '状态', width: 100, render: (row) => renderStatus(row.status) },
  {
    key: 'images',
    title: '图片',
    width: 150,
    render: (row) => h(ImageThumbnails, { images: (row.images ?? []) as FileObject[] }),
  },
]

const recordColumnDefs: ShareColumnDef[] = [
  {
    key: 'plan_date',
    title: '需求日期',
    width: 110,
    render: (row) => formatDate(String(row.plan_date)),
  },
  {
    key: 'purchase_order_no',
    title: '申购单号',
    width: 140,
    render: (row) => String(row.purchase_order_no ?? '—'),
  },
  { key: 'trace_no', title: '追溯号', width: 130, render: (row) => String(row.trace_no ?? '—') },
  { key: 'category', title: '类别', width: 100, render: (row) => String(row.category ?? '—') },
  {
    key: 'demand_department',
    title: '需求部门',
    width: 150,
    ellipsis: { tooltip: true },
    render: (row) => String(row.demand_department ?? ''),
  },
  {
    key: 'material_name',
    title: '物资名称',
    width: 180,
    render: (row) => renderName(row.material_name),
  },
  {
    key: 'model_spec',
    title: '型号规格',
    width: 190,
    ellipsis: { tooltip: true },
    render: (row) => String(row.model_spec ?? ''),
  },
  {
    key: 'purchase_qty',
    title: '申购数量',
    width: 110,
    align: 'right',
    render: (row) => renderQuantity(row.purchase_qty, row.unit_name),
  },
  {
    key: 'actual_demand_person',
    title: '提报员工',
    width: 120,
    ellipsis: { tooltip: true },
    render: (row) => String(row.actual_demand_person ?? ''),
  },
  {
    key: 'purchase_responsible',
    title: '实际需求人',
    width: 120,
    ellipsis: { tooltip: true },
    render: (row) => String(row.purchase_responsible ?? ''),
  },
  {
    key: 'salesperson',
    title: '业务员',
    width: 100,
    render: (row) => String(row.salesperson ?? '—'),
  },
  { key: 'subitem_no', title: '子项号', width: 90, render: (row) => String(row.subitem_no ?? '—') },
  {
    key: 'usage',
    title: '用途',
    width: 210,
    ellipsis: { tooltip: true },
    render: (row) => String(row.usage ?? ''),
  },
  { key: 'status', title: '状态', width: 100, render: (row) => renderStatus(row.status) },
  {
    key: 'images',
    title: '图片',
    width: 150,
    render: (row) => h(ImageThumbnails, { images: (row.images ?? []) as FileObject[] }),
  },
]

const ledgerColumnDefs: ShareColumnDef[] = [
  { key: 'subitem_no', title: '子项号', width: 90, render: (row) => String(row.subitem_no ?? '—') },
  { key: 'name', title: '名称', width: 170, render: (row) => renderName(row.name) },
  {
    key: 'model_spec',
    title: '型号',
    width: 190,
    ellipsis: { tooltip: true },
    render: (row) => String(row.model_spec ?? ''),
  },
  {
    key: 'parent',
    title: '所属台账',
    width: 170,
    ellipsis: { tooltip: true },
    render: (row) => String(row.parent ?? '—'),
  },
  {
    key: 'quantity',
    title: '数量',
    width: 110,
    align: 'right',
    render: (row) => renderQuantity(row.quantity, row.unit_name),
  },
  {
    key: 'usage',
    title: '用途',
    width: 210,
    ellipsis: { tooltip: true },
    render: (row) => String(row.usage ?? ''),
  },
  {
    key: 'maker',
    title: '制作人',
    width: 110,
    ellipsis: { tooltip: true },
    render: (row) => String(row.maker ?? '—'),
  },
  {
    key: 'reviewer',
    title: '审核人',
    width: 110,
    ellipsis: { tooltip: true },
    render: (row) => String(row.reviewer ?? '—'),
  },
  {
    key: 'remark',
    title: '备注',
    width: 220,
    ellipsis: { tooltip: true },
    render: (row) => String(row.remark ?? ''),
  },
  { key: 'tags', title: '标签', width: 240, render: (row) => renderTags(row.tags) },
  {
    key: 'images',
    title: '图片',
    width: 150,
    render: (row) => h(ImageThumbnails, { images: (row.images ?? []) as FileObject[] }),
  },
]

const columnDefs = computed<ShareColumnDef[]>(() => {
  if (isLedger.value) return ledgerColumnDefs
  return isRecord.value ? recordColumnDefs : planColumnDefs
})

/** 展示列：配置了 columns 且非空时按配置过滤注册表，否则用默认展示列（全部列去掉「状态」）。 */
const visibleKeys = computed<string[]>(() => {
  const all = columnDefs.value.map((def) => def.key)
  const configured = data.value?.columns
  if (!configured || configured.length === 0) {
    const defaults = new Set(defaultShareColumnKeys(shareType.value))
    return all.filter((key) => defaults.has(key))
  }
  return all.filter((key) => configured.includes(key))
})

const columns = computed<DataTableColumns<ShareRow>>(() =>
  visibleKeys.value.map((key) => {
    const def = columnDefs.value.find((item) => item.key === key)
    if (!def) return { title: key, key, width: 150 }
    return {
      title: def.title,
      key: def.key,
      width: def.width,
      align: def.align,
      ellipsis: def.ellipsis,
      render: def.render,
    }
  }),
)

const rows = computed<ShareRow[]>(() => (data.value?.items ?? []) as ShareRow[])

const scrollX = computed(() =>
  columns.value.reduce((total, column) => {
    const width = Number(column.width ?? column.minWidth ?? 150)
    return total + (Number.isFinite(width) ? width : 150)
  }, 0),
)

const rowKey = (row: ShareRow) => String(isRecord.value ? row.line_id : row.id)

onMounted(async () => {
  if (!token.value) {
    error.value = '分享链接无效'
    loading.value = false
    return
  }
  try {
    data.value = await shareApi.getShare(token.value)
  } catch (err) {
    error.value = err instanceof AppError ? err.message : '链接不存在或已失效'
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="share-page">
    <div class="share-shell">
      <header class="share-header">
        <div class="share-header-main">
          <div class="share-title-row">
            <h1 class="share-title">{{ title }}</h1>
            <span class="share-title-suffix">分享</span>
          </div>
          <p v-if="data" class="share-meta">
            共 {{ data.item_count }} 条 · 分享时间 {{ createdLabel }}
          </p>
        </div>
        <n-button
          size="small"
          type="primary"
          secondary
          :disabled="!data"
          @click="showImageExport = true"
        >
          导出图片
        </n-button>
      </header>

      <section class="share-table-card">
        <LoadingMask :show="loading" text="加载中…" />
        <div v-if="error" class="share-error">
          <n-result status="error" title="无法查看分享" :description="error">
            <template #footer>
              <span class="share-error-hint">链接可能已过期，或已被分享人撤回。</span>
            </template>
          </n-result>
        </div>
        <PersistentDataTable
          v-else-if="data"
          storage-key="public/share"
          :bordered="false"
          :columns="columns"
          :data="rows"
          :row-key="rowKey"
          :scroll-x="scrollX"
          striped
          size="small"
          class="share-table"
        />
      </section>
    </div>
    <ShareImageExportDialog v-model:show="showImageExport" :token="token" :view="data" />
  </div>
</template>

<style scoped>
.share-page {
  min-height: 100vh;
  box-sizing: border-box;
  background: var(--color-bg);
  display: flex;
  flex-direction: column;
}

.share-shell {
  width: 100%;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.share-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 18px 28px 14px;
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-surface);
}

.share-header-main {
  min-width: 0;
}

.share-title-row {
  display: flex;
  align-items: baseline;
  gap: 6px;
}

.share-title {
  margin: 0;
  font-size: 22px;
  color: var(--color-text-strong);
  font-weight: 700;
}

.share-title-suffix {
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 400;
}

.share-meta {
  margin: 8px 0 0;
  color: var(--color-text-muted);
  font-size: 13px;
}

.share-table-card {
  flex: 1;
  min-width: 0;
  padding: 14px 28px 20px;
  background: var(--color-surface);
  /* 作为局部加载遮罩（LoadingMask）的定位上下文 */
  position: relative;
}

.share-table {
  font-size: 13px;
}

.share-table :deep(.n-data-table-th) {
  background: var(--color-bg);
  color: var(--color-table-header-text);
  font-weight: 600;
}

.share-table :deep(.n-data-table-tr:hover) {
  background: var(--color-table-row-hover);
}

.cell-name {
  font-weight: 600;
  color: var(--color-text-strong);
}

.share-error {
  padding: 24px 0;
}

.share-error-hint {
  color: var(--color-text-muted);
  font-size: 13px;
}

@media (max-width: 640px) {
  .share-header {
    padding: 14px 16px 12px;
  }

  .share-table-card {
    padding: 10px 12px 14px;
  }

  .share-title {
    font-size: 18px;
  }
}
</style>
