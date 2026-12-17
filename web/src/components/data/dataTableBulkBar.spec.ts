// @vitest-environment node
/**
 * 表格选中批量条的布局守卫。
 *
 * 选中后出现的「已选 N 项 / 取消选择」必须悬浮在视口底部，不能回到文档流里
 * 把表格与分页推下去；否则勾选 / 取消勾选时整张表会上下跳动。
 */
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const source = readFileSync(`${process.cwd()}/src/components/data/DataTable.vue`, 'utf8')

const bulkRule = source.match(/\.data-table-bulk \{[^}]*\}/)?.[0] ?? ''
const countRule = source.match(/\.data-table-bulk-count \{[^}]*\}/)?.[0] ?? ''

describe('DataTable 已选批量条布局', () => {
  it('固定在视口底部居中，不占文档流', () => {
    expect(bulkRule).toContain('position: fixed;')
    expect(bulkRule).toContain('left: 50%;')
    expect(bulkRule).toContain('bottom:')
    expect(bulkRule).toContain('transform: translateX(-50%);')
    expect(bulkRule).not.toContain('margin-bottom:')
  })

  it('选中数量使用等宽数字，数字变化不抖动宽度', () => {
    expect(countRule).toContain('font-variant-numeric: tabular-nums;')
  })
})
