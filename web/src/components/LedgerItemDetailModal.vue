<script setup lang="ts">
/**
 * 台账详情弹窗：在台账浏览页行点击 / 叶子节点 /「查看详情」时打开。
 *
 * 以台账名称为唯一标题，型号与标签放在摘要条；内容分为基本信息 / 关联台账 / 备注与附件三个 Tab。
 * 点击所属 / 下级台账由父级在弹窗栈顶部再叠一个详情弹窗，保留当前弹窗；新增下级与编辑沿用现有弹窗。
 */
import { computed, ref, watch } from 'vue'
import { NButton, NEmpty, NSpin, NTabPane, NTabs, NTag } from 'naive-ui'
import { ledgerApi } from '@/api/ledger'
import type { LedgerItem } from '@/api/generated'
import FormSurface from '@/components/FormSurface.vue'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import LedgerItemFormModal from '@/components/LedgerItemFormModal.vue'
import { useMaskCloseGuard } from '@/composables/useMaskCloseGuard'
import { useAuthStore } from '@/stores/auth'
import { displayLedgerModelSpec } from '@/utils/ledger'
import { formatShanghaiTime } from '@/utils/time'

const props = withDefaults(
  defineProps<{
    show: boolean
    /** 要查看的台账 id；null 表示未指定 */
    itemId?: number | null
  }>(),
  { itemId: null },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  /** 弹窗内编辑或新增下级成功，父级刷新台账树 / 列表 */
  saved: []
  /** 当前台账被删除，父级关闭详情并刷新 */
  deleted: []
  /** 点击所属 / 下级台账，父级在弹窗栈顶部再叠一个详情弹窗 */
  'open-item': [id: number]
}>()

const auth = useAuthStore()
const canWrite = computed(() => auth.can('ledger:write'))

const showModel = computed({
  get: () => props.show,
  set: (value: boolean) => emit('update:show', value),
})

const item = ref<LedgerItem | null>(null)
const childItems = computed(() => item.value?.children ?? [])
const modelLabel = computed(() => displayLedgerModelSpec(item.value?.model_spec))
const loading = ref(false)
const itemError = ref<unknown>(null)
const loadedId = ref<number | null>(null)
let loadSeq = 0

const activeTab = ref<'basic' | 'related' | 'notes'>('basic')
const showEdit = ref(false)
const showCreateChild = ref(false)

const errorMessage = computed(() => {
  if (itemError.value instanceof Error && itemError.value.message) return itemError.value.message
  return '台账加载失败'
})

