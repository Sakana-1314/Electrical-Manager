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

  it('内容指纹变化时自动换新键，相同内容重试复用', () => {
    let seq = 0
    vi.stubGlobal('crypto', { randomUUID: () => `uuid-${++seq}` })
    const submitKey = useSubmitKey()
    const first = submitKey.current({ name: '甲', qty: 1 })
    expect(first).toBe('uuid-1')
    expect(submitKey.current({ name: '甲', qty: 1 })).toBe(first)

    const changed = submitKey.current({ name: '乙', qty: 1 })
    expect(changed).toBe('uuid-2')
    expect(submitKey.current({ name: '乙', qty: 1 })).toBe(changed)
  })
})
