// @vitest-environment node
/**
 * 列表页固定表格区的布局守卫。
 *
 * 含 DataTable 的列表页占满内容区可用高度：页面高度由滚动视口（100%）决定，
 * 筛选卡片 / 页头保持自然高度，表格卡片吃掉剩余高度并在卡片内部滚动（表头固定、分页贴底）。
 * 高度随视口与筛选展开自动伸缩，不再用写死的 calc 视口高度。
 */
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const styles = readFileSync(`${process.cwd()}/src/styles.css`, 'utf8')
const dataTable = readFileSync(`${process.cwd()}/src/components/data/DataTable.vue`, 'utf8')
const layout = readFileSync(`${process.cwd()}/src/layouts/AppLayout.vue`, 'utf8')

describe('列表页固定表格区', () => {
  it('页面与滚动内容占满可用高度，表格卡片吃掉剩余高度', () => {
    expect(styles).toMatch(
      /\.app-content \.n-scrollbar-content:has\(\.page \.data-table\) \{\s*height: 100%;/,
    )
    expect(styles).toMatch(/\.page:has\(\.data-table\) \{\s*height: 100%;\s*min-height: 0;/)
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) > \.data-card,\s*\n\.page:has\(\.data-table\) > \.purchase-plan-table-area,\s*\n\.page:has\(\.data-table\) > div:has\(> \.data-card\) \{\s*display: flex;\s*flex: 1 1 0;/,
    )
    // 筛选卡片 / 页头 / 统计区不参与拉伸，保持自然高度
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) > \.filter-card,\s*\n\.page:has\(\.data-table\) > \.page-header,\s*\n\.page:has\(\.data-table\) > \.repair-metrics \{\s*flex: none;/,
    )
    // 筛选区过高时表格区保留最小高度，外层滚动兜底
    expect(styles).toMatch(/min-height: 180px;/)
  })

  it('表格卡片内部 flex 链贯穿到 NDataTable，悬浮分页不压缩卡片高度', () => {
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.data-card > \.n-card-content \{\s*display: flex;\s*flex: 1 1 0;\s*flex-direction: column;\s*min-height: 0;/,
    )
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.data-table \{\s*display: flex;\s*flex: 1 1 0;\s*flex-direction: column;\s*min-height: 0;\s*overflow: hidden;/,
    )
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.data-table > \.n-data-table \{\s*flex: 1 1 0;\s*min-height: 0;/,
    )
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.data-table-toolbar,\s*\n\.page:has\(\.data-table\) \.data-table-filters \{\s*flex: none;/,
    )
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.pagination-bar \{\s*position: fixed;\s*right: max\(24px, env\(safe-area-inset-right\)\);\s*bottom: var\(--floating-dock-bottom\);/,
    )
    // 悬浮分页器为克制圆角的磨砂玻璃圆角矩形，与回顶圆钮 / 批量条等高；按钮 28px、四周内边距统一 6px
    const floatingPaginationRule =
      styles.match(/\.page:has\(\.data-table\) \.pagination-bar \{[^}]*\}/)?.[0] ?? ''
    expect(floatingPaginationRule).toContain('height: var(--floating-dock-height, 42px);')
    expect(floatingPaginationRule).toContain('padding: 6px;')
    expect(floatingPaginationRule).toContain('border-radius: var(--radius-floating, 8px);')
    expect(floatingPaginationRule).toContain('background: var(--color-glass-surface);')
    expect(floatingPaginationRule).toContain('border: 1px solid var(--color-glass-border);')
    expect(floatingPaginationRule).toContain('box-shadow: var(--shadow-floating);')
    expect(floatingPaginationRule).toContain(
      'backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);',
    )
    expect(floatingPaginationRule).toContain(
      '-webkit-backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);',
    )
    expect(floatingPaginationRule).not.toContain('border-radius: 999px;')
    // 分页按钮缩至 28px 并与每页条数选择器同高（28 + 6×2 + 边框 2 = 42px）
    expect(styles).toMatch(/\.n-pagination \{\s*--n-item-size: 28px !important;/)
    expect(styles).toMatch(/\.n-pagination \.n-base-selection \{\s*--n-height: 28px !important;/)
    // 浅色 / 深色两套磨砂玻璃令牌、克制的悬浮圆角与区分边界的悬浮阴影
    expect(styles).toMatch(/--color-glass-surface: rgb\(255 255 255 \/ 78%\);/)
    expect(styles).toMatch(
      /\[data-theme='dark'\][\s\S]*--color-glass-surface: rgb\(25 30 38 \/ 76%\);/,
    )
    expect(styles).toMatch(/--radius-floating: 8px;/)
    expect(styles).toMatch(/--shadow-floating:[\s\S]*?0 6px 18px rgb\(15 23 42 \/ 18%\)/)
    expect(styles).toMatch(/\[data-theme='dark'\][\s\S]*--shadow-floating:[\s\S]*?0 8px 22px/)
  })

  it('悬浮控件不压表格高度：底部留白加在表体滚动内容里，滚到底最后一行可完整露出', () => {
    expect(styles).toMatch(/--floating-scroll-clearance: 80px;/)
    expect(styles).toMatch(
      /\.page:has\(\.data-table\)\s+\.n-data-table-base-table-body\s*>\s*\.n-scrollbar-container\s*>\s*\.n-scrollbar-content \{\s*padding-bottom: var\(--floating-scroll-clearance\);/,
    )
    // 不再缩小页面 / 卡片高度来给悬浮控件让位，表体下方滚动时内容照常从浮层底下经过
    expect(styles).not.toMatch(
      /\.page:has\(\.data-table\):has\(\.pagination-bar\) \{\s*padding-bottom:/,
    )
    // 窄屏有分页器时悬浮控件多占一行，底部留白同步加大
    expect(styles).toMatch(
      /\.page:has\(\.data-table\):has\(\.pagination-bar\) \{\s*--floating-scroll-clearance: 128px;/,
    )
  })

  it('页面内容区与一级区块边距统一缩小为 --page-gap', () => {
    expect(styles).toMatch(/--page-gap: 8px;/)
    expect(layout).toMatch(/\.app-content \{\s*padding: var\(--page-gap\);/)
    expect(layout).toMatch(/\.app-topbar \{[^}]*padding: 0 var\(--page-gap\);/)
    expect(layout).not.toContain('padding: 16px 28px 32px;')
  })

  it('DataTable 用 flex-height 在表体内部滚动，不再写死 calc 高度', () => {
    expect(dataTable).toContain('flex-height')
    expect(dataTable).not.toContain('calc(100vh - 320px)')
  })

  it('手机端取消固定顶部与固定高度：整页自然滚动，分页器回到列表卡片底部', () => {
    expect(layout).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.app-content > :deep\(\.n-scrollbar\) \{\s*height: auto;\s*overflow: visible;/,
    )
    expect(styles).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.page:has\(\.data-table\) \{\s*height: auto;\s*min-height: 0;\s*--floating-scroll-clearance: 80px;\s*padding-bottom: var\(--floating-scroll-clearance\);/,
    )
    expect(styles).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.page:has\(\.data-table\) \.data-table > \.mobile-table-cards \{\s*flex: none;\s*min-height: 0;\s*padding-bottom: 12px;\s*overflow: visible;/,
    )
    expect(styles).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.page:has\(\.data-table\) \.pagination-bar \{\s*position: static;/,
    )
  })

  it('回到顶部按钮同时接管页面滚动、手机外层滚动与表体内部滚动', () => {
    expect(layout).toContain("target.closest('.data-table') !== null")
    expect(layout).toContain('function refreshBackToTopState')
    expect(layout).toContain(
      'const nestedScrollers = contentScrollEl?.querySelectorAll<HTMLElement>(',
    )
    expect(layout).toContain('outerScrollEl?.scrollTo({ top: 0, behavior })')
  })
})
