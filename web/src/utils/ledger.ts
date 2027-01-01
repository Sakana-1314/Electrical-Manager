/**
 * 台账管理的纯逻辑：标签 id 串的解析 / 规范化、扁平标签 → 横向树、下拉选项与筛选条件。
 * 这里不放请求，全部可在单测里直接断言（页面只做渲染与交互）。
 */
import type { LedgerTag, LedgerTagRef, LedgerTree, LedgerTreeItem } from '@/api/generated'

/** 标签最多 3 层（与后端 `ledger_service.MAX_TAG_LEVEL` 一致，页面据此隐藏「新增子标签」）。 */
export const LEDGER_TAG_MAX_LEVEL = 3

/** 标签管理的筛选范围：孤立标签 = 既无父节点又无子节点；树标签 = 处在层级里的节点。 */
export type LedgerTagScope = 'orphan' | 'tree'

/** 标签筛选下拉的选项（按 UI 规范不放「全部」，清空即不限）。 */
export const ledgerTagScopeOptions: { label: string; value: LedgerTagScope }[] = [
  { label: '孤立标签', value: 'orphan' },
  { label: '树标签', value: 'tree' },
]

/** 台账节点层级筛选：默认只查叶子节点（没有下级的台账）。 */
export type LedgerNodeScope = 'leaf' | 'parent' | 'all'

export const ledgerNodeScopeOptions: { label: string; value: LedgerNodeScope }[] = [
  { label: '仅叶子节点', value: 'leaf' },
  { label: '仅父节点', value: 'parent' },
  { label: '全部节点', value: 'all' },
]

function parseNodeScope(value: unknown): LedgerNodeScope {
  return value === 'parent' || value === 'all' ? value : 'leaf'
}

/** 台账表的筛选条件（文本框用空串、标签多选用数组，与仓库其它列表页一致）。 */
export interface LedgerItemFilters {
  keyword: string
  tag_ids: number[]
  node_scope: LedgerNodeScope
}

/** 筛选条件初始值（重置即回到这里）。 */
export function initialLedgerFilters(): LedgerItemFilters {
  return { keyword: '', tag_ids: [], node_scope: 'leaf' }
}

/** 逗号分隔的标签 id 串 → 去重升序的正整数数组（非数字项直接丢弃）。 */
export function parseTagIds(value: string | null | undefined): number[] {
  if (!value) return []
  const ids = new Set<number>()
  for (const part of value.split(',')) {
    const trimmed = part.trim()
    if (!/^\d+$/.test(trimmed)) continue
    const id = Number(trimmed)
    if (id > 0) ids.add(id)
  }
  return [...ids].sort((a, b) => a - b)
}

/** 标签 id 数组 → 去重升序的英文逗号分隔串（与后端存储口径一致）。 */
export function formatTagIds(ids: number[]): string {
  return [...new Set(ids.filter((id) => Number.isInteger(id) && id > 0))]
    .sort((a, b) => a - b)
    .join(',')
}

/** 筛选条件 → 接口查询参数：空值一律不传（标签按选择顺序传给后端）。 */
export function ledgerQuery(
  filters: LedgerItemFilters,
): Record<string, string | number | undefined> {
  return {
    keyword: filters.keyword.trim() || undefined,
    tag_ids: filters.tag_ids.length ? formatTagIds(filters.tag_ids) : undefined,
    node_scope: filters.node_scope === 'leaf' ? undefined : filters.node_scope,
  }
}

/** URL query → 筛选条件（从 URL 恢复；非法标签 id 由 parseTagIds 丢弃）。 */
export function ledgerFiltersFromQuery(query: Record<string, unknown>): LedgerItemFilters {
  return {
    keyword: String(query.keyword ?? ''),
    tag_ids: parseTagIds(String(query.tag_ids ?? '')),
    node_scope: parseNodeScope(query.node_scope),
  }
}

/** 孤立标签：既没有父节点，也没有子节点（接口的 parent_id 可选，undefined 与 null 同义）。 */
export function isOrphanTag(tag: LedgerTag): boolean {
  return (tag.parent_id ?? null) === null && tag.child_count === 0
}

/**
 * 标签上展示的「台账使用数量」：直接引用该标签的台账记录数（不含子标签的使用量）。
 *
 * 返回 `null` 表示接口没给这个字段（还没升级的后端）：此时页面不渲染徽标，
 * 而不是把它当成 0 显示一个错误的使用量。
 */
