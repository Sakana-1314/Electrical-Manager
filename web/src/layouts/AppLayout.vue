<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, type RouteLocationNormalizedLoaded } from 'vue-router'
import { type MenuOption } from 'naive-ui'
import { MenuOutline } from '@vicons/ionicons5'
import { useMediaQuery } from '@vueuse/core'
import { useAuthStore } from '@/stores/auth'
import { buildMainMenu } from '@/layouts/mainMenu'
import { buildAdminMenu } from '@/layouts/adminMenu'
import AppTabs from '@/layouts/AppTabs.vue'
import UserMenu from '@/layouts/UserMenu.vue'
import BackToTopButton from '@/components/BackToTopButton.vue'
import { LOGO_MARK_URL } from '@/constants/branding'
import { isTabRoute, MAX_APP_TABS, useAppTabs } from '@/composables/useAppTabs'
import { accordionExpandedKeys, groupKeyForRoute } from '@/layouts/menuAccordion'
import {
  BACK_TO_TOP_THRESHOLD,
  setScrollToTopHandler,
  useBackToTop,
} from '@/composables/useBackToTop'

const props = withDefaults(defineProps<{ admin?: boolean }>(), { admin: false })

const route = useRoute()
const auth = useAuthStore()
const collapsed = ref(false)
// 移动端断点：≤768px 时侧边栏切换为抽屉导航
const isMobile = useMediaQuery('(max-width: 768px)')
const drawerOpen = ref(false)
const closeDrawer = () => {
  drawerOpen.value = false
}

const { tabCacheKey } = useAppTabs()

/** 当前页是否作为标签页打开（决定走 keep-alive 还是每次重新挂载）。 */
function isTabPage(current: RouteLocationNormalizedLoaded): boolean {
  return isTabRoute(current) && typeof current.name === 'string'
}

/**
 * 导航项在 `layouts/mainMenu.ts` / `layouts/adminMenu.ts` 里拼装（纯逻辑）：
 * 业务端按权限位过滤一级项；管理端使用固定的系统管理菜单。
 */
const menuOptions = computed<MenuOption[]>(() =>
  props.admin
    ? buildAdminMenu({ onNavigate: closeDrawer })
    : buildMainMenu({
        can: (permission) => auth.can(permission),
        onNavigate: closeDrawer,
      }),
)
const brandTitle = computed(() => (props.admin ? '管理控制台' : '电气无忧'))

/**
 * 折叠分组做成手风琴：左侧菜单同时只展开一个分组。
 * 用户点开另一个分组时前一个自动收起；进入某个页面时自动展开它所在的分组。
 */
const expandedKeys = ref<string[]>([])
function onUpdateExpandedKeys(keys: string[]) {
  expandedKeys.value = accordionExpandedKeys(expandedKeys.value, keys)
}
/** 侧栏高亮键：详情页等非菜单子页面通过 meta.menuKey 指向所属菜单项。 */
const activeMenuKey = computed(() => String(route.meta.menuKey || route.name || ''))
watch(
  () => activeMenuKey.value,
  (key) => {
    const group = groupKeyForRoute(menuOptions.value, key || null)
    if (group) expandedKeys.value = [group]
  },
  { immediate: true },
)

/**
 * 侧栏与移动抽屉都改成纵向弹性容器：品牌行、菜单、左下角用户菜单三段。
 * 覆盖 Naive UI 滚动容器自带的 `overflow: auto`，让滚动只发生在菜单区，
 * 用户菜单固定在左下角、不随菜单滚走。
 */
const panelColumnStyle = { display: 'flex', flexDirection: 'column', overflow: 'hidden' }

/**
 * 滚动与回到顶部：
 * - 桌面端导航条固定在内容区上方，只有 n-layout-content 内的页面内容滚动；
 * - 手机端不使用固定顶部布局，导航条与筛选 / 表格随外层滚动容器（.app-shell > .n-layout-scroll-container）自然滚动；
 * - 回到顶部按钮同时接管桌面内容区滚动、手机外层滚动、桌面表体与移动端卡片内部滚动：
 *   任一可滚动区域向下滚过 360px 即出现，点击平滑滚回各自顶部。
 * 未选中行时由这里渲染独立圆钮；选中行后圆钮并入 DataTable 底部悬浮条左侧（见 useBackToTop）。
 */
