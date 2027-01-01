import { describe, expect, it } from 'vitest'
import type { LedgerTag, LedgerTree } from '@/api/generated'
import {
  buildLedgerTagTree,
  collectSubtreeIds,
  displayLedgerModelSpec,
  ledgerItemLabel,
  formatTagIds,
  initialLedgerFilters,
  isOrphanTag,
  ledgerBreadcrumb,
  ledgerExpandedKeysForSelection,
  ledgerFiltersFromQuery,
  ledgerItemTreeKey,
  ledgerLocationTreeKey,
  ledgerParentSelectionForItem,
  ledgerQuery,
  ledgerSelectionFromQuery,
  ledgerSelectionListQuery,
  ledgerSelectionToQuery,
  ledgerTreeFilter,
  splitLedgerHighlight,
  buildLedgerTree,
  resolveLedgerSelection,
  parseTagIds,
  tagColumnDisplay,
  tagItemCount,
  tagItemCountHint,
  tagParentOptions,
  tagPath,
  tagSelectOptions,
} from './ledger'

function tag(
  id: number,
  name: string,
  parentId: number | null,
  childCount = 0,
  itemCount = 0,
): LedgerTag {
  return {
    id,
    parent_id: parentId,
    name,
    remark: null,
    level: parentId === null ? 1 : 2,
    child_count: childCount,
    item_count: itemCount,
    created_at: '2026-09-01T00:00:00+00:00',
    updated_at: '2026-09-01T00:00:00+00:00',
    version: 1,
  }
}

/** 配电柜 / 低压柜 / 抽屉柜 + 高压柜 + 两个孤立标签，父子顺序故意打乱。 */
const tags: LedgerTag[] = [
  tag(3, '抽屉柜', 2),
  tag(1, '配电柜', null, 2),
  tag(6, '临时标签', null),
  tag(2, '低压柜', 1, 1),
  tag(4, '高压柜', 1),
  tag(5, '现场仪表', null),
]

describe('标签 id 串解析与规范化', () => {
  it('空值与非数字项一律丢弃', () => {
    expect(parseTagIds(undefined)).toEqual([])
    expect(parseTagIds('')).toEqual([])
    expect(parseTagIds(' , , ')).toEqual([])
    expect(parseTagIds('3,abc,-1,0,12')).toEqual([3, 12])
  })
  it('去重并升序', () => {
    expect(parseTagIds('12, 3,12,7')).toEqual([3, 7, 12])
    expect(formatTagIds([12, 3, 12, 0, -5])).toBe('3,12')
    expect(formatTagIds([])).toBe('')
  })
  it('URL 恢复与筛选参数序列化互逆，默认只查叶子节点', () => {
    const filters = ledgerFiltersFromQuery({ keyword: ' 电机 ', tag_ids: '7,3' })
    expect(filters).toEqual({ keyword: ' 电机 ', tag_ids: [3, 7], node_scope: 'leaf' })
    expect(ledgerQuery(filters)).toEqual({ keyword: '电机', tag_ids: '3,7', node_scope: undefined })
    expect(ledgerQuery(initialLedgerFilters())).toEqual({
      keyword: undefined,
      tag_ids: undefined,
      node_scope: undefined,
    })
    const all = ledgerFiltersFromQuery({ node_scope: 'all' })
    expect(all.node_scope).toBe('all')
    expect(ledgerQuery(all)).toMatchObject({ node_scope: 'all' })
    expect(ledgerFiltersFromQuery({ node_scope: 'bad' }).node_scope).toBe('leaf')
  })
})

describe('孤立标签判定与层级路径', () => {
  it('孤立 = 无父且无子；根节点有子标签不算孤立', () => {
    expect(isOrphanTag(tag(6, '临时标签', null))).toBe(true)
    expect(isOrphanTag(tags[2])).toBe(true)
    expect(isOrphanTag(tags[0])).toBe(false)
    expect(isOrphanTag(tags[1])).toBe(false)
  })
  it('路径按层级拼接，父节点缺失时止于当前节点', () => {
    expect(tagPath(tags, tag(3, '抽屉柜', 2))).toBe('配电柜 / 低压柜 / 抽屉柜')
    expect(tagPath(tags, tag(99, '孤儿', 88))).toBe('孤儿')
  })
})

