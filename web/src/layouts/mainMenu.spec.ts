import { describe, expect, it } from 'vitest'
import type { MenuOption } from 'naive-ui'
import { buildMainMenu, type MainMenuContext } from './mainMenu'
import type { Permission } from '@/types/navigation'

const ALL_PERMISSIONS: Permission[] = [
  'system:admin',
  'warehouse:read',
  'warehouse:write',
  'lite:read',
  'lite:write',
  'purchase:read',
  'purchase:write',
  'huaxing:read',
  'ledger:read',
  'ledger:write',
  'hazard:read',
  'hazard:write',
  'work:read',
  'work:write',
  'repair:read',
  'repair:create',
  'repair:write',
  'repair:read_all',
  'repair:write_all',
  'ai:use',
]

const context = (overrides: Partial<MainMenuContext> = {}): MainMenuContext => ({
  can: (permission) => ALL_PERMISSIONS.includes(permission),
  ...overrides,
})

/** 一级菜单项的 key（子项挂在 `children` 里）。 */
const topKeys = (options: MenuOption[]): string[] => options.map((option) => String(option.key))

/** 指定一级项的二级 key 列表。 */
const childKeys = (options: MenuOption[], key: string): string[] => {
  const group = options.find((option) => option.key === key)
  const children = (group?.children as MenuOption[] | undefined) ?? []
  return children.map((child) => String(child.key))
}

describe('buildMainMenu（侧栏主 tab 可见性）', () => {
  it('默认渲染全部业务主 tab（系统管理已迁到独立管理端）', () => {
    expect(topKeys(buildMainMenu(context()))).toEqual([
      'dashboard',
      'memos',
      'agents',
      'warehouse-group',
      'warehouse-lite',
      'hua-xing-stock',
      'procurement-group',
      'hazard-group',
      'ledger-group',
      'work-tasks',
      'repair-group',
    ])
  })

  it('没有读权限的主 tab 连同分组整体不渲染，其余顺序不变', () => {
    const options = buildMainMenu(
      context({
        can: (permission) =>
          permission !== 'work:read' && permission !== 'huaxing:read' && permission !== 'lite:read',
      }),
    )
    expect(topKeys(options)).toEqual([
      'dashboard',
      'memos',
      'agents',
      'warehouse-group',
      'procurement-group',
      'hazard-group',
      'ledger-group',
      'repair-group',
    ])
    expect(topKeys(options)).not.toContain('work-tasks')
  })

  it('没有任何权限时只保留工作台 / 备忘录（智能体需要 ai:use）', () => {
    const options = buildMainMenu(context({ can: () => false }))
    expect(topKeys(options)).toEqual(['dashboard', 'memos'])
  })

  it('智能体能力管理不再出现在业务菜单，业务端只保留智能体入口', () => {
    const options = buildMainMenu(context())
    expect(topKeys(options)).toContain('agents')
    expect(topKeys(options)).not.toContain('agent-capabilities')
    expect(childKeys(options, 'agents-group')).toEqual([])
  })

  it('系统管理不再出现在业务侧栏，即使拥有 system:admin 权限', () => {
    expect(topKeys(buildMainMenu(context()))).not.toContain('settings-group')
  })

  it('二级库 Lite 是独立一级项：持有 lite:read 才渲染，二级库 Pro 始终是分组', () => {
    expect(topKeys(buildMainMenu(context()))).toContain('warehouse-lite')
    expect(
      topKeys(buildMainMenu(context({ can: (permission) => permission !== 'lite:read' }))),
    ).not.toContain('warehouse-lite')
    expect(childKeys(buildMainMenu(context()), 'warehouse-group')).toEqual([
      'stock',
      'stock-materials',
      'operations',
      'inbound',
      'outbound',
    ])
  })

  it('无 warehouse:write 权限时二级库里没有入库 / 出库', () => {
    const options = buildMainMenu(
      context({ can: (permission) => permission !== 'warehouse:write' }),
    )
    expect(childKeys(options, 'warehouse-group')).toEqual([
      'stock',
      'stock-materials',
      'operations',
    ])
  })

  it('高级设置入口只保留在管理端，不再挂在业务菜单', () => {
    expect(childKeys(buildMainMenu(context()), 'settings-group')).toEqual([])
  })
})