type ContentScrollTo = (options: { top: number; behavior: 'auto' | 'smooth' }) => void
const contentRef = ref<{ scrollTo: ContentScrollTo; $el?: unknown } | null>(null)
const { showBackToTop } = useBackToTop()
let contentScrollEl: HTMLElement | null = null
let outerScrollEl: HTMLElement | null = null

/** 只跟踪手机外层滚动容器、桌面页面滚动容器、桌面表体与卡片列表，避免把其它局部滚动算进来。 */
function isTrackedScroller(target: HTMLElement): boolean {
  if (target === outerScrollEl) return true
  if (target.classList.contains('mobile-table-cards')) return true
  if (!target.classList.contains('n-scrollbar-container')) return false
  if (target.closest('.data-table') !== null) return true
  // 桌面页面级滚动容器：.app-content > .n-scrollbar > .n-scrollbar-container
  return target.parentElement?.parentElement === contentScrollEl
}

function onContentScroll(event: Event): void {
  const target = event.target
  if (!(target instanceof HTMLElement) || !isTrackedScroller(target)) return
  const visible = target.scrollTop > BACK_TO_TOP_THRESHOLD
  if (visible !== showBackToTop.value) showBackToTop.value = visible
}

function refreshBackToTopState(): void {
  const root = contentScrollEl
  if (!root) {
    showBackToTop.value = false
    return
  }
  const pageScroller = root.querySelector<HTMLElement>('.n-scrollbar-container')
  const nestedScrollers = root.querySelectorAll<HTMLElement>(
    '.data-table .n-scrollbar-container, .data-table .mobile-table-cards',
  )
  showBackToTop.value =
    (outerScrollEl?.scrollTop ?? 0) > BACK_TO_TOP_THRESHOLD ||
    (pageScroller?.scrollTop ?? 0) > BACK_TO_TOP_THRESHOLD ||
    Array.from(nestedScrollers).some((el) => el.scrollTop > BACK_TO_TOP_THRESHOLD)
}

function scrollContentToTop(): void {
  const reduced =
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  const behavior: 'auto' | 'smooth' = reduced ? 'auto' : 'smooth'
  outerScrollEl?.scrollTo({ top: 0, behavior })
  contentRef.value?.scrollTo({ top: 0, behavior })
  const nestedScrollers = contentScrollEl?.querySelectorAll<HTMLElement>(
    '.data-table .n-scrollbar-container, .data-table .mobile-table-cards',
  )
  nestedScrollers?.forEach((el) => {
    if (el.scrollTop > 0) el.scrollTo({ top: 0, behavior })
  })
  showBackToTop.value = false
}

onMounted(() => {
  const el = contentRef.value?.$el
  if (!(el instanceof HTMLElement)) return
  contentScrollEl = el
  outerScrollEl =
    el.closest('.app-shell')?.querySelector<HTMLElement>(':scope > .n-layout-scroll-container') ??
    null
  // 滚动事件不冒泡，window 捕获阶段才能同时接到手机外层滚动容器、桌面内容区与表体滚动容器
  window.addEventListener('scroll', onContentScroll, true)
  setScrollToTopHandler(scrollContentToTop)
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onContentScroll, true)
  contentScrollEl = null
  outerScrollEl = null
  setScrollToTopHandler(null)
  showBackToTop.value = false
})

watch(
  () => route.fullPath,
  () => {
    void nextTick(refreshBackToTopState)
  },
)
</script>

