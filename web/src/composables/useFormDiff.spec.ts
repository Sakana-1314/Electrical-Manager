import { describe, expect, it } from 'vitest'
import { reactive } from 'vue'

import { useFormDiff } from './useFormDiff'

describe('useFormDiff', () => {
  it('按字段统计变化数量，数组按值比较', () => {
    const form = reactive({ name: 'a', remark: '', tags: ['x'] })
    const diff = useFormDiff(() => ({
      name: form.name,
      remark: form.remark,
      tags: [...form.tags],
    }))
    expect(diff.changedCount.value).toBe(0)
    expect(diff.isDirty.value).toBe(false)

    form.name = 'b'
    expect(diff.changedCount.value).toBe(1)
    form.tags.push('y')
    expect(diff.changedCount.value).toBe(2)
    expect(diff.changedKeys.value).toEqual(['name', 'tags'])

    // 改回原值也算未修改（按值比较）。
    form.name = 'a'
    expect(diff.changedCount.value).toBe(1)
  })

  it('markClean 刷新基准', () => {
    const form = reactive({ name: 'a' })
    const diff = useFormDiff(() => ({ name: form.name }))
    form.name = 'b'
    expect(diff.isDirty.value).toBe(true)
    diff.markClean()
    expect(diff.isDirty.value).toBe(false)
  })

  it('ignore 的字段不参与比较', () => {
    const form = reactive({ name: 'a', version: 1 })
    const diff = useFormDiff(() => ({ name: form.name, version: form.version }), {
      ignore: ['version'],
    })
    form.version = 2
    expect(diff.changedCount.value).toBe(0)
    form.name = 'b'
    expect(diff.changedCount.value).toBe(1)
  })
})
