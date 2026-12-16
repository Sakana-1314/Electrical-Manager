import { apiClient } from './client'
import { activeBackendUrl } from './backend'
import type {
  LoginRequest,
  LoginResponse,
  PasswordChangeRequest,
  QrLoginPoll,
  QrLoginSession,
  TokenPairResponse,
  User,
  UserApiTokenRead,
  UserScriptAuthSessionConfirmRead,
} from './generated'

export const authApi = {
  login: (payload: LoginRequest) =>
    apiClient.post<LoginResponse>('/auth/login', payload, { retry: false }).then((r) => r.data),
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
  /** 轮询扫码登录状态；confirmed 时返回一次性登录凭据。 */
  qrSession: (sessionId: string) =>
    apiClient
      .get<QrLoginPoll>(`/auth/qr-sessions/${encodeURIComponent(sessionId)}`, {
        // 轮询是短请求，失败由调用方下一轮重试，不叠加全局弱网重试。
        retry: false,
      })
      .then((r) => r.data),
  /** 扫码登录小程序码图片地址（直接给 <img>，无需鉴权）。 */
  qrCodeUrl: (sessionId: string) =>
    `${activeBackendUrl()}/auth/qr-sessions/${encodeURIComponent(sessionId)}/code`,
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
