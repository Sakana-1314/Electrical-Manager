import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { FILTER_FOLDED_CLASS } from '@/utils/filterCollapse'
import FilterExpandButton from './FilterExpandButton.vue'

/**
 * 挂在真实筛选卡片结构里（与页面一致），便于设置容器宽度模拟栅格排版；
 * 用父组件监听器捕获 update:expanded 事件，规避部分环境下 VTU emitted() 记录不稳定的问题。
 */
function mountWithHost(fieldCount = 0) {
  const expanded = ref(false)
  const received: boolean[] = []
  const Host = defineComponent({
    name: 'FilterExpandButtonHost',
    components: { FilterExpandButton },
    setup() {
      return {
        expanded,
        fieldCount,
        onToggle: (value: boolean) => {
          received.push(value)
        },
      }
    },
    template: `
      <div class="filter-card">
        <div class="filter-grid" :class="{ 'is-collapsed': !expanded }">
          <label v-for="index in fieldCount" :key="index" class="filter-field">{{ index }}</label>
        </div>
        <div class="filter-actions">
          <FilterExpandButton :expanded="expanded" @update:expanded="onToggle" />
        </div>
      </div>
    `,
  })
  const wrapper = mount(Host, { attachTo: document.body })
  return { wrapper, expanded, received }
}

afterEach(() => {
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('FilterExpandButton', () => {
  it('shows "更多筛选" and aria-expanded=false when collapsed', () => {
    const { wrapper } = mountWithHost()

    expect(wrapper.find('button').attributes('aria-expanded')).toBe('false')
    expect(wrapper.text()).toContain('更多筛选')
  })

  it('shows "收起筛选" and aria-expanded=true when expanded', async () => {
    const { wrapper, expanded } = mountWithHost()

    expanded.value = true
    await nextTick()

    expect(wrapper.find('button').attributes('aria-expanded')).toBe('true')
    expect(wrapper.text()).toContain('收起筛选')
  })

  it('emits the toggled value on click', async () => {
    const { wrapper, received } = mountWithHost()

    await wrapper.find('button').trigger('click')

    expect(received).toEqual([true])
  })

  it('rotates the chevron when expanded', async () => {
    const { wrapper, expanded } = mountWithHost()

    expanded.value = true
    await nextTick()

    expect(wrapper.find('.filter-collapse-chevron').classes()).toContain('is-expanded')
  })

  it('筛选项排得下一排时不折叠：按钮隐藏、不标记任何项', async () => {
    const { wrapper } = mountWithHost(4)
    const root = wrapper.element as HTMLElement
    const grid = root.querySelector<HTMLElement>('.filter-grid')!
    Object.defineProperty(grid, 'clientWidth', { configurable: true, value: 1600 })
    window.dispatchEvent(new Event('resize'))
    await flushPromises()

    const fields = Array.from(grid.querySelectorAll<HTMLElement>('.filter-field'))
    expect(fields.every((field) => !field.classList.contains(FILTER_FOLDED_CLASS))).toBe(true)
    const button = root.querySelector<HTMLElement>('.filter-collapse-btn')!
    expect(button.style.display).toBe('none')
  })

  it('会换行时才折叠到第一排，并按容器宽度重新计算', async () => {
    const { wrapper } = mountWithHost(4)
    const root = wrapper.element as HTMLElement
    const grid = root.querySelector<HTMLElement>('.filter-grid')!
    // 800px 按 190px 列宽 + 14px 间距排 3 列，第 4 项会换行
    Object.defineProperty(grid, 'clientWidth', { configurable: true, value: 800 })
    window.dispatchEvent(new Event('resize'))
    await flushPromises()

    const fields = () => Array.from(grid.querySelectorAll<HTMLElement>('.filter-field'))
    expect(
      fields()
        .slice(0, 3)
        .every((field) => !field.classList.contains(FILTER_FOLDED_CLASS)),
    ).toBe(true)
    expect(fields()[3]!.classList.contains(FILTER_FOLDED_CLASS)).toBe(true)
    const button = root.querySelector<HTMLElement>('.filter-collapse-btn')!
    expect(button.style.display).not.toBe('none')

    // 容器变宽后 4 项排进一排：自动取消折叠并隐藏按钮
    Object.defineProperty(grid, 'clientWidth', { configurable: true, value: 1600 })
    window.dispatchEvent(new Event('resize'))
    await flushPromises()
    expect(fields().every((field) => !field.classList.contains(FILTER_FOLDED_CLASS))).toBe(true)
    expect(button.style.display).toBe('none')
  })
})
