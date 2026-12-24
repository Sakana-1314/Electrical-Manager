<script setup lang="ts">
import DataTable from '@/components/data/DataTable.vue'
import { computed, h, ref } from 'vue'
import { NButton, NTag, useDialog, useMessage } from 'naive-ui'
import type { ShareExpiryOption, ShareListRead, ShareType } from '@/api/generated'
import { shareApi } from '@/api/share'
import {
  defaultShareColumnKeys,
  shareColumnOptions,
  type ShareColumnOption,
} from '@/constants/shareColumns'
import { preventTableColumnCompression, tableColumnWidths } from '@/constants/table'
import { usePagedTable } from '@/composables/usePagedTable'
import { formatShanghaiTime } from '@/utils/time'
import FormSurface from '@/components/FormSurface.vue'
import ShareColumnPicker from '@/components/ShareColumnPicker.vue'
import ShareImageExportDialog from '@/components/ShareImageExportDialog.vue'
import { useFormDiff } from '@/composables/useFormDiff'
import { useMaskCloseGuard } from '@/composables/useMaskCloseGuard'

const props = withDefaults(
  defineProps<{
    /** 「我的分享」：只列当前用户创建的分享，并隐藏创建人列。 */
    mineOnly?: boolean
  }>(),
  { mineOnly: false },
)

const message = useMessage()
const dialog = useDialog()
const { items, total, page, pageSize, loading, load, changePage, changePageSize } = usePagedTable<
  ShareListRead,
  Record<string, never>
>({
  fetch: (_filters, pager) =>
    shareApi.listShares({
      page: pager.page,
      page_size: pager.page_size,
      ...(props.mineOnly ? { mine: true } : {}),
    }),
  initialFilters: () => ({}),
  defaultPageSize: 20,
})

const shareTypeLabels: Record<ShareType, string> = {
  purchase_plan: '申购计划',
  purchase_record: '申购记录',
}

// ---- 编辑弹窗（展示列 + 到期时间 + 删除） ----
const showEditModal = ref(false)
const editingShare = ref<ShareListRead | null>(null)
const selectedColumns = ref<string[]>([])
const selectedExpiry = ref<ShareExpiryOption | 'keep'>('keep')
const saving = ref(false)
const showImageExport = ref(false)
const imageExportToken = ref('')

const {
  changedCount: changedFieldCount,
  isDirty: formDirty,
  markClean: markFormClean,
} = useFormDiff(() => ({
  columns: [...selectedColumns.value],
  expiry: selectedExpiry.value,
}))

const { requestClose } = useMaskCloseGuard({
  isDirty: () => formDirty.value,
  close: () => {
    showEditModal.value = false
  },
})

const columnOptions = computed<ShareColumnOption[]>(() =>
  editingShare.value ? shareColumnOptions(editingShare.value.share_type) : [],
)

/** 到期时间选项：keep = 保持不变（编辑时默认，不改动原到期时间）。 */
const expiryOptions: Array<{ value: ShareExpiryOption | 'keep'; label: string }> = [
  { value: 'keep', label: '保持不变' },
  { value: '24h', label: '24小时' },
  { value: '3d', label: '3天' },
  { value: '7d', label: '7天' },
  { value: '30d', label: '30天' },
  { value: 'permanent', label: '永久' },
]

const currentExpiryLabel = computed(() =>
  editingShare.value?.expires_at ? formatShanghaiTime(editingShare.value.expires_at) : '永久有效',
)

function openEditModal(row: ShareListRead) {
  editingShare.value = row
  const allKeys = shareColumnOptions(row.share_type).map((option) => option.key)
  // 未配置列时默认展示列（全部列去掉「状态」）；已配置则按配置回显。
  selectedColumns.value =
    row.columns == null
      ? allKeys.filter((key) => defaultShareColumnKeys(row.share_type).includes(key))
      : allKeys.filter((key) => row.columns?.includes(key))
  selectedExpiry.value = 'keep'
  showEditModal.value = true
  markFormClean()
}

