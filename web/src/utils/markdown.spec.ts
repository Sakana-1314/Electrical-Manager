import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { renderMarkdown } from './markdown'

function render(source: string) {
  const Host = defineComponent({
    setup() {
      return () => h('div', { class: 'md-root' }, renderMarkdown(source))
    },
  })
  return mount(Host)
}

describe('renderMarkdown', () => {
  it('渲染段落、加粗、行内代码与换行', () => {
    const wrapper = render('**重点** 和 `code`\n第二行')
    expect(wrapper.find('strong').text()).toBe('重点')
    expect(wrapper.find('code').text()).toBe('code')
    expect(wrapper.findAll('br')).toHaveLength(1)
    expect(wrapper.text()).toContain('第二行')
  })

  it('链接新窗口打开并带 noopener noreferrer', () => {
    const wrapper = render('[文档](https://example.com/doc)')
    const link = wrapper.find('a')
    expect(link.attributes('href')).toBe('https://example.com/doc')
    expect(link.attributes('target')).toBe('_blank')
    expect(link.attributes('rel')).toBe('noopener noreferrer')
  })

  it('原始 HTML 与脚本不会生成元素，只按文本显示', () => {
    const wrapper = render('<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>')
    expect(wrapper.find('script').exists()).toBe(false)
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toContain('<script>alert(1)</script>')
    expect(wrapper.text()).toContain('<img src=x onerror=alert(1)>')
  })

  it('渲染列表、引用与代码块', () => {
    const wrapper = render('- 一\n- 二\n\n> 引用\n\n```ts\nconst a = 1\n```')
    expect(wrapper.findAll('li')).toHaveLength(2)
    expect(wrapper.find('blockquote').text()).toContain('引用')
    expect(wrapper.find('pre code').text()).toContain('const a = 1')
  })

  it('空内容返回空数组', () => {
    expect(renderMarkdown('  ')).toEqual([])
  })
})
