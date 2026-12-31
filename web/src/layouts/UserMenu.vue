<script setup lang="ts">
import { computed, h, ref, type Component as VueComponent } from 'vue'
import { useRouter } from 'vue-router'
import { NIcon, useMessage, type MenuOption } from 'naive-ui'
import { PersonCircleOutline, SettingsOutline, ShareSocialOutline } from '@vicons/ionicons5'
import AccountSettingsModal from '@/components/AccountSettingsModal.vue'
import { useAuthStore } from '@/stores/auth'
import { useProjectStore } from '@/stores/project'
import { useThemeStore } from '@/stores/theme'
import { activeBackendIndex, backendCandidates, selectBackend } from '@/api/backend'
import { buildThemeMenuSubmenu, isThemeModeKey } from '@/layouts/appearanceMenu'
import { buildTableModeSubmenu, isTableModeKey } from '@/layouts/tableModeMenu'
import { buildConsoleSwitchMenu, consoleSwitchRouteName } from '@/layouts/consoleSwitchMenu'
import { buildAccountExitMenu, EXIT_WEBVIEW_KEY, LOGOUT_KEY } from '@/layouts/accountMenu'
import { exitMiniProgramWebview, isMiniProgramWebview } from '@/utils/miniProgramWebview'
import {
  backendIndexFromMenuKey,
  buildBackendMenuSubmenu,
  isBackendMenuKey,
} from '@/layouts/backendMenu'
import { resetAppTabs } from '@/composables/useAppTabs'
import {
  useDropdownSafeTriangle,
  userMenuDropdownMenuProps,
} from '@/composables/useDropdownSafeTriangle'
import { useTableMode } from '@/composables/useTableMode'

const props = withDefaults(
  defineProps<{
    /** 侧栏折叠时只保留用户图标；移动端抽屉与展开态显示用户名与权限摘要。 */
    collapsed?: boolean
    /**
     * 下拉浮层的 z-index。移动端抽屉内的菜单会 teleport 到 body，默认 z-index auto
     * 会被抽屉（Naive 从 2000 起）盖住，需要由调用方指定高于抽屉的值。
     */
    zIndex?: number
    /** 管理端菜单把入口换成「返回业务系统」，与业务端的「管理控制台」对称。 */
    admin?: boolean
    /** 切换系统后收起移动端抽屉。 */
    onNavigate?: () => void
  }>(),
  { admin: false, onNavigate: undefined, zIndex: undefined },
)

const router = useRouter()
const auth = useAuthStore()
const project = useProjectStore()
const theme = useThemeStore()
const table = useTableMode()
const message = useMessage()
/** 小程序 web-view 内不提供退出登录，改为「退出网页版」返回小程序首页。 */
const miniProgramWebview = isMiniProgramWebview()
// 级联子菜单（外观 / 表格 / 线路）的「安全三角区」：斜向移入子菜单时不被其它菜单项截胡
useDropdownSafeTriangle()
/** 「用户设置」弹窗：个人资料只读，只能改密码与复制自己的 MCP 令牌。 */
const showAccountSettings = ref(false)

/** 统一用组件库图标（Naive UI 的 NIcon + @vicons/ionicons5），尺寸与居中由 n-menu 控制。 */
const renderIcon = (icon: VueComponent) => () => h(NIcon, null, { default: () => h(icon) })

const displayName = computed(() => auth.user?.display_name || auth.user?.username || '未登录')
/** 权限摘要：系统管理 / 各模块读写 / 只读，替代原来的角色名（权限位是唯一事实源）。 */
const permissionLabel = computed(() => {
  const perms = auth.user?.permissions ?? []
  if (perms.length === 0) return '未分配权限'
  if (perms.includes('system:admin')) return '系统管理'
  const modules: Array<[string, string]> = [
    ['warehouse', '二级库 Pro'],
    ['lite', '二级库 Lite'],
    ['purchase', '申购'],
    ['huaxing', '华星'],
    ['codes', '编码库'],
    ['ledger', '台账'],
    ['hazard', '隐患'],
    ['work', '工作管理'],
  ]
  const writable = modules.filter(([key]) => perms.includes(`${key}:write`))
  if (writable.length > 0) return writable.map(([, label]) => `${label}读写`).join(' / ')
  const readable = modules.filter(([key]) => perms.includes(`${key}:read`))
  return readable.length > 0 ? '只读' : '未分配权限'
})

/* ============ 左下角用户下拉：外观（自动 / 浅色 / 深色）+ 表格 + 线路 ============
 * 入口在侧栏（移动端在抽屉）左下角，下拉向上展开，子菜单向右浮现；
 * 斜向移入子菜单时按安全三角区保持展开（useDropdownSafeTriangle）。
 * 「外观」一级同样是二级菜单：当前档位显示对勾，父项图标反映当前实际明暗；
 * 菜单结构在 appearanceMenu.ts（有单测）。
 * 「线路」只在配置了多条后端地址时出现：当前线路显示对勾，切换后整页刷新；
 * 菜单结构在 backendMenu.ts（有单测）。 */
