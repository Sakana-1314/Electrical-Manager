import { describe, expect, it, vi } from 'vitest'

import { useSubmitKey } from './useSubmitKey'

describe('useSubmitKey', () => {
  it('同一次提交周期复用同一个键，reset 后生成新键', () => {
    let seq = 0
    vi.stubGlobal('crypto', { randomUUID: () => `uuid-${++seq}` })
    const submitKey = useSubmitKey()
    expect(submitKey.key.value).toBe('')
    const first = submitKey.current()
    expect(first).toBe('uuid-1')
    // 用户手动重试：仍拿到同一个键
    expect(submitKey.current()).toBe(first)
    expect(submitKey.key.value).toBe(first)

    submitKey.reset()
    expect(submitKey.key.value).toBe('')
    expect(submitKey.current()).toBe('uuid-2')
  })
})
