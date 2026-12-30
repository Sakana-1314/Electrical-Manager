import { describe, expect, it } from 'vitest'
import type { MenuOption } from 'naive-ui'
import { buildAdminMenu } from './adminMenu'

const keys = (options: MenuOption[]) => options.map((option) => String(option.key))

describe('管理端侧栏菜单', () => {
  it('只列系统管理页面，不再把返回业务系统放在侧栏', () => {
    expect(keys(buildAdminMenu())).toEqual([
      'users',
      'organizations',
      'third-party-accounts',
      'projects',
      'agent-capabilities',
      'push-channels',
      'advanced-settings',
      'attachments',
      'share-links',
      'about',
    ])
    expect(keys(buildAdminMenu())).not.toContain('dashboard')
  })

  it('智能体能力展开为四个独立页面链接', () => {
    const group = buildAdminMenu().find((option) => option.key === 'agent-capabilities')
    const children = (group?.children ?? []) as MenuOption[]
    expect(children.map((option) => String(option.key))).toEqual([
      'agent-tools',
      'agent-resources',
      'agent-prompts',
      'agent-agents',
    ])
  })
})
