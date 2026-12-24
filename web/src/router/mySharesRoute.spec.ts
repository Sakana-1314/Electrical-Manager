import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import router from './index'

describe('我的分享入口', () => {
  it('业务路由复用分享列表并启用 mineOnly', () => {
    const resolved = router.resolve({ name: 'my-shares' })
    expect(resolved.path).toBe('/my-shares')
    expect(resolved.meta.title).toBe('我的分享')
    expect(resolved.matched[0]?.path).toBe('/')
    expect(resolved.meta.permission).toBeUndefined()
    const record = resolved.matched[resolved.matched.length - 1] as unknown as {
      props?: { default?: Record<string, unknown> }
    }
    expect(record.props?.default).toMatchObject({ mineOnly: true })
  })

  it('左下角用户菜单提供我的分享入口', () => {
    const source = readFileSync('src/layouts/UserMenu.vue', 'utf-8')
    expect(source).toContain("label: '我的分享'")
    expect(source).toContain("router.push({ name: 'my-shares' })")
  })
})