async function loadItem(id: number): Promise<void> {
  const seq = ++loadSeq
  if (loadedId.value !== id) item.value = null
  loading.value = true
  itemError.value = null
  try {
    const data = await ledgerApi.item(id)
    if (seq !== loadSeq || !props.show || props.itemId !== id) return
    item.value = data
    loadedId.value = id
  } catch (error) {
    if (seq !== loadSeq) return
    itemError.value = error
    if (loadedId.value !== id) item.value = null
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

function reload(): void {
  if (props.itemId) void loadItem(props.itemId)
}

watch(
  () => [props.show, props.itemId] as const,
  ([visible, id]) => {
    if (!visible) {
      showEdit.value = false
      showCreateChild.value = false
      return
    }
    if (id) {
      activeTab.value = 'basic'
      void loadItem(id)
    } else {
      item.value = null
      loadedId.value = null
      itemError.value = new Error('台账记录不存在')
    }
  },
  { immediate: true },
)

const { requestClose } = useMaskCloseGuard({
  isDirty: () => false,
  close: () => {
    showModel.value = false
  },
})

function handleCloseClick(): false {
  requestClose()
  return false
}

function openItem(id: number): void {
  if (id === props.itemId) return
  emit('open-item', id)
}

function handleEdited(): void {
  emit('saved')
  reload()
}

function handleDeleted(): void {
  showEdit.value = false
  emit('deleted')
}

function handleEditOpenItem(id: number): void {
  showEdit.value = false
  openItem(id)
}

function handleChildSaved(): void {
  emit('saved')
  reload()
}
</script>

<template>
  <FormSurface
    :show="showModel"
    detail
    :title="item?.name ?? ''"
    modal-width="min(720px, calc(100vw - 24px))"
    @update:show="showModel = $event"
    @mask-click="requestClose"
    @esc="requestClose"
    @close="handleCloseClick"
  >
    <template v-if="item" #header-extra>
      <span class="card-header-time">{{ formatShanghaiTime(item.updated_at) }}</span>
    </template>

    <n-spin :show="loading">
      <template v-if="item">
        <div v-if="modelLabel || item.tags.length" class="ledger-detail-summary">
          <div v-if="modelLabel" class="ledger-detail-model-line">
            <span class="ledger-detail-model-label">型号</span>
            <span class="ledger-detail-model-value">{{ modelLabel }}</span>
          </div>
          <div v-if="item.tags.length" class="ledger-detail-tags">
            <n-tag
              v-for="tag in item.tags"
              :key="tag.id"
              size="small"
              :bordered="false"
              type="info"
              :title="tag.path"
            >
              {{ tag.path }}
            </n-tag>
          </div>
        </div>

        <n-tabs
          v-model:value="activeTab"
          type="line"
          size="small"
          display-directive="show"
          class="ledger-detail-tabs"
        >
          <n-tab-pane name="basic" tab="基本信息">
            <div class="form-grid ledger-detail-fields">
              <div class="ledger-detail-field">
                <span class="ledger-detail-label">位置 / 子项号</span>
                <div class="ledger-detail-value">{{ item.subitem_no || '未设置位置' }}</div>
              </div>
              <div class="ledger-detail-field">
                <span class="ledger-detail-label">数量</span>
                <div class="ledger-detail-value">{{ item.quantity }} {{ item.unit_name }}</div>
              </div>
              <div class="ledger-detail-field">
                <span class="ledger-detail-label">制作人</span>
                <div class="ledger-detail-value">{{ item.maker || '—' }}</div>
              </div>
              <div class="ledger-detail-field">
                <span class="ledger-detail-label">审核人</span>
                <div class="ledger-detail-value">{{ item.reviewer || '—' }}</div>
              </div>
              <div class="ledger-detail-field ledger-detail-field--wide">
                <span class="ledger-detail-label">用途</span>
                <div class="ledger-detail-value">{{ item.usage || '—' }}</div>
              </div>
            </div>
          </n-tab-pane>

          <n-tab-pane name="related" tab="关联台账">
            <section class="ledger-detail-related-section">
              <div class="dialog-section-title">所属台账</div>
              <button
                v-if="item.parent"
                type="button"
                class="ledger-related-item"
                @click="openItem(item.parent.id)"
              >
                <span class="ledger-related-item__main">
                  <span class="ledger-related-item__name">{{ item.parent.name }}</span>
                  <span
                    v-if="displayLedgerModelSpec(item.parent.model_spec)"
                    class="ledger-related-item__meta"
                  >
                    {{ displayLedgerModelSpec(item.parent.model_spec) }}
                  </span>
                </span>
                <span class="ledger-related-item__hint">查看</span>
              </button>
              <span v-else class="ledger-detail-empty">无所属台账</span>
            </section>

            <section class="ledger-detail-related-section">
              <div class="dialog-section-title">下级台账（{{ childItems.length }}）</div>
              <ul v-if="childItems.length" class="ledger-related-list">
                <li v-for="child in childItems" :key="child.id">
                  <button type="button" class="ledger-related-item" @click="openItem(child.id)">
                    <span class="ledger-related-item__main">
                      <span class="ledger-related-item__name">{{ child.name }}</span>
                      <span
                        v-if="displayLedgerModelSpec(child.model_spec)"
                        class="ledger-related-item__meta"
                      >
                        {{ displayLedgerModelSpec(child.model_spec) }}
                      </span>
                    </span>
                    <span class="ledger-related-item__extra">
                      <span>{{ child.quantity }} {{ child.unit_name }}</span>
                      <span v-if="child.child_count > 0" class="ledger-related-item__badge">
                        下级 {{ child.child_count }} 项
                      </span>
                    </span>
                  </button>
                </li>
              </ul>
              <span v-else class="ledger-detail-empty">暂无下级台账</span>
            </section>
          </n-tab-pane>

          <n-tab-pane name="notes" tab="备注与附件">
            <div class="dialog-section-title">备注</div>
            <div class="ledger-detail-remark" :class="{ 'is-empty': !item.remark }">
              {{ item.remark || '暂无备注' }}
            </div>
            <div class="dialog-section-title ledger-detail-attachment-title">
              图片附件（{{ item.images.length }}）
            </div>
            <ImageThumbnails v-if="item.images.length" :images="item.images" :max="9" :size="72" />
            <span v-else class="ledger-detail-empty">暂无图片</span>
          </n-tab-pane>
        </n-tabs>
      </template>

      <div v-else-if="itemError && !loading" class="ledger-detail-error">
        <n-empty :description="errorMessage">
          <template #extra>
            <n-button @click="reload">重试</n-button>
          </template>
        </n-empty>
      </div>
      <div v-else class="ledger-detail-placeholder" />
    </n-spin>

    <template #footer>
      <div class="modal-footer">
        <div class="modal-footer-left">
          <n-button v-if="canWrite && item" @click="showCreateChild = true">新增下级</n-button>
          <n-button v-if="canWrite && item" @click="showEdit = true">编辑</n-button>
        </div>
        <div class="modal-footer-right">
          <n-button type="primary" @click="requestClose">关闭</n-button>
        </div>
      </div>
    </template>
  </FormSurface>

  <LedgerItemFormModal
    v-model:show="showEdit"
    :item-id="item?.id ?? null"
    @saved="handleEdited"
    @deleted="handleDeleted"
    @open-item="handleEditOpenItem"
  />
  <LedgerItemFormModal
    v-model:show="showCreateChild"
    :default-parent-id="item?.id ?? null"
    :default-subitem-no="item?.subitem_no ?? ''"
    @saved="handleChildSaved"
    @deleted="handleChildSaved"
  />
</template>

<style scoped>
.ledger-detail-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  padding: 10px 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 8px;
  background: var(--color-surface-soft);
}

.ledger-detail-model-line {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
  margin-right: auto;
}

.ledger-detail-model-label {
  flex: none;
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size, 12px);
  line-height: 1.4;
}

