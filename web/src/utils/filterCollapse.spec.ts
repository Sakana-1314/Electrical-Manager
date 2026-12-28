import { describe, expect, it } from 'vitest'
import { computeFilterCollapse } from './filterCollapse'

const fields = (...classes: Array<string | undefined>) =>
  classes.map((extra) => ({
    classList: {
      contains: (token: string) =>
        token === 'filter-field' || (extra !== undefined && token === extra),
    },
  }))

describe('computeFilterCollapse', () => {
  it('全部项能排进第一排时不折叠', () => {
    expect(computeFilterCollapse(fields(undefined, undefined, undefined), 3, false, true)).toEqual({
      firstRowCount: 3,
      visibleCount: 3,
      hasOverflow: false,
    })
    expect(computeFilterCollapse(fields(undefined, undefined), 5, false, true)).toEqual({
      firstRowCount: 2,
      visibleCount: 2,
      hasOverflow: false,
    })
  })

  it('会换行时只保留第一排，其余项折叠', () => {
    expect(
      computeFilterCollapse(fields(undefined, undefined, undefined, undefined), 3, false, true),
    ).toEqual({ firstRowCount: 3, visibleCount: 3, hasOverflow: true })
  })

  it('宽控件占两列，第一排计数按栅格占用模拟', () => {
    // 4 列时：普通 + 普通 + 宽控件（2 列）= 第一排 3 项；第 4 项换行
    expect(
      computeFilterCollapse(
        fields(undefined, undefined, 'filter-field-wide', undefined),
        4,
        false,
        true,
      ),
    ).toEqual({ firstRowCount: 3, visibleCount: 3, hasOverflow: true })
    // 窄屏（<=900px）宽控件回到一列
    expect(
      computeFilterCollapse(
        fields(undefined, undefined, 'filter-field-wide', undefined),
        4,
        false,
        false,
      ),
    ).toEqual({ firstRowCount: 4, visibleCount: 4, hasOverflow: false })
  })

  it('手机端收起时至少保留 2 个常用项，但总数不超过 2 时不显示折叠', () => {
    expect(computeFilterCollapse(fields(undefined, undefined), 1, true, false)).toEqual({
      firstRowCount: 1,
      visibleCount: 2,
      hasOverflow: false,
    })
    expect(computeFilterCollapse(fields(undefined, undefined, undefined), 1, true, false)).toEqual({
      firstRowCount: 1,
      visibleCount: 2,
      hasOverflow: true,
    })
  })

  it('列数未知或没有筛选项时不折叠', () => {
    expect(computeFilterCollapse(fields(undefined, undefined), 0, false, true)).toEqual({
      firstRowCount: 2,
      visibleCount: 2,
      hasOverflow: false,
    })
    expect(computeFilterCollapse([], 3, false, true)).toEqual({
      firstRowCount: 0,
      visibleCount: 0,
      hasOverflow: false,
    })
  })
})
