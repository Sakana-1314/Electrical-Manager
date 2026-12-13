import { describe, expect, it } from 'vitest'
import router from './index'

/**
 * 管理端路由边界：`/admin` 独立外壳 + 旧 `/settings/*` 重定向。
 * 管理端只是 UI 边界，页面仍由父路由的 `system:admin` 统一门禁。
 */
describe('管理端路由', () => {
  it('管理端页面挂在 /admin 父路由下，并继承 system:admin 门禁', () => {
    for (const name of [
      'users',
      'third-party-accounts',
      'projects',
      'push-channels',
      'advanced-settings',
      'attachments',
      'share-links',
      'about',
    ]) {
      const resolved = router.resolve({ name })
      expect(resolved.matched[0]?.path).toBe('/admin')
      expect(resolved.meta.permission).toBe('system:admin')
      expect(resolved.meta.parent).toBe('管理控制台')
    }
  })

  it('管理端复用业务端 AppLayout，只切换菜单', () => {
    const record = router.resolve({ name: 'users' }).matched[0] as unknown as {
      props?: { default?: Record<string, unknown> }
    }
    expect(record.props?.default).toMatchObject({ admin: true })
  })

  it('/admin 默认进入用户管理', () => {
    expect(router.resolve('/admin').matched[0]?.redirect).toEqual({ name: 'users' })
  })

  it('旧 /settings/* 路径仍重定向到管理端对应页面', () => {
    const cases: Array<[string, string]> = [
      ['/settings/users', 'users'],
      ['/settings/third-party-accounts', 'third-party-accounts'],
      ['/settings/projects', 'projects'],
      ['/settings/push-channels', 'push-channels'],
      ['/settings/advanced', 'advanced-settings'],
      ['/settings/attachments', 'attachments'],
      ['/settings/share-links', 'share-links'],
      ['/settings/about', 'about'],
    ]
    for (const [path, name] of cases) {
      expect(router.resolve(path).matched[0]?.redirect, path).toEqual({ name })
    }
  })
})
