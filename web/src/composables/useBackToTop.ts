import { ref } from 'vue'

/**
 * 回到顶部按钮的共享状态。
 *
 * 页面滚动与固定表格区的表体内部滚动都可能在向下滚动后需要回顶：
 * - 未选中表格行时，由 AppLayout 渲染独立的回顶部圆钮；
 * - 选中行后，DataTable 的底部悬浮条左侧直接渲染同一个圆钮，与批量条组成横向感叹号。
 * AppLayout 负责监听滚动并注册回顶动作，任意位置通过 useBackToTop 读取可见性与触发回顶。
 */
export const BACK_TO_TOP_THRESHOLD = 360

const showBackToTop = ref(false)
let scrollToTopHandler: (() => void) | null = null

export function setScrollToTopHandler(handler: (() => void) | null): void {
  scrollToTopHandler = handler
}

export function useBackToTop() {
  return {
    showBackToTop,
    scrollToTop: () => scrollToTopHandler?.(),
  }
}
