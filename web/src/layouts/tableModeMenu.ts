import type { MenuOption } from 'naive-ui'
import { CheckmarkOutline, GridOutline, ListOutline, ReorderThreeOutline } from '@vicons/ionicons5'
import { TABLE_MODE_LABELS, TABLE_MODE_OPTIONS, type TableMode } from '@/utils/tableMode'
import type { IconRender } from './appearanceMenu'

/**
 * 用户菜单里的「表格」二级菜单：表格模式 / 紧凑列表 / 舒适列表。
 *
 * 与「外观」一致：父项负责展开子菜单（key 不是模式），子项 key 就是 TableMode 本身，
 * 当前模式前显示对勾，其余项显示对应图标。切换后所有列表立即生效并写入本地。
 */
export const TABLE_MENU_LABEL = '表格'
export const TABLE_MENU_KEY = 'table-mode-menu'

const TABLE_MODE_ICONS = {
  grid: GridOutline,
  compact: ReorderThreeOutline,
  comfortable: ListOutline,
} as const

/** key 是否属于表格模式（用于用户菜单 select 分发）。 */
export function isTableModeKey(key: string): key is TableMode {
  return (TABLE_MODE_OPTIONS as readonly string[]).includes(key)
}

export function buildTableModeSubmenu(mode: TableMode, renderIcon: IconRender): MenuOption[] {
  return [
    {
      label: TABLE_MENU_LABEL,
      key: TABLE_MENU_KEY,
      icon: renderIcon(TABLE_MODE_ICONS[mode]),
      children: TABLE_MODE_OPTIONS.map((option) => ({
        key: option,
        label: TABLE_MODE_LABELS[option],
        icon: renderIcon(option === mode ? CheckmarkOutline : TABLE_MODE_ICONS[option]),
      })),
    },
  ]
}
