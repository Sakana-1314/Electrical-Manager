import { h } from 'vue'
import { describe, expect, it } from 'vitest'
import type { MenuOption } from 'naive-ui'
import {
  ADMIN_CONSOLE_KEY,
  BUSINESS_CONSOLE_KEY,
  buildConsoleSwitchMenu,
  consoleSwitchRouteName,
} from './consoleSwitchMenu'
import type { IconRender } from './appearanceMenu'

const renderIcon: IconRender = () => () => h('i')

const labels = (options: MenuOption[]) => options.map((option) => String(option.label))
const keys = (options: MenuOption[]) => options.map((option) => String(option.key))

describe('用户菜单里的系统切换入口', () => {
  it('管理端显示「返回业务系统」，不再显示「管理控制台」', () => {
    const options = buildConsoleSwitchMenu(true, true, renderIcon)
    expect(labels(options)).toEqual(['返回业务系统'])
    expect(keys(options)).toEqual([BUSINESS_CONSOLE_KEY])
    expect(consoleSwitchRouteName(BUSINESS_CONSOLE_KEY)).toBe('dashboard')
  })

  it('业务端有系统管理权限时显示「管理控制台」', () => {
    const options = buildConsoleSwitchMenu(false, true, renderIcon)
    expect(labels(options)).toEqual(['管理控制台'])
    expect(keys(options)).toEqual([ADMIN_CONSOLE_KEY])
    expect(consoleSwitchRouteName(ADMIN_CONSOLE_KEY)).toBe('users')
  })

  it('业务端没有系统管理权限时不显示系统切换入口', () => {
    expect(buildConsoleSwitchMenu(false, false, renderIcon)).toEqual([])
  })

  it('其它菜单 key 不会被当成系统切换', () => {
    expect(consoleSwitchRouteName('theme:dark')).toBeNull()
  })
})
