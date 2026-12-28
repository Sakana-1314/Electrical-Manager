/**
 * 筛选区折叠：根据筛选网格的实际列数与栅格占用计算可见项。
 *
 * 「收起筛选」只为减少页面纵向占用：全部筛选项排得下一排（无需换行）时，
 * 不应隐藏任何项或显示折叠按钮；只有会换行时才折叠到第一排。
 */

/** 折叠态下被隐藏的筛选项标记类（样式见 `styles.css` 的 `.filter-grid.is-collapsed > .filter-field--folded`）。 */
export const FILTER_FOLDED_CLASS = 'filter-field--folded'
/** 与 `styles.css` 的移动端断点一致：手机端至少保留 2 个常用条件。 */
export const FILTER_COMPACT_MAX_WIDTH = 768
/** 与 `styles.css` 中 `.filter-field-wide` 的断点一致：超过该宽度时宽控件占两列。 */
export const FILTER_WIDE_MAX_WIDTH = 900

const FALLBACK_MIN_WIDTH = 190
const FALLBACK_GAP = 14

export interface FilterFieldElement {
  classList: { contains(token: string): boolean }
}

export interface FilterCollapseResult {
  /** 第一排能放下的筛选项数。 */
  firstRowCount: number
  /** 折叠态保留的筛选项数。 */
  visibleCount: number
  /** 是否存在被折叠的项（即是否真的会换行）。 */
  hasOverflow: boolean
}

/** 解析筛选网格当前排布出的列数；元素尚未布局（隐藏 / 无宽度）时返回 0。 */
export function resolveFilterColumns(grid: HTMLElement): number {
  if (grid.clientWidth <= 0) return 0
  const style = getComputedStyle(grid)
  const template = style.gridTemplateColumns?.trim() ?? ''
  if (template && template !== 'none' && !template.includes('repeat(')) {
    const tracks = template.split(/\s+/).filter((track) => track && track !== '0px')
    if (tracks.length > 0) return tracks.length
  }
  const rootStyle = getComputedStyle(document.documentElement)
  const parsedMin = parseFloat(rootStyle.getPropertyValue('--list-filter-col-min-width'))
  const minWidth = Number.isFinite(parsedMin) && parsedMin > 0 ? parsedMin : FALLBACK_MIN_WIDTH
  const parsedGap =
    parseFloat(style.columnGap || '') ||
    parseFloat(rootStyle.getPropertyValue('--list-filter-grid-gap')) ||
    FALLBACK_GAP
  const gap = Number.isFinite(parsedGap) && parsedGap >= 0 ? parsedGap : FALLBACK_GAP
  return Math.max(1, Math.floor((grid.clientWidth + gap) / (minWidth + gap)))
}

/**
 * 计算折叠后可见数量：桌面端保留第一排（按每项占 1 / 2 列模拟），
 * 手机端至少保留 2 个常用条件；总项数不超过可见数时视为不需要折叠。
 */
export function computeFilterCollapse(
  children: ArrayLike<FilterFieldElement>,
  columns: number,
  compact: boolean,
  wideEnabled: boolean,
): FilterCollapseResult {
  const total = children.length
  if (total === 0) return { firstRowCount: 0, visibleCount: 0, hasOverflow: false }
  if (columns <= 0) return { firstRowCount: total, visibleCount: total, hasOverflow: false }

  let used = 0
  let firstRowCount = 0
  for (let i = 0; i < total; i += 1) {
    const span = wideEnabled && children[i]!.classList.contains('filter-field-wide') ? 2 : 1
    if (used + span > columns) break
    used += span
    firstRowCount += 1
  }
  const firstRow = Math.max(1, firstRowCount)
  const visibleCount = compact ? Math.max(firstRow, Math.min(2, total)) : firstRow
  return { firstRowCount: firstRow, visibleCount, hasOverflow: total > visibleCount }
}
