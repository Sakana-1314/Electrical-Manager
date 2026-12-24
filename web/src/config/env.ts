export function normalizeBaseUrl(value: string | undefined, fallback: string): string {
  const baseUrl = value?.trim() || fallback
  return baseUrl === '/' ? baseUrl : baseUrl.replace(/\/+$/, '')
}

/** 把 public/ 下的资源按构建 base 拼成正确路径。
 *
 * Vite 只会重写 index.html 里的绝对路径，代码里的字符串（例如 '/logo.png'）不会自动加 base，
 * 于是子路径部署（如演示站 /Electrical-Manager/demo/）会去站点根找资源而 404。
 * 这里统一经 import.meta.env.BASE_URL 拼接；默认 base='/' 时结果与原来完全一致。
 */
export function publicUrl(path: string, base: string = import.meta.env.BASE_URL): string {
  return joinUrl(base, path)
}

export function joinUrl(baseUrl: string, path: string): string {
  const normalizedBaseUrl = baseUrl === '/' ? '' : baseUrl.replace(/\/+$/, '')
  return `${normalizedBaseUrl}/${path.replace(/^\/+/, '')}`
}

function isAbsoluteOrigin(value: string): boolean {
  try {
    const url = new URL(value)
    return url.pathname === '/' && !url.search && !url.hash
  } catch {
    return false
  }
}

export function resolveApiBaseUrl(value: string | undefined): string {
  const baseUrl = normalizeBaseUrl(value, '/api/v1')
  return isAbsoluteOrigin(baseUrl) ? joinUrl(baseUrl, 'api/v1') : baseUrl
}

/**
 * 解析后端线路列表：优先读逗号分隔的 `VITE_API_BASE_URLS`，未配置时兼容旧的单地址
 * `VITE_API_BASE_URL`（线上静态站构建仍注入该变量）；都为空时退回 `/api/v1`。
 * 逐项规范化、去重，顺序即配置顺序（探测延迟相同时选靠前的一条，全部不可用时也以第一条为默认）。
 */
export function resolveApiBaseUrls(
  listValue: string | undefined,
  singleValue: string | undefined,
  fallback = '/api/v1',
): string[] {
  const raw = listValue?.trim() ? listValue : singleValue
  const values = (raw ?? '')
    .split(',')
    .map((value) => value.trim())
    .filter(Boolean)
  return [...new Set((values.length ? values : [fallback]).map(resolveApiBaseUrl))]
}

function resolveMcpEndpointUrl(
  resolvedApiBaseUrl: string,
  origin: string = window.location.origin,
): string {
  return new URL(joinUrl(resolvedApiBaseUrl, 'mcp/'), origin).toString()
}

export function resolveMcpUrl(
  resolvedApiBaseUrl: string,
  token: string,
  origin: string = window.location.origin,
): string {
  const url = new URL(resolveMcpEndpointUrl(resolvedApiBaseUrl, origin))
  // MCP 链接只携带接口令牌，不带 project 参数；申购工具固定使用系统默认项目。
  url.searchParams.set('token', token)
  return url.toString()
}

/** MCP 客户端 JSON 配置：地址不带令牌，令牌放请求头（服务端同时支持 ?token= 与请求头）。 */
export function resolveMcpJson(
  resolvedApiBaseUrl: string,
  token: string,
  origin: string = window.location.origin,
): string {
  return JSON.stringify(
    {
      mcpServers: {
        'electrical-manager': {
          type: 'http',
          url: resolveMcpEndpointUrl(resolvedApiBaseUrl, origin),
          headers: { 'X-API-Token': token },
        },
      },
    },
    null,
    2,
  )
}

/**
 * 解析最终生效的后端线路：
 * 部署期运行时配置（public/scripts/app-config.js 的 window.__APP_CONFIG__）优先于构建期环境变量，
 * 便于同一份 dist 在 Cloudflare Workers（部署时写入后端地址）与 :web 镜像（同源 /api/v1）间复用。
 */
export function resolveEffectiveApiBaseUrls(
  runtime: AppRuntimeConfig | undefined,
  listValue: string | undefined,
  singleValue: string | undefined,
): string[] {
  return resolveApiBaseUrls(
    runtime?.apiBaseUrls?.trim() || listValue,
    runtime?.apiBaseUrl?.trim() || singleValue,
  )
}

/** 后端线路候选（至少一条）：实际使用哪条由 `api/backend.ts` 在启动时探测决定。 */
export const apiBaseUrls = resolveEffectiveApiBaseUrls(
  typeof window === 'undefined' ? undefined : window.__APP_CONFIG__,
  import.meta.env.VITE_API_BASE_URLS,
  import.meta.env.VITE_API_BASE_URL,
)
export const buildTime = __BUILD_TIME__
