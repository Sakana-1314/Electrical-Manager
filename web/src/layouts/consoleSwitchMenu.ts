import type { MenuOption } from 'naive-ui'
import { ArrowBackOutline, SettingsOutline } from '@vicons/ionicons5'
import type { IconRender } from './appearanceMenu'

/**
 * 左下角用户菜单里的系统切换入口：
 * - 业务端：有系统管理权限时显示「管理控制台」，进入 `/admin`；
 * - 管理端：显示「返回业务系统」，回到工作台。
 *
 * 两端入口放在同一位置并由同一个菜单组件渲染，交互保持一致。
 */
export const ADMIN_CONSOLE_KEY = 'admin-console'
export const BUSINESS_CONSOLE_KEY = 'business-console'

export function buildConsoleSwitchMenu(
  admin: boolean,
  canManage: boolean,
  renderIcon: IconRender,
): MenuOption[] {
  if (admin) {
    return [
      {
        label: '返回业务系统',
        key: BUSINESS_CONSOLE_KEY,
        icon: renderIcon(ArrowBackOutline),
      },
    ]
  }
  if (!canManage) return []
  return [
    {
      label: '管理控制台',
      key: ADMIN_CONSOLE_KEY,
      icon: renderIcon(SettingsOutline),
    },
  ]
}

/** 系统切换项对应的路由名；其它菜单 key 返回 null。 */
export function consoleSwitchRouteName(key: string): 'users' | 'dashboard' | null {
  if (key === ADMIN_CONSOLE_KEY) return 'users'
  if (key === BUSINESS_CONSOLE_KEY) return 'dashboard'
  return null
}
