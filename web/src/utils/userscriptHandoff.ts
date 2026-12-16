import type { LocationQuery } from 'vue-router'

/**
 * 油猴脚本的「弹窗登录 → 授权 → 轮询取令牌」交接协议。
 *
 * ## 为什么需要它
 *
 * 油猴脚本运行在外部物资平台上，拿不到本系统的登录态；过去要用户手工粘贴接口令牌，
 * 既麻烦又容易泄露。改成：脚本弹窗打开本系统登录页，用户正常登录后点一次「授权」，
 * 本页登记授权的当前用户，脚本轮询会话取走令牌。
 *
 * 脚本先用 `/auth/userscript-sessions` 建会话，把 `session` 带进弹窗地址；用户点授权时
 * 本页调 `/auth/userscript-sessions/{id}/confirm` 登记当前用户，脚本轮询同一个会话即可拿到令牌。
 * 不依赖 `window.opener`，发起窗口被刷新、关闭或跨域跳转都能送达。
 *
 * `/web-open` 是小程序 → 网页（一次性登录交接码换会话）；这里是外部站点 → 网页，
 * 需要用户显式点击授权，两者都不需要复制接口令牌。
 *
 * ## 参数与安全
 *
 * - `origin` 是发起方 origin，只接受**纯 origin**（不能带路径/查询），用来让脚本侧确认会话来源；
 * - `session` 由脚本创建并签发的会话 id，服务端只认「用户确认过」的会话，且取一次即删除。
 */

/** 查询参数名：`?userscript=1` 表示这是脚本发起的交接窗口。 */
const FLAG = 'userscript'

/** 会话 id 的查询参数名：脚本创建会话后带进来的 id。 */
const SESSION_PARAM = 'session'

/**
 * 允许接收登录态的页面白名单。
 *
 * 脚本只跑在华友印尼数据平台（与脚本头 `@match` 一致），不在白名单里的 origin 一律拒绝：
 * 否则任何站点都能弹这个窗口、诱导一次「授权」就拿到系统登录态。脚本的匹配地址变了要同步改这里。
 */
export const ALLOWED_ORIGINS = new Set(['http://43.154.152.157:8080'])

/** 会话通道的授权请求：会话 id + 来源 origin（不需要 nonce，也不需要 opener）。 */
export interface SessionHandoffRequest {
  origin: string
  sessionId: string
}

/** 只接受 `协议//域名[:端口]`；path、query、hash 一律视为非法。 */
function pureOrigin(raw: string): string {
  try {
    const url = new URL(raw)
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return ''
    // targetOrigin 只认 origin：带路径的值浏览器会直接抛错，提前挡下来。
    return url.origin === raw ? url.origin : ''
  } catch {
    return ''
  }
}

/**
 * 判断这个登录页地址是不是脚本发起的交接请求（只校验参数形态，不要求 `window.opener`）。
 *
 * 路由守卫用它：浏览器已登录时，普通 `/login` 会被送去落地页，但授权弹窗必须留在登录页，
 * 否则 `LoginView` 不挂载、脚本永远等不到回传。守卫不做安全把关（这里放行最多多显示一次
 * 登录页），真正的授权仍由 `sessionHandoffRequest` 的会话校验决定。
 *
 * 只有带合法 `session` 的地址才算交接意图。
 */
export function hasHandoffIntent(query: LocationQuery): boolean {
  if (query[FLAG] !== '1') return false
  const origin = typeof query.origin === 'string' ? pureOrigin(query.origin) : ''
  if (origin === '' || !ALLOWED_ORIGINS.has(origin)) return false
  return readSessionId(query) !== ''
}

/** 会话 id 只接受 UUID（带连字符或 32 位紧凑写法），其余一律视为无效。 */
function readSessionId(query: LocationQuery): string {
  const raw = typeof query[SESSION_PARAM] === 'string' ? query[SESSION_PARAM].trim() : ''
  if (raw === '' || raw.length > 36) return ''
  return /^[0-9a-fA-F]{8}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{12}$/.test(
    raw,
  )
    ? raw
    : ''
}

/**
 * 读出会话通道的授权请求（不要求 `window.opener`）。
 *
 * 返回 null 表示地址里没有合法会话，按普通登录处理。
 */
export function sessionHandoffRequest(query: LocationQuery): SessionHandoffRequest | null {
  if (query[FLAG] !== '1') return null
  const origin = typeof query.origin === 'string' ? pureOrigin(query.origin) : ''
  const sessionId = readSessionId(query)
  if (origin === '' || !ALLOWED_ORIGINS.has(origin) || sessionId === '') return null
  return { origin, sessionId }
}
