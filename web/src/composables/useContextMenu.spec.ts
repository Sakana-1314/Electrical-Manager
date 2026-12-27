import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  buildContextMenuEntries,
  closeContextMenu,
  contextMenuState,
  installContextMenu,
  openContextMenu,
  runContextMenuAction,
  type ContextMenuEntry,
} from './useContextMenu'
import { setScrollToTopHandler, useBackToTop } from './useBackToTop'

/**
 * 右键菜单的命令构造与全局接管：
 * - 命令只列当前上下文确实可用的项（不可用不出现，不置灰）；
 * - 复制走剪贴板、回到顶部走已注册的滚动处理器；
 * - 只接管 `#app` 内的右键，输入框等保留浏览器原生菜单。
 */
function labelsOf(entries: ContextMenuEntry[]): string[] {
  return entries.map((entry) => ('type' in entry ? '—' : entry.label))
}

function findItem(entries: ContextMenuEntry[], label: string) {
  return entries.find((entry) => !('type' in entry) && entry.label === label)
}

let disposers: Array<() => void> = []

beforeEach(() => {
  document.body.innerHTML = ''
  useBackToTop().showBackToTop.value = false
  setScrollToTopHandler(null)
})

afterEach(() => {
  for (const dispose of disposers) dispose()
  disposers = []
  closeContextMenu(false)
  document.body.innerHTML = ''
})

describe('右键菜单命令', () => {
  it('表格单元格：复制单元格 / 复制整行，跳过序号列与操作列', () => {
    document.body.innerHTML = `
      <div id="app">
        <table><tbody><tr>
          <td class="n-data-table-td n-data-table-td--selection">1</td>
          <td class="n-data-table-td">UK 接线端子</td>
          <td class="n-data-table-td">128</td>
          <td class="n-data-table-td"><button type="button">详情</button></td>
        </tr></tbody></table>
      </div>`
    const cell = document.querySelector<HTMLElement>('.n-data-table-td:nth-child(2)')!
    const entries = buildContextMenuEntries(cell)
    expect(labelsOf(entries)).toEqual(['复制单元格', '复制整行', '—', '复制页面链接'])
  })

  it('复制整行按制表符拼接，便于直接贴进表格', async () => {
    document.body.innerHTML = `
      <div id="app">
        <table><tbody><tr>
          <td class="n-data-table-td">UK 接线端子</td>
          <td class="n-data-table-td">128</td>
          <td class="n-data-table-td"><button type="button">详情</button></td>
        </tr></tbody></table>
      </div>`
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    const cell = document.querySelector<HTMLElement>('.n-data-table-td')!
    const item = findItem(buildContextMenuEntries(cell), '复制整行')
    expect(item).toBeDefined()
    runContextMenuAction(item!)
    await vi.waitFor(() => expect(writeText).toHaveBeenCalledWith('UK 接线端子\t128'))
  })

  it('移动端记录卡：复制本条记录（标题 + 标签：值）', () => {
    document.body.innerHTML = `
      <div id="app">
        <article class="mobile-card">
          <div class="mobile-card-title">UK 接线端子</div>
          <div class="mobile-card-field">
            <span class="mobile-card-label">库存</span>
            <span class="mobile-card-value">128</span>
          </div>
        </article>
      </div>`
    const card = document.querySelector<HTMLElement>('.mobile-card')!
    const entries = buildContextMenuEntries(card)
    expect(labelsOf(entries)).toEqual(['复制本条记录', '—', '复制页面链接'])
  })

  it('有选中文字时第一项是「复制」', () => {
    document.body.innerHTML = '<div id="app"><p class="lead">接线端子库存偏低</p></div>'
    vi.spyOn(window, 'getSelection').mockReturnValue({
      toString: () => '接线端子库存偏低',
    } as unknown as Selection)
    const entries = buildContextMenuEntries(document.querySelector<HTMLElement>('.lead')!)
    expect(labelsOf(entries)[0]).toBe('复制')
    expect(labelsOf(entries)).toContain('复制页面链接')
  })

  it('未滚动时不出现「回到顶部」，滚动后出现并调用滚动处理器', () => {
    document.body.innerHTML = '<div id="app"><p class="lead">说明</p></div>'
    const lead = document.querySelector<HTMLElement>('.lead')!
    expect(labelsOf(buildContextMenuEntries(lead))).not.toContain('回到顶部')

    const scrollToTop = vi.fn()
    setScrollToTopHandler(scrollToTop)
    useBackToTop().showBackToTop.value = true
    const entries = buildContextMenuEntries(lead)
    expect(labelsOf(entries)).toContain('回到顶部')
    runContextMenuAction(findItem(entries, '回到顶部')!)
    expect(scrollToTop).toHaveBeenCalledTimes(1)
  })
})

describe('右键菜单接管', () => {
  it('应用内的空白 / 文本接管右键，输入框保留浏览器原生菜单', () => {
    document.body.innerHTML = '<div id="app"><p class="lead">说明</p><input class="field" /></div>'
    disposers.push(installContextMenu())

    const onInput = new MouseEvent('contextmenu', {
      bubbles: true,
      cancelable: true,
      clientX: 20,
      clientY: 30,
    })
    document.querySelector('.field')!.dispatchEvent(onInput)
    expect(onInput.defaultPrevented).toBe(false)
    expect(contextMenuState.visible).toBe(false)

    const onText = new MouseEvent('contextmenu', {
      bubbles: true,
      cancelable: true,
      clientX: 40,
      clientY: 60,
    })
    document.querySelector('.lead')!.dispatchEvent(onText)
    expect(onText.defaultPrevented).toBe(true)
    expect(contextMenuState.visible).toBe(true)
    expect(contextMenuState.x).toBe(40)
    expect(contextMenuState.y).toBe(60)
  })

  it('Esc 关闭菜单；菜单外按下指针也关闭', () => {
    document.body.innerHTML = '<div id="app"><p class="lead">说明</p></div>'
    disposers.push(installContextMenu())
    const lead = document.querySelector<HTMLElement>('.lead')!

    lead.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }))
    expect(contextMenuState.visible).toBe(true)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(contextMenuState.visible).toBe(false)

    lead.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }))
    expect(contextMenuState.visible).toBe(true)
    // jsdom 没有 PointerEvent：监听只用到 target，用同名的 MouseEvent 派发即可
    document.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }))
    expect(contextMenuState.visible).toBe(false)
  })

  it('没有命令时不开菜单（例如只剩浏览器能力可用）', () => {
    openContextMenu([], { x: 1, y: 2 })
    expect(contextMenuState.visible).toBe(false)
  })
})
