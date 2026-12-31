<script setup lang="ts">
import { computed, onActivated, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NButton, NCard, NBreadcrumb, NBreadcrumbItem, NEmpty, NIcon, NSpin, NTag } from 'naive-ui'
import { AddOutline, ArrowBackOutline, CreateOutline, ShareSocialOutline } from '@vicons/ionicons5'
import { ledgerApi } from '@/api/ledger'
import type { LedgerItem, LedgerTree } from '@/api/generated'
import ImageThumbnails from '@/components/ImageThumbnails.vue'
import LedgerItemFormModal from '@/components/LedgerItemFormModal.vue'
import ShareLinkDialog from '@/components/ShareLinkDialog.vue'
import { listVersion, markListStale } from '@/composables/useListRefresh'
import { useAuthStore } from '@/stores/auth'
import {
  buildLedgerTree,
  ledgerBreadcrumb,
  ledgerItemLabel,
  ledgerLocationQueryValue,
  ledgerParentSelectionForItem,
  ledgerSelectionToQuery,
  type LedgerBreadcrumbEntry,
  type LedgerBrowseSelection,
  type LedgerTreeModel,
} from '@/utils/ledger'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const canWrite = computed(() => auth.can('ledger:write'))

const itemId = computed<number | null>(() => {
  const raw = route.params.itemId
  const value = Array.isArray(raw) ? raw[0] : raw
  const id = Number(value)
  return Number.isInteger(id) && id > 0 ? id : null
})

const item = ref<LedgerItem | null>(null)
const tree = ref<LedgerTree | null>(null)
const model = computed<LedgerTreeModel | null>(() =>
  tree.value ? buildLedgerTree(tree.value) : null,
)
const loading = ref(false)
const itemError = ref<unknown>(null)
const loadedId = ref<number | null>(null)
const lastRefreshVersion = ref(listVersion('ledger-browse'))

const childItems = computed(() => item.value?.children ?? [])

const showEdit = ref(false)
const showCreateChild = ref(false)
const showShare = ref(false)

const breadcrumb = computed<LedgerBreadcrumbEntry[]>(() => {
  const current = item.value
  if (!current) return []
  if (model.value) {
    const entries = ledgerBreadcrumb(model.value, { kind: 'item', itemId: current.id })
    if (entries.length) return entries
  }
  return [
    { key: 'all', label: '全部位置', kind: 'all' },
    {
      key: `item:${current.id}`,
      label: ledgerItemLabel(current.name, current.model_spec),
      kind: 'item',
      itemId: current.id,
    },
  ]
})

const errorMessage = computed(() => {
  if (itemError.value instanceof Error && itemError.value.message) return itemError.value.message
  return '台账加载失败'
})

async function loadTree(): Promise<void> {
  try {
    tree.value = await ledgerApi.tree()
  } catch {
    // 目录仅用于面包屑与返回上下文，加载失败不阻塞详情展示。
  }
}

async function loadItem(): Promise<void> {
  const id = itemId.value
  itemError.value = null
  if (!id) {
    item.value = null
    loadedId.value = null
    loading.value = false
    itemError.value = new Error('台账记录不存在')
    return
  }
  if (loadedId.value !== id) item.value = null
  loading.value = true
  void loadTree()
  try {
    const data = await ledgerApi.item(id)
    if (itemId.value !== id) return
    item.value = data
    loadedId.value = id
    lastRefreshVersion.value = listVersion('ledger-browse')
  } catch (error) {
    if (itemId.value !== id) return
    itemError.value = error
    if (loadedId.value !== id) item.value = null
  } finally {
    if (itemId.value === id) loading.value = false
  }
}

watch(
  itemId,
  () => {
    void loadItem()
  },
  { immediate: true },
)

let activatedOnce = false
onActivated(() => {
  if (!activatedOnce) {
    activatedOnce = true
    return
  }
  if (!itemId.value) return
  if (listVersion('ledger-browse') !== lastRefreshVersion.value) {
    void loadItem()
  }
})

function goToItem(id: number): void {
  if (id === itemId.value) return
  void router.push({ name: 'ledger-item-detail', params: { itemId: id } })
}

function openItemFromModal(id: number): void {
  showEdit.value = false
  goToItem(id)
}

function browseSelectionForBack(): LedgerBrowseSelection {
  const current = item.value
  if (!current) return { kind: 'all' }
  if (model.value && model.value.itemsById.has(current.id)) {
    return ledgerParentSelectionForItem(model.value, current.id)
  }
  const parentId = current.parent_id ?? null
  if (parentId !== null) return { kind: 'item', itemId: parentId }
  return { kind: 'location', locationKey: (current.subitem_no ?? '').trim() }
}

