import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import {
  SAFE_TRIANGLE_MARGIN,
  SAFE_TRIANGLE_TIME_LIMIT_MS,
  USER_MENU_DROPDOWN_CLASS,
  pointInSafeTriangle,
  pointInTriangle,
  safeTriangleVertices,
  useDropdownSafeTriangle,
  userMenuDropdownMenuProps,
  type Point,
  type RectLike,
} from './useDropdownSafeTriangle'

function rect(left: number, top: number, right: number, bottom: number): RectLike {
  return { left, top, right, bottom }
}

function mockRectOf(element: Element, box: RectLike): void {
  vi.spyOn(element, 'getBoundingClientRect').mockReturnValue({
    ...box,
    x: box.left,
    y: box.top,
    width: box.right - box.left,
    height: box.bottom - box.top,
    toJSON: () => ({}),
  } as DOMRect)
}

describe('useDropdownSafeTriangle 几何计算', () => {
  const anchor: Point = { x: 90, y: 120 }
  const parent = rect(10, 100, 100, 130)
  const submenuRight = rect(100, 100, 180, 180)
  const submenuLeft = rect(-70, 100, 10, 180)

  it('点是否在三角形内（含边界）', () => {
    const a: Point = { x: 0, y: 0 }
    const b: Point = { x: 10, y: 0 }
    const c: Point = { x: 0, y: 10 }
    expect(pointInTriangle({ x: 2, y: 2 }, a, b, c)).toBe(true)
    expect(pointInTriangle(a, a, b, c)).toBe(true)
    expect(pointInTriangle({ x: 5, y: 5 }, a, b, c)).toBe(true)
    expect(pointInTriangle({ x: 6, y: 5 }, a, b, c)).toBe(false)
    expect(pointInTriangle({ x: -1, y: 2 }, a, b, c)).toBe(false)
  })

  it('子菜单在右侧：底边贴住子菜单左边线（不留缝隙）', () => {
    const [a, b, c] = safeTriangleVertices(anchor, parent, submenuRight)
    expect(a).toEqual(anchor)
    expect(b).toEqual({ x: 100, y: 100 })
    expect(c).toEqual({ x: 100, y: 180 })
  })

  it('子菜单翻到左侧：底边贴住子菜单右边线', () => {
    const [a, b, c] = safeTriangleVertices(anchor, parent, submenuLeft)
    expect(a).toEqual(anchor)
    expect(b.x).toBe(10)
    expect(c.x).toBe(10)
  })

  it('三角区内的斜线路径、紧贴子菜单边缘的点都在安全区', () => {
    const [a, b, c] = safeTriangleVertices(anchor, parent, submenuRight)
    // 指向子菜单下半部的斜线路径
    expect(pointInSafeTriangle({ x: 94, y: 140 }, a, b, c)).toBe(true)
    // 贴着子菜单左边缘（旧实现容差方向反了会漏掉这条缝）
    expect(pointInSafeTriangle({ x: 99, y: 140 }, a, b, c)).toBe(true)
    // 子菜单靠近底边一侧（在 16px 缓冲内；更深处由子菜单放行分支处理）
    expect(pointInSafeTriangle({ x: 110, y: 140 }, a, b, c)).toBe(true)
  })

  it('安全区比三角形外扩 SAFE_TRIANGLE_MARGIN 像素', () => {
    const [a, b, c] = safeTriangleVertices(anchor, parent, submenuRight)
    // (80,140) 在三角形外，但距边约 13px，落在 16px 缓冲内
    expect(pointInTriangle({ x: 80, y: 140 }, a, b, c)).toBe(false)
    expect(pointInSafeTriangle({ x: 80, y: 140 }, a, b, c)).toBe(true)
    expect(SAFE_TRIANGLE_MARGIN).toBeGreaterThanOrEqual(12)
    // 更远的其它菜单项（距边超过 16px）不在安全区，可正常切换
    expect(pointInSafeTriangle({ x: 70, y: 140 }, a, b, c)).toBe(false)
  })
})

describe('userMenuDropdownMenuProps', () => {
  it('主菜单根节点带标记类与 data-dropdown-option，子菜单不加', () => {
    expect(userMenuDropdownMenuProps(undefined, [])).toEqual({
      class: USER_MENU_DROPDOWN_CLASS,
      'data-dropdown-option': '',
    })
    expect(userMenuDropdownMenuProps({ key: 'theme-menu', label: '外观' }, [])).toEqual({})
  })
})