const userMenuOptions = computed<MenuOption[]>(() => [
  ...buildThemeMenuSubmenu(theme.mode, theme.isDark, renderIcon),
  ...buildTableModeSubmenu(table.mode.value, renderIcon),
  ...buildBackendMenuSubmenu(backendCandidates(), activeBackendIndex(), renderIcon),
  ...buildConsoleSwitchMenu(props.admin, auth.can('system:admin'), renderIcon),
  { type: 'divider', key: 'account-divider' },
  { label: '我的分享', key: 'my-shares', icon: renderIcon(ShareSocialOutline) },
  { label: '用户设置', key: 'account-settings', icon: renderIcon(SettingsOutline) },
  buildAccountExitMenu(miniProgramWebview, renderIcon),
])

/** 用户菜单选择：退出登录 / 退出网页版 + 外观三档 + 线路切换。 */
function onUserMenuSelect(key: string) {
  if (key === 'my-shares') {
    props.onNavigate?.()
    void router.push({ name: 'my-shares' })
    return
  }
  if (key === 'account-settings') {
    showAccountSettings.value = true
    return
  }
  if (key === EXIT_WEBVIEW_KEY) {
    void exitWebVersion()
    return
  }
  if (key === LOGOUT_KEY) {
    logout()
    return
  }
  const consoleRoute = consoleSwitchRouteName(key)
  if (consoleRoute) {
    props.onNavigate?.()
    void router.push({ name: consoleRoute })
    return
  }
  if (isThemeModeKey(key)) {
    theme.setMode(key)
    return
  }
  if (isTableModeKey(key)) {
    table.setMode(key)
    return
  }
  if (isBackendMenuKey(key)) {
    const index = backendIndexFromMenuKey(key)
    // 页面大量使用 keep-alive，换线路后整页刷新，避免继续显示上一条线路的数据。
    if (index !== null && selectBackend(index)) location.reload()
  }
}

function logout() {
  auth.logout()
  // 退出登录同时清掉项目选择：同一标签页换账号登录后要重新解析当前项目
  project.clear()
  // 标签页也全部作废：换账号后不能还留着上一个账号打开的页面（含权限不同的菜单）
  resetAppTabs()
  void router.push({ name: 'login' })
}

/** 退出网页版：回到小程序首页（只在小程序 web-view 内显示该入口）。 */
async function exitWebVersion() {
  try {
    await exitMiniProgramWebview()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '退出网页版失败，请重试')
  }
}
</script>

<template>
  <n-dropdown
    :options="userMenuOptions"
    :z-index="zIndex"
    :menu-props="userMenuDropdownMenuProps"
    placement="top-start"
    trigger="click"
    @select="onUserMenuSelect"
  >
    <button
      type="button"
      class="user-menu-trigger"
      :class="{ compact: collapsed }"
      aria-label="打开用户菜单"
    >
      <span class="user-menu-icon" aria-hidden="true">
        <n-icon :size="18"><PersonCircleOutline /></n-icon>
      </span>
      <span v-if="!collapsed" class="user-summary">
        <span class="user-name">{{ displayName }}</span>
        <span class="user-role">{{ permissionLabel }}</span>
      </span>
      <span v-if="!collapsed" class="user-menu-caret" aria-hidden="true" />
    </button>
  </n-dropdown>
  <AccountSettingsModal v-model:show="showAccountSettings" />
</template>

<style scoped>
/* 默认轻量，仅悬停与键盘聚焦时用主色浅背景 + 弱边框（与侧栏菜单项的交互一致） */
.user-menu-trigger {
  display: flex;
  width: 100%;
  min-height: 44px;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border: 1px solid transparent;
  border-radius: 10px;
  color: inherit;
  background: transparent;
  cursor: pointer;
  transition:
    background-color 0.2s ease,
    border-color 0.2s ease;
}
.user-menu-trigger:hover,
.user-menu-trigger:focus-visible {
  border-color: var(--color-primary-border);
  background: var(--color-primary-soft);
  outline: none;
}
.user-menu-trigger.compact {
  justify-content: center;
  padding: 6px 0;
}
.user-menu-icon {
  display: grid;
  flex: none;
  place-items: center;
  color: var(--color-text-muted);
}
.user-summary {
  display: grid;
  flex: 1 1 auto;
  min-width: 0;
  gap: 2px;
  text-align: left;
}
.user-name,
.user-role {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.user-name {
  color: var(--color-text-strong);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.25;
}
.user-role {
  color: var(--color-text-muted);
  font-size: 12px;
  line-height: 1.25;
}
/* 下拉向上展开，箭头指向上方 */
.user-menu-caret {
  flex: none;
  width: 7px;
  height: 7px;
  margin-top: 3px;
  border-right: 1.5px solid var(--color-text-muted);
  border-bottom: 1.5px solid var(--color-text-muted);
  transform: rotate(-135deg);
}
</style>
