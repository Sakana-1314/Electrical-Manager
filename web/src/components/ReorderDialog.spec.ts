import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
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
  return [...document.querySelectorAll<HTMLElement>('.reorder-item')]
}

function buttonByText(text: string): HTMLButtonElement {
  const button = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.replace(/\s+/g, '') === text.replace(/\s+/g, ''),
  )
  if (!button) throw new Error(`找不到按钮：${text}`)
  return button
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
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
    handle.dispatchEvent(new Event('dragstart', { bubbles: true }))
    rows[2].dispatchEvent(new Event('dragover', { bubbles: true, cancelable: true }))
    rows[2].dispatchEvent(new Event('drop', { bubbles: true, cancelable: true }))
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
