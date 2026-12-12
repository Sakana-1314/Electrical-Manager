<script setup lang="ts">
/**
 * 一级编辑表单的统一「表面」：默认右侧抽屉，可切换为居中弹窗。
 *
 * - 抽屉：header / footer 固定，只有内容区滚动；窄屏宽度 100vw。
 * - 弹窗：沿用 `preset="card"` 的既有宽度与全局排版令牌。
 * - 偏好按 `storageKey` 记在 localStorage（`form.surface:<key>`），下次打开沿用。
 * - 关闭语义不在这里做判断：点遮罩 / ESC / 右上角 × 分别 emit `mask-click` / `esc` / `close`，
 *   由调用方接 `useMaskCloseGuard`（详情弹窗必须拦住误触）。
 * - 二级弹窗（抽屉 / 弹窗里再打开的确认、选择器）不使用本组件，继续用 NModal。
 */
import { computed, ref, watch } from 'vue'
import { NButton, NDrawer, NDrawerContent, NModal } from 'naive-ui'

type Surface = 'drawer' | 'modal'

const props = withDefaults(
  defineProps<{
    show: boolean
    /** 偏好键：同一实体的抽屉 / 弹窗选择跨页面共享 */
    storageKey: string
    title: string
    /** 抽屉宽度（默认 640，移动端自动收成 100vw） */
    drawerWidth?: string | number
    /** 弹窗宽度（沿用各表单原来的宽度） */
    modalWidth?: string | number
    /** 详情弹窗标记（沿用 data-detail-modal 的测试与关闭接线） */
    detail?: boolean
    draggable?: boolean
  }>(),
  {
    drawerWidth: 'min(680px, 100vw)',
    modalWidth: 'min(720px, calc(100vw - 24px))',
    detail: false,
    draggable: true,
  },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  /** 点右上角 ×（调用方接 useMaskCloseGuard） */
  close: []
  /** 点遮罩（调用方接 useMaskCloseGuard） */
  'mask-click': []
  /** 按 ESC（调用方接 useMaskCloseGuard） */
  esc: []
}>()

const SURFACE_STORAGE_PREFIX = 'form.surface:'
const surface = ref<Surface>('drawer')

function readSurface(): Surface {
  try {
    return localStorage.getItem(SURFACE_STORAGE_PREFIX + props.storageKey) === 'modal'
      ? 'modal'
      : 'drawer'
  } catch {
    return 'drawer'
  }
}

// 每次打开都按偏好决定表面：用户在上一个表单里切换不影响这一个。
watch(
  () => props.show,
  (open) => {
    if (open) surface.value = readSurface()
  },
  { immediate: true },
)

function toggleSurface() {
  surface.value = surface.value === 'drawer' ? 'modal' : 'drawer'
  try {
    localStorage.setItem(SURFACE_STORAGE_PREFIX + props.storageKey, surface.value)
  } catch {
    // 隐私模式 / 存储被禁用时只影响记忆，不影响本次切换。
  }
}

const detailAttrs = computed(() => (props.detail ? { 'data-detail-modal': '' } : {}))
</script>

<template>
  <n-drawer
    v-if="surface === 'drawer'"
    :show="show"
    placement="right"
    :width="drawerWidth"
    :mask-closable="false"
    :close-on-esc="false"
    class="form-surface-drawer"
    @update:show="emit('update:show', $event)"
    @mask-click="emit('mask-click')"
    @esc="emit('esc')"
  >
    <n-drawer-content
      :closable="false"
      :native-scrollbar="false"
      :body-content-style="{ padding: 'var(--dialog-content-padding)' }"
      v-bind="detailAttrs"
    >
      <template #header>
        <div class="form-surface-header">
          <span class="form-surface-title">{{ title }}</span>
          <div class="form-surface-header-extra">
            <slot name="header-extra" />
            <n-button quaternary size="tiny" @click="toggleSurface">切换为弹窗</n-button>
            <n-button quaternary circle size="tiny" aria-label="关闭" @click="emit('close')">
              ×
            </n-button>
          </div>
        </div>
      </template>
      <slot />
      <template v-if="$slots.footer" #footer>
        <slot name="footer" />
      </template>
    </n-drawer-content>
  </n-drawer>

  <n-modal
    v-else
    :show="show"
    preset="card"
    :draggable="draggable"
    :closable="false"
    :style="{ width: modalWidth }"
    :mask-closable="false"
    :close-on-esc="false"
    v-bind="detailAttrs"
    @update:show="emit('update:show', $event)"
    @mask-click="emit('mask-click')"
    @esc="emit('esc')"
    @close="emit('close')"
  >
    <template #header>
      <div class="form-surface-header">
        <span class="form-surface-title">{{ title }}</span>
        <div class="form-surface-header-extra">
          <slot name="header-extra" />
          <n-button quaternary size="tiny" @click="toggleSurface">切换为抽屉</n-button>
          <n-button quaternary circle size="tiny" aria-label="关闭" @click="emit('close')">
            ×
          </n-button>
        </div>
      </div>
    </template>
    <slot />
    <template v-if="$slots.footer" #footer>
      <slot name="footer" />
    </template>
  </n-modal>
</template>
