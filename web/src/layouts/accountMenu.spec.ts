// @vitest-environment node
import { readFileSync } from 'node:fs'
import { h } from 'vue'
import { describe, expect, it } from 'vitest'
import { buildAccountExitMenu, EXIT_WEBVIEW_KEY, LOGOUT_KEY } from './accountMenu'
import type { IconRender } from './appearanceMenu'

const renderIcon: IconRender = () => () => h('i')

describe('用户菜单退出入口', () => {
  it('普通浏览器显示「退出登录」', () => {
    const option = buildAccountExitMenu(false, renderIcon)
    expect(option.label).toBe('退出登录')
    expect(option.key).toBe(LOGOUT_KEY)
  })

  it('小程序 web-view 内显示「退出网页版」且不提供退出登录', () => {
    const option = buildAccountExitMenu(true, renderIcon)
    expect(option.label).toBe('退出网页版')
    expect(option.key).toBe(EXIT_WEBVIEW_KEY)
    expect(option.key).not.toBe(LOGOUT_KEY)
  })

  it('UserMenu 接线：按 JS-SDK 环境检测结果切换入口，退出网页版不清登录态', () => {
    const source = readFileSync('src/layouts/UserMenu.vue', 'utf-8')
    expect(source).toContain('buildAccountExitMenu(miniProgramWebview.value, renderIcon)')
    expect(source).toContain('exitMiniProgramWebview()')
    const main = readFileSync('src/main.ts', 'utf-8')
    expect(main).toContain('detectMiniProgramWebview()')
    const exitFn = source.match(/function exitWebVersion\(\) \{[\s\S]*?\n\}/)?.[0] ?? ''
    expect(exitFn).toContain('exitMiniProgramWebview()')
    expect(exitFn).not.toContain('auth.logout()')
    expect(exitFn).not.toContain('resetAppTabs()')
  })
})
