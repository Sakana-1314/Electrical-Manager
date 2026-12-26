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

  it('表格卡片内部 flex 链贯穿到 NDataTable，分页器悬浮不占卡片高度', () => {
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
    // 分页条移出卡片底部改为固定悬浮，页面底部预留分页条占位（高度仍自动重算）
    expect(styles).toMatch(
      /\.page:has\(\.data-table\):has\(\.pagination-bar\) \{\s*padding-bottom: 56px;/,
    )
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.pagination-bar \{\s*position: fixed;\s*right: max\(24px, env\(safe-area-inset-right\)\);\s*bottom: var\(--floating-dock-bottom\);/,
    )
  })

  it('DataTable 用 flex-height 在表体内部滚动，不再写死 calc 高度', () => {
    expect(dataTable).toContain('flex-height')
    expect(dataTable).not.toContain('calc(100vh - 320px)')
  })

  it('移动端记录卡片在固定表格区内滚动', () => {
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.data-table > \.mobile-table-cards \{\s*flex: 1 1 0;\s*min-height: 0;\s*overflow-y: auto;/,
    )
  })

  it('回到顶部按钮同时接管页面滚动与表体内部滚动', () => {
    expect(layout).toContain("target.closest('.data-table') !== null")
    expect(layout).toContain('function refreshBackToTopState')
    expect(layout).toContain(
      'const nestedScrollers = contentScrollEl?.querySelectorAll<HTMLElement>(',
    )
  })
})
