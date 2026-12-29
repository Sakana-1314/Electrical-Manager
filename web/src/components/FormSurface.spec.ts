import { mount } from '@vue/test-utils'
import { NModal } from 'naive-ui'
import { afterEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { installEscapeLayerGuard } from '@/utils/escape'

import FormSurface from './FormSurface.vue'

function mountSurface(props: Record<string, unknown> = {}) {
  return mount(FormSurface, {
    attachTo: document.body,
    props: {
      show: true,
      title: '测试表单',
      ...props,
    },
    slots: {
      default: '<div class="surface-body">表单内容</div>',
      footer: '<button class="surface-save">保存</button>',
    },
  })
}

describe('FormSurface', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('默认用居中弹窗，header / footer 与内容插槽都在', () => {
    const wrapper = mountSurface()
    const html = document.body.innerHTML
    expect(html).toContain('测试表单')
    expect(html).toContain('surface-body')
    expect(html).toContain('surface-save')
    expect(html).toContain('n-modal')
    expect(html).not.toContain('n-drawer')
    expect(html).not.toContain('切换为')
    wrapper.unmount()
  })

  it('点关闭 / 遮罩 / ESC 只发事件，由调用方决定是否关闭', async () => {
    const wrapper = mountSurface()
    const close = document.querySelector<HTMLButtonElement>('button[aria-label="关闭"]')
    expect(close).not.toBeNull()
    close!.click()
    await nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    const modal = wrapper.findComponent(NModal)
    expect(modal.props('maskClosable')).toBe(false)
    expect(modal.props('closeOnEsc')).toBe(false)
    modal.vm.$emit('mask-click')
    modal.vm.$emit('esc')
    expect(wrapper.emitted('mask-click')).toHaveLength(1)
    expect(wrapper.emitted('esc')).toHaveLength(1)
    wrapper.unmount()
  })

  it('图片预览叠在弹窗上时 ESC 只关预览，不向调用方发 esc', () => {
    const preview = document.createElement('div')
    preview.className = 'n-image-preview-container'
    const image = document.createElement('div')
    image.className = 'n-image-preview-wrapper'
    preview.appendChild(image)
    document.body.appendChild(preview)

    const wrapper = mountSurface()
    const modal = wrapper.findComponent(NModal)
    modal.vm.$emit('esc')
    expect(wrapper.emitted('esc')).toBeUndefined()

    // 关闭过渡中图片被隐藏后，弹窗恢复响应 ESC
    image.style.display = 'none'
    modal.vm.$emit('esc')
    expect(wrapper.emitted('esc')).toHaveLength(1)

    preview.remove()
    wrapper.unmount()
  })

  it('真实 ESC 键事件：只关上层图片预览，不关闭弹窗', async () => {
    installEscapeLayerGuard()
    const preview = document.createElement('div')
    preview.className = 'n-image-preview-container'
    const image = document.createElement('div')
    image.className = 'n-image-preview-wrapper'
    preview.appendChild(image)
    document.body.appendChild(preview)

    const wrapper = mountSurface()
    await nextTick()
    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true }),
    )
    expect(wrapper.emitted('esc')).toBeUndefined()

    preview.remove()
    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true }),
    )
    expect(wrapper.emitted('esc')).toHaveLength(1)
    wrapper.unmount()
  })

  it('详情表面带 data-detail-modal 标记', () => {
    const wrapper = mountSurface({ detail: true })
    expect(document.body.innerHTML).toContain('data-detail-modal')
    wrapper.unmount()
  })
})
