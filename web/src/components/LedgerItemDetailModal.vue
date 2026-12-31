<script setup lang="ts">
/**
 * 台账详情弹窗：替换独立详情页，在台账浏览页行点击 / 叶子节点 /「查看详情」时打开。
 *
 * 只读展示完整字段、标签完整路径、图片与下级台账，支持在弹窗内切换所属 / 下级台账；
 * 新增下级、编辑（含删除）与分享沿用现有弹窗，按层叠加在当前页内，不跳转页面。
 */
import { computed, ref, watch } from 'vue'
import { NButton, NEmpty, NIcon, NSpin, NTabPane, NTabs, NTag } from 'naive-ui'
import { AddOutline, CreateOutline, ShareSocialOutline } from '@vicons/ionicons5'
import { ledgerApi } from '@/api/ledger'
import type { LedgerItem } from '@/api/generated'
import FormSurface from '@/components/FormSurface.vue'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import LedgerItemFormModal from '@/components/LedgerItemFormModal.vue'
import ShareLinkDialog from '@/components/ShareLinkDialog.vue'
import { useMaskCloseGuard } from '@/composables/useMaskCloseGuard'
import { useAuthStore } from '@/stores/auth'
import { displayLedgerModelSpec, ledgerItemLabel } from '@/utils/ledger'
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
  /** 在弹窗内点击所属 / 下级台账，父级切换详情 id */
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
const loading = ref(false)
const itemError = ref<unknown>(null)
const loadedId = ref<number | null>(null)
let loadSeq = 0

const activeTab = ref<'basic' | 'children' | 'images'>('basic')
const showEdit = ref(false)
const showCreateChild = ref(false)
const showShare = ref(false)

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
      showShare.value = false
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
    title="台账详情"
    modal-width="min(760px, calc(100vw - 24px))"
    @update:show="showModel = $event"
    @mask-click="requestClose"
    @esc="requestClose"
    @close="handleCloseClick"
  >
    <n-spin :show="loading">
      <template v-if="item">
        <div class="ledger-detail-hero">
          <div class="ledger-detail-hero__heading">
            <h3 class="ledger-detail-name">{{ item.name }}</h3>
            <span v-if="displayLedgerModelSpec(item.model_spec)" class="ledger-detail-model">
              {{ displayLedgerModelSpec(item.model_spec) }}
            </span>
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
                <span class="ledger-detail-label">所属台账</span>
                <div class="ledger-detail-value">
                  <n-button
                    v-if="item.parent"
                    text
                    type="primary"
                    size="small"
                    class="ledger-detail-parent-link"
                    @click="openItem(item.parent.id)"
                  >
                    {{ ledgerItemLabel(item.parent.name, item.parent.model_spec) }}
                  </n-button>
                  <span v-else>—</span>
                </div>
              </div>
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
              <div class="ledger-detail-field">
                <span class="ledger-detail-label">更新时间</span>
                <div class="ledger-detail-value">{{ formatShanghaiTime(item.updated_at) }}</div>
              </div>
              <div class="ledger-detail-field ledger-detail-field--wide">
                <span class="ledger-detail-label">用途</span>
                <div class="ledger-detail-value">{{ item.usage || '—' }}</div>
              </div>
              <div class="ledger-detail-field ledger-detail-field--wide">
                <span class="ledger-detail-label">备注</span>
                <div class="ledger-detail-value ledger-detail-multiline">
                  {{ item.remark || '—' }}
                </div>
              </div>
            </div>
          </n-tab-pane>

          <n-tab-pane name="children" :tab="`下级台账（${childItems.length}）`">
            <ul v-if="childItems.length" class="ledger-child-list">
              <li v-for="child in childItems" :key="child.id">
                <button type="button" class="ledger-child-item" @click="openItem(child.id)">
                  <span class="ledger-child-item__main">
                    <span class="ledger-child-item__name">{{ child.name }}</span>
                    <span
                      v-if="displayLedgerModelSpec(child.model_spec)"
                      class="ledger-child-item__meta"
                    >
                      {{ displayLedgerModelSpec(child.model_spec) }}
                    </span>
                  </span>
                  <span class="ledger-child-item__extra">
                    <span>{{ child.quantity }} {{ child.unit_name }}</span>
                    <span v-if="child.child_count > 0" class="ledger-child-item__badge">
                      下级 {{ child.child_count }} 项
                    </span>
                  </span>
                </button>
              </li>
            </ul>
            <span v-else class="ledger-detail-empty">暂无下级台账</span>
          </n-tab-pane>

          <n-tab-pane name="images" :tab="`图片附件（${item.images.length}）`">
            <ImageThumbnails v-if="item.images.length" :images="item.images" :max="9" :size="64" />
            <span v-else class="ledger-detail-empty">暂无图片</span>
          </n-tab-pane>
        </n-tabs>
      </template>

      <div v-else-if="itemError && !loading" class="ledger-detail-error">
        <n-empty :description="errorMessage">
          <template #extra>
            <n-button size="small" @click="reload">重试</n-button>
          </template>
        </n-empty>
      </div>
      <div v-else class="ledger-detail-placeholder" />
    </n-spin>

    <template #footer>
      <div class="modal-footer">
        <div class="modal-footer-left">
          <n-button v-if="canWrite && item" @click="showCreateChild = true">
            <template #icon>
              <n-icon><AddOutline /></n-icon>
            </template>
            新增下级
          </n-button>
          <n-button v-if="canWrite && item" type="primary" secondary @click="showEdit = true">
            <template #icon>
              <n-icon><CreateOutline /></n-icon>
            </template>
            编辑
          </n-button>
        </div>
        <div class="modal-footer-right">
          <n-button v-if="item" @click="showShare = true">
            <template #icon>
              <n-icon><ShareSocialOutline /></n-icon>
            </template>
            分享
          </n-button>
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
  <ShareLinkDialog
    v-model:show="showShare"
    share-type="ledger_item"
    :item-ids="item ? [item.id] : []"
    title="台账"
  />
</template>

<style scoped>
.ledger-detail-hero {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ledger-detail-hero__heading {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 10px;
  min-width: 0;
}

.ledger-detail-name {
  margin: 0;
  color: var(--color-text-strong);
  font-size: 18px;
  font-weight: 600;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.ledger-detail-model {
  color: var(--color-text-muted);
  font-size: 13px;
  overflow-wrap: anywhere;
}

.ledger-detail-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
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
  gap: 12px 20px;
}

.ledger-detail-field {
  display: flex;
  flex-direction: column;
  gap: 3px;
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
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.ledger-detail-multiline {
  white-space: pre-wrap;
}

.ledger-detail-parent-link {
  padding: 0;
  height: auto;
  vertical-align: top;
}

.ledger-detail-empty {
  color: var(--color-text-muted);
  font-size: var(--dialog-body-size, 13px);
}

.ledger-child-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.ledger-child-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  padding: 7px 9px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 8px;
  background: var(--color-surface);
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.ledger-child-item:hover {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
}

.ledger-child-item__main {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.ledger-child-item__name {
  overflow: hidden;
  color: var(--color-text-strong);
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ledger-child-item__meta {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ledger-child-item__extra {
  display: flex;
  flex: none;
  flex-direction: column;
  align-items: flex-end;
  gap: 1px;
  color: var(--color-text-muted);
  font-size: 12px;
}

.ledger-child-item__badge {
  color: var(--color-primary);
}

.ledger-detail-error {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 180px;
}

.ledger-detail-placeholder {
  min-height: 180px;
}
</style>
