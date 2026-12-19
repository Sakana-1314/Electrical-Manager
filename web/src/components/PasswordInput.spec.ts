import { readFileSync } from 'node:fs'
import { mount } from '@vue/test-utils'
import { NInput } from 'naive-ui'
import { describe, expect, it } from 'vitest'
import PasswordInput from './PasswordInput.vue'

function mountPasswordInput(props: Record<string, unknown> = {}) {
  return mount(PasswordInput, {
    props: {
      value: '',
      autocomplete: 'new-password',
      ...props,
    },
    global: { components: { NInput } },
  })
}

describe('PasswordInput', () => {
  it('真实密码框前渲染 text + password 两个诱饵框，且 tabindex=-1', () => {
    const wrapper = mountPasswordInput()

    const inputs = wrapper.findAll('input')
    expect(inputs.map((input) => input.attributes('type'))).toEqual([
      'text',
      'password',
      'password',
    ])
    expect(inputs[0].attributes('tabindex')).toBe('-1')
    expect(inputs[1].attributes('tabindex')).toBe('-1')
    expect(inputs[2].attributes('tabindex')).toBeUndefined()

    const decoys = wrapper.find('.password-input__decoys')
    expect(decoys.exists()).toBe(true)
    expect(decoys.attributes('aria-hidden')).toBe('true')
    wrapper.unmount()
  })

  it('autocomplete 写在真实 input 上而不是只写在 form 上', () => {
    const newPassword = mountPasswordInput({ autocomplete: 'new-password' })
    expect(newPassword.findAll('input')[2].attributes('autocomplete')).toBe('new-password')
    newPassword.unmount()

    const currentPassword = mountPasswordInput({ autocomplete: 'current-password' })
    expect(currentPassword.findAll('input')[2].attributes('autocomplete')).toBe('current-password')
    currentPassword.unmount()
  })

  it('name / id 带随机后缀，且不同实例互不相同', () => {
    const first = mountPasswordInput({ namePrefix: 'new-password' })
    const second = mountPasswordInput({ namePrefix: 'new-password' })

    const firstReal = first.findAll('input')[2]
    const secondReal = second.findAll('input')[2]
    const firstName = firstReal.attributes('name') ?? ''
    const secondName = secondReal.attributes('name') ?? ''

    expect(firstName).toMatch(/^new-password-[a-z0-9]{10}$/)
    expect(firstReal.attributes('id')).toBe(firstName)
    expect(secondName).toMatch(/^new-password-[a-z0-9]{10}$/)
    expect(secondName).not.toBe(firstName)
    expect(firstReal.attributes('autocomplete')).not.toBe('off')
    first.unmount()
    second.unmount()
  })

  it('不修改 id / name 时也带随机后缀，并正常双向绑定', async () => {
    const wrapper = mountPasswordInput()

    const real = wrapper.findAll('input')[2]
    expect(real.attributes('name')).toMatch(/^password-[a-z0-9]{10}$/)

    await real.setValue('secret-123')
    expect(wrapper.emitted('update:value')?.[0]).toEqual(['secret-123'])
    wrapper.unmount()
  })

  it('外层容器占满表单项宽度，避免 flex 布局下宽度收缩', () => {
    const source = readFileSync(`${process.cwd()}/src/components/PasswordInput.vue`, 'utf8')
    const rule = source.match(/\.password-input\s*\{([^}]*)\}/)?.[1] ?? ''
    expect(rule).toMatch(/\bwidth:\s*100%/)
    expect(rule).toMatch(/\bmin-width:\s*0/)
  })
})
