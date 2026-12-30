<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useMessage } from 'naive-ui'
import type { SharePublicView, ShareType } from '@/api/generated'
import { shareApi } from '@/api/share'
import FormSurface from '@/components/FormSurface.vue'
import { formatShanghaiTime } from '@/utils/time'
import { downloadBlob } from '@/utils/download'
import { renderShareImages, resolveShareImageColumns, type ShareImageRow } from '@/utils/shareImage'

const props = withDefaults(
  defineProps<{
    show: boolean
    token: string
    /** 已有分享数据时直接复用，避免重复请求公开详情。 */
    view?: SharePublicView | null
  }>(),
  { view: null },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
}>()

const message = useMessage()
const shareTypeLabels: Record<ShareType, string> = {
  purchase_plan: '申购计划',
  purchase_record: '申购记录',
  ledger_item: '台账',
}
const loading = ref(false)
const error = ref('')
const images = ref<Array<{ url: string; blob: Blob; filename: string }>>([])
let objectUrls: string[] = []
let runId = 0

function revokeImageUrls() {
  for (const url of objectUrls) URL.revokeObjectURL(url)
  objectUrls = []
}

function clearImages() {
  revokeImageUrls()
  images.value = []
}

function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('小程序码加载失败'))
    img.src = url
  })
}

function timestampLabel(): string {
  const now = new Date()
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}_${pad(now.getHours())}${pad(now.getMinutes())}`
}

async function generate() {
  if (!props.token) return
  const currentRun = ++runId
  loading.value = true
  error.value = ''
  clearImages()
  let qrObjectUrl = ''
  try {
    const [view, qrBlob] = await Promise.all([
      props.view ? Promise.resolve(props.view) : shareApi.getShare(props.token),
      shareApi.getShareMiniProgramCode(props.token),
    ])
    if (currentRun !== runId) return
    const columns = resolveShareImageColumns(view.share_type, view.columns)
    if (columns.length === 0) throw new Error('分享未选择可导出图片的列')
    qrObjectUrl = URL.createObjectURL(qrBlob)
    const qrImage = await loadImage(qrObjectUrl)
    if (currentRun !== runId) return
    const typeLabel = shareTypeLabels[view.share_type] ?? view.share_type
    const blobs = await renderShareImages({
      shareType: view.share_type,
      columns,
      rows: (view.items ?? []) as ShareImageRow[],
      title: typeLabel,
      titleSuffix: '分享',
      metaLines: [`共 ${view.item_count} 条 · 分享时间 ${formatShanghaiTime(view.created_at)}`],
      qrImage,
    })
    if (currentRun !== runId) return
    const stamp = timestampLabel()
    images.value = blobs.map((blob, index) => {
      const url = URL.createObjectURL(blob)
      objectUrls.push(url)
      const suffix = blobs.length > 1 ? `_${index + 1}` : ''
      return { url, blob, filename: `分享_${typeLabel}_${stamp}${suffix}.png` }
    })
  } catch (err) {
    if (currentRun !== runId) return
    error.value = err instanceof Error ? err.message : '生成图片失败'
  } finally {
    if (qrObjectUrl) URL.revokeObjectURL(qrObjectUrl)
    if (currentRun === runId) loading.value = false
  }
}

function saveImage(image: { blob: Blob; filename: string }) {
  downloadBlob(image.blob, image.filename)
  message.success('图片已保存')
}

function close() {
  runId++
  loading.value = false
  emit('update:show', false)
}

watch(
  () => [props.show, props.token] as const,
  ([visible]) => {
    if (visible) {
      void generate()
    } else {
      runId++
      loading.value = false
      clearImages()
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  runId++
  clearImages()
})
</script>

<template>
  <FormSurface
    :show="show"
    title="导出图片"
    modal-width="min(1080px, calc(100vw - 24px))"
    @update:show="emit('update:show', $event)"
    @close="close"
    @mask-click="close"
    @esc="close"
  >
    <div class="share-image-body">
      <div v-if="loading" class="share-image-state">正在生成图片…</div>
      <div v-else-if="error" class="share-image-state share-image-error">
        <span>{{ error }}</span>
        <n-button size="small" @click="generate">重试</n-button>
      </div>
      <template v-else>
        <div v-for="(image, index) in images" :key="image.url" class="share-image-item">
          <img :src="image.url" :alt="image.filename" class="share-image-preview" />
          <div v-if="images.length > 1" class="share-image-page-actions">
            <n-button size="small" secondary @click="saveImage(image)">
              保存第 {{ index + 1 }} 张
            </n-button>
          </div>
        </div>
      </template>
    </div>
    <template #footer>
      <n-space justify="end">
        <n-button @click="close">关闭</n-button>
        <n-button
          v-if="!loading && !error && images.length === 1"
          type="primary"
          @click="saveImage(images[0])"
        >
          保存图片
        </n-button>
      </n-space>
    </template>
  </FormSurface>
</template>

<style scoped>
.share-image-body {
  max-height: min(68vh, 760px);
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.share-image-state {
  display: flex;
  min-height: 160px;
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: var(--color-text-muted);
  font-size: var(--dialog-body-size);
}

.share-image-error {
  color: var(--color-danger);
}

.share-image-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.share-image-preview {
  display: block;
  max-width: 100%;
  height: auto;
  border: 1px solid var(--color-border-subtle);
  border-radius: 8px;
  /* 分享图本身是白底成品图，预览底与成品保持一致 */
  background: var(--color-scan-surface);
}

.share-image-page-actions {
  display: flex;
  justify-content: center;
}
</style>
