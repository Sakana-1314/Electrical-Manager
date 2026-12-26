import { onBeforeUnmount, onMounted } from 'vue'
import type { DropdownMenuProps } from 'naive-ui'

/**
 * 左下角用户菜单的级联子菜单（外观 / 表格 / 线路）的「安全三角区」。
 *
 * 鼠标从父项斜向移入右侧子菜单时，路径会穿过父菜单里的其它项；Naive UI 的 NDropdown
 * 一旦收到其它项的 mouseenter / mousemove 就会立即切换悬停项并把子菜单收起来。
 * 这里在 document 捕获阶段拦住落在「父项最后位置 → 子菜单近侧两角」三角形内的
 * 其它项鼠标事件，让悬停态留在父项上、子菜单保持展开；移出三角区或停留超过
 * SAFE_TRIANGLE_TIME_LIMIT_MS 后恢复原生行为（三角区只是短暂过渡，不是持久的）。
 *
 * 使用约定：通过 NDropdown 的 menuProps 给主菜单根节点加 USER_MENU_DROPDOWN_CLASS，
 * 并带 data-dropdown-option（Naive 用它判断 relatedTarget 是否仍在菜单内：指针从父项
 * 移到菜单内边距 / 分隔线时不会清空悬停态）。
 */

export const USER_MENU_DROPDOWN_CLASS = 'user-menu-dropdown'

/** 给主菜单根节点加标记；子菜单（menuProps 的 option 非空）保持原样。 */
export const userMenuDropdownMenuProps: DropdownMenuProps = (option) => {
  if (option) return {}
  return {
    class: USER_MENU_DROPDOWN_CLASS,
    // NDropdown 的 DropdownOption.handleMouseLeave 只检查 relatedTarget 是否在
    // [data-dropdown-option] 内；根节点带上它，指针移到菜单内边距 / 分隔线时悬停态
    // 仍然保留，子菜单不会提前收起。
    'data-dropdown-option': '',
  }
}

export interface Point {
  x: number
  y: number
}

export interface RectLike {
  left: number
  top: number
  right: number
  bottom: number
}

/**
 * 安全三角区向四周外扩的缓冲（px）：吸收指针抖动与子菜单进场动画的轻微缩放。
 * 16px 比普通指针抖动宽裕，同时从父项中部垂直移到下一项时仍能正常切换（不会被
 * 缓冲一路吞到下一项中间）；底边直接贴着子菜单近侧边，保证父项到子菜单之间没有缝隙。
 */
export const SAFE_TRIANGLE_MARGIN = 16

/**
 * 安全三角区的最长停留时间（ms）：三角区只是父项 → 子菜单的短暂过渡保护，
 * 指针停在三角区内的其它菜单项上超过这个时间，就不再拦截悬停事件，让指针下的
 * 菜单项正常接管（避免悬停态被安全区永久吸在父项上）。
 */
export const SAFE_TRIANGLE_TIME_LIMIT_MS = 400

function cross(a: Point, b: Point, p: Point): number {
  return (b.x - a.x) * (p.y - a.y) - (b.y - a.y) * (p.x - a.x)
}

/** 点是否在三角形内（含边界）。 */
export function pointInTriangle(point: Point, a: Point, b: Point, c: Point): boolean {
  const d1 = cross(a, b, point)
  const d2 = cross(b, c, point)
  const d3 = cross(c, a, point)
  const hasNegative = d1 < 0 || d2 < 0 || d3 < 0
  const hasPositive = d1 > 0 || d2 > 0 || d3 > 0
  return !(hasNegative && hasPositive)
}

function distanceToSegment(point: Point, a: Point, b: Point): number {
  const dx = b.x - a.x
  const dy = b.y - a.y
  const lengthSquared = dx * dx + dy * dy
  if (lengthSquared === 0) return Math.hypot(point.x - a.x, point.y - a.y)
  const t = Math.max(0, Math.min(1, ((point.x - a.x) * dx + (point.y - a.y) * dy) / lengthSquared))
  return Math.hypot(point.x - (a.x + t * dx), point.y - (a.y + t * dy))
}