function goBackToBrowse(): void {
  void router.push({
    name: 'ledger-browse',
    query: ledgerSelectionToQuery(browseSelectionForBack()),
  })
}

function goBreadcrumb(entry: LedgerBreadcrumbEntry): void {
  if (entry.kind === 'all') {
    void router.push({ name: 'ledger-browse' })
    return
  }
  if (entry.kind === 'location') {
    void router.push({
      name: 'ledger-browse',
      query: { location: ledgerLocationQueryValue(entry.locationKey ?? '') },
    })
    return
  }
  if (entry.itemId !== undefined && entry.itemId !== itemId.value) {
    goToItem(entry.itemId)
  }
}

function handleSaved(): void {
  markListStale('ledger-browse', 'ledger-table')
  lastRefreshVersion.value = listVersion('ledger-browse')
  void loadItem()
}

function handleDeleted(): void {
  const target = browseSelectionForBack()
  markListStale('ledger-browse', 'ledger-table')
  void router.push({ name: 'ledger-browse', query: ledgerSelectionToQuery(target) })
}
</script>

<template>
  <div class="page ledger-detail-page">
    <n-card class="ledger-detail-topbar" :bordered="false">
      <div class="ledger-detail-topbar__inner">
        <n-breadcrumb v-if="breadcrumb.length">
          <n-breadcrumb-item v-for="(entry, index) in breadcrumb" :key="entry.key">
            <button
              v-if="index < breadcrumb.length - 1"
              type="button"
              class="ledger-crumb-button"
              :title="entry.label"
              @click="goBreadcrumb(entry)"
            >
              {{ entry.label }}
            </button>
            <span v-else class="ledger-crumb-current" :title="entry.label">
              {{ entry.label }}
            </span>
          </n-breadcrumb-item>
        </n-breadcrumb>
        <span v-else class="ledger-crumb-muted">台账详情</span>

        <div class="ledger-detail-actions">
          <n-button size="small" @click="goBackToBrowse">
            <template #icon>
              <n-icon><ArrowBackOutline /></n-icon>
            </template>
            返回台账浏览
          </n-button>
          <n-button size="small" :disabled="!item" @click="showShare = true">
            <template #icon>
              <n-icon><ShareSocialOutline /></n-icon>
            </template>
            分享
          </n-button>
          <n-button v-if="canWrite && item" size="small" @click="showCreateChild = true">
            <template #icon>
              <n-icon><AddOutline /></n-icon>
            </template>
            新增下级
          </n-button>
          <n-button v-if="canWrite && item" size="small" type="primary" @click="showEdit = true">
            <template #icon>
              <n-icon><CreateOutline /></n-icon>
            </template>
            编辑
          </n-button>
        </div>
      </div>
    </n-card>

    <n-spin :show="loading">
      <template v-if="item">
        <n-card class="ledger-detail-hero" :bordered="false">
          <div class="ledger-detail-hero__heading">
            <h2 class="ledger-detail-name">{{ item.name }}</h2>
            <span class="ledger-detail-model">{{ item.model_spec }}</span>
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
        </n-card>

        <div class="ledger-detail-grid">
          <n-card class="ledger-detail-info" title="基本信息" :bordered="false">
            <dl class="ledger-detail-fields">
              <div class="ledger-detail-field">
                <dt>所属台账</dt>
                <dd>
                  <n-button
                    v-if="item.parent"
                    text
                    type="primary"
                    size="small"
                    class="ledger-detail-parent-link"
                    @click="goToItem(item.parent.id)"
                  >
                    {{ ledgerItemLabel(item.parent.name, item.parent.model_spec) }}
                  </n-button>
                  <span v-else>—</span>
                </dd>
              </div>
              <div class="ledger-detail-field">
                <dt>位置 / 子项号</dt>
                <dd>{{ item.subitem_no || '未设置位置' }}</dd>
              </div>
              <div class="ledger-detail-field">
                <dt>数量</dt>
                <dd>{{ item.quantity }} {{ item.unit_name }}</dd>
              </div>
              <div class="ledger-detail-field">
                <dt>制作人</dt>
                <dd>{{ item.maker || '—' }}</dd>
              </div>
              <div class="ledger-detail-field">
                <dt>审核人</dt>
                <dd>{{ item.reviewer || '—' }}</dd>
              </div>
              <div class="ledger-detail-field ledger-detail-field--wide">
                <dt>用途</dt>
                <dd>{{ item.usage || '—' }}</dd>
              </div>
              <div class="ledger-detail-field ledger-detail-field--wide">
                <dt>备注</dt>
                <dd class="ledger-detail-multiline">{{ item.remark || '—' }}</dd>
              </div>
            </dl>
          </n-card>

          <div class="ledger-detail-side">
            <n-card :title="`下级台账（${childItems.length}）`" :bordered="false">
              <ul v-if="childItems.length" class="ledger-child-list">
                <li v-for="child in childItems" :key="child.id">
                  <button type="button" class="ledger-child-item" @click="goToItem(child.id)">
                    <span class="ledger-child-item__main">
                      <span class="ledger-child-item__name">{{ child.name }}</span>
                      <span class="ledger-child-item__meta">{{ child.model_spec }}</span>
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
            </n-card>

            <n-card :title="`图片附件（${item.images.length}）`" :bordered="false">
              <ImageThumbnails
                v-if="item.images.length"
                :images="item.images"
                :max="9"
                :size="72"
              />
              <span v-else class="ledger-detail-empty">暂无图片</span>
            </n-card>
          </div>
        </div>
      </template>

      <n-card v-else-if="itemError && !loading" class="ledger-detail-error" :bordered="false">
        <n-empty :description="errorMessage">
          <template #extra>
            <n-button size="small" @click="loadItem">重试</n-button>
          </template>
        </n-empty>
      </n-card>
    </n-spin>

    <LedgerItemFormModal
      v-model:show="showEdit"
      :item-id="item?.id ?? null"
      @saved="handleSaved"
      @deleted="handleDeleted"
      @open-item="openItemFromModal"
    />
    <LedgerItemFormModal
      v-model:show="showCreateChild"
      :default-parent-id="item?.id ?? null"
      :default-subitem-no="item?.subitem_no ?? ''"
      @saved="handleSaved"
      @deleted="handleSaved"
    />
    <ShareLinkDialog
      v-model:show="showShare"
      share-type="ledger_item"
      :item-ids="item ? [item.id] : []"
      title="台账"
    />
  </div>
