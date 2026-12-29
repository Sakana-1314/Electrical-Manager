import { eventEffectNotPerformed, markEventEffectPerformed } from 'naive-ui/es/_utils/event/index'

let installed = false
let currentEscapeEvent: KeyboardEvent | null = null

/**
 * 统一接管 ESC 的分层优先级：
 *
 * - naive-ui 的 `n-image` 预览层不是 FocusTrap，打开时按 ESC 只关闭自己，不会把事件标记为已消费；
 *   叠在下面的 `n-modal`（`close-on-esc`）或 `FormSurface` 的 `@esc` 仍会收到回调，导致一次 ESC
 *   把预览和弹窗一起关掉。这里在 capture 阶段发现预览打开就标记事件已消费。
 * - 下拉框、日期面板等内层控件会自行 `markEventEffectPerformed`，把当前事件透出给 FormSurface 查询。
 */
export function installEscapeLayerGuard(): void {
  if (installed || typeof document === 'undefined') return
  installed = true
  document.addEventListener(
    'keydown',
    (event) => {
      if (event.code !== 'Escape' && event.key !== 'Escape') return
      currentEscapeEvent = event
      if (isImagePreviewOpen()) markEventEffectPerformed(event)
      // 事件同步派发完（含冒泡阶段）后清空，避免后续合成的 @esc 回调误判
      queueMicrotask(() => {
        if (currentEscapeEvent === event) currentEscapeEvent = null
      })
    },
    true,
  )
}

/** 图片预览是否打开（关闭过渡中图片已被 v-show 隐藏，视为已关闭）。 */
export function isImagePreviewOpen(): boolean {
  if (typeof document === 'undefined') return false
  const containers = document.querySelectorAll<HTMLElement>('.n-image-preview-container')
  return Array.from(containers).some((container) => {
    const preview = container.querySelector<HTMLElement>('.n-image-preview-wrapper')
    return !preview || preview.style.display !== 'none'
  })
}

/** 本次 ESC 是否已被上层（图片预览、下拉、日期面板等）消费，此时弹窗不应再响应。 */
export function isEscapeHandledByInnerLayer(): boolean {
  if (isImagePreviewOpen()) return true
  return currentEscapeEvent !== null && !eventEffectNotPerformed(currentEscapeEvent)
}
