import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { authApi } from '@/api/auth'
import type { LoginRequest, User } from '@/api/generated'
import type { Permission } from '@/types/navigation'
import { hasPermission } from '@/types/navigation'

const savedUser = localStorage.getItem('auth_user')

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(savedUser ? JSON.parse(savedUser) : null)
  const token = ref<string | null>(localStorage.getItem('access_token'))
  const isAuthenticated = computed(() => Boolean(token.value && user.value))

  /** 权限门禁：用户权限位展开的权限键（后端按位算出放在 user.permissions）。 */
  function can(permission: Permission): boolean {
    return hasPermission(user.value?.permissions ?? [], permission)
  }

  async function login(payload: LoginRequest, turnstileToken?: string) {
    adoptSession(await authApi.login(payload, turnstileToken))
  }

  /** 登录响应写入本地会话：密码登录、扫码登录、小程序登录交接码兑换共用同一套令牌对。 */
  function adoptSession(response: { access_token: string; refresh_token: string; user: User }) {
    token.value = response.access_token
    user.value = response.user
    localStorage.setItem('access_token', response.access_token)
    localStorage.setItem('refresh_token', response.refresh_token)
    localStorage.setItem('auth_user', JSON.stringify(response.user))
  }

  async function refresh() {
    if (!token.value) return
    // /web-open 会直接换掉会话令牌：启动时发出的旧请求回来晚于换令牌时，不能覆盖新用户。
    const expected = token.value
    const fresh = await authApi.me()
    if (token.value !== expected) return
    user.value = fresh
    localStorage.setItem('auth_user', JSON.stringify(fresh))
  }

  function logout() {
    token.value = null
    user.value = null
    localStorage.removeItem('access_token')
    localStorage.removeItem('refresh_token')
    localStorage.removeItem('auth_user')
  }

  return {
    user,
    token,
    isAuthenticated,
    can,
    login,
    adoptSession,
    refresh,
    logout,
  }
})
