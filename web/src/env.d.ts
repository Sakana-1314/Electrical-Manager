/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_BASE_URLS?: string
  readonly VITE_API_BASE_URL?: string
  readonly VITE_API_PROXY?: string
  readonly VITE_BASE_PATH?: string
  /** 账号密码登录的 Cloudflare Turnstile 公开 site key（非机密）；留空不启用登录人机验证。 */
  readonly VITE_TURNSTILE_SITE_KEY?: string
  /** 可选 Turnstile 脚本地址覆盖（中国大陆站点用 challenges.cloudflare-cn.com）。 */
  readonly VITE_TURNSTILE_SCRIPT_URL?: string
}

/** public/scripts/app-config.js 提供的部署期运行时配置。 */
interface AppRuntimeConfig {
  /**
   * 部署期覆盖的后端线路，格式同 VITE_API_BASE_URLS（英文逗号分隔）。
   * Cloudflare Workers 部署时由 scripts/deploy-worker.mjs 写入；为空时回退构建期配置。
   */
  apiBaseUrls?: string
  /** 部署期覆盖的单后端地址，格式同 VITE_API_BASE_URL；为空时回退构建期配置。 */
  apiBaseUrl?: string
  /** 部署期覆盖的 Turnstile 公开 site key；为空时回退 VITE_TURNSTILE_SITE_KEY。 */
  turnstileSiteKey?: string
  /** 部署期覆盖的 Turnstile 脚本地址；为空时回退 VITE_TURNSTILE_SCRIPT_URL。 */
  turnstileScriptUrl?: string
}

interface Window {
  __APP_CONFIG__?: AppRuntimeConfig
}

declare const __BUILD_TIME__: string
