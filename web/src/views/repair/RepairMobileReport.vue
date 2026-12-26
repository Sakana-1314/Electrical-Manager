<script setup lang="ts">
import ResponsivePagination from '@/components/ResponsivePagination.vue'
/**
 * 检修作业 · 报修页（移动端）：问卷式报修表单 + 我的报修记录。
 *
 * - 有 repair:create 时直接展示报修问卷（不再需要先点「新建」弹出弹窗）；编辑本人待接单的记录需要 repair:write；
 * - 下方是「我提交的」报修记录（卡片列表，分页），点击打开详情，可在详情里验收 / 撤销；
 * - 本人待接单的记录可从卡片直接进入编辑（回填到上方问卷）。
 */
import { computed, ref } from 'vue'
import { NButton, NCard, NEmpty, NSpin, NTag } from 'naive-ui'
import RepairQuestionnaire from '@/components/RepairQuestionnaire.vue'
import RepairHandleModal from '@/components/RepairHandleModal.vue'
import { repairApi } from '@/api/repairs'
import type { Repair } from '@/api/generated'
import { usePagedTable } from '@/composables/usePagedTable'
import { useAuthStore } from '@/stores/auth'
import { formatShanghaiTime } from '@/utils/time'
import { canEditOwnRepair, repairStatusType } from '@/utils/repair'

const auth = useAuthStore()
const canCreate = computed(() => auth.can('repair:create'))
const canEditOwn = computed(() => auth.can('repair:write'))

const questionnaireEl = ref<HTMLElement | null>(null)
const editing = ref<Repair | null>(null)
const showHandle = ref(false)
const handleRepairId = ref<number | null>(null)

const { items, total, page, pageSize, loading, query, changePage } = usePagedTable<
  Repair,
  Record<string, never>
>({
  fetch: (_f, pager) =>
    repairApi.list({ page: pager.page, page_size: pager.page_size, mine: true }),
  initialFilters: () => ({}),
  defaultPageSize: 10,
  rollbackEmptyPage: true,
})

function canEdit(row: Repair): boolean {
  return canEditOwnRepair(row, auth.user?.id, canEditOwn.value)
}

function startEdit(row: Repair): void {
  editing.value = row
  questionnaireEl.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function cancelEdit(): void {
  editing.value = null
}

function onSaved(): void {
  editing.value = null
  void query()
}

function openHandle(row: Repair): void {
  handleRepairId.value = row.id
  showHandle.value = true
}

function onHandleEdit(row: Repair): void {
  startEdit(row)
}
</script>

<template>
  <div class="page repair-mobile">
    <div ref="questionnaireEl">
      <RepairQuestionnaire
        v-if="canCreate || editing"
        :repair="editing"
        @saved="onSaved"
        @cancel-edit="cancelEdit"
      />
      <n-card v-else class="data-card" :bordered="false">
        <div class="repair-mobile-empty">
          当前账号没有报修登记权限；如需报修，请联系管理员开通「报修登记」权限。
          <template v-if="canEditOwn">已有报修可在下方记录里编辑。</template>
        </div>
      </n-card>
    </div>

    <n-card class="data-card repair-records" :bordered="false">
      <div class="repair-records-head">
        <span class="repair-records-title">我的报修记录</span>
        <n-tag size="small" :bordered="false" round>{{ total }} 条</n-tag>
      </div>
      <n-spin :show="loading">
        <n-empty
          v-if="!loading && items.length === 0"
          description="还没有报修记录，填写上面的问卷提交第一条报修"
        />
        <div v-else class="repair-record-list">
          <article
            v-for="row in items"
            :key="row.id"
            class="repair-record"
            @click="openHandle(row)"
          >
            <div class="repair-record-top">
              <span class="repair-record-no">{{ row.order_no }}</span>
              <n-tag size="small" :type="repairStatusType(row.status)" round>{{
                row.status
              }}</n-tag>
            </div>
            <div class="repair-record-title">{{ row.equipment_name }}</div>
            <div class="repair-record-desc">{{ row.fault_description }}</div>
            <div class="repair-record-meta">
              {{ formatShanghaiTime(row.reported_at) }} · {{ row.organization_name }}
            </div>
            <div class="repair-record-foot">
              <span>{{
                row.maintenance_leader_name
                  ? `检修负责人：${row.maintenance_leader_name}`
                  : '等待接单'
              }}</span>
              <n-button
                v-if="canEdit(row)"
                text
                type="primary"
                size="small"
                @click.stop="startEdit(row)"
                >编辑报修</n-button
              >
            </div>
          </article>
        </div>
      </n-spin>
      <div v-if="total > pageSize" class="repair-records-pager">
        <ResponsivePagination
          simple
          :page="page"
          :page-size="pageSize"
          :item-count="total"
          @update:page="changePage"
        />
      </div>
    </n-card>

    <RepairHandleModal
      v-model:show="showHandle"
      :repair-id="handleRepairId"
      @saved="query"
      @edit="onHandleEdit"
    />
  </div>
</template>

<style scoped>
.repair-mobile {
  display: flex;
  flex-direction: column;
  gap: var(--list-inline-gap);
}
.repair-mobile-empty {
  color: var(--color-text-muted);
  font-size: var(--list-body-size);
  line-height: var(--list-body-line-height);
}
.repair-records {
  padding-top: var(--list-card-padding, 14px);
}
.repair-records-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--list-inline-gap);
  margin-bottom: var(--list-inline-gap);
}
.repair-records-title {
  color: var(--color-text-strong);
  font-size: var(--list-body-size);
  font-weight: var(--heading-weight);
  line-height: var(--list-cell-title-line-height);
}
.repair-record-list {
  display: flex;
  flex-direction: column;
  gap: var(--list-inline-gap);
}
.repair-record {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px 14px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card, 14px);
  background: var(--color-panel);
  cursor: pointer;
}
.repair-record:active {
  background: var(--color-primary-soft);
}
.repair-record-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--list-inline-gap);
}
.repair-record-no {
  color: var(--color-text-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: var(--list-caption-size);
}
.repair-record-title {
  color: var(--color-text-strong);
  font-size: var(--list-body-size);
  font-weight: var(--heading-weight);
  line-height: var(--list-cell-title-line-height);
}
.repair-record-desc {
  display: -webkit-box;
  overflow: hidden;
  color: var(--color-text);
  font-size: var(--list-body-size);
  line-height: var(--list-body-line-height);
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow-wrap: anywhere;
}
.repair-record-meta,
.repair-record-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--list-inline-gap);
  color: var(--color-text-muted);
  font-size: var(--list-caption-size);
  line-height: var(--list-caption-line-height);
}
.repair-records-pager {
  display: flex;
  justify-content: center;
  padding-top: var(--list-inline-gap);
}
</style>