export function tagItemCount(tag: LedgerTag): number | null {
  const value = (tag as Partial<LedgerTag>).item_count
  return typeof value === 'number' ? value : null
}

/** 节点徽标的 tooltip 文案：0 与被使用时分开表述，避免看成「加载失败」。 */
export function tagItemCountHint(count: number): string {
  return count > 0 ? `${count} 条台账使用该标签` : '暂无台账使用该标签'
}

/** 标签的完整层级路径，如「配电柜 / 低压柜 / 抽屉柜」。 */
export function tagPath(tags: LedgerTag[], tag: LedgerTag): string {
  const byId = new Map(tags.map((item) => [item.id, item]))
  const names: string[] = []
  const seen = new Set<number>()
  let current: LedgerTag | undefined = tag
  while (current && !seen.has(current.id)) {
    seen.add(current.id)
    names.push(current.name)
    const parentId: number | null = current.parent_id ?? null
    current = parentId === null ? undefined : byId.get(parentId)
  }
  return names.reverse().join(' / ')
}

/** 横向树节点：`id` / `label` / `expand` / `children` 与 vue3-tree-org 的默认字段约定一致。 */
export interface LedgerTagNode {
  id: string
  label: string
  expand: boolean
  children: LedgerTagNode[]
  /** 该节点对应的原始标签数据（点击编辑、悬停浮层展示备注都用它）。 */
  tag: LedgerTag
}

/**
 * 扁平标签列表 → 横向树（至多 3 层）。
 *
 * - 同级按 id 升序（也是创建顺序，后端同样按 id 返回）；
 * - 返回**全新对象**：vue3-tree-org 会往节点上写 `$` 前缀字段，不能污染接口数据；
 * - 父节点不在入参里（关键字筛选把父节点滤掉）时按根节点处理，节点不会凭空消失；
 * - 传 `scope` 时先在本地剪枝（页面筛选走后端，这里主要用于展示与测试）。
 */
export function buildLedgerTagTree(tags: LedgerTag[], scope?: LedgerTagScope): LedgerTagNode[] {
  const visible = scope
    ? tags.filter((tag) => (scope === 'orphan' ? isOrphanTag(tag) : !isOrphanTag(tag)))
    : tags
  const nodes = new Map<number, LedgerTagNode>()
  for (const tag of [...visible].sort((a, b) => a.id - b.id)) {
    nodes.set(tag.id, { id: `tag:${tag.id}`, label: tag.name, expand: true, children: [], tag })
  }
  const roots: LedgerTagNode[] = []
  for (const node of nodes.values()) {
    const parentId = node.tag.parent_id ?? null
    const parent = parentId === null ? undefined : nodes.get(parentId)
    if (parent) parent.children.push(node)
    else roots.push(node)
  }
  return roots
}

/** n-tree-select 的选项节点：`key` 用标签 id，`path` 供已选标签展示完整层级。 */
export interface LedgerTagSelectOption {
  key: number
  label: string
  path: string
  disabled?: boolean
  children?: LedgerTagSelectOption[]
}

/** 台账表单里的标签选择器选项：与树同构，任意层级都可选中。 */
export function tagSelectOptions(tags: LedgerTag[]): LedgerTagSelectOption[] {
  const nodes = new Map<number, LedgerTagSelectOption>()
  const ordered = [...tags].sort((a, b) => a.id - b.id)
  for (const tag of ordered) {
    nodes.set(tag.id, { key: tag.id, label: tag.name, path: tagPath(ordered, tag) })
  }
  const roots: LedgerTagSelectOption[] = []
  for (const tag of ordered) {
    const node = nodes.get(tag.id)
    if (!node) continue
    const parentId = tag.parent_id ?? null
    const parent = parentId === null ? undefined : nodes.get(parentId)
    if (parent) parent.children = [...(parent.children ?? []), node]
    else roots.push(node)
  }
  return roots
}

/** 列表「标签」列的展示切片：最多前 `max` 个，其余用 +N 表示（与图片列的展示口径一致）。 */
export function tagColumnDisplay(
  refs: LedgerTagRef[],
  max = 3,
): { visible: LedgerTagRef[]; extra: number } {
  return { visible: refs.slice(0, max), extra: Math.max(0, refs.length - max) }
}

