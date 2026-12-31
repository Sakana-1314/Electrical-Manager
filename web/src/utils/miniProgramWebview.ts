/**
 * 小程序内嵌网页版（web-view）的识别与退出。
 *
 * 小程序「进入网页版」通过 `/web-open` 的一次性交接码进入，入口页在 sessionStorage 写下标记；
 * 同一 web-view 会话内刷新、切换业务路由都保持该标记，左下角用户菜单据此把「退出登录」
 * 替换为「退出网页版」。普通浏览器直接打开站点没有标记（UA 也不含 miniProgram），仍显示「退出登录」。
 *
 * 退出时按需加载微信官方 JS-SDK，调用 `wx.miniProgram.reLaunch` 回到小程序首页；
 * 不清除浏览器里的登录态——web-view 关闭后重新进入会走新的交接码兑换并覆盖会话。
 */
export const MINI_PROGRAM_WEBVIEW_STORAGE_KEY = 'mini_program_webview'
export const MINI_PROGRAM_HOME_URL = '/pages/home/home'
export const WECHAT_JSSDK_URL = 'https://res.wx.qq.com/open/js/jweixin-1.6.0.js'

export interface WechatMiniProgramApi {
  reLaunch?: (options: { url: string }) => void
}

interface WechatSdk {
  miniProgram?: WechatMiniProgramApi
}

type WechatWindow = Window & { wx?: WechatSdk }

/** `/web-open` 成功或失败进入时打标记：只要是从小程序 web-view 打开的就保留「退出网页版」入口。 */
export function markMiniProgramWebview(): void {
  try {
    sessionStorage.setItem(MINI_PROGRAM_WEBVIEW_STORAGE_KEY, '1')
  } catch {
    // 隐私模式 / 存储被禁用：不影响页面，UA 兜底仍可识别小程序环境。
  }
}

/** 当前页面是否运行在小程序 web-view 内。 */
export function isMiniProgramWebview(): boolean {
  try {
    if (sessionStorage.getItem(MINI_PROGRAM_WEBVIEW_STORAGE_KEY) === '1') return true
  } catch {
    // 同 markMiniProgramWebview。
  }
  return /miniProgram/i.test(navigator.userAgent)
}

function currentWechatSdk(): WechatSdk | undefined {
  return (window as WechatWindow).wx
}

let sdkPromise: Promise<WechatSdk> | null = null

/** 按需加载微信 JS-SDK（仅退出网页版时调用；静态站 CSP 已允许 res.wx.qq.com）。 */
export function loadWechatJssdk(): Promise<WechatSdk> {
  const existing = currentWechatSdk()
  if (existing?.miniProgram) return Promise.resolve(existing)
  if (sdkPromise) return sdkPromise
  sdkPromise = new Promise<WechatSdk>((resolve, reject) => {
    const script = document.createElement('script')
    script.src = WECHAT_JSSDK_URL
    script.async = true
    script.onload = () => {
      const sdk = currentWechatSdk()
      if (sdk?.miniProgram) resolve(sdk)
      else reject(new Error('微信 JS-SDK 未提供小程序接口'))
    }
    script.onerror = () => reject(new Error('微信 JS-SDK 加载失败'))
    document.head.appendChild(script)
  }).catch((error: unknown) => {
    sdkPromise = null
    throw error
  })
  return sdkPromise
}

/** 退出网页版：返回小程序首页。 */
export async function exitMiniProgramWebview(): Promise<void> {
  const sdk = await loadWechatJssdk()
  const api = sdk.miniProgram
  if (!api?.reLaunch) throw new Error('当前环境不支持返回小程序')
  api.reLaunch({ url: MINI_PROGRAM_HOME_URL })
}
