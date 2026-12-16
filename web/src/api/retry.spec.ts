import {
  AxiosError,
  CanceledError,
  type AxiosAdapter,
  type AxiosResponse,
  type InternalAxiosRequestConfig,
} from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppError, apiClient } from './client'
import {
  MAX_ATTEMPTS,
  MAX_RETRIES,
  REQUEST_TIMEOUT_MS,
  cancelRetry,
  isReplayable,
  retryAfterMs,
  retryDelayMs,
  shouldRetry,
  subscribeRetry,
  type RetryStatus,
} from './retry'

function configOf(overrides: Partial<InternalAxiosRequestConfig>): InternalAxiosRequestConfig {
  return { method: 'get', headers: {}, ...overrides } as InternalAxiosRequestConfig
}

function networkError(overrides: Partial<InternalAxiosRequestConfig> = {}): AxiosError {
  return new AxiosError('Network Error', AxiosError.ERR_NETWORK, configOf(overrides))
}

function statusError(
  status: number,
  overrides: Partial<InternalAxiosRequestConfig> = {},
): AxiosError {
  return statusFailure(status, configOf(overrides))
}

/** 与 axios 自带适配器一致：错误携带**本次请求实际的 config**，重试计数才接得上。 */
function networkFailure(config: InternalAxiosRequestConfig, code = AxiosError.ERR_NETWORK) {
  return new AxiosError('Network Error', code, config)
}

function statusFailure(
  status: number,
  config: InternalAxiosRequestConfig,
  headers: Record<string, string> = {},
): AxiosError {
  return new AxiosError(`HTTP ${status}`, AxiosError.ERR_BAD_RESPONSE, config, null, {
    status,
    statusText: '',
    headers,
    config,
    data: {},
  })
}

describe('isReplayable', () => {
  it('缺省所有方法都可重放（写请求由服务端幂等键去重）', () => {
    expect(isReplayable(configOf({ method: 'get' }))).toBe(true)
    expect(isReplayable(configOf({ method: 'post' }))).toBe(true)
    expect(isReplayable(configOf({ method: 'patch' }))).toBe(true)
    expect(isReplayable(configOf({ method: 'delete' }))).toBe(true)
  })

  it('retry: false 关闭重放', () => {
    expect(isReplayable(configOf({ method: 'get', retry: false }))).toBe(false)
    expect(isReplayable(configOf({ method: 'post', retry: false }))).toBe(false)
  })
})

describe('shouldRetry', () => {
  it('连接层失败（断网 / 超时）在额度内重试', () => {
    expect(shouldRetry(networkError(), 0)).toBe(true)
    expect(shouldRetry(networkError(), MAX_ATTEMPTS - 2)).toBe(true)
    expect(shouldRetry(networkError(), MAX_ATTEMPTS - 1)).toBe(false)
  })

  it('只重试网络类状态码', () => {
    for (const status of [408, 502, 503, 504]) {
      expect(shouldRetry(statusError(status), 0)).toBe(true)
    }
    // 429 限流与 500 服务内部错误不重试：重放不会让它们变好，反而放大压力。
    for (const status of [400, 401, 403, 404, 409, 422, 429, 500, 501, 505]) {
      expect(shouldRetry(statusError(status), 0)).toBe(false)
    }
  })

  it('写请求默认重试，retry: false 时关闭', () => {
    expect(shouldRetry(statusError(503, { method: 'post' }), 0)).toBe(true)
    expect(shouldRetry(statusError(503, { method: 'post', retry: false }), 0)).toBe(false)
    expect(shouldRetry(statusError(503, { method: 'get', retry: false }), 0)).toBe(false)
  })

  it('主动取消不是网络故障，不重试', () => {
    const canceled = new CanceledError('canceled', configOf({ method: 'get' }))
    expect(shouldRetry(canceled, 0)).toBe(false)
    const aborted = new AbortController()
    aborted.abort()
    expect(shouldRetry(networkError({ signal: aborted.signal }), 0)).toBe(false)
  })
})

describe('retryDelayMs', () => {
  it('600ms 起、每次 ×1.5，不叠加抖动', () => {
    expect([1, 2, 3, 4, 5].map(retryDelayMs)).toEqual([600, 900, 1350, 2025, 3038])
  })

  it('单次等待有上限', () => {
    for (let attempt = 1; attempt <= 20; attempt += 1) {
      expect(retryDelayMs(attempt)).toBeLessThanOrEqual(5_000)
    }
  })
})

describe('retryAfterMs', () => {
  it('读取服务端 Retry-After 秒数', () => {
    expect(retryAfterMs(statusFailure(503, configOf({}), { 'retry-after': '2' }))).toBe(2_000)
  })

  it('非法或缺失的头返回 0，超大值有上限', () => {
    expect(retryAfterMs(statusFailure(503, configOf({}), {}))).toBe(0)
    expect(retryAfterMs(statusFailure(503, configOf({}), { 'retry-after': 'soon' }))).toBe(0)
    expect(retryAfterMs(statusFailure(503, configOf({}), { 'retry-after': '3600' }))).toBe(30_000)
  })
})