</template>

<style scoped>
.ledger-detail-topbar {
  flex: none;
}

.ledger-detail-topbar :deep(.n-card-content) {
  padding: 10px 14px;
}

.ledger-detail-topbar__inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-width: 0;
}

.ledger-detail-topbar :deep(.n-breadcrumb) {
  min-width: 0;
  overflow: hidden;
}

.ledger-detail-actions {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.ledger-crumb-button,
.ledger-crumb-current {
  display: inline-block;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  vertical-align: bottom;
}

.ledger-crumb-button {
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-primary);
  font: inherit;
  cursor: pointer;
}

.ledger-crumb-button:hover {
  text-decoration: underline;
}

.ledger-crumb-current {
  color: var(--color-text-strong);
  font-weight: 500;
}

.ledger-crumb-muted {
  color: var(--color-text-muted);
}

.ledger-detail-hero {
  margin-top: var(--page-gap);
}

.ledger-detail-hero :deep(.n-card-content) {
  display: flex;
  flex-direction: column;
  gap: 10px;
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
  font-size: 20px;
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

.ledger-detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(280px, 0.85fr);
  gap: var(--page-gap);
  margin-top: var(--page-gap);
  align-items: start;
}

.ledger-detail-side {
  display: flex;
  flex-direction: column;
  gap: var(--page-gap);
  min-width: 0;
}

.ledger-detail-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 24px;
  margin: 0;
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

.ledger-detail-field dt {
  color: var(--color-text-muted);
  font-size: var(--list-caption-size, 12px);
  line-height: 1.4;
}

.ledger-detail-field dd {
  margin: 0;
  color: var(--color-text-strong);
  font-size: var(--list-body-size, 13px);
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
  padding: 8px 10px;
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
  gap: 2px;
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
  gap: 2px;
  color: var(--color-text-muted);
  font-size: 12px;
}

.ledger-child-item__badge {
  color: var(--color-primary);
}

.ledger-detail-empty {
  color: var(--color-text-muted);
}

.ledger-detail-error {
  margin-top: var(--page-gap);
}

.ledger-detail-error :deep(.n-card-content) {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 240px;
}

@media (max-width: 900px) {
  .ledger-detail-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 768px) {
  .ledger-detail-topbar__inner {
    align-items: flex-start;
    flex-direction: column;
  }

  .ledger-detail-actions {
    justify-content: flex-start;
  }

  .ledger-detail-fields {
    grid-template-columns: minmax(0, 1fr);
  }

  .ledger-detail-field--wide {
    grid-column: auto;
  }
}
</style>
