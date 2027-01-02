import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { TurnstileRenderOptions } from './turnstile'

async function importTurnstile(siteKey: string) {
  vi.resetModules()
  vi.stubEnv('VITE_TURNSTILE_SITE_KEY', siteKey)
  return import('./turnstile')
}

function installFakeTurnstile() {
  const callbacks: Record<string, (...args: unknown[]) => void> = {}
  const render = vi.fn((_container: unknown, options: TurnstileRenderOptions) => {
    Object.assign(callbacks, options)
    return 'widget-1'
  })
  const reset = vi.fn()
  const remove = vi.fn()
  window.turnstile = { render, reset, remove }
  return { render, reset, remove, callbacks }
}

beforeEach(() => {
  vi.clearAllMocks()
  delete window.turnstile
})

afterEach(() => {
  vi.unstubAllEnvs()
  vi.restoreAllMocks()
  delete window.turnstile
  delete window.__APP_CONFIG__
})

describe('Turnstile 前端接入', () => {
  it('未配置 site key 时不启用、不加载脚本，空实现直接返回空令牌', async () => {
    const { turnstileEnabled, renderTurnstile } = await importTurnstile('')
    expect(turnstileEnabled()).toBe(false)

    const container = document.createElement('div')
    const widget = renderTurnstile(container)
    expect(widget.enabled).toBe(false)
    expect(widget.token()).toBe('')
    expect(await widget.waitForToken()).toBe('')
    expect(container.innerHTML).toBe('')
    expect(document.querySelector('script[src*="challenges.cloudflare.com"]')).toBeNull()
  })

  it('渲染时使用固定 action=login 与指定外观，挑战成功回调后拿到令牌', async () => {
    const { renderTurnstile, TURNSTILE_LOGIN_ACTION } = await importTurnstile('site-key-1')
    const fake = installFakeTurnstile()
    const container = document.createElement('div')

    const widget = renderTurnstile(container, 'dark')
    // 等待 loadTurnstile 的微任务队列处理完（window.turnstile 已存在）
    await Promise.resolve()
    await Promise.resolve()

    expect(fake.render).toHaveBeenCalledTimes(1)
    expect(fake.render.mock.calls[0][0]).toBe(container)
    expect(fake.render.mock.calls[0][1]).toMatchObject({
      sitekey: 'site-key-1',
      action: TURNSTILE_LOGIN_ACTION,
      theme: 'dark',
    })

    const pending = widget.waitForToken()
    fake.callbacks.callback('token-1')
    expect(await pending).toBe('token-1')
    expect(widget.token()).toBe('token-1')

    widget.dispose()
    expect(fake.remove).toHaveBeenCalledWith('widget-1')
  })

  it('提交后 reset 清掉旧令牌并调用 turnstile.reset，过期时令牌失效', async () => {
    const { renderTurnstile } = await importTurnstile('site-key-1')
    const fake = installFakeTurnstile()
    const widget = renderTurnstile(document.createElement('div'))
    await Promise.resolve()
    await Promise.resolve()

    fake.callbacks.callback('token-old')
    expect(widget.token()).toBe('token-old')

    widget.reset()
    expect(fake.reset).toHaveBeenCalledWith('widget-1')
    expect(widget.token()).toBe('')

    fake.callbacks.callback('token-new')
    fake.callbacks['expired-callback']()
    expect(widget.token()).toBe('')
  })

  it('人机验证失败时等待返回空串，不抛错', async () => {
    const { renderTurnstile } = await importTurnstile('site-key-1')
    const fake = installFakeTurnstile()
    const widget = renderTurnstile(document.createElement('div'))
    await Promise.resolve()
    await Promise.resolve()

    const pending = widget.waitForToken()
    fake.callbacks['error-callback']()
    expect(await pending).toBe('')
  })

  it('部署期运行时配置优先于构建期 site key', async () => {
    window.__APP_CONFIG__ = {
      turnstileSiteKey: 'runtime-site-key',
      turnstileScriptUrl: 'https://cn.example/api.js',
    }
    const { turnstileSiteKey, turnstileScriptUrl } = await importTurnstile('build-site-key')
    expect(turnstileSiteKey()).toBe('runtime-site-key')
    expect(turnstileScriptUrl()).toBe('https://cn.example/api.js')
  })

  it('脚本加载失败时等待返回空串', async () => {
    const { renderTurnstile, loadTurnstile } = await importTurnstile('site-key-1')
    const append = vi.spyOn(document.head, 'appendChild').mockImplementation((node) => {
      const script = node as HTMLScriptElement
      queueMicrotask(() => script.onerror?.(new Event('error')))
      return node
    })
    await expect(loadTurnstile()).rejects.toThrow('Turnstile 脚本加载失败')
    expect(append).toHaveBeenCalled()

    const widget = renderTurnstile(document.createElement('div'))
    await Promise.resolve()
    await Promise.resolve()
    await Promise.resolve()
    expect(await widget.waitForToken(50)).toBe('')
  })
})
