import { mount } from '@vue/test-utils'
import { NDrawer } from 'naive-ui'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'

import FormSurface from './FormSurface.vue'

function mountSurface(props: Record<string, unknown> = {}) {
  return mount(FormSurface, {
    attachTo: document.body,
    props: {
      show: true,
      storageKey: 'test-form',
      title: '测试表单',
      ...props,
    },
    slots: {
      default: '<div class="surface-body">表单内容</div>',
      footer: '<button class="surface-save">保存</button>',
    },
  })
}

function clickButton(text: string) {
  const button = [...document.querySelectorAll('button')].find(
    (item) => item.textContent?.trim() === text,
  )
  if (!button) throw new Error(`未找到按钮：${text}`)
  button.click()
}

describe('FormSurface', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('默认用右侧抽屉，header / footer 与内容插槽都在', () => {
    const wrapper = mountSurface()
    const html = document.body.innerHTML
    expect(html).toContain('测试表单')
    expect(html).toContain('surface-body')
    expect(html).toContain('surface-save')
    expect(html).toContain('切换为弹窗')
    expect(html).toContain('n-drawer')
    wrapper.unmount()
  })

  it('切换到弹窗后记住偏好，下次打开沿用', async () => {
    const wrapper = mountSurface()
    clickButton('切换为弹窗')
    await nextTick()
    expect(localStorage.getItem('form.surface:test-form')).toBe('modal')
    expect(document.body.innerHTML).toContain('切换为抽屉')
    expect(document.body.innerHTML).toContain('n-modal')

    wrapper.unmount()
    const reopened = mountSurface()
    expect(document.body.innerHTML).toContain('切换为抽屉')
    reopened.unmount()
  })

  it('点关闭 / 遮罩 / ESC 只发事件，由调用方决定是否关闭', async () => {
    const wrapper = mountSurface()
    const close = document.querySelector<HTMLButtonElement>('button[aria-label="关闭"]')
    expect(close).not.toBeNull()
    close!.click()
    await nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    const drawer = wrapper.findComponent(NDrawer)
    drawer.vm.$emit('mask-click')
    drawer.vm.$emit('esc')
    expect(wrapper.emitted('mask-click')).toHaveLength(1)
    expect(wrapper.emitted('esc')).toHaveLength(1)
    wrapper.unmount()
  })

  it('详情表面带 data-detail-modal 标记', () => {
    const wrapper = mountSurface({ detail: true })
    expect(document.body.innerHTML).toContain('data-detail-modal')
    wrapper.unmount()
  })
})
