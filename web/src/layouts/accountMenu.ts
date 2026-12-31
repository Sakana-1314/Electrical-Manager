import type { MenuOption } from 'naive-ui'
import { ExitOutline, LogOutOutline } from '@vicons/ionicons5'
import type { IconRender } from './appearanceMenu'

/** 左下角用户菜单的账号区退出入口。 */
export const LOGOUT_KEY = 'logout'
export const EXIT_WEBVIEW_KEY = 'exit-webview'

/**
 * 小程序 web-view 内不提供退出登录（账号仍在小程序侧保持登录），改为「退出网页版」
 * 返回小程序首页；普通浏览器保持「退出登录」。
 */
export function buildAccountExitMenu(
  miniProgramWebview: boolean,
  renderIcon: IconRender,
): MenuOption {
  return miniProgramWebview
    ? { label: '退出网页版', key: EXIT_WEBVIEW_KEY, icon: renderIcon(ExitOutline) }
    : { label: '退出登录', key: LOGOUT_KEY, icon: renderIcon(LogOutOutline) }
}
