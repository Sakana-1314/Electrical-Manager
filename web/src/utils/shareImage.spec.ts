import { describe, expect, it } from 'vitest'
import {
  resolveShareImageColumns,
  shareImageCellText,
  SHARE_IMAGE_EXCLUDED_KEYS,
} from './shareImage'

describe('分享图片列解析', () => {
  it('图片列始终不进入分享图', () => {
    const columns = resolveShareImageColumns('purchase_plan', ['name', 'images', 'planned_qty'])
    expect(SHARE_IMAGE_EXCLUDED_KEYS).toContain('images')
    expect(columns.map((column) => column.key)).toEqual(['name', 'planned_qty'])
  })

  it('只选了图片列时没有可渲染列', () => {
    expect(resolveShareImageColumns('purchase_plan', ['images'])).toEqual([])
  })

  it('未配置列时默认排除状态列与图片列', () => {
    const columns = resolveShareImageColumns('purchase_record', null)
    const keys = columns.map((column) => column.key)
    expect(keys).not.toContain('status')
    expect(keys).not.toContain('images')
    expect(keys).toContain('material_name')
  })

  it('按注册表顺序输出所选列，并正确格式化数量与日期', () => {
    const columns = resolveShareImageColumns('purchase_plan', ['planned_qty', 'plan_date', 'name'])
    expect(columns.map((column) => column.key)).toEqual(['plan_date', 'name', 'planned_qty'])
    const quantity = columns.find((column) => column.key === 'planned_qty')!
    expect(
      shareImageCellText({ planned_qty: '5', unit_name: '个' }, quantity, 'purchase_plan'),
    ).toBe('5个')
    const date = columns.find((column) => column.key === 'plan_date')!
    expect(shareImageCellText({ plan_date: null }, date, 'purchase_plan')).toBe('—')
  })
})
