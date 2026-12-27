<script setup lang="ts">
import { computed, nextTick, ref, watch, type CSSProperties } from 'vue'
import { NIcon } from 'naive-ui'
import { CheckmarkOutline } from '@vicons/ionicons5'
import {
  runContextMenuAction,
  closeContextMenu,
  type ContextMenuEntry,
  type ContextMenuItem,
} from '@/composables/useContextMenu'

/**
 * 右键菜单面板（Apple HIG 菜单外观）。
 *
 * 外观：浮在内容之上的材质层——半透明底 + 高光模糊 + 极细描边 + 柔和投影，
 * 10px 圆角、5px 内边距、28px 行高、13px 字号、图标 15px；选中项为主色实底 + 白字，
 * 破坏性命令用危险色（选中时危险色实底）。见 `menus.md › Components` 与 `context-menus.md`。
 *
 * 交互：指针位置为锚点，贴近视口右 / 下边时自动翻转；键盘 ↑ ↓ / Home / End 移动、
 * Enter / Space 执行、Esc 关闭并归还焦点；Tab 直接关闭（菜单不是焦点陷阱）。
 */
const props = defineProps<{
  visible: boolean
  x: number
  y: number
  entries: ContextMenuEntry[]
}>()

const panelRef = ref<HTMLElement | null>(null)
const activeKey = ref('')
const measured = ref(false)
const position = ref({ left: 0, top: 0 })
const flipped = ref({ x: false, y: false })

const VIEWPORT_MARGIN = 8

const menuItems = computed<ContextMenuItem[]>(() =>
  props.entries.filter((entry): entry is ContextMenuItem => !('type' in entry)),
)

const panelStyle = computed<CSSProperties>(() => ({
  left: `${position.value.left}px`,
  top: `${position.value.top}px`,
  visibility: measured.value ? 'visible' : 'hidden',
  transformOrigin: `${flipped.value.x ? 'right' : 'left'} ${flipped.value.y ? 'bottom' : 'top'}`,
}))

function itemId(index: number): string {
  return `context-menu-item-${index}`
}

const activeDescendant = computed(() => {
  const index = menuItems.value.findIndex((item) => item.key === activeKey.value)
  return index >= 0 ? itemId(index) : undefined
})

/** 以指针为锚点摆放；放不下时翻到指针左 / 上侧，并始终留出 8px 视口边距。 */
function place(): void {
  const panel = panelRef.value
  if (!panel) return
  const rect = panel.getBoundingClientRect()
  let left = props.x
  let top = props.y
  let flipX = false
  let flipY = false
  if (left + rect.width > window.innerWidth - VIEWPORT_MARGIN) {
    left = props.x - rect.width
    flipX = true
  }
  if (top + rect.height > window.innerHeight - VIEWPORT_MARGIN) {
    top = props.y - rect.height
    flipY = true
  }
  position.value = {
    left: Math.round(Math.max(VIEWPORT_MARGIN, left)),
    top: Math.round(Math.max(VIEWPORT_MARGIN, top)),
  }
  flipped.value = { x: flipX, y: flipY }
  measured.value = true
}

function moveActive(step: number): void {
  const items = menuItems.value
  if (items.length === 0) return
  const current = items.findIndex((item) => item.key === activeKey.value)
  const next =
    current < 0 ? (step > 0 ? 0 : items.length - 1) : (current + step + items.length) % items.length
  activeKey.value = items[next].key
}

function onKeydown(event: KeyboardEvent): void {
  const items = menuItems.value
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      moveActive(1)
      break
    case 'ArrowUp':
      event.preventDefault()
      moveActive(-1)
      break
    case 'Home':
      event.preventDefault()
      if (items.length > 0) activeKey.value = items[0].key
      break
    case 'End':
      event.preventDefault()
      if (items.length > 0) activeKey.value = items[items.length - 1].key
      break
    case 'Enter':
    case ' ': {
      event.preventDefault()
      const target = items.find((item) => item.key === activeKey.value)
      if (target) runContextMenuAction(target)
      break
    }
    case 'Escape':
      event.preventDefault()
      closeContextMenu()
      break
    case 'Tab':
      // 菜单不困住焦点：Tab 关闭菜单，焦点回到触发前的位置
      closeContextMenu()
      break
  }
}

watch(
  () => props.visible,
  async (visible) => {
    if (!visible) {
      measured.value = false
      activeKey.value = ''
      return
    }
    // 先按指针位置隐藏渲染，量到真实尺寸后再落位，避免出现在错误位置再跳一下
    position.value = { left: props.x, top: props.y }
    measured.value = false
    activeKey.value = menuItems.value[0]?.key ?? ''
    await nextTick()
    place()
    // 面板仍在 visibility: hidden 时无法获得焦点：等样式落盘后再聚焦
    await nextTick()
    panelRef.value?.focus({ preventScroll: true })
  },
  { immediate: true },
)
</script>

