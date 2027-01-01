<script setup lang="ts">
import { computed, h } from 'vue'
import { NCheckbox, NSkeleton } from 'naive-ui'
import type { DataTableColumns, DataTableRowData } from 'naive-ui'
import { buildMobileCards } from '@/utils/mobileCards'

/**
 * 移动端「表格 → 卡片」渲染：与桌面表格共用同一份 columns / data / row-key / row-props。
 * 由 `PersistentDataTable` 在 ≤768px 时挂载，页面不需要改。
 *
 * 单元格内容是列定义的 `render` 结果（VNode / 字符串 / 数字），统一用函数式组件包一层渲染，
 * 避免把 VNode 塞进插值里被转成 `[object Object]`。
 */
const props = defineProps<{
  columns: DataTableColumns<DataTableRowData>
  data: DataTableRowData[]
  rowKey?: (row: DataTableRowData) => string | number
  rowProps?: (row: DataTableRowData) => Record<string, unknown>
  /** 紧凑模式：减小卡片内边距与字段间距。 */
  density?: 'comfortable' | 'compact'
  /** 是否显示多选复选框；与桌面表格的选择列保持同一份选中集合。 */
  selectable?: boolean
  checkedKeys?: Array<string | number>
  onToggleCheck?: (key: string | number, checked: boolean) => void
  /** 加载中：无数据时用骨架卡片占位，已有数据时压暗并禁用点击（对齐桌面表格 loading 表现）。 */
  loading?: boolean
}>()

const cards = computed(() => buildMobileCards(props.columns, props.data, props.rowKey))
const checkedSet = computed(() => new Set(props.checkedKeys ?? []))

function isChecked(key: string | number): boolean {
  return checkedSet.value.has(key)
}

function toggleCheck(key: string | number, checked: boolean) {
  props.onToggleCheck?.(key, checked)
}

/** 单元格 / 操作按钮内容 → 可直接挂载的组件。 */
function cellComponent(value: unknown) {
  return () =>
    typeof value === 'string' || typeof value === 'number'
      ? String(value)
      : h('span', null, [value as never])
}

/** 卡片与行一一对应：点击行为沿用页面传给表格的 row-props（整行可点）。 */
function onCardClick(index: number, event: MouseEvent) {
  const row = props.data[index]
  if (!row) return
  const handler = props.rowProps?.(row)?.onClick
  if (typeof handler === 'function') (handler as (e: MouseEvent) => void)(event)
}

/** 行内样式（页面用 row-props 传 `cursor: pointer` 这类）沿用，其它属性不逐项复制。 */
function cardStyle(index: number) {
  const style = props.rowProps?.(props.data[index] ?? {})?.style
  return typeof style === 'string' ? style : undefined
}
</script>

<template>
  <div
    class="mobile-table-cards"
    :class="{ 'is-compact': density === 'compact', 'is-loading': loading && cards.length > 0 }"
    :aria-busy="loading || undefined"
  >
    <template v-if="loading && !cards.length">
      <div
        v-for="index in 3"
        :key="index"
        class="mobile-card mobile-card-skeleton"
        aria-hidden="true"
      >
        <n-skeleton :width="'52%'" :height="15" />
        <div class="mobile-card-fields">
          <div class="mobile-card-field">
            <n-skeleton :width="56" :height="12" />
            <n-skeleton :width="'62%'" :height="12" />
          </div>
          <div class="mobile-card-field">
            <n-skeleton :width="44" :height="12" />
            <n-skeleton :width="'48%'" :height="12" />
          </div>
        </div>
      </div>
    </template>
    <template v-else>
      <div
        v-for="(card, index) in cards"
        :key="card.key"
        class="mobile-card"
        :style="cardStyle(index)"
        @click="onCardClick(index, $event)"
      >
        <div class="mobile-card-title">
          <n-checkbox
            v-if="selectable"
            class="mobile-card-checkbox"
            :checked="isChecked(card.key)"
            @click.stop
            @update:checked="toggleCheck(card.key, $event)"
          />
          <component :is="cellComponent(card.title)" />
        </div>
        <div v-if="card.fields.length" class="mobile-card-fields">
          <div v-for="field in card.fields" :key="field.label" class="mobile-card-field">
            <span class="mobile-card-label">{{ field.label }}</span>
            <span class="mobile-card-value"><component :is="cellComponent(field.value)" /></span>
          </div>
        </div>
        <div v-if="card.actions.length" class="mobile-card-actions">
          <span
            v-for="(action, actionIndex) in card.actions"
            :key="actionIndex"
            class="mobile-card-action"
          >
            <component :is="cellComponent(action)" />
          </span>
        </div>
      </div>
      <slot v-if="!cards.length" name="empty">
        <div class="mobile-card-empty">暂无数据</div>
      </slot>
    </template>
  </div>
</template>

<style scoped>
/* 加载中已有卡片：压暗并禁止点击，翻页 / 筛选后返回前不会误触旧数据（与桌面表格一致）。 */
.mobile-table-cards.is-loading :deep(.mobile-card) {
  opacity: 0.55;
  pointer-events: none;
  transition: opacity 0.2s ease;
}

.mobile-card-skeleton {
  pointer-events: none;
}

/* 扩大勾选点击热区（图标位置不变），手机上不必精准点小方框。 */
.mobile-card-checkbox {
  margin: -10px 8px -10px -10px;
  padding: 10px;
  flex: none;
}

.mobile-table-cards.is-compact :deep(.mobile-card) {
  padding: var(--table-compact-cell-padding-y) var(--table-compact-cell-padding-x);
}

.mobile-table-cards.is-compact :deep(.mobile-card-fields) {
  gap: 2px;
}
</style>
