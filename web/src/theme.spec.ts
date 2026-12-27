import { describe, expect, it } from 'vitest'
import { themeOverrides, type ResolvedThemeMode } from './theme'

/**
 * 主题调色板的对比度守卫。
 *
 * 设计约定（见 `docs/websites/pages/ui-design-guidelines.md` 的「设计令牌」）：
 * - 同一语义色分「强调色（浅底上的文字 / 图标）」与「实底色（承载白字）」两个角色；
 * - 13px 文字在页面底、卡片底上都不得低于 4.5:1，实底上的白字同样不得低于 4.5:1。
 *
 * 这里直接把 theme.ts 交给 Naive UI 的值取出来核算，改动配色时若掉档会立刻失败——
 * 不需要打开页面逐个量。
 */

function channel(value: number): number {
  const c = value / 255
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
}

function luminance(hex: string): number {
  const raw = hex.replace('#', '')
  const full =
    raw.length === 3
      ? raw
          .split('')
          .map((char) => char + char)
          .join('')
      : raw
  expect(full, `需要 6 位 hex，收到 ${hex}`).toMatch(/^[0-9a-fA-F]{6}$/)
  return (
    0.2126 * channel(parseInt(full.slice(0, 2), 16)) +
    0.7152 * channel(parseInt(full.slice(2, 4), 16)) +
    0.0722 * channel(parseInt(full.slice(4, 6), 16))
  )
}

function contrast(foreground: string, background: string): number {
  const a = luminance(foreground)
  const b = luminance(background)
  const [high, low] = a > b ? [a, b] : [b, a]
  return (high + 0.05) / (low + 0.05)
}

const modes: ResolvedThemeMode[] = ['light', 'dark']

describe.each(modes)('%s 调色板对比度', (mode) => {
  const overrides = themeOverrides(mode)
  const common = overrides.common!
  const card = common.cardColor as string
  const body = common.bodyColor as string

  it('实底主色上的白字 ≥ 4.5:1', () => {
    expect(contrast('#ffffff', common.primaryColor as string)).toBeGreaterThanOrEqual(4.5)
  })

  it('主色强调色在卡片底与页面底上作为文字 ≥ 4.5:1', () => {
    const accent = overrides.Button!.textColorTextPrimary as string
    expect(contrast(accent, card)).toBeGreaterThanOrEqual(4.5)
    expect(contrast(accent, body)).toBeGreaterThanOrEqual(4.5)
  })

  it('正文 / 弱文本 / 占位文字在卡片底上 ≥ 4.5:1', () => {
    for (const color of [
      common.textColor1,
      common.textColor2,
      common.textColor3,
      common.placeholderColor,
    ]) {
      expect(contrast(color as string, card), color as string).toBeGreaterThanOrEqual(4.5)
    }
    expect(contrast(common.textColor2 as string, body)).toBeGreaterThanOrEqual(4.5)
  })

  it('成功 / 警告 / 危险作为文字 ≥ 4.5:1', () => {
    for (const color of [common.successColor, common.warningColor, common.errorColor]) {
      expect(contrast(color as string, card), color as string).toBeGreaterThanOrEqual(4.5)
    }
  })

  it('菜单选中项与当前生效项的文字 ≥ 4.5:1', () => {
    const dropdown = overrides.Dropdown!
    expect(
      contrast(dropdown.optionTextColorHover as string, dropdown.optionColorHover as string),
    ).toBeGreaterThanOrEqual(4.5)
    expect(
      contrast(dropdown.optionTextColorActive as string, dropdown.optionColorActive as string),
    ).toBeGreaterThanOrEqual(4.5)
  })

  it('表头文字在表头底色上 ≥ 4.5:1', () => {
    const table = overrides.DataTable!
    expect(contrast(table.thTextColor as string, table.thColor as string)).toBeGreaterThanOrEqual(
      4.5,
    )
  })
})

describe('主题角色分离', () => {
  it('深色档的实底色与强调色必须不同（同一个蓝无法同时满足白字与自身文字）', () => {
    const overrides = themeOverrides('dark')
    expect(overrides.common!.primaryColor).not.toBe(overrides.Button!.textColorTextPrimary)
  })

  it('明暗两套调色板结构一致：同一组关键令牌两边都存在', () => {
    const keys = [
      'primaryColor',
      'bodyColor',
      'cardColor',
      'textColor2',
      'borderColor',
      'dividerColor',
      'successColor',
      'warningColor',
      'errorColor',
    ] as const
    for (const key of keys) {
      expect(themeOverrides('light').common![key], `light.${key}`).toBeTruthy()
      expect(themeOverrides('dark').common![key], `dark.${key}`).toBeTruthy()
    }
  })
})
