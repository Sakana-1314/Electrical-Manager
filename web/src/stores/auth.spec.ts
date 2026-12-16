import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { useAuthStore } from './auth'
import type { User } from '@/api/generated'

const user = {
  id: 9,
  username: 'mini',
  display_name: '小程序用户',
  organization_id: 2,
  organization_name: '检修维护部',
  permissions: ['warehouse:read'],
  created_at: '2026-11-27T00:00:00+00:00',
  updated_at: '2026-11-27T00:00:00+00:00',
  last_used_at: null,
  version: 1,
  bound: true,
} as unknown as User

describe('auth store 统一登录态令牌', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
  })

  it('所有登录方式共用同一套会话写入逻辑（access + refresh + user）', () => {
    const store = useAuthStore()
    store.adoptSession({ access_token: 'access-1', refresh_token: 'refresh-1', user })

    expect(store.token).toBe('access-1')
    expect(store.user?.id).toBe(9)
    expect(store.isAuthenticated).toBe(true)
    expect(localStorage.getItem('access_token')).toBe('access-1')
    expect(localStorage.getItem('refresh_token')).toBe('refresh-1')
    expect(JSON.parse(localStorage.getItem('auth_user') || '{}').id).toBe(9)
  })

  it('退出登录清空全部会话存储', () => {
    const store = useAuthStore()
    store.adoptSession({ access_token: 'access-1', refresh_token: 'refresh-1', user })
    store.logout()

    expect(store.token).toBeNull()
    expect(store.user).toBeNull()
    expect(localStorage.getItem('access_token')).toBeNull()
    expect(localStorage.getItem('refresh_token')).toBeNull()
    expect(localStorage.getItem('auth_user')).toBeNull()
  })
})