/** 节点自身 + 全部子孙的 id（改上级时用来把自己这棵子树排除掉；环状脏数据也终止）。 */
export function collectSubtreeIds(tags: LedgerTag[], rootId: number): number[] {
  const children = new Map<number, number[]>()
  for (const tag of tags) {
    const parentId = tag.parent_id ?? null
    if (parentId === null) continue
    children.set(parentId, [...(children.get(parentId) ?? []), tag.id])
  }
  const collected: number[] = []
  const seen = new Set<number>()
  const stack: number[] = [rootId]
  while (stack.length) {
    const current = stack.pop()
    if (current === undefined || seen.has(current)) continue
    seen.add(current)
    collected.push(current)
    stack.push(...(children.get(current) ?? []))
  }
  // 顺序与层级无关（只用于置灰判断），升序返回便于断言与阅读。
  return collected.sort((a, b) => a - b)
}

/**
 * 「上级标签」选择器的选项：
 * - 已到第 3 层的节点不能再挂子标签，置灰不可选；
 * - 传 `excludeId`（编辑某个标签时传它自己的 id）时，该节点**及其全部子孙**一并置灰——
 *   移到自身或子孙下会形成环，后端也会拒绝。
 */
export function tagParentOptions(tags: LedgerTag[], excludeId?: number): LedgerTagSelectOption[] {
  const blocked = new Set(
    tags.filter((tag) => tag.level >= LEDGER_TAG_MAX_LEVEL).map((tag) => tag.id),
  )
  if (excludeId !== undefined) {
    for (const id of collectSubtreeIds(tags, excludeId)) blocked.add(id)
  }
  const decorate = (options: LedgerTagSelectOption[]): LedgerTagSelectOption[] =>
    options.map((option) => ({
      ...option,
      ...(blocked.has(option.key) ? { disabled: true } : {}),
      ...(option.children ? { children: decorate(option.children) } : {}),
    }))
  return decorate(tagSelectOptions(tags))
}

/* ===== 台账浏览：位置 / 设备混合树 ===== */

export const LEDGER_LOCATION_TREE_PREFIX = 'location:'
export const LEDGER_ITEM_TREE_PREFIX = 'item:'
export const LEDGER_UNASSIGNED_LOCATION_LABEL = '未设置位置'
export const LEDGER_UNASSIGNED_LOCATION_QUERY = '__unassigned__'

/** 台账浏览当前选择：某个位置分组 / 某条台账（显示其直接下级）。 */
export type LedgerBrowseSelection =
  { kind: 'location'; locationKey: string } | { kind: 'item'; itemId: number }

/** 左侧混合树节点；额外字段供搜索、选中解析与面包屑使用。 */
export interface LedgerTreeOption {
  key: string
  label: string
  kind: 'location' | 'item'
  locationKey?: string
  itemId?: number
  item?: LedgerTreeItem
  rootCount?: number
  searchText: string
  isLeaf?: boolean
  children?: LedgerTreeOption[]
}

export interface LedgerTreeModel {
  /** NTree 数据：顶层直接是位置分组，位置下是该位置的顶层设备与逐级元器件。 */
  options: LedgerTreeOption[]
  nodes: Map<string, LedgerTreeOption>
  parentKeys: Map<string, string | null>
  itemsById: Map<number, LedgerTreeItem>
  /** 每条台账所属的顶层位置分组键（未填写位置为空串）。 */
  rootLocationByItem: Map<number, string>
  /** 未指定选择时默认选中第一个位置分组；没有任何位置时为 null。 */
  defaultSelection: LedgerBrowseSelection | null
}

export interface LedgerBreadcrumbEntry {
  key: string
  label: string
  kind: 'location' | 'item'
  locationKey?: string
  itemId?: number
}

export function ledgerLocationLabel(locationKey: string): string {
  return locationKey || LEDGER_UNASSIGNED_LOCATION_LABEL
}

export function ledgerLocationTreeKey(locationKey: string): string {
  return `${LEDGER_LOCATION_TREE_PREFIX}${encodeURIComponent(locationKey)}`
}

export function ledgerItemTreeKey(itemId: number): string {
  return `${LEDGER_ITEM_TREE_PREFIX}${itemId}`
}

