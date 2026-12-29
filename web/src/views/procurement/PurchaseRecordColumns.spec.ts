import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const source = readFileSync(
  `${process.cwd()}/src/views/procurement/PurchaseRequestsView.vue`,
  'utf8',
)

describe('申购记录列表列定义', () => {
  it('名称与型号规格拆成独立两列，不再合并成物资列', () => {
    expect(source).toContain("key: 'material_name',\n    label: '名称'")
    expect(source).toContain("key: 'model_spec',\n    label: '型号规格'")
    expect(source).not.toContain("class: 'table-material-summary'")
    const modelSpecIndex = source.indexOf("key: 'model_spec'")
    const purchaseQtyIndex = source.indexOf("key: 'purchase_qty'")
    expect(modelSpecIndex).toBeGreaterThan(-1)
    expect(modelSpecIndex).toBeLessThan(purchaseQtyIndex)
  })

  it('列显隐存储升级，避免旧用户看不到新增的型号规格列', () => {
    expect(source).toContain('procurement.purchase-records.visible-columns.v5')
    expect(source).not.toContain('procurement.purchase-records.visible-columns.v4')
  })
})
