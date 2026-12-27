import { readFileSync } from 'node:fs'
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

/** 把半透明前景叠到实底上，还原实际看到的颜色，再参与对比度计算。 */
function flatten(foreground: string, background: string): string {
  const front = parseColor(foreground)
  const back = parseColor(background)
  const channels = [0, 1, 2].map((index) =>
    Math.round(front[index] * front[3] + back[index] * (1 - front[3])),
  )
  return `#${channels.map((channel) => channel.toString(16).padStart(2, '0')).join('')}`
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

  it('菜单悬停 / 选中项的文字 ≥ 4.5:1', () => {
    const dropdown = overrides.Dropdown!
    // 悬停是半透明浅灰垫底：先合成到卡片底，再算文字对比度
    const hoverBackground = flatten(dropdown.optionColorHover as string, card)
    expect(
      contrast(dropdown.optionTextColorHover as string, hoverBackground),
    ).toBeGreaterThanOrEqual(4.5)
    // 选中是「玻璃面板 + 蓝色叠加」两层半透明：先合成面板，再合成选中底色
    const panelBackground = flatten(dropdown.color as string, card)
    const selectedBackground = flatten(dropdown.optionColorActive as string, panelBackground)
    expect(
      contrast(dropdown.optionTextColorActive as string, selectedBackground),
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

/**
 * 控件底色只能有一个来源。
 *
 * Naive 的输入框、下拉、日期、数字输入都从 `common.inputColor` 取填充；只要页面 / 全局样式
 * 单独给其中一种控件上底色（历史写法：`.filter-field .n-input { background-color: … }`），
 * 同一个筛选区里就会出现两种底色。这里把「主题值 == 令牌值」与「样式里不再分叉」都守住。
 */
const stylesSource = readFileSync(`${process.cwd()}/src/styles.css`, 'utf8')
// 用「行首 + 花括号」定位真正的深色令牌块：文件前面的注释里也提到了 [data-theme='dark']
const darkBlockStart = stylesSource.indexOf("\n[data-theme='dark'] {")
const lightBlock = stylesSource.slice(0, darkBlockStart)
const darkBlock = stylesSource.slice(darkBlockStart)

function cssToken(source: string, name: string): string {
  const found = source.match(new RegExp(`${name}\\s*:\\s*([^;]+);`))
  if (!found) throw new Error(`styles.css 缺少 ${name}`)
  return found[1].trim()
}

/** 取令牌的实际颜色，`var(--x)` 形式再解析一层。 */
function cssColor(source: string, name: string): string {
  const value = cssToken(source, name)
  const reference = value.match(/^var\(\s*(--[\w-]+)\s*\)$/)
  return reference ? cssToken(source, reference[1]) : value
}

/** 解析 hex / rgb() / rgba()，返回 `[r, g, b, a]`（通道 0–255，透明度 0–1）。 */
function parseColor(value: string): number[] {
  const round = (channel: number) => Math.round(channel * 1000) / 1000
  const hex = value.trim().match(/^#([0-9a-fA-F]{3,8})$/)
  if (hex) {
    const raw = hex[1]
    const full =
      raw.length === 3
        ? raw
            .split('')
            .map((char) => char + char)
            .join('')
        : raw.slice(0, 6)
    const alpha = raw.length === 8 ? Number.parseInt(raw.slice(6, 8), 16) / 255 : 1
    return [
      ...[0, 2, 4].map((index) => Number.parseInt(full.slice(index, index + 2), 16)),
      alpha,
    ].map(round)
  }
  const match = value.match(
    /rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)/,
  )
  if (!match) throw new Error(`无法解析颜色：${value}`)
  const rawAlpha = match[4]
  const alpha =
    rawAlpha === undefined
      ? 1
      : rawAlpha.endsWith('%')
        ? Number.parseFloat(rawAlpha) / 100
        : Number.parseFloat(rawAlpha)
  const channels = [match[1], match[2], match[3]].map((channel) => Number.parseFloat(channel))
  return [...channels, alpha].map(round)
}

describe('控件底色单一来源', () => {
  it.each(modes)('%s：inputColor 与 --color-field-surface 同值', (mode) => {
    const token = cssToken(mode === 'light' ? lightBlock : darkBlock, '--color-field-surface')
    const inputColor = themeOverrides(mode).common!.inputColor as string
    expect(parseColor(inputColor)).toEqual(parseColor(token))
  })

  it('全局样式不再单独给输入框 / 下拉框上底色', () => {
    const offenders: string[] = []
    for (const rule of stylesSource.matchAll(/([^{}]+)\{([^}]*)\}/g)) {
      const body = rule[2]
      if (!/(?:^|[;\s])background(?:-color)?\s*:/.test(body)) continue
      for (const selector of rule[1].split(',')) {
        // 只看选择器主体（最后一个复合选择器）：浮动标签规则在 :has(.n-input) 上命中的是标签，
        // 不是控件本身，不能算作「给控件上底色」。
        const subject = selector.trim().split(/\s+/).pop() ?? ''
        if (/^\.n-(?:input|base-selection)(?![-_])/.test(subject)) {
          offenders.push(selector.trim().replace(/\s+/g, ' '))
        }
      }
    }
    expect(offenders).toEqual([])
  })
})

/**
 * 菜单（下拉 / 选择器 / 日期 / 右键 / 左下角用户菜单）是同一套设计：
 * 同一种半透明磨砂玻璃材质、同一种悬停浅灰、同一种选中浅蓝。
 * Naive 的 Dropdown / 选择器 / 日期面板各画各的底色，这里把「主题值 == 令牌值」与
 * 「材质选择器覆盖全」都守住，避免只有下拉是磨砂、选择器与日期是半透明塑料。
 */
describe('菜单材质与状态色统一', () => {
  it.each(modes)('%s：下拉菜单与右键菜单共用同一套菜单令牌', (mode) => {
    const dropdown = themeOverrides(mode).Dropdown!
    const block = mode === 'light' ? lightBlock : darkBlock
    expect(parseColor(dropdown.optionColorHover as string)).toEqual(
      parseColor(cssColor(block, '--color-menu-hover')),
    )
    expect(parseColor(dropdown.optionColorActive as string)).toEqual(
      parseColor(cssColor(block, '--color-menu-selected')),
    )
    expect(parseColor(dropdown.optionTextColorActive as string)).toEqual(
      parseColor(cssColor(block, '--color-menu-selected-text')),
    )
  })

  it('所有菜单面板统一使用同一套磨砂玻璃材质', () => {
    const glassBlock = stylesSource.slice(
      stylesSource.indexOf('.n-dropdown-menu,'),
      stylesSource.indexOf('@media (prefers-reduced-transparency'),
    )
    for (const selector of [
      '.n-dropdown-menu',
      '.n-base-select-menu',
      '.n-tree-select-menu',
      '.n-date-panel',
      '.n-time-picker-panel',
    ]) {
      expect(glassBlock, selector).toContain(selector)
    }
    expect(glassBlock).toContain('background-color: var(--color-menu-surface)')
    expect(glassBlock).toContain('backdrop-filter: blur(var(--blur-menu))')
    expect(glassBlock).toContain('border-radius: 12px')
  })
})
