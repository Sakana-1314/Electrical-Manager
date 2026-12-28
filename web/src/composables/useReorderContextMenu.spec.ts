import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, type Ref } from 'vue'
import {
  buildContextMenuEntries,
  closeContextMenu,
  runContextMenuAction,
  type ContextMenuEntry,
} from './useContextMenu'
import { useReorderContextMenu } from './useReorderContextMenu'
import { setScrollToTopHandler, useBackToTop } from './useBackToTop'

let wrapper: VueWrapper | null = null

function mountHost(canShow: Ref<boolean>, open: () => void) {
  const Host = defineComponent({
    setup() {
      const area = ref<HTMLElement | null>(null)
      useReorderContextMenu({
        canShow: () => canShow.value,
        open,
        tableArea: area,
      })
      return () =>
        h('div', [
          h('div', { ref: area }, [
            h('table', [
              h('tbody', [h('tr', [h('td', { class: 'n-data-table-td' }, 'UK 接线端子')])]),
            ]),
            h('article', { class: 'mobile-card' }, [
              h('div', { class: 'mobile-card-title' }, '小型断路器'),
            ]),
            h('p', { class: 'outside' }, '页面空白'),
          ]),
        ])
    },
  })
  wrapper = mount(Host, { attachTo: document.body })
  return wrapper
}

function labelsOf(entries: ContextMenuEntry[]): string[] {
  return entries.map((entry) => ('type' in entry ? '—' : entry.label))
}

function findReorderEntry(entries: ContextMenuEntry[]) {
  return entries.find((entry) => !('type' in entry) && entry.label === '调整顺序')
}

beforeEach(() => {
  document.body.innerHTML = ''
  useBackToTop().showBackToTop.value = false
  setScrollToTopHandler(null)
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  closeContextMenu(false)
  document.body.innerHTML = ''
})

describe('useReorderContextMenu', () => {
  it('表格行与移动端记录卡上出现「调整顺序」，并排在内置复制命令之前', () => {
    mountHost(ref(true), vi.fn())
    const cell = document.querySelector<HTMLElement>('.n-data-table-td')!
    const rowLabels = labelsOf(buildContextMenuEntries(cell))
    expect(rowLabels[0]).toBe('调整顺序')
    expect(rowLabels[1]).toBe('—')
    expect(rowLabels).toContain('复制单元格')
    expect(rowLabels).toContain('复制整行')

    const card = document.querySelector<HTMLElement>('.mobile-card')!
    const cardLabels = labelsOf(buildContextMenuEntries(card))
    expect(cardLabels[0]).toBe('调整顺序')
    expect(cardLabels[1]).toBe('—')
    expect(cardLabels).toContain('复制本条记录')
  })

  it('列表行以外的空白不出现「调整顺序」；条件不满足时也隐藏', () => {
    const canShow = ref(true)
    mountHost(canShow, vi.fn())
    const outside = document.querySelector<HTMLElement>('.outside')!
    expect(labelsOf(buildContextMenuEntries(outside))).not.toContain('调整顺序')

    const cell = document.querySelector<HTMLElement>('.n-data-table-td')!
    canShow.value = false
    expect(labelsOf(buildContextMenuEntries(cell))).not.toContain('调整顺序')
  })

  it('点击菜单项复用页面的调整顺序入口，卸载后注销 provider', () => {
    const open = vi.fn()
    const view = mountHost(ref(true), open)
    const cell = document.querySelector<HTMLElement>('.n-data-table-td')!
    const entry = findReorderEntry(buildContextMenuEntries(cell))
    expect(entry).toBeDefined()
    runContextMenuAction(entry!)
    expect(open).toHaveBeenCalledTimes(1)

    view.unmount()
    wrapper = null
    expect(labelsOf(buildContextMenuEntries(cell))).not.toContain('调整顺序')
  })
})
