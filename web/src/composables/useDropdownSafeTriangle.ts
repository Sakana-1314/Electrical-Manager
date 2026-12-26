import { onBeforeUnmount, onMounted } from 'vue'
import type { DropdownMenuProps } from 'naive-ui'

/**
 * 左下角用户菜单的级联子菜单（外观 / 表格 / 线路）的「安全三角区」。
 *
 * 鼠标从父项斜向移入右侧子菜单时，路径会穿过父菜单里的其它项；Naive UI 的 NDropdown
 * 一旦收到其它项的 mouseenter / mousemove 就会立即切换悬停项并把子菜单收起来。
 * 这里在 document 捕获阶段拦住落在「父项最后位置 → 子菜单近侧两角」三角形内的
 * 其它项鼠标事件，让悬停态留在父项上、子菜单保持展开；移出三角区后恢复原生行为。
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

  function resetAnchor(): void {
    anchor = null
    anchorBody = null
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
      return
    }
    const previousPointer = lastPointer
    lastPointer = point

    const context = findOpenSubmenu(root)
    if (!context) {
      resetAnchor()
      return
    }
    const target = event.target as Element
    const { parentBody, parentOption, submenu, submenuBox } = context

    // 指针还在父项上：持续更新三角区锚点，不拦截任何事件。
    if (target === parentBody || parentBody.contains(target)) {
      anchorBody = parentBody
      anchor = point
      return
    }

    // 子菜单内部（或其外层包装）正常交给 Naive 处理：悬停子项时 pending 路径仍包含
    // 父项，子菜单保持展开。
    if (
      target === submenu ||
      submenu.contains(target) ||
      target === submenuBox ||
      submenuBox.contains(target)
    ) {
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
    }
    const submenuRect = rectOf(submenuBox)
    const [a, b, c] = safeTriangleVertices(anchor, parentRect, submenuRect)
    if (!pointInSafeTriangle(point, a, b, c)) return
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
  })
}