<template>
  <Teleport to="body">
    <Transition name="context-menu">
      <div
        v-if="visible"
        ref="panelRef"
        class="context-menu"
        role="menu"
        aria-label="操作菜单"
        :aria-activedescendant="activeDescendant"
        :style="panelStyle"
        tabindex="-1"
        @contextmenu.prevent
        @keydown="onKeydown"
      >
        <template v-for="entry in entries" :key="entry.key">
          <div
            v-if="'type' in entry"
            class="context-menu__separator"
            role="separator"
            aria-orientation="horizontal"
          />
          <button
            v-else
            :id="itemId(menuItems.findIndex((item) => item.key === entry.key))"
            type="button"
            class="context-menu__item"
            :class="{
              'is-active': entry.key === activeKey,
              'is-selected': entry.checked,
              'is-destructive': entry.destructive,
            }"
            role="menuitem"
            tabindex="-1"
            @mouseenter="activeKey = entry.key"
            @click="runContextMenuAction(entry)"
          >
            <span class="context-menu__icon" aria-hidden="true">
              <n-icon v-if="entry.checked" :size="15"><CheckmarkOutline /></n-icon>
              <n-icon v-else-if="entry.icon" :size="15">
                <component :is="entry.icon" />
              </n-icon>
            </span>
            <span class="context-menu__label">{{ entry.label }}</span>
          </button>
        </template>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
/* 材质层：半透明底 + 高斯模糊，让表格与内容在菜单下仍可感知（不是一块纯色方块）。
 * 描边、投影、底色取自主题令牌，明暗两档各一套。 */
.context-menu {
  position: fixed;
  z-index: 3000;
  box-sizing: border-box;
  max-width: 280px;
  max-height: calc(100vh - 16px);
  padding: 5px;
  overflow-y: auto;
  border: 1px solid var(--color-menu-border);
  border-radius: 12px;
  background: var(--color-menu-surface);
  box-shadow: var(--shadow-menu);
  color: var(--color-text-strong);
  font-size: 13px;
  line-height: 1.4;
  outline: none;
  overscroll-behavior: contain;
  -webkit-backdrop-filter: blur(var(--blur-menu)) saturate(180%);
  backdrop-filter: blur(var(--blur-menu)) saturate(180%);
  user-select: none;
}

.context-menu__item {
  display: flex;
  width: 100%;
  min-width: 168px;
  height: 30px;
  align-items: center;
  gap: 8px;
  padding: 0 8px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: default;
}

/* 悬停 / 键盘移动：浅灰垫底，文字保持原色（不抢内容） */
.context-menu__item.is-active {
  background: var(--color-menu-hover);
}

/* 选中 / 当前生效项：浅蓝垫底 + 主色文字，与下拉菜单的 optionColorActive 同一套令牌 */
.context-menu__item.is-selected {
  background: var(--color-menu-selected);
  color: var(--color-menu-selected-text);
}

.context-menu__item.is-selected.is-active {
  background: var(--color-menu-selected-hover);
}

.context-menu__item.is-destructive {
  color: var(--color-danger);
}

.context-menu__item.is-destructive.is-active {
  background: var(--color-menu-hover);
  color: var(--color-danger);
}

.context-menu__icon {
  display: grid;
  flex: none;
  width: 16px;
  place-items: center;
}

.context-menu__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.context-menu__separator {
  height: 1px;
  margin: 4px 6px;
  background: var(--color-menu-separator);
}

.context-menu-enter-active {
  transition:
    opacity 0.12s ease,
    transform 0.12s ease;
}

.context-menu-leave-active {
  transition: opacity 0.08s ease;
}

.context-menu-enter-from {
  opacity: 0;
  transform: scale(0.96);
}

.context-menu-leave-to {
  opacity: 0;
}

/* 降低透明度：退化为不透明底，文字始终压在实底上 */
@media (prefers-reduced-transparency: reduce) {
  .context-menu {
    background: var(--color-surface);
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
  }
}

/* 增强对比度：描边与分隔线加深一档 */
@media (prefers-contrast: more) {
  .context-menu {
    border-color: var(--color-border);
  }
  .context-menu__separator {
    background: var(--color-border);
  }
}

@media (prefers-reduced-motion: reduce) {
  .context-menu-enter-active,
  .context-menu-leave-active {
    transition: none;
  }
  .context-menu-enter-from {
    transform: none;
  }
}
</style>