<template>
  <n-layout :has-sider="!isMobile" class="app-shell">
    <!-- 侧栏几何：展开 180px / 折叠 64px；菜单字号 13px 在 theme.ts 的 Menu 覆盖里（见 UI 设计规范「侧栏导航」） -->
    <n-layout-sider
      v-if="!isMobile"
      bordered
      collapse-mode="width"
      :collapsed-width="64"
      :width="180"
      :collapsed="collapsed"
      :content-style="panelColumnStyle"
      show-trigger
      @collapse="collapsed = true"
      @expand="collapsed = false"
    >
      <div class="brand" :class="{ compact: collapsed }">
        <img class="brand-mark" :src="LOGO_MARK_URL" alt="系统 Logo" />
        <span v-if="!collapsed">{{ brandTitle }}</span>
      </div>
      <n-menu
        class="sider-menu"
        :collapsed="collapsed"
        :collapsed-width="64"
        :icon-size="16"
        :collapsed-icon-size="18"
        :options="menuOptions"
        :value="activeMenuKey"
        :expanded-keys="expandedKeys"
        @update:expanded-keys="onUpdateExpandedKeys"
      />
      <!-- 用户菜单固定在侧栏左下角：外观（自动 / 浅色 / 深色）+ 线路 + 退出登录 -->
      <div class="sider-user">
        <UserMenu :collapsed="collapsed" :admin="admin" :on-navigate="closeDrawer" />
      </div>
    </n-layout-sider>
    <div class="app-main">
      <!-- 顶部导航条：所有视口共用一条很矮的条（桌面 40px / 移动端 48px）。
           导航条本体就是标签栏（AppTabs），当前页由激活标签呈现，不再单独写页面名，
           避免同一页面名在标题与标签上出现两次；移动端没有侧栏，左侧额外放抽屉入口。
           导航条固定在内容区上方，不随页面内容滚动。 -->
      <n-layout-header bordered class="app-topbar" :class="{ 'is-mobile': isMobile }">
        <button
          v-if="isMobile"
          type="button"
          class="menu-toggle"
          aria-label="打开导航菜单"
          @click="drawerOpen = true"
        >
          <n-icon :size="18"><MenuOutline /></n-icon>
        </button>
        <AppTabs />
      </n-layout-header>
      <n-layout-content ref="contentRef" class="app-content" :native-scrollbar="false">
        <!-- 标签页里的页面全部 keep-alive（上限与标签数一致，均为 8）：
             切标签只做激活 / 停用，不重新挂载、不重新请求数据；
             关闭标签或超限淘汰时把实例代号 +1，下次打开是干净的新实例。
             非标签页（登录、分享、入库 / 出库单据）不进缓存，保持原有每次进入重新初始化。
             缓存键按「页面名 + 实例代号」：入库 / 出库共用 OperationEditorView 时也不会互相串数据。 -->
        <router-view v-slot="{ Component, route: currentRoute }">
          <keep-alive :max="MAX_APP_TABS">
            <component
              :is="Component"
              v-if="isTabPage(currentRoute)"
              :key="tabCacheKey(String(currentRoute.name))"
            />
          </keep-alive>
          <component
            :is="Component"
            v-if="!isTabPage(currentRoute)"
            :key="String(currentRoute.name)"
          />
        </router-view>
      </n-layout-content>
    </div>
  </n-layout>

  <BackToTopButton v-if="showBackToTop" class="back-to-top" @click="scrollContentToTop" />

  <!-- 移动端抽屉导航：底部同样固定用户菜单（与桌面侧栏同一组件） -->
  <n-drawer
    v-model:show="drawerOpen"
    placement="left"
    :width="250"
    :z-index="2000"
    :content-style="panelColumnStyle"
    aria-label="导航菜单"
  >
    <div class="drawer-brand">
      <img class="brand-mark" :src="LOGO_MARK_URL" alt="系统 Logo" />
      <span>{{ brandTitle }}</span>
    </div>
    <n-menu
      class="drawer-menu"
      :icon-size="16"
      :options="menuOptions"
      :value="activeMenuKey"
      :expanded-keys="expandedKeys"
      @update:expanded-keys="onUpdateExpandedKeys"
      @update:value="closeDrawer"
    />
    <div class="drawer-user">
      <!-- 抽屉内的下拉浮层挂在 body 上，必须显式高于抽屉（2000），否则会被抽屉与遮罩压住 -->
      <UserMenu :z-index="2001" :admin="admin" :on-navigate="closeDrawer" />
    </div>
  </n-drawer>
</template>

