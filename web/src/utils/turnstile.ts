/**
 * Cloudflare Turnstile 账号密码登录人机验证的前端接入。
 *
 * 约定：
 * - site key 是公开值（非机密），构建期由 VITE_TURNSTILE_SITE_KEY 注入；没配就不加载脚本、
 *   不显示验证、不附带令牌，登录照常可用；
 * - 脚本地址默认官方地址（https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit），
 *   面向中国大陆的站点可用 VITE_TURNSTILE_SCRIPT_URL 覆盖为 challenges.cloudflare-cn.com；
 * - 显式渲染：render 返回 widgetId；token 一次性，提交后调用 reset 拿新 token；
 * - 只做前端采集，验证与放行一律由后端 siteverify 决定。
 */

export interface TurnstileApi {
  render(container: string | HTMLElement, options: TurnstileRenderOptions): string
  reset(widgetId?: string): void
  remove(widgetId?: string): void
}

export interface TurnstileRenderOptions {
  sitekey: string
  action?: string
  theme?: 'auto' | 'light' | 'dark'
  language?: string
  callback?: (token: string) => void
  'expired-callback'?: () => void
  'timeout-callback'?: () => void
  'error-callback'?: () => void
  'unsupported-callback'?: () => void
}

declare global {
  interface Window {
    turnstile?: TurnstileApi
  }
}

const DEFAULT_SCRIPT_URL = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
/** 登录表单一律使用固定 action，后端 siteverify 会校验 action 一致。 */
export const TURNSTILE_LOGIN_ACTION = 'login'

/** 部署期运行时配置优先于构建期变量（与 apiBaseUrls 的解析顺序一致）。 */
function runtimeConfig(): AppRuntimeConfig | undefined {
  return typeof window === 'undefined' ? undefined : window.__APP_CONFIG__
}

/** 当前配置的 Turnstile site key（公开值）；为空表示未启用。 */
export function turnstileSiteKey(): string {
  return (
    runtimeConfig()?.turnstileSiteKey?.trim() ||
    (import.meta.env.VITE_TURNSTILE_SITE_KEY ?? '').trim()
  )
}

export function turnstileEnabled(): boolean {
  return turnstileSiteKey() !== ''
}

export function turnstileScriptUrl(): string {
  return (
    runtimeConfig()?.turnstileScriptUrl?.trim() ||
    (import.meta.env.VITE_TURNSTILE_SCRIPT_URL ?? '').trim() ||
    DEFAULT_SCRIPT_URL
  )
}

let scriptPromise: Promise<TurnstileApi> | null = null

/** 懒加载 Turnstile 脚本：只在登录页且配置了 site key 时调用；多次调用共享同一个 Promise。 */
export function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile)
  scriptPromise ??= new Promise((resolve, reject) => {
    const script = document.createElement('script')
    script.src = turnstileScriptUrl()
    script.async = true
    script.defer = true
    script.onload = () => {
      if (window.turnstile) resolve(window.turnstile)
      else reject(new Error('Turnstile 脚本加载后未初始化'))
    }
    script.onerror = () => {
      scriptPromise = null
      reject(new Error('Turnstile 脚本加载失败'))
    }
    document.head.appendChild(script)
  })
  return scriptPromise
}

export interface TurnstileWidgetHandlers {
  /** 令牌变化：挑战成功给非空 token；过期 / 重置 / 失败 / 卸载给空串。 */
  onToken?: (token: string) => void
  /** 挑战失败或脚本加载失败的错误提示（已做用户可读处理）。 */
  onError?: (message: string) => void
}

export interface TurnstileWidget {
  /** 当前持有的令牌（挑战成功后才非空）。 */
  token(): string
  /** 提交完成后重置并重新挑战，拿到下一个一次性令牌。 */
  reset(): void
  /** 卸载时移除 DOM 与回调。 */
  dispose(): void
  /** 等待挑战成功；超时或失败时返回空串（由调用方统一提示）。 */
  waitForToken(timeoutMs?: number): Promise<string>
  /** 是否启用（未配置 site key 时是空实现）。 */
  enabled: boolean
}

const TOKEN_TIMEOUT_MS = 20_000

/**
 * 在 container 上显式渲染 Turnstile widget。
 * 未配置 site key 时返回空实现：token 恒为空、不加载脚本、不抛错。
 */
export function renderTurnstile(
  container: HTMLElement,
  theme: 'auto' | 'light' | 'dark' = 'auto',
  handlers: TurnstileWidgetHandlers = {},
): TurnstileWidget {
  if (!turnstileEnabled()) {
    return {
      enabled: false,
      token: () => '',
      reset: () => undefined,
      dispose: () => undefined,
      waitForToken: async () => '',
    }
  }
  let currentToken = ''
  let widgetId: string | null = null
  let disposed = false
  let waiters: Array<(token: string) => void> = []
  let failure: string | null = null

  const setToken = (token: string) => {
    currentToken = token
    handlers.onToken?.(token)
  }
  const settle = (token: string) => {
    const pending = waiters
    waiters = []
    for (const resolve of pending) resolve(token)
  }
  const fail = (message: string) => {
    failure = message
    setToken('')
    handlers.onError?.(message)
    // 失败时让等待方立刻失败，而不是等到超时。
    const pending = waiters
    waiters = []
    for (const resolve of pending) resolve('')
  }

  void loadTurnstile()
    .then((turnstile) => {
      if (disposed) return
      widgetId = turnstile.render(container, {
        sitekey: turnstileSiteKey(),
        action: TURNSTILE_LOGIN_ACTION,
        theme,
        callback: (token) => {
          failure = null
          setToken(token)
          settle(token)
        },
        'expired-callback': () => {
          setToken('')
        },
        'timeout-callback': () => {
          setToken('')
        },
        'error-callback': () => {
          fail('人机验证失败，请重试')
        },
        'unsupported-callback': () => {
          fail('当前浏览器不支持人机验证，请更换浏览器后重试')
        },
      })
    })
    .catch(() => {
      if (!disposed) fail('人机验证加载失败，请刷新页面后重试')
    })

  return {
    enabled: true,
    token: () => currentToken,
    reset() {
      failure = null
      setToken('')
      if (!widgetId || !window.turnstile) return
      window.turnstile.reset(widgetId)
    },
    dispose() {
      disposed = true
      setToken('')
      if (widgetId && window.turnstile) {
        try {
          window.turnstile.remove(widgetId)
        } catch {
          // widget 已不存在时忽略
        }
      }
      widgetId = null
      waiters = []
    },
    waitForToken(timeoutMs: number = TOKEN_TIMEOUT_MS) {
      if (currentToken) return Promise.resolve(currentToken)
      if (failure) return Promise.resolve('')
      return new Promise<string>((resolve) => {
        let done = false
        const timer = window.setTimeout(() => {
          if (done) return
          done = true
          resolve('')
        }, timeoutMs)
        waiters.push((token) => {
          if (done) return
          done = true
          window.clearTimeout(timer)
          resolve(token)
        })
      })
    },
  }
}