/** 位置分组键 → 地址栏 / 接口参数值（空串用 __unassigned__ 表示）。 */
export function ledgerLocationQueryValue(locationKey: string): string {
  return locationKey === '' ? LEDGER_UNASSIGNED_LOCATION_QUERY : locationKey
}

export function ledgerLocationKeyFromQuery(value: string): string {
  return value === LEDGER_UNASSIGNED_LOCATION_QUERY ? '' : value
}

/** 台账型号展示值：空值或历史占位「未标注型号」按无型号处理，不展示。 */
export function displayLedgerModelSpec(value?: string | null): string {
  const trimmed = (value ?? '').trim()
  return trimmed === '' || trimmed === '未标注型号' ? '' : trimmed
}

/** 台账在面包屑 / 下拉中的展示名：名称 + 型号（无有效型号时只显示名称）。 */
export function ledgerItemLabel(name: string, modelSpec: string): string {
  return [name, displayLedgerModelSpec(modelSpec)].filter(Boolean).join(' ')
}

function normalizeLocationKey(subitemNo?: string | null): string {
  return (subitemNo ?? '').trim()
}

function compareLocationKeys(a: string, b: string): number {
  if (a === b) return 0
  if (a === '') return 1
  if (b === '') return -1
  const aNumber = /^\d+$/.test(a) ? Number(a) : null
  const bNumber = /^\d+$/.test(b) ? Number(b) : null
  if (aNumber !== null && bNumber !== null) {
    if (aNumber !== bNumber) return aNumber - bNumber
    return a.localeCompare(b)
  }
  if (aNumber !== null) return -1
  if (bNumber !== null) return 1
  return a.localeCompare(b)
}

/**
 * 把接口的树数据组装成 NTree 数据结构。
 *
 * 顶层节点直接是位置分组（来自顶层台账的 subitem_no，未填写归入「未设置位置」），
 * 位置下按 parent_id 挂设备 / 元器件。遇到缺失父节点或脏数据环时按顶层节点兜底。
 */
export function buildLedgerTree(tree: LedgerTree): LedgerTreeModel {
  const items = [...(tree.items ?? [])].sort((a, b) => a.id - b.id)
  const itemsById = new Map(items.map((item) => [item.id, item]))
  const childrenByParent = new Map<number, LedgerTreeItem[]>()
  const roots: LedgerTreeItem[] = []
  for (const item of items) {
    const parentId = item.parent_id ?? null
    if (parentId !== null && itemsById.has(parentId)) {
      childrenByParent.set(parentId, [...(childrenByParent.get(parentId) ?? []), item])
    } else {
      roots.push(item)
    }
  }
  // 纯环（没有顶层节点）也把节点暴露出来，而不是从界面上消失。
  const reachable = new Set<number>()
  const markReachable = (item: LedgerTreeItem) => {
    const stack = [item]
    while (stack.length) {
      const current = stack.pop()
      if (!current || reachable.has(current.id)) continue
      reachable.add(current.id)
      stack.push(...(childrenByParent.get(current.id) ?? []))
    }
  }
  roots.forEach(markReachable)
  for (const item of items) {
    if (!reachable.has(item.id)) {
      roots.push(item)
      markReachable(item)
    }
  }

  const knownLocations = new Map<string, string>()
  for (const location of tree.locations ?? []) {
    knownLocations.set(normalizeLocationKey(location.key), location.label)
  }
  const rootsByLocation = new Map<string, LedgerTreeItem[]>()
  for (const root of roots) {
    const locationKey = normalizeLocationKey(root.subitem_no)
    rootsByLocation.set(locationKey, [...(rootsByLocation.get(locationKey) ?? []), root])
  }
  const locationKeys = [...new Set([...knownLocations.keys(), ...rootsByLocation.keys()])].sort(
    compareLocationKeys,
  )

  const nodes = new Map<string, LedgerTreeOption>()
  const parentKeys = new Map<string, string | null>()
  const rootLocationByItem = new Map<number, string>()

  const buildItemNode = (
    item: LedgerTreeItem,
    locationKey: string,
    parentKey: string,
    visited: Set<number>,
  ): LedgerTreeOption => {
    const key = ledgerItemTreeKey(item.id)
    const childItems = (childrenByParent.get(item.id) ?? []).filter(
      (child) => !visited.has(child.id) && child.id !== item.id,
    )
    visited.add(item.id)
    rootLocationByItem.set(item.id, locationKey)
    const children = childItems.map((child) => buildItemNode(child, locationKey, key, visited))
    const locationText = `${locationKey} ${ledgerLocationLabel(locationKey)}`
    const searchText = [
      item.name,
      displayLedgerModelSpec(item.model_spec),
      item.subitem_no ?? '',
      locationText,
    ]
      .join(' ')
      .toLowerCase()
    const node: LedgerTreeOption = {
      key,
      label: item.name,
      kind: 'item',
      locationKey,
      itemId: item.id,
      item,
      searchText,
      ...(children.length ? { children } : { isLeaf: true }),
    }
    nodes.set(key, node)
    parentKeys.set(key, parentKey)
    return node
  }

  const locationNodes: LedgerTreeOption[] = []
  const visited = new Set<number>()
  for (const locationKey of locationKeys) {
    const locationKeyNode = ledgerLocationTreeKey(locationKey)
    const locationLabel = knownLocations.get(locationKey) ?? ledgerLocationLabel(locationKey)
    const rootsForLocation = (rootsByLocation.get(locationKey) ?? []).filter(
      (root) => !visited.has(root.id),
    )
    const children = rootsForLocation.map((root) =>
      buildItemNode(root, locationKey, locationKeyNode, visited),
    )
    const locationNode: LedgerTreeOption = {
      key: locationKeyNode,
      label: locationLabel,
      kind: 'location',
      locationKey,
      rootCount: children.length,
      searchText: `${locationLabel} ${locationKey}`.toLowerCase(),
      ...(children.length ? { children } : { isLeaf: true }),
    }
    nodes.set(locationKeyNode, locationNode)
    parentKeys.set(locationKeyNode, null)
    locationNodes.push(locationNode)
  }

  const firstLocation = locationNodes[0]
  return {
    options: locationNodes,
    nodes,
    parentKeys,
    itemsById,
    rootLocationByItem,
    defaultSelection: firstLocation
      ? { kind: 'location', locationKey: firstLocation.locationKey ?? '' }
      : null,
  }
}

