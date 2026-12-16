import { describe, expect, it } from 'vitest'
import { ALLOWED_ORIGINS, hasHandoffIntent, sessionHandoffRequest } from './userscriptHandoff'

/**
 * 油猴脚本的交接协议。
 *
 * 1. `hasHandoffIntent` 只校验参数形态 —— 路由守卫用它决定「已登录也不跳走」；
 * 2. `sessionHandoffRequest` 带合法会话 id 时就成立，不要求 `window.opener`。
 */
const PLATFORM_ORIGIN = 'http://43.154.152.157:8080'
const SESSION_ID = '0198f3a7-2c00-7000-8000-000000000002'

function query(overrides: Record<string, unknown> = {}) {
  return { userscript: '1', origin: PLATFORM_ORIGIN, session: SESSION_ID, ...overrides } as never
}

describe('hasHandoffIntent（路由守卫用的参数判定）', () => {
  it('白名单 origin + 合法会话 id 时成立', () => {
    expect(hasHandoffIntent(query())).toBe(true)
  })

  it('缺少 userscript 标记、origin 或会话 id 一律不成立', () => {
    expect(hasHandoffIntent(query({ userscript: undefined }))).toBe(false)
    expect(hasHandoffIntent(query({ userscript: '0' }))).toBe(false)
    expect(hasHandoffIntent(query({ origin: undefined }))).toBe(false)
    expect(hasHandoffIntent(query({ session: undefined }))).toBe(false)
  })

  it('origin 必须是纯 origin，不能带路径 / 查询 / 伪协议', () => {
    expect(hasHandoffIntent(query({ origin: `${PLATFORM_ORIGIN}/evil` }))).toBe(false)
    expect(hasHandoffIntent(query({ origin: `${PLATFORM_ORIGIN}?x=1` }))).toBe(false)
    expect(hasHandoffIntent(query({ origin: 'javascript:alert(1)' }))).toBe(false)
  })

  it('不在白名单的 origin 不成立', () => {
    expect(hasHandoffIntent(query({ origin: 'https://evil.example.com' }))).toBe(false)
  })

  it('不依赖 window.opener', () => {
    expect(window.opener ?? null).toBeNull()
    expect(hasHandoffIntent(query())).toBe(true)
  })

  it('白名单与脚本 @match 的站点一致', () => {
    expect(ALLOWED_ORIGINS.has(PLATFORM_ORIGIN)).toBe(true)
  })
})

describe('sessionHandoffRequest', () => {
  it('没有 window.opener 也能成立', () => {
    expect(window.opener ?? null).toBeNull()
    expect(sessionHandoffRequest(query())).toEqual({
      origin: PLATFORM_ORIGIN,
      sessionId: SESSION_ID,
    })
  })

  it('接受 32 位紧凑 UUID，且原样保留（服务端两种写法都认）', () => {
    const compact = SESSION_ID.replace(/-/g, '')
    expect(sessionHandoffRequest(query({ session: compact }))?.sessionId).toBe(compact)
  })

  it('会话 id 不是 UUID 时不成立', () => {
    for (const bad of ['', 'abc', 'x'.repeat(36), `${SESSION_ID}/extra`]) {
      expect(sessionHandoffRequest(query({ session: bad }))).toBeNull()
    }
  })

  it('非白名单 origin 不成立', () => {
    expect(sessionHandoffRequest(query({ origin: 'https://evil.example.com' }))).toBeNull()
  })

  it('没有 userscript 标记时不成立（普通登录不受影响）', () => {
    expect(sessionHandoffRequest(query({ userscript: undefined }))).toBeNull()
  })
})
