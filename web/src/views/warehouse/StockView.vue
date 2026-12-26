<script setup lang="ts">
import ResponsivePagination from '@/components/ResponsivePagination.vue'
import DataTable from '@/components/data/DataTable.vue'
import { h, onActivated, onDeactivated, ref, watch } from 'vue'
import { NButton, NTag, useMessage } from 'naive-ui'
import { useRoute, useRouter } from 'vue-router'
import { inventoryApi } from '@/api/inventory'
import type { InventoryBalance } from '@/api/generated'
import { useAuthStore } from '@/stores/auth'
import { formatShanghaiTime } from '@/utils/time'
import { createTableRowClickGuard } from '@/utils/tableRowNavigation'
import FilterExpandButton from '@/components/FilterExpandButton.vue'
import StockMaterialFormModal from '@/components/StockMaterialFormModal.vue'
import { usePagedTable } from '@/composables/usePagedTable'
import { routeQueryString } from '@/utils/routeQuery'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const message = useMessage()
const rowClickGuard = createTableRowClickGuard()
const filterExpanded = ref(false)

// 物资详情弹窗（原 /warehouse/materials/:id 详情页）
const showMaterial = ref(false)
const detailMaterialId = ref<number | null>(null)

async function openMaterial(id: number) {
  detailMaterialId.value = id
  showMaterial.value = true
  if (routeQueryString(route.query.detail) !== String(id)) {
    await router.replace({ query: { ...route.query, detail: String(id) } })
  }
}

async function closeMaterial() {
  showMaterial.value = false
  detailMaterialId.value = null
  if (routeQueryString(route.query.detail)) {
    await router.replace({ query: { ...route.query, detail: undefined } })
  }
}

function onMaterialShow(value: boolean) {
  showMaterial.value = value
  if (!value) void closeMaterial()
}

/**
 * 当前标签页实例是否仍处于激活状态：标签页关闭 / 被淘汰后旧缓存键的实例不会立即卸载，
 * 其路由 watcher 仍会响应全局导航；不判断激活状态会跟着新实例再开一份弹窗。
 */
const pageActive = ref(true)
let wasDeactivated = false
onDeactivated(() => {
  pageActive.value = false
  wasDeactivated = true
  // 弹窗 teleport 到 body，停用不会自动隐藏：收起本地状态，重新激活时按 URL 的 ?detail= 恢复
  if (showMaterial.value) {
    showMaterial.value = false
    detailMaterialId.value = null
  }
})

function syncDetailFromRoute() {
  if (route.name !== 'stock') return
  const id = Number(routeQueryString(route.query.detail))
  if (!Number.isInteger(id) || id <= 0) return
  if (showMaterial.value && detailMaterialId.value === id) return
  void openMaterial(id)
}

onActivated(() => {
  pageActive.value = true
  if (!wasDeactivated) return
  wasDeactivated = false
  syncDetailFromRoute()
})

