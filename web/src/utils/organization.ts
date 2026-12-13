import type { TreeSelectOption } from 'naive-ui'

import type { Organization } from '@/api/generated'

/** 组织树最多 3 层（一级组织 = 1），与后端 service/organization 的 MaxLevel 一致。 */
export const ORGANIZATION_MAX_LEVEL = 3

/** 横向树节点：`id` / `label` / `expand` / `children` 与 vue3-tree-org 的默认字段约定一致。 */
export interface OrganizationNode {
  id: string
  label: string
  expand: boolean
  children: OrganizationNode[]
  organization: Organization
}

function sortOrganizations(items: Organization[]): Organization[] {
  return [...items].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id)
}

/** 平铺组织列表 → 横向树（无父节点的挂到顶层；父节点缺失的也按顶层处理，避免数据异常时整段丢失）。 */
export function buildOrganizationTree(items: Organization[]): OrganizationNode[] {
  const nodes = new Map<number, OrganizationNode>()
  for (const item of sortOrganizations(items)) {
    nodes.set(item.id, {
      id: `organization:${item.id}`,
      label: item.name,
      expand: true,
      children: [],
      organization: item,
    })
  }
  const roots: OrganizationNode[] = []
  for (const node of nodes.values()) {
    const parentId = node.organization.parent_id ?? null
    const parent = parentId === null ? undefined : nodes.get(parentId)
    if (parent) parent.children.push(node)
    else roots.push(node)
  }
  return roots
}

/** 组织树选择项（用户管理 / 报修表单共用）：默认组织带「默认」后缀，方便辨认新用户归属。 */
export function buildOrganizationOptions(items: Organization[]): TreeSelectOption[] {
  const nodes = new Map<number, TreeSelectOption & { children: TreeSelectOption[] }>()
  for (const item of sortOrganizations(items)) {
    nodes.set(item.id, {
      key: item.id,
      label: item.is_default ? `${item.name}（默认）` : item.name,
      children: [],
    })
  }
  const roots: TreeSelectOption[] = []
  for (const item of sortOrganizations(items)) {
    const node = nodes.get(item.id)
    if (!node) continue
    const parentId = item.parent_id ?? null
    const parent = parentId === null ? undefined : nodes.get(parentId)
    if (parent) parent.children.push(node)
    else roots.push(node)
  }
  return roots
}

/** 组织 id → 名称（用于列表快照展示）。 */
export function organizationNameOf(items: Organization[], id: number | null | undefined): string {
  if (id === null || id === undefined) return ''
  return items.find((item) => item.id === id)?.name ?? ''
}
