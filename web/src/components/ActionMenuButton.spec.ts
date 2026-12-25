import { mount } from '@vue/test-utils'
import { NButton, NDropdown } from 'naive-ui'
import { describe, expect, it } from 'vitest'
import ActionMenuButton from './ActionMenuButton.vue'

describe('ActionMenuButton', () => {
  it('渲染悬浮展开的下拉菜单并透传选项与选择事件', async () => {
    const wrapper = mount(ActionMenuButton, {
      props: {
        label: '批量（2）',
        options: [
          { label: '批量修改', key: 'edit' },
          { label: '批量转为申购记录', key: 'move' },
        ],
      },
    })

    const dropdown = wrapper.findComponent(NDropdown)
    expect(dropdown.props('trigger')).toBe('hover')
    expect(dropdown.props('options')).toEqual([
      { label: '批量修改', key: 'edit' },
      { label: '批量转为申购记录', key: 'move' },
    ])
    expect(wrapper.get('button').text()).toContain('批量（2）')

    dropdown.vm.$emit('select', 'move')
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('select')).toEqual([['move']])
  })

  it('禁用 / 加载中 / 无选项时按钮与菜单都不可展开', () => {
    const cases = [
      { loading: true, disabled: false, options: [{ label: '导入', key: 'update' }] },
      { loading: false, disabled: true, options: [{ label: '导入', key: 'update' }] },
      { loading: false, disabled: false, options: [] },
    ]
    for (const props of cases) {
      const wrapper = mount(ActionMenuButton, { props: { label: '导入', ...props } })
      expect(wrapper.findComponent(NDropdown).props('disabled')).toBe(true)
      expect(wrapper.get('button').attributes('disabled')).toBeDefined()
    }
  })

  it('secondary 样式用于导入等非主操作', () => {
    const wrapper = mount(ActionMenuButton, {
      props: {
        label: '导入',
        secondary: true,
        options: [{ label: '导入表格全量更新', key: 'update' }],
      },
    })
    expect(wrapper.findComponent(NButton).props('secondary')).toBe(true)
  })
})
