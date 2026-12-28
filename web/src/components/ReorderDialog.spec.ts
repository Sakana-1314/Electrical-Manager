import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import ReorderDialog from './ReorderDialog.vue'

const items = [
  { id: 1, title: '交流接触器', subtitle: 'CJX2-2510 · E011-00237' },
  { id: 2, title: '小型断路器', subtitle: 'C65N-C16/2P · E011-00312' },
  { id: 3, title: '热继电器', subtitle: 'JRS1-25/Z · E011-00327' },
]

let wrapper: VueWrapper | null = null

function mountDialog(show = true) {
  wrapper = mount(ReorderDialog, {
    attachTo: document.body,
    props: {
      show,
      title: '调整申购计划顺序',
      items,
    },
  })
  return wrapper
}

function rowElements(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('.reorder-list .reorder-item')]
}

function buttonByText(text: string): HTMLButtonElement {
  const button = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.replace(/\s+/g, '') === text.replace(/\s+/g, ''),
  )
  if (!button) throw new Error(`找不到按钮：${text}`)
  return button
}

function dispatchPointer(target: EventTarget, type: string, init: MouseEventInit = {}) {
  target.dispatchEvent(
    new MouseEvent(type, {
      bubbles: true,
      cancelable: true,
      button: 0,
      ...init,
    }),
  )
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  vi.unstubAllGlobals()
  document.body.innerHTML = ''
})

