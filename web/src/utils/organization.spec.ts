import { describe, expect, it } from 'vitest'
import type { Organization } from '@/api/generated'
import { buildOrganizationOptions, buildOrganizationTree, organizationNameOf } from './organization'

function org(partial: Partial<Organization> & { id: number; name: string }): Organization {
  return {
    parent_id: null,
    sort_order: 0,
    is_default: false,
    remark: null,
    level: 1,
    created_at: '2026-01-01T00:00:00+00:00',
    updated_at: '2026-01-01T00:00:00+00:00',
    version: 1,
    ...partial,
  }
}

const items: Organization[] = [
  org({ id: 1, name: '波马拉火法事业部', sort_order: 10 }),
  org({ id: 2, name: '检修维护部', parent_id: 1, sort_order: 20, level: 2 }),
  org({ id: 3, name: '冶炼厂', parent_id: 1, sort_order: 10, level: 2 }),
  org({ id: 4, name: '游客', is_default: true, sort_order: 0 }),
  // 父节点缺失：按顶层处理，不丢节点
  org({ id: 5, name: '孤立节点', parent_id: 99, level: 2 }),
]

describe('组织架构纯逻辑', () => {
  it('扁平列表拼成横向树：按 sort_order / id 排序，父节点缺失挂到顶层', () => {
    const tree = buildOrganizationTree(items)
    expect(tree.map((node) => node.organization.name)).toEqual([
      '游客',
      '孤立节点',
      '波马拉火法事业部',
    ])
    const group = tree.find((node) => node.organization.id === 1)
    expect(group?.children.map((node) => node.organization.name)).toEqual(['冶炼厂', '检修维护部'])
    expect(tree[0]?.id).toBe('organization:4')
  })

  it('树选择项：默认组织带「默认」后缀，层级完整', () => {
    const options = buildOrganizationOptions(items)
    expect(options.map((option) => option.label)).toEqual([
      '游客（默认）',
      '孤立节点',
      '波马拉火法事业部',
    ])
    expect(options[2]?.children?.map((option) => option.label)).toEqual(['冶炼厂', '检修维护部'])
  })

  it('组织 id 转名称：未知 id / 空值返回空串', () => {
    expect(organizationNameOf(items, 2)).toBe('检修维护部')
    expect(organizationNameOf(items, 404)).toBe('')
    expect(organizationNameOf(items, null)).toBe('')
  })
})
