<script setup lang="ts">
import { computed } from 'vue'
import { NCard } from 'naive-ui'
import FilterExpandButton from '@/components/FilterExpandButton.vue'

/**
 * 统一筛选区：折叠 / 展开、生效条件计数、查询与重置按钮插槽。
 *
 * 用法：
 * <FilterPanel v-model:expanded="filterExpanded" :active-count="activeFilterCount">
 *   <label class="filter-field">…</label>
 *   <template #actions>列显隐等右侧工具</template>
 *   <template #buttons>
 *     <n-button @click="resetFilters">重置</n-button>
 *     <n-button type="primary" @click="query">查询</n-button>
 *   </template>
 * </FilterPanel>
 */
const props = withDefaults(
  defineProps<{
    activeCount?: number
    expanded?: boolean
  }>(),
  {
    activeCount: 0,
    expanded: false,
  },
)

const emit = defineEmits<{ 'update:expanded': [value: boolean] }>()

const isExpanded = computed({
  get: () => props.expanded,
  set: (value: boolean) => emit('update:expanded', value),
})
</script>

<template>
  <n-card class="filter-card" :bordered="false">
    <div class="filter-panel">
      <div class="filter-grid" :class="{ 'is-collapsed': !isExpanded }">
        <slot />
      </div>
      <div class="filter-actions">
        <span v-if="activeCount" class="filter-count">已启用 {{ activeCount }} 项</span>
        <FilterExpandButton v-model:expanded="isExpanded" />
        <slot name="actions" :expanded="isExpanded" />
        <div class="filter-action-buttons">
          <slot name="buttons" />
        </div>
      </div>
    </div>
  </n-card>
</template>