describe('apiClient 的弱网重试', () => {
  const originalAdapter = apiClient.defaults.adapter

  beforeEach(() => {
    localStorage.setItem('access_token', 'token-1')
  })

  afterEach(() => {
    apiClient.defaults.adapter = originalAdapter
    localStorage.clear()
    vi.useRealTimers()
  })

  /** 记录每次尝试，前 `failures` 次按给定方式失败，之后成功。 */
  function stubAdapter(
    failures: number,
    makeError: (config: InternalAxiosRequestConfig, attempt: number) => AxiosError,
  ) {
    const attempts: Array<{ id: unknown; data: unknown; idempotencyKey: unknown }> = []
    const adapter: AxiosAdapter = (config) => {
      attempts.push({
        id: config.headers['X-Request-ID'],
        data: config.data as unknown,
        idempotencyKey: config.headers['Idempotency-Key'],
      })
      if (attempts.length <= failures) throw makeError(config, attempts.length)
      return Promise.resolve({
        data: { ok: true },
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      } as AxiosResponse)
    }
    apiClient.defaults.adapter = adapter
    return attempts
  }

  it('默认超时 30s', () => {
    expect(apiClient.defaults.timeout).toBe(REQUEST_TIMEOUT_MS)
    expect(REQUEST_TIMEOUT_MS).toBe(30_000)
  })

  it('读请求瞬时失败自动重试，并沿用同一个 X-Request-ID', async () => {
    vi.useFakeTimers()
    const attempts = stubAdapter(2, (config, attempt) =>
      networkFailure(config, attempt === 1 ? AxiosError.ECONNABORTED : AxiosError.ERR_NETWORK),
    )

    const pending = apiClient.get('/warehouse/inventory/balances')
    await vi.advanceTimersByTimeAsync(10_000)

    await expect(pending).resolves.toMatchObject({ status: 200 })
    expect(attempts).toHaveLength(3)
    expect(attempts.every((attempt) => attempt.id === attempts[0].id)).toBe(true)
    expect(attempts[0].id).toEqual(expect.any(String))
  })

  it('重试用尽后仍按原有约定归一化为 AppError', async () => {
    vi.useFakeTimers()
    const attempts = stubAdapter(Number.POSITIVE_INFINITY, (config) => networkFailure(config))

    const failure = apiClient.get('/warehouse/inventory/balances').catch((error: unknown) => error)
    await vi.advanceTimersByTimeAsync(20_000)

    const error = (await failure) as AppError
    expect(attempts).toHaveLength(MAX_ATTEMPTS)
    expect(error).toBeInstanceOf(AppError)
    expect(error.code).toBe('NETWORK_ERROR')
    expect(error.requestId).toBe(attempts[0].id)
  })

  it('写请求默认重试，并带稳定的幂等键', async () => {
    vi.useFakeTimers()
    const body = { quantity: '2' }
    const attempts = stubAdapter(1, (config) => networkFailure(config))

    const pending = apiClient.post('/warehouse/inventory/outbounds', body)
    await vi.advanceTimersByTimeAsync(3_000)

    await expect(pending).resolves.toMatchObject({ status: 200 })
    expect(attempts).toHaveLength(2)
    expect(attempts[1].data).toBe(JSON.stringify(body))
    expect(attempts[0].idempotencyKey).toEqual(expect.any(String))
    expect(attempts[1].idempotencyKey).toBe(attempts[0].idempotencyKey)
  })

  it('retry: false 的请求不重放：上传 / 登录这类请求必须快速失败', async () => {
    vi.useFakeTimers()
    const attempts = stubAdapter(Number.POSITIVE_INFINITY, (config) => networkFailure(config))

    const failure = apiClient
      .post('/auth/login', { username: 'admin' }, { retry: false })
      .catch((error: unknown) => error)
    await vi.advanceTimersByTimeAsync(10_000)

    expect((await failure) as AppError).toMatchObject({ code: 'NETWORK_ERROR' })
    expect(attempts).toHaveLength(1)
  })

  it('订阅者能看到重试进度，成功后收到结束事件', async () => {
    vi.useFakeTimers()
    stubAdapter(1, (config) => networkFailure(config))
    const events: RetryStatus[] = []
    const unsubscribe = subscribeRetry((status) => events.push(status))

    const pending = apiClient.get('/warehouse/inventory/balances')
    await vi.advanceTimersByTimeAsync(3_000)
    await expect(pending).resolves.toMatchObject({ status: 200 })
    unsubscribe()

    expect(events[0]).toMatchObject({ active: true, attempt: 1, maxRetries: MAX_RETRIES })
    expect(events[events.length - 1]).toMatchObject({ active: false })
  })

  it('取消重试会中止后续尝试', async () => {
    vi.useFakeTimers()
    const attempts = stubAdapter(Number.POSITIVE_INFINITY, (config) => networkFailure(config))
    let requestId = ''
    const unsubscribe = subscribeRetry((status) => {
      if (status.active) requestId = status.requestId
    })

    const failure = apiClient.get('/warehouse/inventory/balances').catch((error: unknown) => error)
    await vi.advanceTimersByTimeAsync(100)
    expect(requestId).not.toBe('')
    cancelRetry(requestId)
    await vi.advanceTimersByTimeAsync(10_000)
    unsubscribe()

    expect(attempts).toHaveLength(1)
    await expect(failure).resolves.toBeInstanceOf(AppError)
  })
})
