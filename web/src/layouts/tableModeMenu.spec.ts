import { describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import type { MenuOption } from 'naive-ui'
import type { IconRender } from './appearanceMenu'
import { buildTableModeSubmenu, isTableModeKey, TABLE_MENU_KEY } from './tableModeMenu'
import { readTableMode, TABLE_MODE_STORAGE_KEY, writeTableMode } from '@/utils/tableMode'

const renderIcon = vi.fn<IconRender>(() => () => h('span'))

const children = (options: MenuOption[]): MenuOption[] =>
  (options[0]?.children as MenuOption[] | undefined) ?? []

describe('表格模式菜单', () => {
  it('父项固定为「表格」，子项按表格模式 / 紧凑列表 / 舒适列表排列', () => {
    const options = buildTableModeSubmenu('compact', renderIcon)
    expect(options[0]?.label).toBe('表格')
    expect(options[0]?.key).toBe(TABLE_MENU_KEY)
    expect(children(options).map((item) => item.key)).toEqual(['grid', 'compact', 'comfortable'])
    expect(children(options).map((item) => item.label)).toEqual([
      '表格模式',
      '紧凑列表',
      '舒适列表',
    ])
    // 父项图标 + 三个子项图标（当前模式换成对勾）
    expect(renderIcon).toHaveBeenCalledTimes(4)
  })

  it('key → 模式判定只认三个合法值', () => {
    expect(isTableModeKey('grid')).toBe(true)
    expect(isTableModeKey('compact')).toBe(true)
    expect(isTableModeKey('comfortable')).toBe(true)
    expect(isTableModeKey('standard')).toBe(false)
    expect(isTableModeKey(TABLE_MENU_KEY)).toBe(false)
    expect(isTableModeKey('logout')).toBe(false)
  })

  it('模式读写：默认舒适列表，写入后按本地值读取', () => {
    localStorage.clear()
    expect(readTableMode()).toBe('comfortable')
    expect(writeTableMode('grid')).toBe('grid')
    expect(localStorage.getItem(TABLE_MODE_STORAGE_KEY)).toBe('grid')
    expect(readTableMode()).toBe('grid')
  })
})
