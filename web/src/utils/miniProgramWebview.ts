import { ref } from 'vue'

/**
 * 小程序内嵌网页版（web-view）环境检测与退出。
 *
 * 微信 JS-SDK 在 index.html 中通过 `<script async>` 引入（静态站 CSP 的 script-src
 * 已放行 `https://res.wx.qq.com`）。是否处于小程序 web-view 由 `wx.miniProgram.getEnv`
 * 判定（回调参数 `miniprogram`）：
 * - 小程序 web-view 内回调为 true，左下角用户菜单把「退出登录」替换为「退出网页版」；
 * - 微信内置浏览器 / 普通浏览器为 false（非微信浏览器不会触发回调，按普通网页处理）。
 *
 * 退出网页版调用 `wx.miniProgram.reLaunch('/pages/home/home')` 返回小程序首页，
 * 不清除浏览器登录态——web-view 关闭后重新进入会走新的交接码兑换并覆盖会话。
 */
export const MINI_PROGRAM_HOME_URL = '/pages/home/home'

/** 等待 `async` 脚本加载的轮询间隔与上限。 */
const SDK_POLL_INTERVAL_MS = 50
const SDK_LOAD_TIMEOUT_MS = 3000
/** 非微信浏览器里 jweixin 的 getEnv 不会回调（内部等待 WeixinJSBridge），超时按非小程序环境收口。 */
const ENV_CALLBACK_TIMEOUT_MS = 1000

export interface WechatMiniProgramApi {
  reLaunch?: (options: { url: string }) => void
  getEnv?: (callback: (res: { miniprogram?: boolean }) => void) => void
}

interface WechatSdk {
  miniProgram?: WechatMiniProgramApi
}

type WechatWindow = Window & { wx?: WechatSdk }

/** 当前是否在小程序 web-view 内；由 `detectMiniProgramWebview()` 的检测结果驱动，供菜单响应式更新。 */
export const miniProgramWebview = ref(false)

function currentWechatSdk(): WechatSdk | undefined {
  return (window as WechatWindow).wx
}

/** 等待 index.html 的 async 脚本把 `window.wx.miniProgram` 挂上来；超时返回 null。 */
function waitForWechatSdk(): Promise<WechatMiniProgramApi | null> {
  const existing = currentWechatSdk()?.miniProgram
  if (existing?.getEnv) return Promise.resolve(existing)
  return new Promise((resolve) => {
    let settled = false
    const finish = (api: WechatMiniProgramApi | null) => {
      if (settled) return
      settled = true
      window.clearInterval(interval)
      window.clearTimeout(timeout)
      resolve(api)
    }
    const check = () => {
      const api = currentWechatSdk()?.miniProgram
      if (api?.getEnv) finish(api)
    }
    const interval = window.setInterval(check, SDK_POLL_INTERVAL_MS)
    const timeout = window.setTimeout(() => {
      const api = currentWechatSdk()?.miniProgram
      finish(api?.getEnv ? api : null)
    }, SDK_LOAD_TIMEOUT_MS)
    check()
  })
}

let detection: Promise<boolean> | null = null

/** 通过微信 JS-SDK 的 `wx.miniProgram.getEnv` 检测是否运行在小程序 web-view 内。重复调用复用同一次检测。 */
export function detectMiniProgramWebview(): Promise<boolean> {
  if (detection) return detection
  detection = (async () => {
    const api = await waitForWechatSdk()
    if (!api?.getEnv) {
      miniProgramWebview.value = false
      return false
    }
    const value = await new Promise<boolean>((resolve) => {
      let settled = false
      const finish = (result: boolean) => {
        if (settled) return
        settled = true
        window.clearTimeout(timer)
        resolve(result)
      }
      const timer = window.setTimeout(() => finish(false), ENV_CALLBACK_TIMEOUT_MS)
      try {
        api.getEnv?.((res) => finish(Boolean(res && res.miniprogram)))
      } catch {
        finish(false)
      }
    })
    miniProgramWebview.value = value
    return value
  })()
  return detection
}

/** 退出网页版：返回小程序首页。 */
export function exitMiniProgramWebview(): void {
  const api = currentWechatSdk()?.miniProgram
  if (!api?.reLaunch) throw new Error('当前环境不支持返回小程序')
  api.reLaunch({ url: MINI_PROGRAM_HOME_URL })
}
