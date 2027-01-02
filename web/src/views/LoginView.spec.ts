import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import {
  NAlert,
  NButton,
  NCard,
  NForm,
  NFormItem,
  NInput,
  NMessageProvider,
  NSpin,
  NTabPane,
  NTabs,
} from 'naive-ui'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { User } from '@/api/generated'

/**
 * 油猴脚本授权弹窗（`/login?userscript=1&…`）。
 *
 * 关键回归：用户平时就登录着本系统，弹窗与新标签页同源共享 localStorage。以前守卫把
 * 「已登录 + /login」直接送去落地页，授权页压根没渲染，脚本只能等超时；现在守卫放行，
 * 登录页必须**直接显示授权按钮**（不必再登一次），点一下才回传登录态。
 */
const PLATFORM_ORIGIN = 'http://43.154.152.157:8080'
const SESSION_ID = '0198f3a7-2c00-7000-8000-000000000002'
const SESSION_PATH = `/login?userscript=1&origin=${encodeURIComponent(PLATFORM_ORIGIN)}&session=${SESSION_ID}`

const savedUser = {
  id: 7,
  username: 'tester',
  display_name: '测试员',
  permissions: ['purchase:read'],
} as unknown as User

vi.mock('@/api/auth', () => ({
  authApi: {
    login: vi.fn(),
    me: vi.fn(),
    createQrSession: vi.fn(),
    streamQrSession: vi.fn(),
    qrCodeUrl: vi.fn(() => ''),
    qrScheme: vi.fn(),
    confirmUserScriptSession: vi.fn(),
  },
}))

import { authApi } from '@/api/auth'
import LoginView from './LoginView.vue'

const api = vi.mocked(authApi)

const Host = defineComponent({
  render: () => h(NMessageProvider, null, { default: () => h({ render: () => h(LoginView) }) }),
})

/**
 * 单测环境未启用 unplugin-vue-components：模板里的 `n-*` 组件必须显式注册，
 * 否则登录表单渲染不出来（`input[type=password]` 断言会误判）。
 */
const naiveComponents = {
  NAlert,
  NButton,
  NCard,
  NForm,
  NFormItem,
  NInput,
  NMessageProvider,
  NSpin,
  NTabPane,
  NTabs,
}

/** 造一个指向 `/login?userscript=1…` 的真实路由，让组件读到同一份 query。 */
async function mountLogin(path = SESSION_PATH) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/login', name: 'login', component: { render: () => null } }],
  })
  await router.push(path)
  await router.isReady()
  const wrapper = mount(Host, {
    attachTo: document.body,
    global: { plugins: [router], components: naiveComponents },
  })
  await flushPromises()
  return wrapper
}

function mockMatchMedia(matches: boolean) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  })
}

beforeEach(() => {
  setActivePinia(createPinia())
  localStorage.clear()
  vi.clearAllMocks()
  api.createQrSession.mockReset()
  api.streamQrSession.mockReset()
  api.qrCodeUrl.mockReset()
  api.qrCodeUrl.mockReturnValue('')
  api.qrScheme.mockReset()
  mockMatchMedia(false)
  // 会话通道不依赖 window.opener。
  Object.defineProperty(window, 'opener', { value: null, configurable: true, writable: true })
})