describe('useDropdownSafeTriangle 鼠标事件拦截', () => {
  let wrapper: VueWrapper | null = null
  let fixture: HTMLElement | null = null

  afterEach(() => {
    wrapper?.unmount()
    wrapper = null
    fixture?.remove()
    fixture = null
    vi.useRealTimers()
  })

  function buildFixture() {
    const root = document.createElement('div')
    root.className = `${USER_MENU_DROPDOWN_CLASS} n-dropdown-menu`
    root.setAttribute('data-dropdown-option', '')

    const parentOption = document.createElement('div')
    parentOption.className = 'n-dropdown-option'
    const parentBody = document.createElement('div')
    parentBody.className = 'n-dropdown-option-body n-dropdown-option-body--pending'
    const submenuBox = document.createElement('div')
    submenuBox.className = 'n-dropdown-menu-wrapper'
    const submenu = document.createElement('div')
    submenu.className = 'n-dropdown-menu'
    const submenuBody = document.createElement('div')
    submenuBody.className = 'n-dropdown-option-body'
    submenu.append(submenuBody)
    submenuBox.append(submenu)
    parentOption.append(parentBody, submenuBox)

    const siblingOption = document.createElement('div')
    siblingOption.className = 'n-dropdown-option'
    const siblingBody = document.createElement('div')
    siblingBody.className = 'n-dropdown-option-body'
    siblingOption.append(siblingBody)

    root.append(parentOption, siblingOption)
    document.body.append(root)

    mockRectOf(parentBody, rect(10, 100, 100, 130))
    mockRectOf(submenuBox, rect(100, 100, 180, 180))
    mockRectOf(siblingBody, rect(10, 130, 100, 160))

    return { root, parentBody, submenuBody, siblingBody }
  }

  function mountComposable() {
    wrapper = mount(
      defineComponent({
        setup() {
          useDropdownSafeTriangle()
          return () => null
        },
      }),
    )
  }

  function dispatchMouse(element: Element, type: string, x: number, y: number) {
    element.dispatchEvent(
      new MouseEvent(type, {
        bubbles: type === 'mousemove',
        cancelable: true,
        clientX: x,
        clientY: y,
      }),
    )
  }

  it('三角区内的其它菜单项事件被拦住，移出三角区后放行', () => {
    const { parentBody, siblingBody } = buildFixture()
    fixture = document.body.lastElementChild as HTMLElement
    mountComposable()
    const hits: string[] = []
    parentBody.addEventListener('mousemove', () => hits.push('parent'))
    siblingBody.addEventListener('mouseenter', () => hits.push('sibling-enter'))
    siblingBody.addEventListener('mousemove', () => hits.push('sibling-move'))

    // 指针在父项上移动：记录锚点，本身正常触发
    dispatchMouse(parentBody, 'mousemove', 90, 120)
    expect(hits).toEqual(['parent'])

    // 斜向路径穿过「表格」项（三角区内）：mouseenter / mousemove 都被拦住
    dispatchMouse(siblingBody, 'mouseenter', 94, 140)
    dispatchMouse(siblingBody, 'mousemove', 94, 140)
    expect(hits).toEqual(['parent'])

    // 继续往左下方（安全区外）移动：放行，让 Naive 正常切换悬停项
    dispatchMouse(siblingBody, 'mousemove', 55, 140)
    expect(hits).toEqual(['parent', 'sibling-move'])
  })

  it('子菜单内部的鼠标事件始终放行', () => {
    const { parentBody, submenuBody } = buildFixture()
    fixture = document.body.lastElementChild as HTMLElement
    mountComposable()
    const hits: string[] = []
    submenuBody.addEventListener('mousemove', () => hits.push('submenu'))

    dispatchMouse(parentBody, 'mousemove', 90, 120)
    dispatchMouse(submenuBody, 'mousemove', 94, 140)
    expect(hits).toEqual(['submenu'])
  })

  it('三角区停留超时后解除拦截并切换到指针下的菜单项', () => {
    vi.useFakeTimers()
    const { parentBody, siblingBody } = buildFixture()
    fixture = document.body.lastElementChild as HTMLElement
    mountComposable()
    const hits: string[] = []
    siblingBody.addEventListener('mousemove', () => hits.push('sibling-move'))

    dispatchMouse(parentBody, 'mousemove', 90, 120)
    dispatchMouse(siblingBody, 'mouseenter', 94, 140)
    dispatchMouse(siblingBody, 'mousemove', 94, 140)
    // 时限内仍被安全区保护
    vi.advanceTimersByTime(SAFE_TRIANGLE_TIME_LIMIT_MS - 1)
    expect(hits).toEqual([])

    // 到点后自动补发一次 mousemove，让 Naive 切换到指针下的菜单项
    vi.advanceTimersByTime(1)
    expect(hits).toEqual(['sibling-move'])

    // 超时后保护不再生效，继续移动也直接放行
    dispatchMouse(siblingBody, 'mousemove', 94, 141)
    expect(hits).toEqual(['sibling-move', 'sibling-move'])
  })

  it('中途回到父项会重新获得完整停留时间', () => {
    vi.useFakeTimers()
    const { parentBody, siblingBody } = buildFixture()
    fixture = document.body.lastElementChild as HTMLElement
    mountComposable()
    const hits: string[] = []
    siblingBody.addEventListener('mousemove', () => hits.push('sibling-move'))

    dispatchMouse(parentBody, 'mousemove', 90, 120)
    dispatchMouse(siblingBody, 'mousemove', 94, 140)
    vi.advanceTimersByTime(SAFE_TRIANGLE_TIME_LIMIT_MS - 100)
    expect(hits).toEqual([])

    // 回到父项：重置计时，前一次的停留时间不会带入下一轮
    dispatchMouse(parentBody, 'mousemove', 90, 120)
    dispatchMouse(siblingBody, 'mousemove', 94, 140)
    vi.advanceTimersByTime(SAFE_TRIANGLE_TIME_LIMIT_MS - 1)
    expect(hits).toEqual([])
    vi.advanceTimersByTime(1)
    expect(hits).toEqual(['sibling-move'])
  })
})