/**
 * 点是否在安全三角区内：三角形本身 + 距离三条边不超过 margin 的外扩区域
 * （等价于把三角形向外扩 margin 像素，尖角处是圆角，仍覆盖指针抖动）。
 */
export function pointInSafeTriangle(
  point: Point,
  a: Point,
  b: Point,
  c: Point,
  margin: number = SAFE_TRIANGLE_MARGIN,
): boolean {
  if (pointInTriangle(point, a, b, c)) return true
  return (
    distanceToSegment(point, a, b) <= margin ||
    distanceToSegment(point, b, c) <= margin ||
    distanceToSegment(point, c, a) <= margin
  )
}

/**
 * 计算安全三角形：锚点是鼠标留在父项上的最后位置，底边贴住子菜单朝向父项的一侧
 * （子菜单默认在父项右边；窗口右侧放不下时 Naive UI 会翻到左边）。
 */
export function safeTriangleVertices(
  anchor: Point,
  parentRect: RectLike,
  submenuRect: RectLike,
): [Point, Point, Point] {
  const parentCenterX = (parentRect.left + parentRect.right) / 2
  const submenuCenterX = (submenuRect.left + submenuRect.right) / 2
  const nearX = submenuCenterX >= parentCenterX ? submenuRect.left : submenuRect.right
  return [anchor, { x: nearX, y: submenuRect.top }, { x: nearX, y: submenuRect.bottom }]
}

interface OpenSubmenuContext {
  parentOption: HTMLElement
  parentBody: HTMLElement
  submenu: HTMLElement
  submenuBox: HTMLElement
}

function directChildWithClass(parent: Element, className: string): HTMLElement | null {
  for (const child of parent.children) {
    if (child.classList.contains(className)) return child as HTMLElement
  }
  return null
}

function findOpenSubmenu(root: HTMLElement): OpenSubmenuContext | null {
  for (const submenu of root.querySelectorAll<HTMLElement>('.n-dropdown-menu')) {
    const parentOption = submenu.closest<HTMLElement>('.n-dropdown-option')
    if (!parentOption) continue
    const parentBody = directChildWithClass(parentOption, 'n-dropdown-option-body')
    // 正在退场的旧子菜单父项已经不再是 pending，忽略它，避免拦住下一项。
    if (!parentBody || !parentBody.classList.contains('n-dropdown-option-body--pending')) {
      continue
    }
    const submenuBox = submenu.closest<HTMLElement>('.n-dropdown-menu-wrapper') ?? submenu
    return { parentOption, parentBody, submenu, submenuBox }
  }
  return null
}

function rectOf(element: Element): RectLike {
  const rect = element.getBoundingClientRect()
  return { left: rect.left, top: rect.top, right: rect.right, bottom: rect.bottom }
}

function insideRect(point: Point, rect: RectLike): boolean {
  return (
    point.x >= rect.left && point.x <= rect.right && point.y >= rect.top && point.y <= rect.bottom
  )
}

/**
 * 在 document 捕获阶段监听鼠标移动，保护用户菜单的级联子菜单。
 * 组件卸载时自动移除监听。
 */
