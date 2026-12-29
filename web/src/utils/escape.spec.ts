import { markEventEffectPerformed } from 'naive-ui/es/_utils/event/index'
import { afterEach, describe, expect, it } from 'vitest'
import { installEscapeLayerGuard, isEscapeHandledByInnerLayer, isImagePreviewOpen } from './escape'

function addImagePreview(): { preview: HTMLDivElement; image: HTMLDivElement } {
  const preview = document.createElement('div')
  preview.className = 'n-image-preview-container'
  const image = document.createElement('div')
  image.className = 'n-image-preview-wrapper'
  preview.appendChild(image)
  document.body.appendChild(preview)
  return { preview, image }
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('ESC 分层守卫', () => {
  it('识别图片预览的打开与关闭过渡', () => {
    expect(isImagePreviewOpen()).toBe(false)
    const { preview, image } = addImagePreview()
    expect(isImagePreviewOpen()).toBe(true)
    image.style.display = 'none'
    expect(isImagePreviewOpen()).toBe(false)
    preview.remove()
  })

  it('图片预览打开时在捕获阶段标记 ESC，弹窗据此跳过', async () => {
    installEscapeLayerGuard()
    addImagePreview()
    document.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true }),
    )
    expect(isEscapeHandledByInnerLayer()).toBe(true)
    // 微任务清理后图片预览本身仍挡住弹窗
    await Promise.resolve()
    expect(isEscapeHandledByInnerLayer()).toBe(true)
  })

  it('下拉等内层控件标记事件后弹窗不再响应本次 ESC', async () => {
    installEscapeLayerGuard()
    const target = document.createElement('div')
    document.body.appendChild(target)
    target.addEventListener('keydown', (event) => markEventEffectPerformed(event))
    target.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true }),
    )
    expect(isEscapeHandledByInnerLayer()).toBe(true)
    await Promise.resolve()
    expect(isEscapeHandledByInnerLayer()).toBe(false)
  })
})
