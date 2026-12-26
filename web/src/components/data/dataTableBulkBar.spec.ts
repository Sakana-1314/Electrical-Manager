// @vitest-environment node
/**
 * 表格选中批量条的布局守卫。
 *
 * 选中后底部悬浮操作区固定在视口底部居中，不占文档流，避免表格与分页被推下去；
 * 容器里左侧是回顶部圆钮（可回顶时显示）、右侧是「已选 N 项 / 取消选择」批量条，
 * 两者等高横向拼接成感叹号形状；未选中时圆钮由 AppLayout 单独居中显示。
 */
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const source = readFileSync(`${process.cwd()}/src/components/data/DataTable.vue`, 'utf8')
const dockRule = source.match(/\.data-table-bulk-dock \{[^}]*\}/)?.[0] ?? ''
const bulkRule = source.match(/\.data-table-bulk \{[^}]*\}/)?.[0] ?? ''
const countRule = source.match(/\.data-table-bulk-count \{[^}]*\}/)?.[0] ?? ''

describe('DataTable 已选批量条布局', () => {
  it('悬浮操作区固定在视口底部居中，不占文档流', () => {
    expect(dockRule).toContain('position: fixed;')
    expect(dockRule).toContain('left: 50%;')
    expect(dockRule).toContain('bottom: var(--floating-dock-bottom')
    expect(dockRule).toContain('transform: translateX(-50%);')
    expect(dockRule).not.toContain('margin-bottom:')
    expect(bulkRule).not.toContain('position: fixed;')
    expect(bulkRule).not.toContain('transform:')
  })

  it('回顶部圆钮在批量条左侧，两者与外层容器横向排布', () => {
    expect(dockRule).toContain('display: flex;')
    expect(dockRule).toContain('align-items: center;')
    expect(source).toContain('<BackToTopButton v-if="showBackToTop"')
    expect(source.indexOf('<BackToTopButton')).toBeLessThan(
      source.indexOf('<div class="data-table-bulk">'),
    )
    expect(bulkRule).toContain('min-height: var(--floating-dock-height')
    expect(bulkRule).toContain('border-radius: 999px;')
    // 批量悬浮条与其他底部悬浮控件统一使用磨砂玻璃材质与明确投影
    expect(bulkRule).toContain('border: 1px solid var(--color-glass-border);')
    expect(bulkRule).toContain('background: var(--color-glass-surface);')
    expect(bulkRule).toContain('box-shadow: var(--shadow-floating);')
    expect(bulkRule).toContain('backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);')
    expect(bulkRule).toContain(
      '-webkit-backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);',
    )
  })

  it('选中数量使用等宽数字，数字变化不抖动宽度', () => {
    expect(countRule).toContain('font-variant-numeric: tabular-nums;')
  })
})