describe('ReorderDialog', () => {
  it('未调整时保存按钮禁用，上下移动后可按新顺序保存', async () => {
    const view = mountDialog()
    expect(buttonByText('保存顺序').disabled).toBe(true)

    rowElements()[0].querySelectorAll<HTMLButtonElement>('button')[1].click()
    await nextTick()
    expect(rowElements().map((row) => row.querySelector('.reorder-title')?.textContent)).toEqual([
      '小型断路器',
      '交流接触器',
      '热继电器',
    ])

    const save = buttonByText('保存顺序')
    expect(save.disabled).toBe(false)
    save.click()
    await nextTick()
    expect(view.emitted('save')?.[0]?.[0]).toEqual([2, 1, 3])
  })

  it('边界项的上移 / 下移按钮禁用', () => {
    mountDialog()
    const rows = rowElements()
    const firstButtons = rows[0].querySelectorAll<HTMLButtonElement>('button')
    const lastButtons = rows[rows.length - 1].querySelectorAll<HTMLButtonElement>('button')
    expect(firstButtons[0].disabled).toBe(true)
    expect(firstButtons[1].disabled).toBe(false)
    expect(lastButtons[0].disabled).toBe(false)
    expect(lastButtons[1].disabled).toBe(true)
  })

  it('拖动把手调整顺序，取消关闭不保存', async () => {
    const view = mountDialog()
    const rows = rowElements()
    const handle = rows[0].querySelector<HTMLElement>('.reorder-handle')
    if (!handle) throw new Error('找不到拖动把手')
    dispatchPointer(handle, 'pointerdown', { clientX: 10, clientY: 10 })
    dispatchPointer(window, 'pointermove', { clientX: 10, clientY: 500 })
    dispatchPointer(window, 'pointerup', { clientX: 10, clientY: 500 })
    await nextTick()
    expect(rowElements().map((row) => row.querySelector('.reorder-title')?.textContent)).toEqual([
      '小型断路器',
      '热继电器',
      '交流接触器',
    ])
    expect(view.emitted('save')).toBeUndefined()

    buttonByText('取消').click()
    await nextTick()
    expect(view.emitted('update:show')?.[0]?.[0]).toBe(false)
    expect(view.emitted('save')).toBeUndefined()
  })

  it('拖动时其它行按 FLIP 平滑让位', async () => {
    mountDialog()
    const rows = rowElements()
    for (const row of rows) {
      const rowIndex = () => [...(row.parentElement?.children ?? [])].indexOf(row)
      Object.defineProperty(row, 'offsetTop', {
        configurable: true,
        get: () => rowIndex() * 50,
      })
      Object.defineProperty(row, 'offsetHeight', { configurable: true, value: 40 })
    }
    const animate = vi.fn<(frames: Keyframe[], options: KeyframeAnimationOptions) => Animation>()
    animate.mockReturnValue({
      cancel: vi.fn(),
      addEventListener: vi.fn(),
    } as unknown as Animation)
    for (const row of rows) {
      Object.defineProperty(row, 'animate', { configurable: true, value: animate })
    }

    const handle = rows[0].querySelector<HTMLElement>('.reorder-handle')
    if (!handle) throw new Error('找不到拖动把手')
    dispatchPointer(handle, 'pointerdown', { clientX: 10, clientY: 10 })
    // 越过第二行中线（70）但未越过第三行中线（120）：拖到第 2 位
    dispatchPointer(window, 'pointermove', { clientX: 10, clientY: 80 })
    await nextTick()
    expect(rowElements().map((row) => row.querySelector('.reorder-title')?.textContent)).toEqual([
      '小型断路器',
      '交流接触器',
      '热继电器',
    ])
    expect(animate).toHaveBeenCalledTimes(1)
    const frames = animate.mock.calls[0]?.[0] as Keyframe[] | undefined
    expect(frames?.[0]?.transform).toBe('translateY(50px)')
    expect(document.querySelector('.reorder-item--placeholder')?.textContent).toContain(
      '交流接触器',
    )
    expect(document.querySelector('.reorder-ghost')).not.toBeNull()

    dispatchPointer(window, 'pointerup', { clientX: 10, clientY: 80 })
    await nextTick()
    expect(document.querySelector('.reorder-ghost')).toBeNull()
  })

  it('拖到滚动区域边缘时自动滚动列表', async () => {
    mountDialog()
    let scrollTop = 0
    const scroller = document.querySelector<HTMLElement>('.n-scrollbar-container')
    if (!scroller) throw new Error('找不到滚动容器')
    Object.defineProperty(scroller, 'clientHeight', { configurable: true, value: 100 })
    Object.defineProperty(scroller, 'scrollHeight', { configurable: true, value: 400 })
    Object.defineProperty(scroller, 'scrollTop', {
      configurable: true,
      get: () => scrollTop,
      set: (value: number) => {
        scrollTop = value
      },
    })
    scroller.getBoundingClientRect = () =>
      ({
        top: 0,
        bottom: 100,
        height: 100,
        left: 0,
        right: 300,
        width: 300,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      }) as DOMRect

    let frameId = 0
    const frames = new Map<number, FrameRequestCallback>()
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      frameId += 1
      frames.set(frameId, callback)
      return frameId
    })
    vi.stubGlobal('cancelAnimationFrame', (id: number) => {
      frames.delete(id)
    })

    const handle = rowElements()[0].querySelector<HTMLElement>('.reorder-handle')
    if (!handle) throw new Error('找不到拖动把手')
    dispatchPointer(handle, 'pointerdown', { clientX: 10, clientY: 10 })
    dispatchPointer(window, 'pointermove', { clientX: 10, clientY: 95 })
    expect(frames.size).toBe(1)
    const tick = [...frames.values()][0]
    frames.clear()
    tick?.(16)
    expect(scrollTop).toBeGreaterThan(0)
    dispatchPointer(window, 'pointerup', { clientX: 10, clientY: 95 })
    expect(frames.size).toBe(0)
  })

  it('重新打开时恢复为最新的传入顺序', async () => {
    const view = mountDialog()
    rowElements()[0].querySelectorAll<HTMLButtonElement>('button')[1].click()
    await nextTick()
    await view.setProps({ show: false })
    await view.setProps({ show: true })
    await nextTick()
    expect(rowElements().map((row) => row.querySelector('.reorder-title')?.textContent)).toEqual([
      '交流接触器',
      '小型断路器',
      '热继电器',
    ])
    expect(buttonByText('保存顺序').disabled).toBe(true)
  })
})
