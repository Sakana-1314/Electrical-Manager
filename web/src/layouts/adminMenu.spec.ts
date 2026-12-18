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
})
