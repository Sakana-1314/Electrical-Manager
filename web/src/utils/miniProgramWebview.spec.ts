import { beforeEach, describe, expect, it, vi } from 'vitest'

type GetEnvCallback = (res: { miniprogram?: boolean }) => void
type TestWindow = Window & {
  wx?: {
    miniProgram?: {
      reLaunch?: (options: { url: string }) => void
      getEnv?: (callback: GetEnvCallback) => void
    }
  }
}

async function loadModule() {
  return import('./miniProgramWebview')
}

beforeEach(() => {
  vi.resetModules()
  delete (window as TestWindow).wx
})

describe('小程序 web-view 环境检测', () => {
  it('getEnv 返回 miniprogram=true 时识别为小程序 web-view', async () => {
    const getEnv = vi.fn((callback: GetEnvCallback) => callback({ miniprogram: true }))
    ;(window as TestWindow).wx = { miniProgram: { getEnv } }
    const mod = await loadModule()
    expect(mod.miniProgramWebview.value).toBe(false)
    await expect(mod.detectMiniProgramWebview()).resolves.toBe(true)
    expect(getEnv).toHaveBeenCalledTimes(1)
    expect(mod.miniProgramWebview.value).toBe(true)
  })

  it('getEnv 返回 miniprogram=false 时保持普通网页', async () => {
    ;(window as TestWindow).wx = {
      miniProgram: { getEnv: (callback) => callback({ miniprogram: false }) },
    }
    const mod = await loadModule()
    await expect(mod.detectMiniProgramWebview()).resolves.toBe(false)
    expect(mod.miniProgramWebview.value).toBe(false)
  })

  it('等待 async 脚本挂载 JS-SDK 后完成检测', async () => {
    const mod = await loadModule()
    const pending = mod.detectMiniProgramWebview()
    window.setTimeout(() => {
      ;(window as TestWindow).wx = {
        miniProgram: { getEnv: (callback) => callback({ miniprogram: true }) },
      }
    }, 100)
    await expect(pending).resolves.toBe(true)
    expect(mod.miniProgramWebview.value).toBe(true)
  })

  it('JS-SDK 未加载时超时按普通网页处理', async () => {
    vi.useFakeTimers()
    try {
      const mod = await loadModule()
      const pending = mod.detectMiniProgramWebview()
      await vi.advanceTimersByTimeAsync(3000)
      await expect(pending).resolves.toBe(false)
      expect(mod.miniProgramWebview.value).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })

  it('getEnv 不回调时（非微信浏览器）超时按普通网页处理', async () => {
    vi.useFakeTimers()
    try {
      ;(window as TestWindow).wx = { miniProgram: { getEnv: vi.fn() } }
      const mod = await loadModule()
      const pending = mod.detectMiniProgramWebview()
      await vi.advanceTimersByTimeAsync(1000)
      await expect(pending).resolves.toBe(false)
      expect(mod.miniProgramWebview.value).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })

  it('重复调用复用同一次检测', async () => {
    const getEnv = vi.fn((callback: GetEnvCallback) => callback({ miniprogram: true }))
    ;(window as TestWindow).wx = { miniProgram: { getEnv } }
    const mod = await loadModule()
    const [first, second] = await Promise.all([
      mod.detectMiniProgramWebview(),
      mod.detectMiniProgramWebview(),
    ])
    expect(first).toBe(true)
    expect(second).toBe(true)
    expect(getEnv).toHaveBeenCalledTimes(1)
  })
})

describe('退出网页版', () => {
  it('调用 wx.miniProgram.reLaunch 返回小程序首页', async () => {
    const reLaunch = vi.fn()
    ;(window as TestWindow).wx = { miniProgram: { reLaunch } }
    const mod = await loadModule()
    mod.exitMiniProgramWebview()
    expect(reLaunch).toHaveBeenCalledWith({ url: '/pages/home/home' })
  })

  it('没有 JS-SDK 时抛出错误', async () => {
    const mod = await loadModule()
    expect(() => mod.exitMiniProgramWebview()).toThrow('当前环境不支持返回小程序')
  })
})
