import { h, type Component as VueComponent } from 'vue'
import { RouterLink } from 'vue-router'
import { NIcon, type MenuOption } from 'naive-ui'
import {
  ArrowBackOutline,
  AttachOutline,
  FolderOpenOutline,
  GitNetworkOutline,
  InformationCircleOutline,
  NotificationsOutline,
  PeopleOutline,
  PersonAddOutline,
  SettingsOutline,
  ShareSocialOutline,
} from '@vicons/ionicons5'

/** 管理端侧栏菜单：与业务菜单同一套布局 / 样式，只是菜单项换成系统管理页面。 */
export interface AdminMenuContext {
  /** 点击菜单项后收起移动端抽屉 */
  onNavigate?: () => void
}

const renderIcon = (icon: VueComponent) => () => h(NIcon, null, { default: () => h(icon) })

function link(
  context: AdminMenuContext,
  label: string,
  name: string,
  icon: VueComponent,
): MenuOption {
  return {
    label: () =>
      h(RouterLink, { to: { name }, onClick: context.onNavigate }, { default: () => label }),
    key: name,
    icon: renderIcon(icon),
  }
}

export function buildAdminMenu(context: AdminMenuContext = {}): MenuOption[] {
  return [
    link(context, '用户管理', 'users', PeopleOutline),
    link(context, '组织架构', 'organizations', GitNetworkOutline),
    link(context, '三方账号', 'third-party-accounts', PersonAddOutline),
    link(context, '项目管理', 'projects', FolderOpenOutline),
    link(context, '自定义推送', 'push-channels', NotificationsOutline),
    link(context, '高级设置', 'advanced-settings', SettingsOutline),
    link(context, '附件管理', 'attachments', AttachOutline),
    link(context, '分享链接', 'share-links', ShareSocialOutline),
    link(context, '关于', 'about', InformationCircleOutline),
    { type: 'divider', key: 'admin-divider' },
    link(context, '返回业务系统', 'dashboard', ArrowBackOutline),
  ]
}
