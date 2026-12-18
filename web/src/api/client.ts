import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import { activeBackendUrl, installBackendSwitchInterceptor, withBackendFallback } from './backend'
import { installRetryInterceptor, REQUEST_TIMEOUT_MS } from './retry'
import type { ApiError, TokenPairResponse } from './generated'

declare module 'axios' {
  export interface AxiosRequestConfig {
    /** 公开入口页自行处理 401：不清会话、不跳登录页（如 /web-open 兑换一次性登录交接码）。 */
    skipAuthRedirect?: boolean
  }
}

type RetryableRequestConfig = InternalAxiosRequestConfig & { _authRetry?: boolean }

let refreshRequest: Promise<string> | null = null

/** 未登录时跳登录页：路径带 vite base 前缀（子路径部署时也能跳对）。 */
function redirectToLogin() {
  const loginPath = `${import.meta.env.BASE_URL}login`.replace(/\/{2,}/g, '/')
  if (location.pathname !== loginPath) location.assign(loginPath)
}

/** 当前项目的本地键（stores/project.ts 读写同一个键）。 */
const CURRENT_PROJECT_STORAGE_KEY = 'current_project_id'

/** 会话失效（401 / 刷新令牌失败）时清掉本地登录态与当前项目选择。 */
function clearSession() {
  localStorage.removeItem('access_token')
  localStorage.removeItem('refresh_token')
  localStorage.removeItem('auth_user')
  // 项目选择一并清掉：换账号后必须重新解析当前项目，不能沿用上一个人的选择。
  localStorage.removeItem(CURRENT_PROJECT_STORAGE_KEY)
}

async function renewAccessToken(): Promise<string> {
  const refreshToken = localStorage.getItem('refresh_token')
  if (!refreshToken) throw new Error('missing refresh token')
  // 刷新令牌不走 apiClient（避免 401 拦截器递归）；网络类错误时切到另一条线路重放一次。
  // 与所有写请求一样必须带 Idempotency-Key（重试沿用同一个键，服务端按键去重）。
  const requestId = crypto.randomUUID()
  const idempotencyKey = crypto.randomUUID()
  const response = await withBackendFallback((baseUrl) =>
    axios.post<TokenPairResponse>(
      `${baseUrl}/auth/refresh`,
      { refresh_token: refreshToken },
      {
        timeout: REQUEST_TIMEOUT_MS,
        headers: { 'X-Request-ID': requestId, 'Idempotency-Key': idempotencyKey },
      },
    ),
  )
  localStorage.setItem('access_token', response.data.access_token)
  localStorage.setItem('refresh_token', response.data.refresh_token)
  return response.data.access_token
}

/** 流式请求（fetch）遇到 401 时复用同一套刷新逻辑；并发调用共享一次刷新。 */
export async function refreshAccessToken(): Promise<string> {
  refreshRequest ??= renewAccessToken().finally(() => {
    refreshRequest = null
  })
  return refreshRequest
}

export class AppError extends Error {
  code: string
  details?: Record<string, unknown>
  requestId?: string

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'AppError'
    this.code = error.code
    this.details = error.details
    this.requestId = error.request_id
  }
}

/** 申购域接口前缀：只有这些请求携带 ?project_id=；仓库 / 隐患 / 台账等全局接口不带。 */
const PROJECT_SCOPED_API_PREFIXES = [
  '/procurement/plans',
  '/procurement/plan-templates',
  '/procurement/records',
  '/procurement/record-sync',
  '/procurement/material-codes',
  '/procurement/shares',
  '/procurement/export-jobs',
]

function isProjectScopedApi(url: string | undefined): boolean {
  if (!url) return false
  return PROJECT_SCOPED_API_PREFIXES.some((prefix) => url.startsWith(prefix))
}

export const apiClient = axios.create({
  // 只是初始值：每条请求由拦截器按当前选中的线路覆盖，切换线路后无需重建实例。
  baseURL: activeBackendUrl(),
  timeout: REQUEST_TIMEOUT_MS,
  paramsSerializer: { indexes: null },
})

