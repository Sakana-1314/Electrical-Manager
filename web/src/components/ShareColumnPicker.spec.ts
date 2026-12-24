import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ShareColumnPicker from './ShareColumnPicker.vue'

const options = [
  { key: 'name', label: '名称' },
  { key: 'images', label: '图片' },
  { key: 'usage', label: '用途' },
]

describe('ShareColumnPicker', () => {
  it('点击未选列时追加', async () => {
    const wrapper = mount(ShareColumnPicker, {
      props: { modelValue: ['name'], options },
    })
    await wrapper.findAll('button')[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([['name', 'images']])
  })

  it('点击已选列时移除', async () => {
    const wrapper = mount(ShareColumnPicker, {
      props: { modelValue: ['name', 'images'], options },
    })
    await wrapper.findAll('button')[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([['name']])
  })

  it('只剩最后一列时不可取消', async () => {
    const wrapper = mount(ShareColumnPicker, {
      props: { modelValue: ['images'], options },
    })
    const buttons = wrapper.findAll('button')
    expect(buttons[1].attributes('disabled')).toBeDefined()
    await buttons[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