export function useDropdownSafeTriangle(rootSelector = `.${USER_MENU_DROPDOWN_CLASS}`): void {
  let lastPointer: Point | null = null
  let anchor: Point | null = null
  let anchorBody: HTMLElement | null = null
  let protectionTimer: ReturnType<typeof setTimeout> | null = null
  /** 本次离开父项后的保护已到期 / 已用完；回到父项或切换父项后才重新计时。 */
  let protectionExhausted = false
  let lastBlocked: { target: Element; point: Point } | null = null

  function resetAnchor(): void {
    anchor = null
    anchorBody = null
  }

  function clearProtectionTimer(): void {
    if (protectionTimer !== null) {
      clearTimeout(protectionTimer)
      protectionTimer = null
    }
  }

  function resetProtection(): void {
    clearProtectionTimer()
    protectionExhausted = false
    lastBlocked = null
  }

  function stopProtectionForNow(): void {
    clearProtectionTimer()
    protectionExhausted = true
    lastBlocked = null
  }

  /**
   * 停留超时：解除保护，并对指针脚下最后拦住的元素补发一次 mousemove，
   * 让 Naive UI 的悬停项立即切换到该菜单项（不必等用户再动鼠标）。
   */
  function releaseProtection(): void {
    protectionTimer = null
    protectionExhausted = true
    const blocked = lastBlocked
    lastBlocked = null
    if (!blocked || !blocked.target.isConnected) return
    blocked.target.dispatchEvent(
      new MouseEvent('mousemove', {
        bubbles: true,
        cancelable: false,
        clientX: blocked.point.x,
        clientY: blocked.point.y,
      }),
    )
  }

  function startProtection(target: Element, point: Point): void {
    lastBlocked = { target, point }
    protectionTimer = setTimeout(releaseProtection, SAFE_TRIANGLE_TIME_LIMIT_MS)
  }

  function findRoot(target: EventTarget | null): HTMLElement | null {
    if (!(target instanceof Element)) return null
    return target.closest<HTMLElement>(rootSelector)
  }

  function handlePointer(event: MouseEvent): void {
    const point: Point = { x: event.clientX, y: event.clientY }
    const root = findRoot(event.target)
    if (!root) {
      lastPointer = point
      resetAnchor()
      resetProtection()
      return
    }
    const previousPointer = lastPointer
    lastPointer = point

    const context = findOpenSubmenu(root)
    if (!context) {
      resetAnchor()
      resetProtection()
      return
    }
    const target = event.target as Element
    const { parentBody, parentOption, submenu, submenuBox } = context

    // 指针还在父项上：持续更新三角区锚点，不拦截任何事件；下一次离开重新计时。
    if (target === parentBody || parentBody.contains(target)) {
      anchorBody = parentBody
      anchor = point
      resetProtection()
      return
    }

    // 子菜单内部（或其外层包装）正常交给 Naive 处理：悬停子项时 pending 路径仍包含
    // 父项，子菜单保持展开。到达子菜单后本次保护结束。
    if (
      target === submenu ||
      submenu.contains(target) ||
      target === submenuBox ||
      submenuBox.contains(target)
    ) {
      stopProtectionForNow()
      return
    }
    // 父项外层的其它节点（offset container 本身 pointer-events: none）不拦截。
    if (target === parentOption || parentOption.contains(target)) return

    const parentRect = rectOf(parentBody)
    if (anchorBody !== parentBody || !anchor) {
      anchorBody = parentBody
      anchor =
        previousPointer && insideRect(previousPointer, parentRect)
          ? previousPointer
          : {
              x: (parentRect.left + parentRect.right) / 2,
              y: (parentRect.top + parentRect.bottom) / 2,
            }
      resetProtection()
    }
    // 已经超时或离开过三角区：正常交给 Naive 切换，直到回到父项重新开始。
    if (protectionExhausted) return

    const submenuRect = rectOf(submenuBox)
    const [a, b, c] = safeTriangleVertices(anchor, parentRect, submenuRect)
    if (!pointInSafeTriangle(point, a, b, c)) {
      stopProtectionForNow()
      return
    }
    // 首次进入三角区开始计时；之后只更新时间 / 目标，不延长总时长。
    if (protectionTimer === null) startProtection(target, point)
    else lastBlocked = { target, point }
    // 捕获阶段拦住其它菜单项 / 分隔线上方的悬停事件，Naive 的悬停项继续停在父项。
    event.stopPropagation()
  }

  function onMouseMove(event: MouseEvent): void {
    handlePointer(event)
  }

  function onMouseEnter(event: MouseEvent): void {
    handlePointer(event)
  }

  onMounted(() => {
    document.addEventListener('mousemove', onMouseMove, true)
    document.addEventListener('mouseenter', onMouseEnter, true)
  })

  onBeforeUnmount(() => {
    document.removeEventListener('mousemove', onMouseMove, true)
    document.removeEventListener('mouseenter', onMouseEnter, true)
    resetProtection()
  })
}