// URL → 弹窗的唯一入口：用 watch 而不是 onMounted，同页导航也能生效
watch(
  () => routeQueryString(route.query.detail),
  () => {
    if (!pageActive.value) return
    syncDetailFromRoute()
  },
  { immediate: true },
)
type StockFilters = {
  keyword: string
  low_stock: boolean | null
  min_qty: string
  max_qty: string
}
const {
  items,
  total,
  page,
  pageSize,
  loading,
  filters,
  load,
  query,
  changePage,
  changePageSize,
  resetFilters,
} = usePagedTable<InventoryBalance, StockFilters>({
  fetch: (f, pager) => {
    // 低库存筛选动态切换 API（lowStock 只返回低库存物资）
    const api = f.low_stock ? inventoryApi.lowStock : inventoryApi.balances
    return api({
      page: pager.page,
      page_size: pager.page_size,
      keyword: f.keyword || undefined,
      min_qty: f.min_qty || undefined,
      max_qty: f.max_qty || undefined,
    })
  },
  initialFilters: () => ({ keyword: '', low_stock: null, min_qty: '', max_qty: '' }),
  onError: (error) => message.error(error instanceof Error ? error.message : '库存查询失败'),
  urlSync: {
    routeName: 'stock',
    fromQuery: (route) => ({
      keyword: String(route.query.keyword || ''),
      low_stock: route.query.low_stock === 'true' ? true : null,
      min_qty: String(route.query.min_qty || ''),
      max_qty: String(route.query.max_qty || ''),
    }),
    toQuery: (f) => ({
      keyword: f.keyword || undefined,
      low_stock: f.low_stock === true ? 'true' : undefined,
      min_qty: f.min_qty || undefined,
      max_qty: f.max_qty || undefined,
    }),
    // 详情弹窗的 id 不属于筛选状态，翻页/筛选时都必须留在 URL 里
    preservedQueryKeys: ['detail'],
  },
})
const columns = preventTableColumnCompression<InventoryBalance>([
  {
    title: '物资名称',
    key: 'name',
    width: tableColumnWidths.material,
    render: (r) =>
      h('div', [
        h('strong', r.alias ? `${r.name}（${r.alias}）` : r.name),
        h('div', { class: 'muted' }, r.model_spec),
      ]),
  },
  { title: '计量单位', key: 'unit_name', width: tableColumnWidths.unit },
  { title: '当前库存', key: 'current_qty', width: tableColumnWidths.quantity },
  {
    title: '预警状态',
    key: 'is_low_stock',
    width: tableColumnWidths.status,
    render: (r) =>
      r.is_low_stock
        ? h(NTag, { type: 'error', size: 'small' }, { default: () => '低库存' })
        : h(NTag, { size: 'small' }, { default: () => '正常' }),
  },
  {
    title: '更新时间',
    key: 'updated_at',
    width: tableColumnWidths.datetime,
    render: (r) => formatShanghaiTime(r.updated_at),
  },
  {
    title: '操作',
    key: 'actions',
    width: 300,
    render: (r) =>
      h('div', { class: 'action-row' }, [
        h(
          NButton,
          {
            size: 'small',
            onClick: () => void openMaterial(r.stock_material_id),
          },
          { default: () => '详情' },
        ),
        ...(auth.can('warehouse:write')
          ? [
              h(
                NButton,
                {
                  size: 'small',
                  onClick: () =>
                    router.push({
                      name: 'inbound',
                      query: { material_id: r.stock_material_id },
                    }),
                },
                { default: () => '入库' },
              ),
              h(
                NButton,
                {
                  size: 'small',
                  type: 'primary',
                  onClick: () =>
                    router.push({ name: 'outbound', query: { material_id: r.stock_material_id } }),
                },
                { default: () => '出库' },
              ),
            ]
          : []),
      ]),
  },
])
function rowProps(row: InventoryBalance) {
  return {
    style: 'cursor: pointer',
    onMousedown: rowClickGuard.onMouseDown,
    onClick: (event: MouseEvent) => {
      if (!rowClickGuard.shouldIgnore(event)) void openMaterial(row.stock_material_id)
    },
  }
}
</script>

<template>
  <div class="page">
    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <div class="filter-grid" :class="{ 'is-collapsed': !filterExpanded }">
          <label class="filter-field">
            <span>名称、别名或型号规格</span>
            <n-input
              v-model:value="filters.keyword"
              clearable
              placeholder="输入物资名称、别名或型号规格"
              @keyup.enter="query"
            />
          </label>
          <label class="filter-field">
            <span>库存下限</span>
            <n-input v-model:value="filters.min_qty" clearable placeholder="输入库存下限" />
          </label>
          <label class="filter-field">
            <span>库存上限</span>
            <n-input v-model:value="filters.max_qty" clearable placeholder="输入库存上限" />
          </label>
          <label class="filter-field">
            <span>预警状态</span>
            <n-select
              v-model:value="filters.low_stock"
              clearable
              :options="[
                { label: '仅低库存', value: true },
                { label: '全部库存', value: false },
              ]"
              placeholder="选择预警状态"
            />
          </label>
        </div>
        <div class="filter-extras-actions">
          <div class="filter-actions">
            <FilterExpandButton v-model:expanded="filterExpanded" />
            <div class="filter-action-buttons">
              <n-button @click="resetFilters">重置</n-button>
              <n-button type="primary" :loading="loading" @click="query">查询</n-button>
            </div>
          </div>
        </div>
      </div>
    </n-card>
    <n-card class="data-card" :bordered="false"
      ><DataTable
        embedded
        storage-key="warehouse/stock"
        :columns="columns"
        :data="items"
        :loading="loading"
        :row-props="rowProps"
        :row-number-offset="(page - 1) * pageSize"
        :row-key="(r: InventoryBalance) => r.stock_material_id" />
      <div class="pagination-bar">
        <ResponsivePagination
          v-model:page="page"
          v-model:page-size="pageSize"
          :item-count="total"
          :page-sizes="[10, 20, 50, 100, 200]"
          show-size-picker
          @update:page="changePage"
          @update:page-size="changePageSize"
        /></div
    ></n-card>
    <StockMaterialFormModal
      :show="showMaterial"
      :material-id="detailMaterialId"
      @update:show="onMaterialShow"
      @saved="load"
    />
  </div>
</template>
