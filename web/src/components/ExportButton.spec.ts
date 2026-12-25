import { mount } from '@vue/test-utils'
import { NDropdown } from 'naive-ui'
import { describe, expect, it } from 'vitest'
import ExportButton from './ExportButton.vue'

describe('ExportButton', () => {
  it('renders the only export option in a dropdown', async () => {
    const wrapper = mount(ExportButton, {
      props: {
        options: [{ label: '导出查询结果', key: 'results' }],
      },
    })

    const dropdown = wrapper.findComponent(NDropdown)
    expect(dropdown.props('options')).toEqual([{ label: '导出查询结果', key: 'results' }])
    // 导出菜单悬浮即展开，不需要先点击按钮
    expect(dropdown.props('trigger')).toBe('hover')
    expect(wrapper.get('button').text()).toContain('导出')

    dropdown.vm.$emit('select', 'results')
    await wrapper.vm.$nextTick()

    expect(wrapper.emitted('select')).toEqual([['results']])
  })

  it('renders multiple export options in a dropdown', async () => {
    const wrapper = mount(ExportButton, {
      props: {
        options: [
          { label: '导出查询结果', key: 'results' },
          { label: '导出 WMS 申购表', key: 'purchase-application' },
        ],
      },
    })

    wrapper.findComponent(NDropdown).vm.$emit('select', 'purchase-application')
    await wrapper.vm.$nextTick()

    expect(wrapper.emitted('select')).toEqual([['purchase-application']])
  })

  it('does not directly emit a disabled single option', async () => {
    const wrapper = mount(ExportButton, {
      props: {
        options: [{ label: '导出查询结果', key: 'results', disabled: true }],
      },
    })

    await wrapper.get('button').trigger('click')

    expect(wrapper.emitted('select')).toBeUndefined()
  })
})