<style scoped>
.app-shell {
  height: 100vh;
  background: var(--color-bg);
}
.brand {
  flex: none;
  height: 68px;
  display: flex;
  align-items: center;
  gap: 10px;
  /* 200 → 180px 时品牌名放不下，字号与左右内边距同步收一档（Logo 尺寸见 .brand-mark） */
  padding: 0 13px;
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-strong);
  font-size: 15px;
  font-weight: 650;
  white-space: nowrap;
}
/* 品牌名比折叠阈值长，极窄侧栏 / 大字号系统设置下省略而不换行挤压 */
.brand > span,
.drawer-brand > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.brand.compact {
  justify-content: center;
  padding: 0;
}
.brand-mark {
  width: 30px;
  height: 30px;
  object-fit: contain;
  flex: none;
}
/* 菜单区独占剩余高度并自行滚动：用户菜单始终贴在左下角 */
.sider-menu {
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  padding-bottom: 8px;
}
.sider-user {
  flex: none;
  padding: 8px 10px 12px;
  border-top: 1px solid var(--color-border-subtle);
}
/* 右侧内容列：导航条固定在上方，只有 app-content 内部的滚动条滚动页面内容 */
.app-main {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
  height: 100%;
  overflow: hidden;
  background: var(--color-bg);
}
.app-content {
  padding: var(--page-gap);
  background: var(--page-glow), var(--color-bg);
}
.app-main > .app-content {
  flex: 1 1 0;
  min-height: 0;
}
/* 抽屉内导航 */
.drawer-brand {
  display: flex;
  flex: none;
  height: 68px;
  align-items: center;
  gap: 10px;
  padding: 0 18px;
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-strong);
  font-size: 17px;
  font-weight: 650;
  white-space: nowrap;
}
.drawer-menu {
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  padding: 8px 0;
}
.drawer-user {
  flex: none;
  padding: 10px 12px calc(12px + env(safe-area-inset-bottom));
  border-top: 1px solid var(--color-border-subtle);
}
/* 顶部导航条：很矮的一条，本体就是标签栏（AppTabs 撑满整条高度，标签上下不留白）；
   左右内边距与内容区外边距一致（--page-gap），首个「⋯」入口贴近侧栏、右侧与卡片对齐，
   内容区在导航条下方独立滚动。 */
.app-topbar {
  position: relative;
  z-index: 30;
  display: flex;
  flex: none;
  height: 40px;
  align-items: stretch;
  gap: 8px;
  padding: 0 var(--page-gap);
  background: var(--color-surface-translucent);
  backdrop-filter: blur(12px);
}
.menu-toggle {
  display: grid;
  flex: none;
  align-self: center;
  width: 36px;
  height: 36px;
  place-items: center;
  border: 1px solid transparent;
  border-radius: 9px;
  color: var(--color-text);
  background: transparent;
  cursor: pointer;
  transition:
    background-color 0.2s ease,
    border-color 0.2s ease;
}
.menu-toggle:hover,
.menu-toggle:focus-visible {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  outline: none;
}
/* 独立回顶部圆钮：固定在底部居中（外观与点击在 BackToTopButton 组件里）。
   选中行后圆钮改由 DataTable 批量悬浮条左侧渲染，独立按钮由 styles.css 的
   body:has(.data-table-bulk) 规则隐藏，避免出现两个回顶按钮。 */
.back-to-top {
  position: fixed;
  left: 50%;
  bottom: var(--floating-dock-bottom, max(20px, env(safe-area-inset-bottom)));
  z-index: 100;
  transform: translateX(-50%);
}
/* 移动端（≤768px）内容区适配 */
@media (max-width: 768px) {
  /* 手机端不做固定顶部 / 固定高度：导航条与内容一起交给外层 .n-layout-scroll-container 自然滚动 */
  .app-main {
    height: auto;
    min-height: 100%;
    overflow: visible;
  }
  .app-main > .app-content {
    flex: none;
    min-height: auto;
    height: auto;
    overflow: visible;
  }
  .app-content > :deep(.n-scrollbar) {
    height: auto;
    overflow: visible;
  }
  .app-content :deep(.n-scrollbar-container) {
    height: auto;
    overflow: visible;
  }
  /* 触摸目标留 40px，导航条只比桌面高 8px */
  .app-topbar.is-mobile {
    height: 48px;
    padding: 0 var(--page-gap);
  }
  .menu-toggle {
    width: 40px;
    height: 40px;
  }
}
</style>
