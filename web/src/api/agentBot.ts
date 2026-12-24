import { AppError, apiClient } from './client'
import type { AgentBotBindingRead, AgentBotQrSessionRead, AgentBotQrStatusRead } from './generated'

const BASE = '/agent/wechat-bot'

/** 旧后端没有微信 Bot 接口时返回 404：前端据此隐藏入口。 */
export function isAgentBotUnsupported(error: unknown): boolean {
  return (
    error instanceof AppError &&
    (error.code === 'NOT_FOUND' ||
      error.code === 'ROUTE_NOT_FOUND' ||
      error.message.includes('HTTP 404'))
  )
}

/** 微信 ClawBot 绑定接口；扫码状态接口是长轮询，显式关闭自动重试。 */
export const agentBotApi = {
  get: () => apiClient.get<AgentBotBindingRead>(BASE, { retry: false }).then((r) => r.data),
  createQrSession: () =>
    apiClient
      .post<AgentBotQrSessionRead>(`${BASE}/qr-sessions`, undefined, { retry: false })
      .then((r) => r.data),
  pollQrStatus: (sessionId: string, signal?: AbortSignal) =>
    apiClient
      .get<AgentBotQrStatusRead>(`${BASE}/qr-sessions/${encodeURIComponent(sessionId)}`, {
        retry: false,
        signal,
        // 服务端代持一次最长 35 秒的长轮询，留出网络余量；不要触发短超时重试。
        timeout: 45_000,
      })
      .then((r) => r.data),
  verifyCode: (sessionId: string, code: string) =>
    apiClient
      .post<void>(
        `${BASE}/qr-sessions/${encodeURIComponent(sessionId)}/verify`,
        { code },
        {
          retry: false,
        },
      )
      .then(() => undefined),
  unbind: () => apiClient.delete<void>(BASE, { retry: false }).then(() => undefined),
}