/** 解析为当前树里存在的选择；缺省 / 失效时回退到第一个位置分组。 */
export function resolveLedgerSelection(
  model: LedgerTreeModel,
  selection: LedgerBrowseSelection | null,
): LedgerBrowseSelection | null {
  if (selection?.kind === 'item' && model.itemsById.has(selection.itemId)) return selection
  if (
    selection?.kind === 'location' &&
    model.nodes.has(ledgerLocationTreeKey(selection.locationKey))
  ) {
    return selection
  }
  return model.defaultSelection
}

/** 选择 → 浏览页地址栏 query。 */
export function ledgerSelectionToQuery(
  selection: LedgerBrowseSelection | null,
): Record<string, string> {
  if (!selection) return {}
  if (selection.kind === 'item') return { item: String(selection.itemId) }
  return { location: ledgerLocationQueryValue(selection.locationKey) }
}

/** 浏览页地址栏 query → 选择（item 优先于 location；都没传时返回 null）。 */
export function ledgerSelectionFromQuery(
  query: Record<string, unknown>,
): LedgerBrowseSelection | null {
  const read = (value: unknown): string =>
    Array.isArray(value) ? String(value[0] ?? '') : String(value ?? '')
  const rawItem = read(query.item).trim()
  if (/^[1-9]\d*$/.test(rawItem)) {
    return { kind: 'item', itemId: Number(rawItem) }
  }
  const rawLocation = read(query.location).trim()
  if (rawLocation) {
    return { kind: 'location', locationKey: ledgerLocationKeyFromQuery(rawLocation) }
  }
  return null
}

/** 选择 → 当前层级列表查询参数（parent_id / location 筛选）。 */
export function ledgerSelectionListQuery(selection: LedgerBrowseSelection): {
  parent_id?: string
  location?: string
} {
  if (selection.kind === 'item') return { parent_id: String(selection.itemId) }
  return { location: ledgerLocationQueryValue(selection.locationKey) }
}