async function saveEdit() {
  if (!editingShare.value) return
  if (selectedColumns.value.length === 0) {
    message.warning('请至少保留 1 列')
    return
  }
  const row = editingShare.value
  const defaultKeys = defaultShareColumnKeys(row.share_type)
  const isDefaultColumns =
    row.columns == null &&
    selectedColumns.value.length === defaultKeys.length &&
    selectedColumns.value.every((key) => defaultKeys.includes(key))
  saving.value = true
  try {
    await shareApi.updateShare(row.token, {
      columns: isDefaultColumns ? null : selectedColumns.value,
      expires_in: selectedExpiry.value === 'keep' ? null : selectedExpiry.value,
    })
    message.success('分享链接已更新')
    showEditModal.value = false
    markFormClean()
    await load()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally {
    saving.value = false
  }
}

function deleteShare() {
  const row = editingShare.value
  if (!row) return
  dialog.warning({
    draggable: true,
    title: '删除分享链接',
    content: `删除后，该「${shareTypeLabels[row.share_type]}」分享链接将立即失效，任何持有链接的人都无法再查看。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await shareApi.revokeShare(row.token)
        message.success('分享链接已删除')
        showEditModal.value = false
        await load()
      } catch (error) {
        message.error(error instanceof Error ? error.message : '删除失败')
        return false
      }
    },
  })
}

function columnLabels(row: ShareListRead): string {
  const options = shareColumnOptions(row.share_type)
  const keys = row.columns ?? defaultShareColumnKeys(row.share_type)
  return keys.map((key) => options.find((option) => option.key === key)?.label ?? key).join('、')
}

function openImageExport(row: ShareListRead) {
  imageExportToken.value = row.token
  showImageExport.value = true
}

async function copyLink(token: string) {
  try {
    await navigator.clipboard.writeText(`${window.location.origin}/share/${token}`)
    message.success('分享链接已复制')
  } catch {
    message.warning('复制失败，请手动复制')
  }
}

const columns = preventTableColumnCompression<ShareListRead>([
  {
    title: '类型',
    key: 'share_type',
    width: tableColumnWidths.status,
    render: (row) =>
      h(
        NTag,
        { size: 'small', bordered: false, round: true, type: 'primary' },
        { default: () => shareTypeLabels[row.share_type] },
      ),
  },
  { title: '条数', key: 'item_count', width: 80, align: 'right' },
  {
    title: '展示列',
    key: 'columns',
    width: 150,
    render: (row) => {
      const columns = row.columns
      if (columns == null)
        return h(
          NTag,
          {
            size: 'small',
            bordered: false,
            round: true,
            type: 'success',
            title: columnLabels(row),
          },
          { default: () => '默认' },
        )
      return h(
        NTag,
        { size: 'small', bordered: false, round: true, type: 'info', title: columnLabels(row) },
        { default: () => `已展示 ${columns.length} 列` },
      )
    },
  },
  {
    title: '失效时间',
    key: 'expires_at',
    width: tableColumnWidths.datetime,
    render: (row) =>
      row.expires_at
        ? formatShanghaiTime(row.expires_at)
        : h(
            NTag,
            { size: 'small', bordered: false, round: true, type: 'success' },
            { default: () => '永久' },
          ),
  },
  {
    title: '创建时间',
    key: 'created_at',
    width: tableColumnWidths.datetime,
    render: (row) => formatShanghaiTime(row.created_at),
  },
  ...(props.mineOnly
    ? []
    : [
        {
          title: '创建人',
          key: 'created_by_name',
          width: tableColumnWidths.person,
          render: (row: ShareListRead) => row.created_by_name ?? '—',
        },
      ]),
  {
    title: '操作',
    key: 'action',
    width: 250,
    render: (row) =>
      h('div', { style: 'display:flex;gap:8px' }, [
        h(
          NButton,
          { size: 'small', secondary: true, onClick: () => void copyLink(row.token) },
          { default: () => '复制链接' },
        ),
        h(
          NButton,
          { size: 'small', secondary: true, onClick: () => openImageExport(row) },
          { default: () => '导出图片' },
        ),
        h(NButton, { size: 'small', onClick: () => openEditModal(row) }, { default: () => '编辑' }),
      ]),
  },
])
</script>

<template>
  <div class="page">
    <DataTable
      storage-key="settings/share-links"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(r: ShareListRead) => r.token"
      :pagination="{ page, pageSize, total, pageSizes: [10, 20, 50, 100, 200] }"
      @update:page="changePage"
      @update:page-size="changePageSize"
    />

    <FormSurface
      :show="showEditModal"
      title="编辑分享链接"
      modal-width="min(640px, calc(100vw - 32px))"
      @update:show="showEditModal = $event"
      @close="requestClose"
      @mask-click="requestClose"
      @esc="requestClose"
    >
      <template v-if="editingShare">
        <h3 class="dialog-section-title">展示列</h3>
        <ShareColumnPicker v-model="selectedColumns" :options="columnOptions" />

        <h3 class="dialog-section-title edit-section-title--expiry">到期时间</h3>
        <p class="expiry-current">当前到期：{{ currentExpiryLabel }}</p>
        <n-radio-group v-model:value="selectedExpiry" name="share-expiry-edit">
          <n-space wrap>
            <n-radio-button
              v-for="option in expiryOptions"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </n-radio-button>
          </n-space>
        </n-radio-group>
      </template>
      <template #footer>
        <n-space justify="space-between" align="center">
          <n-button type="error" secondary :disabled="saving" @click="deleteShare">删除</n-button>
          <n-space>
            <n-button :disabled="saving" @click="requestClose">取消</n-button>
            <n-button type="primary" :loading="saving" @click="saveEdit"
              >保存修改（{{ changedFieldCount }} 项）</n-button
            >
          </n-space>
        </n-space>
      </template>
    </FormSurface>
    <ShareImageExportDialog v-model:show="showImageExport" :token="imageExportToken" />
  </div>
</template>

<style scoped>
.edit-section-title--expiry {
  margin-top: var(--dialog-section-gap);
}

.expiry-current {
  margin: 0 0 var(--dialog-section-title-gap);
  color: var(--color-text-muted);
  font-size: var(--dialog-body-size);
  line-height: var(--dialog-body-line-height);
}
</style>