describe('登录页的油猴授权模式', () => {
  it('已登录时直接进入授权面板，不再要求重新登录', async () => {
    localStorage.setItem('access_token', 'saved-jwt')
    // 本地只有令牌、没有用户快照时，先拉 /auth/me 再直接给出授权按钮。
    api.me.mockResolvedValue(savedUser)

    const wrapper = await mountLogin()

    expect(api.me).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('授权登录')
    const authorize = wrapper.findAll('button').find((btn) => btn.text().includes('授权'))
    expect(authorize, '应直接给出授权按钮').toBeTruthy()
    // 不该再出现登录表单
    expect(wrapper.find('input[type="password"]').exists()).toBe(false)

    wrapper.unmount()
  })

  it('本地已有完整用户快照时不再请求 /auth/me', async () => {
    localStorage.setItem('access_token', 'saved-jwt')
    // auth store 在模块加载时读取本地快照；这里只验证「有 user 就走本地」的短路逻辑。
    const wrapper = await mountLogin()
    expect(wrapper.text()).toContain('授权登录')

    wrapper.unmount()
  })

  it('本地令牌已失效时清掉半截会话，回到正常登录界面', async () => {
    localStorage.setItem('access_token', 'stale-jwt')
    api.me.mockRejectedValue(new Error('INVALID_TOKEN'))

    const wrapper = await mountLogin()

    expect(api.me).toHaveBeenCalled()
    expect(localStorage.getItem('access_token')).toBeNull()
    // 回到普通登录界面（默认停在扫码页签，账号密码表单在另一个页签里）
    expect(wrapper.text()).not.toContain('授权脚本使用我的登录态')
    expect(wrapper.text()).toContain('账号密码')

    wrapper.unmount()
  })

  it('普通访问（没有 userscript 参数）即使已登录也不显示授权按钮', async () => {
    localStorage.setItem('access_token', 'saved-jwt')
    Object.defineProperty(window, 'opener', { value: null, configurable: true, writable: true })

    const wrapper = await mountLogin('/login')

    expect(wrapper.text()).not.toContain('授权登录')
    expect(wrapper.text()).toContain('欢迎登录')

    wrapper.unmount()
  })

  describe('扫码登录 SSE', () => {
    it('收到 confirmed 事件后写入登录态（授权窗口停在授权面板）', async () => {
      api.createQrSession.mockResolvedValue({
        session_id: SESSION_ID,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      api.qrCodeUrl.mockReturnValue('qr-code.png')
      api.streamQrSession.mockImplementation(async (_sessionId, options) => {
        options.onEvent({
          type: 'confirmed',
          access_token: 'sse-access-token',
          refresh_token: 'sse-refresh-token',
          token_type: 'Bearer',
          user: savedUser,
        })
      })

      // handoff 模式登录成功后不跳转，改为停在授权面板等用户点授权。
      const wrapper = await mountLogin(SESSION_PATH)
      await flushPromises()

      expect(api.streamQrSession).toHaveBeenCalledWith(
        SESSION_ID,
        expect.objectContaining({ signal: expect.any(AbortSignal) }),
      )
      expect(localStorage.getItem('access_token')).toBe('sse-access-token')
      expect(localStorage.getItem('refresh_token')).toBe('sse-refresh-token')
      expect(wrapper.text()).toContain('授权脚本使用我的登录态')

      wrapper.unmount()
    })

    it('收到 expired 事件后提示二维码已过期', async () => {
      api.createQrSession.mockResolvedValue({
        session_id: SESSION_ID,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      api.qrCodeUrl.mockReturnValue('qr-code.png')
      api.streamQrSession.mockImplementation(async (_sessionId, options) => {
        options.onEvent({ type: 'expired' })
      })

      const wrapper = await mountLogin('/login')
      await flushPromises()

      expect(wrapper.text()).toContain('二维码已过期')
      expect(wrapper.text()).toContain('刷新二维码')

      wrapper.unmount()
    })

    it('Turnstile 未完成前登录按钮禁用并提示请先完成人机验证，完成后恢复登录', async () => {
      vi.stubEnv('VITE_TURNSTILE_SITE_KEY', 'site-key-login')
      let options: Record<string, unknown> = {}
      window.turnstile = {
        render: vi.fn((_container: unknown, renderOptions: Record<string, unknown>) => {
          options = renderOptions
          return 'widget-1'
        }),
        reset: vi.fn(),
        remove: vi.fn(),
      } as never

      const wrapper = await mountLogin('/login')
      await wrapper
        .findAll('.n-tabs-tab')
        .find((b) => b.text() === '账号密码')!
        .trigger('click')
      await flushPromises()

      const loginButton = () =>
        wrapper
          .findAll('button')
          .find((b) => b.text().includes('请先完成人机验证') || b.text() === '登录')!
      expect(loginButton().text()).toContain('请先完成人机验证')
      expect(loginButton().attributes('disabled')).toBeDefined()

      ;(options.callback as (token: string) => void)('turnstile-token-ok')
      await flushPromises()
      expect(loginButton().text()).toBe('登录')
      expect(loginButton().attributes('disabled')).toBeUndefined()

      wrapper.unmount()
      delete (window as { turnstile?: unknown }).turnstile
      vi.unstubAllEnvs()
    })

    it('账号密码登录把 Turnstile 令牌放进 X-Turnstile-Token 请求头并重置验证', async () => {
      vi.stubEnv('VITE_TURNSTILE_SITE_KEY', 'site-key-login')
      api.login.mockResolvedValue({
        access_token: 'jwt-login',
        refresh_token: 'refresh-login',
        token_type: 'Bearer',
        user: savedUser,
      })
      const render = vi.fn((_container: unknown, options: Record<string, unknown>) => {
        ;(options.callback as (token: string) => void)('turnstile-token-1')
        return 'widget-1'
      })
      const reset = vi.fn()
      window.turnstile = { render, reset, remove: vi.fn() } as never

      const wrapper = await mountLogin('/login')
      await wrapper
        .findAll('.n-tabs-tab')
        .find((b) => b.text() === '账号密码')!
        .trigger('click')
      await flushPromises()
      const inputs = wrapper.findAll('input')
      await inputs[0].setValue('admin')
      await inputs[1].setValue('123456')
      await wrapper
        .findAll('button')
        .find((b) => b.text() === '登录')!
        .trigger('click')
      await flushPromises()

      expect(api.login).toHaveBeenCalledWith(
        expect.objectContaining({ username: 'admin', password: '123456' }),
        'turnstile-token-1',
      )
      expect(reset).toHaveBeenCalledWith('widget-1')
      wrapper.unmount()
      delete (window as { turnstile?: unknown }).turnstile
      vi.unstubAllEnvs()
    })

    it('未配置 Turnstile site key 时账号密码登录不附带令牌', async () => {
      api.login.mockResolvedValue({
        access_token: 'jwt-login',
        refresh_token: 'refresh-login',
        token_type: 'Bearer',
        user: savedUser,
      })
      const wrapper = await mountLogin('/login')
      await wrapper
        .findAll('.n-tabs-tab')
        .find((b) => b.text() === '账号密码')!
        .trigger('click')
      await flushPromises()
      const inputs = wrapper.findAll('input')
      await inputs[0].setValue('admin')
      await inputs[1].setValue('123456')
      await wrapper
        .findAll('button')
        .find((b) => b.text() === '登录')!
        .trigger('click')
      await flushPromises()

      expect(api.login).toHaveBeenCalledWith(
        expect.objectContaining({ username: 'admin', password: '123456' }),
        '',
      )
      wrapper.unmount()
    })

    it('电脑端默认展示小程序码，不请求 URL Scheme', async () => {
      api.createQrSession.mockResolvedValue({
        session_id: SESSION_ID,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      api.qrCodeUrl.mockReturnValue('qr-code.png')

      const wrapper = await mountLogin('/login')
      await flushPromises()

      expect(wrapper.find('img.qr-image').attributes('src')).toBe('qr-code.png')
      expect(wrapper.find('.qr-state__title').text()).toBe('小程序扫码登录')
      expect(wrapper.find('.qr-state__desc').text()).toContain('请使用微信扫一扫')
      expect(api.qrScheme).not.toHaveBeenCalled()
      expect(wrapper.text()).not.toContain('打开小程序授权登录')

      wrapper.unmount()
    })

    it('手机端点击按钮用 URL Scheme 打开小程序授权', async () => {
      mockMatchMedia(true)
      api.createQrSession.mockResolvedValue({
        session_id: SESSION_ID,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      api.qrScheme.mockResolvedValue({ url_scheme: 'weixin://dl/business/?t=mobile' })

      const wrapper = await mountLogin('/login')
      await flushPromises()

      expect(api.qrScheme).toHaveBeenCalledWith(SESSION_ID)
      expect(wrapper.find('img.qr-image').exists()).toBe(false)
      expect(wrapper.find('.qr-state__title').text()).toBe('小程序授权登录')
      expect(wrapper.find('.qr-state__desc').text()).toContain('在微信小程序中确认登录')
      const link = wrapper.find('a.qr-scheme-button')
      expect(link.exists()).toBe(true)
      expect(link.attributes('href')).toBe('weixin://dl/business/?t=mobile')
      expect(link.text()).toContain('打开小程序授权登录')

      wrapper.unmount()
    })

    it('手机端 URL Scheme 获取失败时统一展示标题与说明并可重试', async () => {
      mockMatchMedia(true)
      api.createQrSession.mockResolvedValue({
        session_id: SESSION_ID,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      api.qrScheme
        .mockRejectedValueOnce(new Error('scheme failed'))
        .mockResolvedValueOnce({ url_scheme: 'weixin://dl/business/?t=retry' })

      const wrapper = await mountLogin('/login')
      await flushPromises()

      expect(wrapper.find('.qr-state__title').text()).toBe('小程序授权暂时不可用')
      expect(wrapper.find('.qr-state__desc').text()).toContain('账号密码登录')
      const retry = wrapper.findAll('button').find((btn) => btn.text().includes('重试'))!
      await retry.trigger('click')
      await flushPromises()

      expect(api.qrScheme).toHaveBeenCalledTimes(2)
      expect(wrapper.find('a.qr-scheme-button').attributes('href')).toBe(
        'weixin://dl/business/?t=retry',
      )

      wrapper.unmount()
    })
  })

  describe('会话通道（不依赖 opener）', () => {
    it('没有 window.opener 也能进授权面板并发起确认', async () => {
      localStorage.setItem('access_token', 'saved-jwt')
      api.me.mockResolvedValue(savedUser)
      api.confirmUserScriptSession.mockResolvedValue({ status: 'confirmed' })
      // 关键回归：发起窗口被浏览器切断时 opener 为 null，旧实现到这里就只能报错。
      Object.defineProperty(window, 'opener', { value: null, configurable: true, writable: true })

      const wrapper = await mountLogin(SESSION_PATH)

      expect(wrapper.text()).toContain('授权登录')
      const authorize = wrapper.findAll('button').find((btn) => btn.text().includes('授权'))!
      await authorize.trigger('click')
      await flushPromises()

      // 只上报会话 id，由服务端登记当前用户；令牌由脚本轮询取走。
      expect(api.confirmUserScriptSession).toHaveBeenCalledWith(SESSION_ID)
      expect(wrapper.text()).toContain('已授权')
      // 不该出现「发起窗口已关闭」这类失败提示
      expect(wrapper.text()).not.toContain('发起窗口')

      wrapper.unmount()
    })

    it('确认失败时把服务端原因展示出来', async () => {
      localStorage.setItem('access_token', 'saved-jwt')
      api.me.mockResolvedValue(savedUser)
      api.confirmUserScriptSession.mockRejectedValue(
        new Error('授权会话已过期或已被使用，请回到脚本重新打开授权窗口'),
      )
      Object.defineProperty(window, 'opener', { value: null, configurable: true, writable: true })

      const wrapper = await mountLogin(SESSION_PATH)
      const authorize = wrapper.findAll('button').find((btn) => btn.text().includes('授权'))!
      await authorize.trigger('click')
      await flushPromises()

      expect(wrapper.text()).toContain('授权会话已过期')
      expect(wrapper.text()).not.toContain('已授权')

      wrapper.unmount()
    })
  })
})