/** 当前选择在树中的面包屑（位置 → 各级所属台账 → 当前台账），不含虚拟根节点。 */
export function ledgerBreadcrumb(
  model: LedgerTreeModel,
  selection: LedgerBrowseSelection | null,
): LedgerBreadcrumbEntry[] {
  const resolved = resolveLedgerSelection(model, selection)
  if (!resolved) return []
  let key: string | null =
    resolved.kind === 'location'
      ? ledgerLocationTreeKey(resolved.locationKey)
      : ledgerItemTreeKey(resolved.itemId)
  const chain: string[] = []
  const seen = new Set<string>()
  while (key !== null && !seen.has(key)) {
    seen.add(key)
    chain.push(key)
    key = model.parentKeys.get(key) ?? null
  }
  chain.reverse()
  const entries: LedgerBreadcrumbEntry[] = []
  for (const chainKey of chain) {
    const node = model.nodes.get(chainKey)
    if (!node) continue
    if (node.kind === 'item' && node.item) {
      entries.push({
        key: node.key,
        label: ledgerItemLabel(node.item.name, node.item.model_spec),
        kind: 'item',
        itemId: node.itemId,
      })
    } else if (node.kind === 'location') {
      entries.push({
        key: node.key,
        label: node.label,
        kind: 'location',
        locationKey: node.locationKey ?? '',
      })
    }
  }
  return entries
}

/** 打开某条台账详情时，返回浏览页应选中的父级（父台账，或顶层台账所属位置）。 */
export function ledgerParentSelectionForItem(
  model: LedgerTreeModel,
  itemId: number,
): LedgerBrowseSelection | null {
  const item = model.itemsById.get(itemId)
  if (!item) return model.defaultSelection
  const parentId = item.parent_id ?? null
  if (parentId !== null && model.itemsById.has(parentId)) {
    return { kind: 'item', itemId: parentId }
  }
  const locationKey = model.rootLocationByItem.get(itemId) ?? normalizeLocationKey(item.subitem_no)
  if (model.nodes.has(ledgerLocationTreeKey(locationKey))) {
    return { kind: 'location', locationKey }
  }
  return model.defaultSelection
}

/** 在左侧树中定位选择需要的展开键（位置或沿父链展开；有下级时也展开该项本身）。 */
export function ledgerExpandedKeysForSelection(
  model: LedgerTreeModel,
  selection: LedgerBrowseSelection | null,
): string[] {
  const resolved = resolveLedgerSelection(model, selection)
  if (!resolved) return []
  if (resolved.kind === 'location') {
    return [ledgerLocationTreeKey(resolved.locationKey)]
  }
  const itemKey = ledgerItemTreeKey(resolved.itemId)
  const keys: string[] = [itemKey]
  let current: string | null = model.parentKeys.get(itemKey) ?? null
  while (current !== null) {
    keys.push(current)
    current = model.parentKeys.get(current) ?? null
  }
  return keys
}

/** 左侧树关键字筛选：对名称 / 型号 / 子项号 / 所属位置做不区分大小写的包含匹配。 */
export function ledgerTreeFilter(
  pattern: string,
  option: { searchText?: string; label?: string },
): boolean {
  const query = pattern.trim().toLowerCase()
  if (!query) return true
  const haystack = `${option.searchText ?? ''} ${option.label ?? ''}`.toLowerCase()
  return haystack.includes(query)
}

/** 搜索关键字高亮片段：命中关键字的部分由调用方标蓝。 */
export interface LedgerHighlightSegment {
  text: string
  match: boolean
}

/**
 * 把展示文本按搜索关键字切成命中 / 未命中片段（不区分大小写，与左侧树筛选口径一致）。
 * 关键字为空或未命中时返回整段未命中。
 */
export function splitLedgerHighlight(text: string, keyword: string): LedgerHighlightSegment[] {
  if (!text) return []
  const query = keyword.trim().toLowerCase()
  if (!query) return [{ text, match: false }]
  const lower = text.toLowerCase()
  const segments: LedgerHighlightSegment[] = []
  let start = 0
  let index = lower.indexOf(query, start)
  while (index !== -1) {
    if (index > start) segments.push({ text: text.slice(start, index), match: false })
    segments.push({ text: text.slice(index, index + query.length), match: true })
    start = index + query.length
    index = lower.indexOf(query, start)
  }
  if (start < text.length) segments.push({ text: text.slice(start), match: false })
  return segments
}