describe('标签的台账使用数量', () => {
  it('0 也照常返回数字（页面按徽标展示）', () => {
    expect(tagItemCount(tag(6, '临时标签', null, 0, 0))).toBe(0)
    expect(tagItemCount(tag(2, '低压柜', 1, 1, 3))).toBe(3)
  })
  it('接口还没返回该字段时返回 null，页面不渲染徽标（避免误显示 0）', () => {
    const legacy = { ...tag(6, '临时标签', null) } as Partial<LedgerTag>
    delete legacy.item_count
    expect(tagItemCount(legacy as LedgerTag)).toBeNull()
  })
  it('tooltip 文案区分「0 条」与被使用', () => {
    expect(tagItemCountHint(0)).toBe('暂无台账使用该标签')
    expect(tagItemCountHint(3)).toBe('3 条台账使用该标签')
  })
})

describe('扁平标签 → 横向树', () => {
  it('按层级挂载，同级按 id 升序', () => {
    const forest = buildLedgerTagTree(tags)
    expect(forest.map((node) => node.label)).toEqual(['配电柜', '现场仪表', '临时标签'])
    expect(forest[0]?.children.map((node) => node.label)).toEqual(['低压柜', '高压柜'])
    expect(forest[0]?.children[0]?.children.map((node) => node.label)).toEqual(['抽屉柜'])
    expect(forest[0]?.id).toBe('tag:1')
    expect(forest[0]?.expand).toBe(true)
  })
  it('父节点被筛掉时按根节点处理，不丢节点', () => {
    const forest = buildLedgerTagTree([tag(3, '抽屉柜', 2)])
    expect(forest.map((node) => node.label)).toEqual(['抽屉柜'])
  })
  it('按 scope 本地剪枝：孤立标签与树标签互斥', () => {
    const orphans = buildLedgerTagTree(tags, 'orphan')
    expect(orphans.map((node) => node.label)).toEqual(['现场仪表', '临时标签'])
    const tree = buildLedgerTagTree(tags, 'tree')
    expect(tree.map((node) => node.label)).toEqual(['配电柜'])
    expect(tree[0]?.children.map((node) => node.label)).toEqual(['低压柜', '高压柜'])
  })
  it('不修改入参（树组件会往节点写 $ 前缀字段）', () => {
    const source = structuredClone(tags)
    buildLedgerTagTree(source)
    expect(source).toEqual(tags)
  })
})

describe('标签选择器与列表展示', () => {
  it('选项与树同构，附带完整路径', () => {
    const options = tagSelectOptions(tags)
    expect(options.map((option) => option.key)).toEqual([1, 5, 6])
    expect(options[0]?.children?.map((option) => option.key)).toEqual([2, 4])
    expect(options[0]?.children?.[0]?.children?.[0]?.path).toBe('配电柜 / 低压柜 / 抽屉柜')
  })
  it('标签列最多展示 3 个，其余计数', () => {
    const refs = [1, 2, 3, 4, 5].map((id) => ({ id, name: `t${id}`, path: `p${id}` }))
    expect(tagColumnDisplay(refs)).toEqual({ visible: refs.slice(0, 3), extra: 2 })
    expect(tagColumnDisplay(refs.slice(0, 2))).toEqual({ visible: refs.slice(0, 2), extra: 0 })
  })
  it('上级标签选项把第 3 层节点置灰（不能再挂子标签）', () => {
    const deep = [...tags, { ...tag(7, '抽屉单元', 3), level: 3 }]
    const options = tagParentOptions(deep)
    const level2 = options[0]?.children ?? []
    const level3 = level2[0]?.children ?? []
    expect(level3.map((option) => option.key)).toEqual([3])
    expect(level2[1]?.disabled).toBeUndefined()
    expect(level3[0]?.disabled).toBeUndefined()
    expect(level3[0]?.children?.[0]).toMatchObject({ key: 7, disabled: true })
  })
})

describe('改上级（reparent）辅助', () => {
  it('collectSubtreeIds 返回自身与全部子孙，环状脏数据也能终止', () => {
    expect(collectSubtreeIds(tags, 1)).toEqual([1, 2, 3, 4])
    expect(collectSubtreeIds(tags, 3)).toEqual([3])
    expect(collectSubtreeIds(tags, 99)).toEqual([99])
    // a → b → a：环里两个节点都只出现一次
    const loop = [tag(11, 'a', 12), tag(12, 'b', 11)]
    expect(collectSubtreeIds(loop, 11)).toEqual([11, 12])
  })

  it('传 excludeId 时自身与子孙置灰，兄弟与非本子树节点保持可选', () => {
    const options = tagParentOptions(tags, 2)
    const root = options[0]
    // 配电柜(1) 不是 低压柜(2) 的子孙，仍可作上级
    expect(root?.disabled).toBeUndefined()
    const children = root?.children ?? []
    expect(children[0]).toMatchObject({ key: 2, disabled: true })
    // 低压柜自己的子标签也在禁用集里
    expect(children[0]?.children?.[0]).toMatchObject({ key: 3, disabled: true })
    // 同层兄弟与其它根节点不受影响
    expect(children[1]?.disabled).toBeUndefined()
    expect(options[1]?.disabled).toBeUndefined()
  })

  it('excludeId 为一级标签时整棵子树（含跨级子孙）都置灰', () => {
    const deep = [...tags, { ...tag(7, '抽屉单元', 3), level: 3 }]
    const options = tagParentOptions(deep, 1)
    const root = options.find((option) => option.key === 1)
    expect(root?.disabled).toBe(true)
    expect(root?.children?.[0]?.disabled).toBe(true)
    expect(root?.children?.[0]?.children?.[0]?.disabled).toBe(true)
    expect(root?.children?.[0]?.children?.[0]?.children?.[0]).toMatchObject({
      key: 7,
      disabled: true,
    })
  })
})

