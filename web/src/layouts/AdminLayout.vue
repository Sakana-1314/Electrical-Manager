<script setup lang="ts">
import { computed, h, ref, type Component as VueComponent } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { NIcon, type MenuOption } from 'naive-ui'
import { useMediaQuery } from '@vueuse/core'
import {
  ArrowBackOutline,
  FolderOpenOutline,
  InformationCircleOutline,
  NotificationsOutline,
  PeopleOutline,
  PersonAddOutline,
  SettingsOutline,
  ShareSocialOutline,
  AttachOutline,
  MenuOutline,
} from '@vicons/ionicons5'
import UserMenu from '@/layouts/UserMenu.vue'
import { LOGO_MARK_URL } from '@/constants/branding'

/** 管理端独立外壳：侧栏只放系统管理页面，业务侧栏不再出现「系统管理」分组。 */
const route = useRoute()
const isMobile = useMediaQuery('(max-width: 768px)')
const collapsed = ref(false)
const drawerOpen = ref(false)

const renderIcon = (icon: VueComponent) => () => h(NIcon, null, { default: () => h(icon) })

const link = (label: string, name: string, icon: VueComponent): MenuOption => ({
  label: () =>
    h(
      RouterLink,
      { to: { name }, onClick: () => (drawerOpen.value = false) },
      { default: () => label },
    ),
  key: name,
  icon: renderIcon(icon),
})

const menuOptions = computed<MenuOption[]>(() => [
  link('用户管理', 'users', PeopleOutline),
  link('三方账号', 'third-party-accounts', PersonAddOutline),
  link('项目管理', 'projects', FolderOpenOutline),
  link('自定义推送', 'push-channels', NotificationsOutline),
  link('高级设置', 'advanced-settings', SettingsOutline),
  link('附件管理', 'attachments', AttachOutline),
  link('分享链接', 'share-links', ShareSocialOutline),
  link('关于', 'about', InformationCircleOutline),
  { type: 'divider', key: 'admin-divider' },
  link('返回业务系统', 'dashboard', ArrowBackOutline),
])

const activeKey = computed(() => String(route.name || 'users'))
</script>

<template>
  <n-layout has-sider class="admin-shell">
    <n-layout-sider
      v-if="!isMobile"
      bordered
      collapse-mode="width"
      :collapsed-width="64"
      :width="200"
      :collapsed="collapsed"
      show-trigger
      @collapse="collapsed = true"
      @expand="collapsed = false"
    >
      <div class="admin-sider">
        <div class="admin-brand" :class="{ compact: collapsed }">
          <img class="admin-brand-mark" :src="LOGO_MARK_URL" alt="系统 Logo" />
          <span v-if="!collapsed">管理控制台</span>
        </div>
        <div class="admin-menu-scroll">
          <n-menu
            :collapsed="collapsed"
            :collapsed-width="64"
            :icon-size="16"
            :collapsed-icon-size="18"
            :options="menuOptions"
            :value="activeKey"
          />
        </div>
        <div class="admin-user">
          <UserMenu :collapsed="collapsed" :show-project="false" />
        </div>
      </div>
    </n-layout-sider>

    <n-layout>
      <n-layout-header bordered class="admin-topbar">
        <button
          v-if="isMobile"
          type="button"
          class="admin-menu-toggle"
          aria-label="打开管理菜单"
          @click="drawerOpen = true"
        >
          <n-icon :size="18"><MenuOutline /></n-icon>
        </button>
        <span class="admin-topbar-title">HXNI 电气无忧 · 管理端</span>
        <div v-if="isMobile" class="admin-topbar-user">
          <UserMenu :show-project="false" />
        </div>
      </n-layout-header>
      <n-layout-content class="admin-content" :native-scrollbar="false">
        <RouterView />
      </n-layout-content>
    </n-layout>
  </n-layout>

  <n-drawer v-model:show="drawerOpen" :width="240" placement="left">
    <n-drawer-content :native-scrollbar="false">
      <div class="admin-brand">
        <img class="admin-brand-mark" :src="LOGO_MARK_URL" alt="系统 Logo" />
        <span>管理控制台</span>
      </div>
      <n-menu :options="menuOptions" :value="activeKey" />
      <template #footer>
        <UserMenu :show-project="false" />
      </template>
    </n-drawer-content>
  </n-drawer>
</template>

<style scoped>
.admin-sider {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}

.admin-shell {
  height: 100vh;
}

.admin-brand {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 56px;
  padding: 0 16px;
  color: var(--color-text-strong);
  font-weight: 600;
  white-space: nowrap;
}

.admin-brand.compact {
  justify-content: center;
  padding: 0;
}

.admin-brand-mark {
  width: 24px;
  height: 24px;
  flex: none;
}

.admin-menu-scroll {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
}

.admin-user {
  flex: none;
  padding: 8px;
  border-top: 1px solid var(--color-border-subtle);
}

.admin-topbar {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 40px;
  padding: 0 14px;
}

.admin-topbar-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-strong);
}

.admin-topbar-user {
  margin-left: auto;
  display: flex;
}

.admin-menu-toggle {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
}

.admin-content {
  height: calc(100vh - 40px);
}
</style>
