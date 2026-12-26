import { mount } from '@vue/test-utils'
import { NPagination } from 'naive-ui'
import { describe, expect, it, vi } from 'vitest'
import ResponsivePagination from './ResponsivePagination.vue'

function mockMatchMedia(matches: boolean) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  })
}

describe('ResponsivePagination', () => {
  it('桌面端沿用 Naive NPagination 页码与每页条数', () => {
    mockMatchMedia(false)
    const wrapper = mount(ResponsivePagination, {
      props: {
        page: 1,
        pageSize: 20,
        itemCount: 45,
        pageSizes: [10, 20, 50],
        showSizePicker: true,
      },
    })
    expect(wrapper.findComponent(NPagination).exists()).toBe(true)
    expect(wrapper.find('.mobile-pager').exists()).toBe(false)
  })

  it('手机端渲染紧凑触屏分页条：上一页 / 第 x / y 页 / 共 N 条 / 下一页', async () => {
    mockMatchMedia(true)
    const wrapper = mount(ResponsivePagination, {
      props: { page: 2, pageSize: 20, itemCount: 45 },
    })
    expect(wrapper.findComponent(NPagination).exists()).toBe(false)
    expect(wrapper.find('.mobile-pager').exists()).toBe(true)
    expect(wrapper.text()).toContain('第 2 / 3 页')
    expect(wrapper.text()).toContain('共 45 条')
    expect(wrapper.findAll('.mobile-pager__button').map((node) => node.text())).toEqual([
      '上一页',
      '下一页',
    ])

    const buttons = wrapper.findAll('.mobile-pager__button')
    await buttons[0]!.trigger('click')
    await buttons[1]!.trigger('click')
    expect(wrapper.emitted('update:page')).toEqual([[1], [3]])
  })

  it('手机端首页 / 末页禁用翻页按钮，单页数据不触发翻页', async () => {
    mockMatchMedia(true)
    const wrapper = mount(ResponsivePagination, {
      props: { page: 1, pageSize: 20, itemCount: 10 },
    })
    expect(wrapper.text()).toContain('第 1 / 1 页')
    expect(wrapper.text()).toContain('共 10 条')
    const buttons = wrapper.findAll('.mobile-pager__button')
    await buttons[0]!.trigger('click')
    await buttons[1]!.trigger('click')
    expect(wrapper.emitted('update:page')).toBeUndefined()
  })

  it('手机端空数据仍显示 1 / 1 页与 0 条', () => {
    mockMatchMedia(true)
    const wrapper = mount(ResponsivePagination, {
      props: { page: 1, pageSize: 20, itemCount: 0 },
    })
    expect(wrapper.text()).toContain('第 1 / 1 页')
    expect(wrapper.text()).toContain('共 0 条')
  })
})