describe('台账型号展示', () => {
  it('空型号与历史占位「未标注型号」不展示，展示名只保留名称', () => {
    expect(displayLedgerModelSpec('未标注型号')).toBe('')
    expect(displayLedgerModelSpec(' 未标注型号 ')).toBe('')
    expect(displayLedgerModelSpec(null)).toBe('')
    expect(displayLedgerModelSpec('YKK-450-6')).toBe('YKK-450-6')
    expect(ledgerItemLabel('布袋MCC柜', '未标注型号')).toBe('布袋MCC柜')
    expect(ledgerItemLabel('配电柜', '606AK201')).toBe('配电柜 606AK201')
  })
})

describe('台账浏览：位置 / 设备混合树', () => {
  const treeData: LedgerTree = {
    locations: [
      { key: '101', label: '101', root_count: 1 },
      { key: '606', label: '606', root_count: 2 },
      { key: '', label: '未设置位置', root_count: 1 },
    ],
    items: [
      {
        id: 1,
        parent_id: null,
        name: '配电柜',
        model_spec: '606AK201',
        subitem_no: '606',
        child_count: 1,
      },
      {
        id: 2,
        parent_id: 1,
        name: '塑壳断路器',
        model_spec: 'NSX250F',
        subitem_no: '606',
        child_count: 1,
      },
      { id: 7, parent_id: 2, name: '脱扣器', model_spec: 'T1', subitem_no: '606', child_count: 0 },
      {
        id: 5,
        parent_id: null,
        name: '2#配电柜',
        model_spec: '606AK202',
        subitem_no: '606',
        child_count: 0,
      },
      {
        id: 3,
        parent_id: null,
        name: '高压柜',
        model_spec: 'KYN28A-12',
        subitem_no: '101',
        child_count: 0,
      },
      {
        id: 4,
        parent_id: null,
        name: '独立台账',
        model_spec: 'SOLO-1',
        subitem_no: null,
        child_count: 0,
      },
    ],
  }

  it('顶层直接是位置分组，位置下挂设备与元器件，未设置位置排最后', () => {
    const model = buildLedgerTree(treeData)
    expect(model.options.map((node) => node.label)).toEqual(['101', '606', '未设置位置'])
    expect(model.options.every((node) => node.kind === 'location')).toBe(true)
    expect(model.defaultSelection).toEqual({ kind: 'location', locationKey: '101' })
    const location606 = model.options[1]
    expect(location606?.rootCount).toBe(2)
    expect(location606?.children?.map((node) => node.itemId)).toEqual([1, 5])
    const cabinet = location606?.children?.[0]
    expect(cabinet?.children?.[0]?.itemId).toBe(2)
    expect(cabinet?.children?.[0]?.children?.[0]?.itemId).toBe(7)
    expect(model.options[2]?.children?.[0]?.itemId).toBe(4)
    expect(model.rootLocationByItem.get(7)).toBe('606')
    expect(model.rootLocationByItem.get(4)).toBe('')
  })

  it('只有未设置位置分组时也能默认选中它', () => {
    const model = buildLedgerTree({
      locations: [{ key: '', label: '未设置位置', root_count: 1 }],
      items: [
        {
          id: 4,
          parent_id: null,
          name: '独立台账',
          model_spec: 'SOLO-1',
          subitem_no: null,
          child_count: 0,
        },
      ],
    })
    expect(model.defaultSelection).toEqual({ kind: 'location', locationKey: '' })
  })

  it('面包屑从位置开始，不含「全部位置」', () => {
    const model = buildLedgerTree(treeData)
    expect(
      ledgerBreadcrumb(model, { kind: 'item', itemId: 7 }).map((entry) => entry.label),
    ).toEqual(['606', '配电柜 606AK201', '塑壳断路器 NSX250F', '脱扣器 T1'])
    expect(
      ledgerBreadcrumb(model, { kind: 'location', locationKey: '' }).map((entry) => entry.label),
    ).toEqual(['未设置位置'])
    expect(ledgerBreadcrumb(model, null).map((entry) => entry.label)).toEqual(['101'])
  })

  it('选择与地址栏 query、当前层级列表参数互相对应', () => {
    expect(ledgerSelectionToQuery(null)).toEqual({})
    expect(ledgerSelectionToQuery({ kind: 'location', locationKey: '' })).toEqual({
      location: '__unassigned__',
    })
    expect(ledgerSelectionToQuery({ kind: 'item', itemId: 7 })).toEqual({ item: '7' })
    expect(ledgerSelectionFromQuery({})).toBeNull()
    expect(ledgerSelectionFromQuery({ item: '7', location: '606' })).toEqual({
      kind: 'item',
      itemId: 7,
    })
    expect(ledgerSelectionFromQuery({ location: '__unassigned__' })).toEqual({
      kind: 'location',
      locationKey: '',
    })
    expect(ledgerSelectionFromQuery({ item: '0' })).toBeNull()
    expect(ledgerSelectionListQuery({ kind: 'location', locationKey: '606' })).toEqual({
      location: '606',
    })
    expect(ledgerSelectionListQuery({ kind: 'location', locationKey: '' })).toEqual({
      location: '__unassigned__',
    })
    expect(ledgerSelectionListQuery({ kind: 'item', itemId: 1 })).toEqual({ parent_id: '1' })
  })

  it('失效选择回退第一个位置；返回浏览定位到所属台账或位置', () => {
    const model = buildLedgerTree(treeData)
    expect(resolveLedgerSelection(model, null)).toEqual({ kind: 'location', locationKey: '101' })
    expect(resolveLedgerSelection(model, { kind: 'item', itemId: 999 })).toEqual({
      kind: 'location',
      locationKey: '101',
    })
    expect(resolveLedgerSelection(model, { kind: 'location', locationKey: '999' })).toEqual({
      kind: 'location',
      locationKey: '101',
    })
    expect(ledgerParentSelectionForItem(model, 7)).toEqual({ kind: 'item', itemId: 2 })
    expect(ledgerParentSelectionForItem(model, 1)).toEqual({
      kind: 'location',
      locationKey: '606',
    })
    expect(ledgerParentSelectionForItem(model, 4)).toEqual({
      kind: 'location',
      locationKey: '',
    })
    expect(ledgerParentSelectionForItem(model, 999)).toEqual({
      kind: 'location',
      locationKey: '101',
    })
  })

  it('定位与展开键覆盖选择路径；筛选按名称、型号、位置匹配', () => {
    const model = buildLedgerTree(treeData)
    const keys = ledgerExpandedKeysForSelection(model, { kind: 'item', itemId: 7 })
    expect(keys).not.toContain('all')
    expect(keys).toContain(ledgerLocationTreeKey('606'))
    expect(keys).toContain(ledgerItemTreeKey(1))
    expect(keys).toContain(ledgerItemTreeKey(2))
    expect(keys).toContain(ledgerItemTreeKey(7))
    expect(ledgerExpandedKeysForSelection(model, { kind: 'location', locationKey: '101' })).toEqual(
      [ledgerLocationTreeKey('101')],
    )
    const node7 = model.nodes.get(ledgerItemTreeKey(7))
    expect(node7).toBeTruthy()
    expect(ledgerTreeFilter('nsx', { searchText: node7?.searchText })).toBe(false)
    const node2 = model.nodes.get(ledgerItemTreeKey(2))
    expect(ledgerTreeFilter('NSX', { searchText: node2?.searchText })).toBe(true)
    expect(ledgerTreeFilter('606', { searchText: node7?.searchText })).toBe(true)
    expect(ledgerTreeFilter('', { searchText: node7?.searchText })).toBe(true)
  })

  it('搜索关键字高亮片段不区分大小写并保留未命中文本', () => {
    expect(splitLedgerHighlight('', 'nsx')).toEqual([])
    expect(splitLedgerHighlight('塑壳断路器', '  ')).toEqual([{ text: '塑壳断路器', match: false }])
    expect(splitLedgerHighlight('塑壳断路器', '接触器')).toEqual([
      { text: '塑壳断路器', match: false },
    ])
    expect(splitLedgerHighlight('NSX 塑壳断路器 nsx100', ' nsx ')).toEqual([
      { text: 'NSX', match: true },
      { text: ' 塑壳断路器 ', match: false },
      { text: 'nsx', match: true },
      { text: '100', match: false },
    ])
    expect(splitLedgerHighlight('606 配电室', '606')).toEqual([
      { text: '606', match: true },
      { text: ' 配电室', match: false },
    ])
  })
})
