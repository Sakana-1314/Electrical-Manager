import { activeBackendUrl } from './backend'
import { AppError, apiClient } from './client'
import type {
  ApiError,
  LoginRequest,
  LoginResponse,
  PasswordChangeRequest,
  QrLoginResult,
  QrLoginScheme,
  QrLoginSession,
  TokenPairResponse,
  User,
  UserApiTokenRead,
  UserScriptAuthSessionConfirmRead,
} from './generated'
import { SseParser, type SseEvent } from '@/utils/sse'

/** 扫码登录 SSE 事件：confirmed 带一次性登录凭据；expired 表示二维码已过期或已被消费。 */
export type QrLoginEvent =
  | {
      type: 'confirmed'
      access_token: string
      refresh_token: string
      token_type: string
      user: User
    }
  | { type: 'expired' }

export interface StreamQrSessionOptions {
  signal?: AbortSignal
  onEvent: (event: QrLoginEvent) => void
}

function qrStreamUrl(sessionId: string): string {
  return `${activeBackendUrl()}/auth/qr-sessions/${encodeURIComponent(sessionId)}/events`
}

function parseQrEvent(raw: SseEvent): QrLoginEvent | null {
  if (raw.event !== 'confirmed' && raw.event !== 'expired') return null
  let payload: unknown
  try {
    payload = JSON.parse(raw.data)
  } catch {
    return null
  }
  if (!payload || typeof payload !== 'object') return null
  const data = payload as Partial<QrLoginResult>
  if (raw.event === 'expired' || data.status === 'expired') return { type: 'expired' }
  if (
    data.status === 'confirmed' &&
    typeof data.access_token === 'string' &&
    typeof data.refresh_token === 'string' &&
    data.user
  ) {
    return {
      type: 'confirmed',
      access_token: data.access_token,
      refresh_token: data.refresh_token,
      token_type: data.token_type || 'Bearer',
      user: data.user,
    }
  }
  return null
}

/**
 * 监听扫码登录结果（SSE 长连接，匿名）。
 *
 * 服务端等待确认期间每 15 秒发心跳注释防 CDN / 代理超时；confirmed / expired 事件后服务端关闭连接。
 * 不使用 axios（不支持流式 body）；流意外结束时 Promise 正常 resolve，由调用方决定是否重连。
 */
export async function streamQrSession(
  sessionId: string,
  options: StreamQrSessionOptions,
): Promise<void> {
  const response = await fetch(qrStreamUrl(sessionId), {
    headers: { Accept: 'text/event-stream' },
    cache: 'no-store',
    signal: options.signal,
  })
  if (!response.ok) {
    let code = 'SERVER_ERROR'
    let message = `服务请求失败（HTTP ${response.status}），请稍后重试`
    try {
      const body = (await response.json()) as Partial<ApiError> | null
      if (body && typeof body.code === 'string' && body.code) code = body.code
      if (body && typeof body.message === 'string' && body.message) message = body.message
    } catch {
      // 非 JSON 错误页（网关 / 代理）走上面的兜底提示
    }
    throw new AppError({ code, message, request_id: '' })
  }
  if (!response.body) {
    throw new AppError({
      code: 'NETWORK_ERROR',
      message: '当前浏览器不支持流式响应，请升级浏览器后重试',
      request_id: '',
    })
  }
  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8')
  const parser = new SseParser()
  const emit = (events: SseEvent[]) => {
    for (const raw of events) {
      const event = parseQrEvent(raw)
      if (event) options.onEvent(event)
    }
  }
  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      if (value) emit(parser.feed(decoder.decode(value, { stream: true })))
    }
    const tail = decoder.decode()
    if (tail) emit(parser.feed(tail))
    emit(parser.finish())
  } finally {
    try {
      reader.releaseLock()
    } catch {
      // 流已关闭时 releaseLock 可能抛错，忽略
    }
  }
}

export const authApi = {
  /**
   * 账号密码登录：turnstileToken 通过 X-Turnstile-Token 请求头传给后端校验
   * （不放进请求体，兼容未升级的旧后端；旧后端会忽略未知请求头）。
   */
  login: (payload: LoginRequest, turnstileToken?: string) =>
    apiClient
      .post<LoginResponse>('/auth/login', payload, {
        retry: false,
        headers: turnstileToken ? { 'X-Turnstile-Token': turnstileToken } : undefined,
      })
      .then((r) => r.data),
  refresh: (refreshToken: string) =>
    apiClient
      .post<TokenPairResponse>('/auth/refresh', { refresh_token: refreshToken }, { retry: false })
      .then((r) => r.data),
  me: (options?: { skipAuthRedirect?: boolean }) =>
    apiClient.get<User>('/auth/me', options).then((r) => r.data),
  /** 自己的接口令牌：用于复制 MCP 地址；首次读取时后端自动生成，之后不轮换。 */
  myApiToken: () => apiClient.get<UserApiTokenRead>('/auth/me/api-token').then((r) => r.data),
  /** 只能改密码，不能改姓名 / 部门等个人资料。 */
  changeMyPassword: (payload: PasswordChangeRequest) =>
    apiClient.patch<void>('/auth/me/password', payload),
  /** 创建扫码登录会话（匿名；会话存在 Redis）。 */
  createQrSession: () =>
    apiClient
      .post<QrLoginSession>('/auth/qr-sessions', undefined, { retry: false })
      .then((r) => r.data),
  /** 监听扫码登录结果（SSE 长连接）；confirmed 时给出一次性登录凭据。 */
  streamQrSession,
  /** 扫码登录小程序码图片地址（直接给 <img>，无需鉴权）。 */
  qrCodeUrl: (sessionId: string) =>
    `${activeBackendUrl()}/auth/qr-sessions/${encodeURIComponent(sessionId)}/code`,
  /** 手机端网页登录：获取拉起小程序授权页的 URL Scheme（weixin://dl/business/?t=…）。 */
  qrScheme: (sessionId: string) =>
    apiClient
      .get<QrLoginScheme>(`/auth/qr-sessions/${encodeURIComponent(sessionId)}/scheme`, {
        retry: false,
      })
      .then((r) => r.data),
  /**
   * 油猴脚本弹窗授权：把当前登录用户登记到脚本创建的一次性会话里。
   *
   * 路径参数就是会话 id，不上传令牌 —— 令牌由脚本轮询该会话时由服务端签发。
   * 因此这条链路不依赖 `window.opener`，发起窗口被刷新或关闭也能送达。
   */
  confirmUserScriptSession: (sessionId: string) =>
    apiClient
      .post<UserScriptAuthSessionConfirmRead>(
        `/auth/userscript-sessions/${encodeURIComponent(sessionId)}/confirm`,
        undefined,
      )
      .then((r) => r.data),
  /** 网页版入口（/web-open）：用小程序签发的一次性登录交接码换取完整会话。 */
  exchangeHandoffCode: (code: string) =>
    apiClient
      .post<LoginResponse>(`/auth/handoff-codes/${encodeURIComponent(code)}/exchange`, undefined, {
        retry: false,
      })
      .then((r) => r.data),
}
