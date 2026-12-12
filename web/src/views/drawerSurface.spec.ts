// @vitest-environment node
/**
 * 表单抽屉的排版接线守卫。
 *
 * 抽屉复用「弹窗统一排版」的 `--dialog-*` 令牌（header / footer 内边距、正文字号、表单行距），
 * 不另起一套密度；窄屏必须收成 100vw，页脚保持单行。这些规则被删掉或改成字面值不会报错，
 * 只会静默让抽屉与弹窗两套排版漂移，所以直接扫 styles.css 源码守住接线约定。
 */
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const styles = readFileSync(`${process.cwd()}/src/styles.css`, 'utf8')

const MARKER = '============ 表单抽屉（FormSurface）'

function drawerSection(): string {
  const at = styles.indexOf(MARKER)
  if (at === -1) return ''
  const start = styles.lastIndexOf('/*', at)
  const end = styles.indexOf('/* ============ 浮动标签', at)
  return end === -1 ? '' : styles.slice(start, end)
}

const drawer = drawerSection()

describe('表单抽屉排版', () => {
  it('抽屉排版区块存在', () => {
    expect(drawer, 'styles.css 缺少「表单抽屉（FormSurface）」区块').not.toBe('')
  })

  it('header / footer / 表单行距全部引用 --dialog-* 令牌', () => {
    expect(drawer).toMatch(
      /\.n-drawer \.n-drawer-header\s*\{[^}]*padding:\s*var\(--dialog-header-padding\)/s,
    )
    expect(drawer).toMatch(
      /\.n-drawer \.n-drawer-footer\s*\{[^}]*padding:\s*var\(--dialog-footer-padding\)/s,
    )
    expect(drawer).toMatch(
      /\.n-drawer \.n-form-item\s*\{[^}]*margin-bottom:\s*var\(--dialog-field-gap\)/s,
    )
    expect(drawer).toContain('font-size: var(--dialog-body-size)')
  })

  it('窄屏抽屉占满视口，页脚按钮不折行', () => {
    expect(drawer).toContain('width: 100vw !important')
    expect(drawer).toMatch(/flex-wrap:\s*nowrap !important/)
  })
})
