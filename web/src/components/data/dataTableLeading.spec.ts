// @vitest-environment node
/**
 * 表格首列「序号 + 勾选」融合样式守卫。
 *
 * 行号必须缩成小号数字嵌在方形勾选框内部（不是并排两列），整格仍可点；
 * 勾选框保持方形、尺寸固定，勾选态用主色填充延续选中反馈。
 */
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const source = readFileSync(`${process.cwd()}/src/components/data/DataTable.vue`, 'utf8')
const checkRule = source.match(/\.data-table :deep\(\.row-index-check\) \{[^}]*\}/)?.[0] ?? ''
const numberRule = source.match(/\.data-table :deep\(\.row-index-number\) \{[^}]*\}/)?.[0] ?? ''

describe('DataTable 首列融合勾选框', () => {
  it('勾选框是固定宽高的方形（等宽高 + 小圆角）', () => {
    expect(checkRule).toContain('width: 24px;')
    expect(checkRule).toContain('height: 24px;')
    expect(checkRule).toContain('border-radius: 4px;')
    expect(checkRule).not.toContain('border-radius: 50%;')
  })

  it('序号嵌在勾选框内部并缩小字号，不再与勾选框并排成两列', () => {
    expect(source).not.toContain('grid-template-columns: 18px minmax(0, 1fr);')
    expect(numberRule).toContain('font-size: 10px;')
    expect(numberRule).toContain('color: inherit;')
    expect(source).toContain("class: 'row-index-check'")
    expect(source).toContain("class: ['row-index-number'")
  })

  it('选中态用主色填充方形勾选框，内部数字反白', () => {
    // 勾选块承载白色序号：用实底主色 --color-primary-solid（--color-primary 是深色档提亮后的
    // 强调色，在实底上白字达不到 4.5:1），语义仍是「选中态主色填充」。
    expect(source).toMatch(
      /\.row-index-cell\.is-selected \.row-index-check\)[\s\S]*?border-color: var\(--color-primary-solid\);[^}]*background: var\(--color-primary-solid\);[^}]*color: #fff;/,
    )
  })
})
