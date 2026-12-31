import { beforeEach, describe, expect, it, vi } from 'vitest'

type TestWindow = Window & {
  wx?: { miniProgram?: { reLaunch?: (options: { url: string }) => void } }
}

async function loadModule() {
  return import('./miniProgramWebview')
}

beforeEach(() => {
  vi.resetModules()
  sessionStorage.clear()
  document.head.innerHTML = ''
  delete (window as TestWindow).wx
})

describe('小程序 web-view 识别', () => {
  it('进入网页版后打标记，会话内保持识别', async () => {
    const mod = await loadModule()
    expect(mod.isMiniProgramWebview()).toBe(false)
    mod.markMiniProgramWebview()
    expect(sessionStorage.getItem(mod.MINI_PROGRAM_WEBVIEW_STORAGE_KEY)).toBe('1')
    expect(mod.isMiniProgramWebview()).toBe(true)
  })

  it('没有标记时按 UA 的 miniProgram 兜底识别', async () => {
    const mod = await loadModule()
    const originalUa = navigator.userAgent
    Object.defineProperty(window.navigator, 'userAgent', {
      configurable: true,
      value: `${originalUa} miniProgram`,
    })
    try {
      expect(mod.isMiniProgramWebview()).toBe(true)
    } finally {
      Object.defineProperty(window.navigator, 'userAgent', {
        configurable: true,
        value: originalUa,
      })
    }
  })
})

describe('退出网页版', () => {
  it('已有微信 JS-SDK 时直接 reLaunch 到小程序首页', async () => {
    const reLaunch = vi.fn()
    ;(window as TestWindow).wx = { miniProgram: { reLaunch } }
    const mod = await loadModule()
    await mod.exitMiniProgramWebview()
    expect(reLaunch).toHaveBeenCalledWith({ url: '/pages/home/home' })
  })

  it('没有微信 JS-SDK 时按需加载后调用 reLaunch', async () => {
    const mod = await loadModule()
    const pending = mod.exitMiniProgramWebview()
    const script = document.head.querySelector<HTMLScriptElement>(
      `script[src="${mod.WECHAT_JSSDK_URL}"]`,
    )
    expect(script).not.toBeNull()
    const reLaunch = vi.fn()
    ;(window as TestWindow).wx = { miniProgram: { reLaunch } }
    script?.onload?.(new Event('load'))
    await expect(pending).resolves.toBeUndefined()
    expect(reLaunch).toHaveBeenCalledWith({ url: mod.MINI_PROGRAM_HOME_URL })
  })

  it('JS-SDK 加载失败时拒绝并允许重试', async () => {
    const mod = await loadModule()
    const pending = mod.exitMiniProgramWebview()
    const first = document.head.querySelector<HTMLScriptElement>(
      `script[src="${mod.WECHAT_JSSDK_URL}"]`,
    )
    first?.onerror?.(new Event('error'))
    await expect(pending).rejects.toThrow('微信 JS-SDK 加载失败')

    const retry = mod.exitMiniProgramWebview()
    const scripts = document.head.querySelectorAll<HTMLScriptElement>(
      `script[src="${mod.WECHAT_JSSDK_URL}"]`,
    )
    expect(scripts).toHaveLength(2)
    const reLaunch = vi.fn()
    ;(window as TestWindow).wx = { miniProgram: { reLaunch } }
    scripts[1]?.onload?.(new Event('load'))
    await expect(retry).resolves.toBeUndefined()
    expect(reLaunch).toHaveBeenCalledWith({ url: mod.MINI_PROGRAM_HOME_URL })
  })
})