.ledger-detail-model-value {
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-strong);
  font-size: var(--dialog-body-size, 13px);
  font-weight: 500;
  line-height: 1.45;
}

.ledger-detail-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  justify-content: flex-end;
}

.ledger-detail-tags :deep(.n-tag) {
  max-width: 100%;
  height: auto;
  white-space: normal;
  line-height: 1.4;
  text-align: left;
}

.ledger-detail-tabs {
  margin-top: 6px;
}

.ledger-detail-fields {
  gap: 14px 20px;
}

.ledger-detail-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.ledger-detail-field--wide {
  grid-column: 1 / -1;
}

.ledger-detail-label {
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size, 12px);
  line-height: 1.4;
}

.ledger-detail-value {
  color: var(--color-text-strong);
  font-size: var(--dialog-body-size, 13px);
  line-height: var(--dialog-body-line-height, 1.5);
  overflow-wrap: anywhere;
}

.ledger-detail-related-section + .ledger-detail-related-section {
  margin-top: 16px;
}

.ledger-related-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.ledger-related-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
  padding: 9px 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 8px;
  background: var(--color-surface-soft);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition:
    border-color 0.15s ease,
    background-color 0.15s ease;
}

.ledger-related-item:hover {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
}

.ledger-related-item__main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.ledger-related-item__name {
  overflow: hidden;
  color: var(--color-text-strong);
  font-size: var(--dialog-body-size, 13px);
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ledger-related-item__meta {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size, 12px);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ledger-related-item__hint {
  flex: none;
  color: var(--color-primary);
  font-size: var(--dialog-caption-size, 12px);
}

.ledger-related-item__extra {
  display: flex;
  flex: none;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size, 12px);
}

.ledger-related-item__badge {
  color: var(--color-primary);
}

.ledger-detail-remark {
  min-height: 42px;
  padding: 10px 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 8px;
  background: var(--color-surface-soft);
  color: var(--color-text-strong);
  font-size: var(--dialog-body-size, 13px);
  line-height: var(--dialog-body-line-height, 1.5);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.ledger-detail-remark.is-empty {
  color: var(--color-text-muted);
}

.ledger-detail-attachment-title {
  margin-top: 16px;
}

.ledger-detail-empty {
  color: var(--color-text-muted);
  font-size: var(--dialog-body-size, 13px);
}

.ledger-detail-error {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 160px;
}

.ledger-detail-placeholder {
  min-height: 160px;
}
</style>
