import axios, { type AxiosError, type AxiosInstance, type InternalAxiosRequestConfig } from 'axios'

declare module 'axios' {
  export interface AxiosRequestConfig {
    /**
     * 重试策略（缺省按「服务端幂等」判定）：
     * - 不传：所有方法都允许重放（写请求由 client.ts 统一带 Idempotency-Key，服务端按键去重）；
     * - `true`：语义显式声明可重放；
     * - `false`：关闭重试（上传、登录、扫码轮询、启动探针等）。
     */
    retry?: boolean
  }
}

/** 单次请求超时：弱网下一次握手动辄十几秒，15s 太容易误杀。 */
export const REQUEST_TIMEOUT_MS = 30_000

/** 最多尝试次数：首次 + 5 次重试。快速失败约 8 秒结束，慢超时最坏约 3.1 分钟。 */
export const MAX_ATTEMPTS = 6

/** 重试次数（展示用）。 */
export const MAX_RETRIES = MAX_ATTEMPTS - 1

/** 服务端尚未受理的网络类失败：连接超时 / 网关与上游抖动。 */
const RETRYABLE_STATUS = new Set([408, 502, 503, 504])

/** 退避：600ms 起、每次 ×1.5（600 / 900 / 1350 / 2025 / 3037ms），单次上限 5s。 */
const BASE_DELAY_MS = 600
const DELAY_FACTOR = 1.5
const MAX_DELAY_MS = 5_000

/** 服务端 Retry-After 的上限，避免被异常头拖住。 */
const MAX_RETRY_AFTER_MS = 30_000

type RetryableConfig = InternalAxiosRequestConfig & { _retryAttempt?: number }

/** 一次重试的进度；active=false 表示该逻辑请求已成功或最终失败。 */
export interface RetryStatus {
  requestId: string
  active: boolean
  /** 第几次重试（1 起） */
  attempt: number
  /** 最多重试次数（不含首次） */
  maxRetries: number
  method: string
  url: string
}

type RetryListener = (status: RetryStatus) => void

const listeners = new Set<RetryListener>()
const controllers = new Map<string, AbortController>()

/** 订阅重试进度（NetworkRetryAlert 使用）。返回取消订阅函数。 */
export function subscribeRetry(listener: RetryListener): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

function emit(status: RetryStatus) {
  for (const listener of listeners) {
    try {
      listener(status)
    } catch {
      // 单个订阅者出错不能影响其它订阅者或请求本身。
    }
  }
}

/** 取消一个逻辑请求的重试（中止后续尝试）。 */
export function cancelRetry(requestId: string): void {
  const controller = controllers.get(requestId)
  if (controller) {
    controller.abort()
    controllers.delete(requestId)
  }
}

/** 可重放 = 未被显式关闭（写请求默认带幂等键，交给服务端去重）。 */
export function isReplayable(config: RetryableConfig): boolean {
  return config.retry !== false
}

/** 是否值得再试一次：可重放 + 额度未用尽 + 失败属于网络类。 */
export function shouldRetry(error: AxiosError, attemptsMade: number): boolean {
  const config = error.config as RetryableConfig | undefined
  if (!config || attemptsMade + 1 >= MAX_ATTEMPTS || !isReplayable(config)) return false
  // 主动取消（组件卸载、用户点取消、切筛选）不是网络故障：重放只会让过期结果覆盖新结果。
  if (axios.isCancel(error) || config.signal?.aborted) return false
  // 无 response = 连接层失败（断网、DNS、超时、连接被重置）；有 response 时只看状态码。
  if (!error.response) return true
  return RETRYABLE_STATUS.has(error.response.status)
}

/** 第 n 次重试前的等待时长（n 从 1 起）：600ms × 1.5^(n-1)，不叠加抖动。 */
export function retryDelayMs(attempt: number): number {
  return Math.round(Math.min(BASE_DELAY_MS * DELAY_FACTOR ** (attempt - 1), MAX_DELAY_MS))
}

/** 服务端给了 Retry-After 时取较大值（只对可重试响应生效）。 */
export function retryAfterMs(error: AxiosError): number {
  const raw = error.response?.headers?.['retry-after']
  const seconds = Number(raw)
  if (!Number.isFinite(seconds) || seconds <= 0) return 0
  return Math.min(Math.round(seconds * 1000), MAX_RETRY_AFTER_MS)
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

function requestIdOf(config: RetryableConfig | undefined): string {
  const value = config?.headers?.['X-Request-ID']
  return typeof value === 'string' && value ? value : 'unknown'
}

function ensureController(config: RetryableConfig, requestId: string): AbortController {
  const existing = controllers.get(requestId)
  if (existing) return existing
  const controller = new AbortController()
  controllers.set(requestId, controller)
  const original = config.signal as AbortSignal | undefined
  if (original) {
    if (original.aborted) controller.abort()
    else original.addEventListener('abort', () => controller.abort(), { once: true })
  }
  config.signal = controller.signal
  return controller
}

function finish(requestId: string) {
  controllers.delete(requestId)
  emit({ requestId, active: false, attempt: 0, maxRetries: MAX_RETRIES, method: '', url: '' })
}

/**
 * 给 axios 实例装上「瞬时失败自动重放」。
 *
 * 必须注册在错误归一化 / 401 刷新拦截器**之前**：只有这里才看得到原始 `AxiosError`
 * （状态码、取消标记），归一化之后只剩 `AppError`，判不出该不该重试。
 */
export function installRetryInterceptor(instance: AxiosInstance): void {
  instance.interceptors.response.use(
    (response) => {
      const config = response.config as RetryableConfig
      if (config._retryAttempt) finish(requestIdOf(config))
      return response
    },
    async (error: AxiosError) => {
      const config = error.config as RetryableConfig | undefined
      const attempt = config?._retryAttempt ?? 0
      if (!config || !shouldRetry(error, attempt)) {
        if (config?._retryAttempt) finish(requestIdOf(config))
        throw error
      }
      const requestId = requestIdOf(config)
      ensureController(config, requestId)
      config._retryAttempt = attempt + 1
      const delay = Math.max(retryDelayMs(attempt + 1), retryAfterMs(error))
      emit({
        requestId,
        active: true,
        attempt: attempt + 1,
        maxRetries: MAX_RETRIES,
        method: (config.method ?? 'get').toUpperCase(),
        url: config.url ?? '',
      })
      await sleep(delay)
      // 取消可能发生在等待期间：sleep 结束后再检查一次，避免无谓地发出下一枪。
      if (config.signal?.aborted) {
        finish(requestId)
        throw error
      }
      return instance(config)
    },
  )
}