apiClient.interceptors.request.use((config) => {
  // 双后端：请求发出时现取当前线路，自动 / 手动切换后所有后续请求立即生效。
  config.baseURL = activeBackendUrl()
  const token = localStorage.getItem('access_token')
  if (token) config.headers.Authorization = `Bearer ${token}`
  // 申购数据按项目隔离：项目是业务查询字段 ?project_id=，不再放在请求头。
  // 只有申购 / 编码库 / 分享 / 导出任务带该参数，全局接口保持干净。
  const projectId = localStorage.getItem(CURRENT_PROJECT_STORAGE_KEY)
  const params = config.params as Record<string, unknown> | undefined
  // 显式传入 project_id（包括空串 / 'all'）时不再注入默认项目：申购列表用它表示「全部项目」。
  const hasExplicitProjectId =
    params !== null &&
    typeof params === 'object' &&
    Object.prototype.hasOwnProperty.call(params, 'project_id')
  if (projectId && isProjectScopedApi(config.url) && !hasExplicitProjectId) {
    config.params = { ...(params ?? {}), project_id: projectId }
  }
  // 一个逻辑请求一个 id：重试沿用同一个，服务端日志里多次尝试能串成同一次请求。
  config.headers['X-Request-ID'] ??= crypto.randomUUID()
  // 写请求带幂等键：服务端用它去重（自动重试复用同一份 config，因此键不变）。
  // 表单如需「用户手动重试也命中同一次提交」，由 useSubmitKey 显式传入同一个键。
  if (!['get', 'head', 'options'].includes((config.method ?? 'get').toLowerCase())) {
    config.headers['Idempotency-Key'] ??= crypto.randomUUID()
  }
  return config
})

// 网络类错误先切线路，再交给重试拦截器：可重放的请求本轮就会打到新线路。
installBackendSwitchInterceptor(apiClient)
// 弱网下瞬时失败自动重试；必须排在 401 刷新与错误归一化之前，那里才拿得到原始 AxiosError。
installRetryInterceptor(apiClient)

apiClient.interceptors.response.use(
  (response) => response,
  async (error: AxiosError<ApiError>) => {
    // 重放会重新走一遍拦截器链，已归一化的错误直接透传，避免层层包装把 code / request_id 洗掉。
    if (error instanceof AppError) return Promise.reject(error)
    const originalRequest = error.config as RetryableRequestConfig | undefined
    // 公开入口页（/web-open）自己展示令牌无效的提示，不要被全局 401 逻辑带去登录页。
    const skipAuthRedirect = Boolean(originalRequest?.skipAuthRedirect)
    // 失败的是“上一个会话”的请求（令牌已被 /web-open 换成新会话）：不能拿旧请求的 401 清掉新会话。
    const sentAuthorization = String(originalRequest?.headers?.Authorization ?? '')
    const currentAuthorization = `Bearer ${localStorage.getItem('access_token') || ''}`
    const sessionChanged = Boolean(sentAuthorization) && sentAuthorization !== currentAuthorization
    if (
      error.response?.status === 401 &&
      !skipAuthRedirect &&
      !sessionChanged &&
      error.response.data?.code === 'INVALID_TOKEN' &&
      originalRequest &&
      !originalRequest._authRetry &&
      localStorage.getItem('refresh_token')
    ) {
      originalRequest._authRetry = true
      refreshRequest ??= renewAccessToken().finally(() => {
        refreshRequest = null
      })
      try {
        const accessToken = await refreshRequest
        originalRequest.headers.Authorization = `Bearer ${accessToken}`
        return apiClient(originalRequest)
      } catch {
        clearSession()
        redirectToLogin()
      }
    } else if (error.response?.status === 401 && !skipAuthRedirect && !sessionChanged) {
      clearSession()
      redirectToLogin()
    }
    const payload = error.response?.data
    // 同一逻辑请求的多次尝试共用 X-Request-ID / Idempotency-Key：弱网失败时带着它，服务端日志能对上，重试也能去重。
    const requestId = originalRequest?.headers?.['X-Request-ID'] ?? ''
    const fallback: ApiError = error.response
      ? {
          code: 'SERVER_ERROR',
          message: `服务请求失败（HTTP ${error.response.status}），请稍后重试`,
          request_id: requestId,
        }
      : {
          code: 'NETWORK_ERROR',
          message: '无法连接服务器，请检查网络后重试',
          request_id: requestId,
        }
    return Promise.reject(payload?.code ? new AppError(payload) : new AppError(fallback))
  },
)
