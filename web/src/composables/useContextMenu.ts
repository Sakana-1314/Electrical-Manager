import { reactive } from 'vue'
import type { Component } from 'vue'
import {
  ArrowUpOutline,
  CopyOutline,
  DuplicateOutline,
  LinkOutline,
  ReaderOutline,
} from '@vicons/ionicons5'
import { useBackToTop } from '@/composables/useBackToTop'

/**
 * 应用内右键菜单（上下文菜单）。
 *
 * 设计依据（Apple HIG）：
 * - `context-menus.md › Best practices`：只放当前上下文最相关的少量命令，菜单本身的可用项随上下文变化，
 *   不可用的命令直接不出现（不是灰掉）；菜单项总能在主界面找到同样入口。
 * - `menus.md › Organization`：菜单项按语义分组，最多约三组，用分隔线区分；标签用动词短语。
 * - `context-menus.md › Content`：菜单通常不显示标题，每一项是短标签 + 熟悉图标。
 *
 * 落地约定：
 * - 只接管应用内（`#app`）的右键；输入框 / 文本域 / 可编辑区 / 链接 / 图片保留浏览器原生菜单，
 *   否则会丢掉「粘贴」「在新标签页打开」「保存图片」这些浏览器能力。
 * - 命令本身复用现有能力：复制走剪贴板、回到顶部走 `useBackToTop` 注册的滚动处理器，
 *   不新增业务逻辑，也不改页面结构。
 * - 页面 / 组件需要额外命令时用 `registerContextMenuProvider`：provider 返回的项排在内置命令之前，
 *   同一 key 由 provider 覆盖内置项。
 */
export interface ContextMenuItem {
  key: string
  label: string
  icon?: Component
  /** 互斥状态项（当前生效）在标签前显示对勾，与 `menus.md › Toggled items` 一致。 */
  checked?: boolean
  /** 破坏性命令：标签用危险色，选中时用危险色实底；始终放在菜单末尾。 */
  destructive?: boolean
  action?: () => void
}

export interface ContextMenuSeparator {
  type: 'separator'
  key: string
}

export type ContextMenuEntry = ContextMenuItem | ContextMenuSeparator

export interface ContextMenuState {
  visible: boolean
  /** 视口坐标（clientX / clientY）：菜单以指针位置为锚点，贴近边缘时自动翻转。 */
  x: number
  y: number
  entries: ContextMenuEntry[]
}

export type ContextMenuProvider = (target: HTMLElement) => ContextMenuEntry[] | null

/** 菜单状态：全局单例，一次只存在一个右键菜单。 */
export const contextMenuState = reactive<ContextMenuState>({
  visible: false,
  x: 0,
  y: 0,
  entries: [],
})

const providers = new Set<ContextMenuProvider>()
let previousFocus: HTMLElement | null = null

/** 保留浏览器原生右键菜单的元素：编辑与浏览器自身能力优先。 */
const NATIVE_MENU_SELECTOR = [
  'input',
  'textarea',
  'select',
  '[contenteditable="true"]',
  '[contenteditable=""]',
  'a[href]',
  'img',
  'video',
  '[data-native-context-menu]',
].join(', ')

/** 注册一组额外菜单项（返回 null 表示不接管该上下文）。 */
export function registerContextMenuProvider(provider: ContextMenuProvider): () => void {
  providers.add(provider)
  return () => providers.delete(provider)
}

function collapseWhitespace(text: string): string {
  return text.replace(/\s+/g, ' ').trim()
}

/** 元素的可读文本：浏览器取 innerText（跳过隐藏内容、保留排版），测试环境退回 textContent。 */
function elementText(element: HTMLElement): string {
  const raw =
    typeof element.innerText === 'string' ? element.innerText : (element.textContent ?? '')
  return collapseWhitespace(raw)
}

function cellTextOf(cell: HTMLElement): string {
  return elementText(cell)
}

/** 一行表格的文字：跳过序号勾选列与纯操作列（按钮 / 链接），避免把「详情 编辑 删除」复制进去。 */
function rowTextOf(row: Element | null): string {
  if (!row) return ''
  return Array.from(row.querySelectorAll<HTMLElement>('.n-data-table-td'))
    .filter((cell) => !cell.classList.contains('n-data-table-td--selection'))
    .filter((cell) => cell.querySelector('button, a, .n-button, .n-checkbox') === null)
    .map(cellTextOf)
    .filter((text) => text.length > 0)
    .join('\t')
}

/** 移动端记录卡的文字：标题 + 「标签：值」，与卡片本身的字段排列一致。 */
function mobileCardTextOf(card: HTMLElement): string {
  const title = collapseWhitespace(card.querySelector('.mobile-card-title')?.textContent ?? '')
  const fields = Array.from(card.querySelectorAll<HTMLElement>('.mobile-card-field'))
    .map((field) => {
      const label = collapseWhitespace(field.querySelector('.mobile-card-label')?.textContent ?? '')
      const value = collapseWhitespace(field.querySelector('.mobile-card-value')?.textContent ?? '')
      if (!value) return ''
      return label ? `${label}：${value}` : value
    })
    .filter((line) => line.length > 0)
  return [title, ...fields].filter((line) => line.length > 0).join('\n')
}

async function writeClipboard(text: string): Promise<void> {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    // 非安全上下文（http 内网访问）没有 Clipboard API：退回临时 textarea 方案。
    const holder = document.createElement('textarea')
    holder.value = text
    holder.setAttribute('readonly', '')
    holder.style.position = 'fixed'
    holder.style.opacity = '0'
    document.body.appendChild(holder)
    holder.select()
    try {
      document.execCommand('copy')
    } finally {
      holder.remove()
    }
  }
}

/**
 * 按右键落点生成内置命令。
 *
 * 顺序按 `menus.md › Organization`：最常用的复制类在前，页面级命令（链接 / 回顶）在后，
 * 破坏性命令（当前没有）必须排最后。不可用命令直接不出现。
 */
export function buildContextMenuEntries(target: HTMLElement): ContextMenuEntry[] {
  const entries: ContextMenuEntry[] = []
  const selection =
    typeof window === 'undefined' ? '' : (window.getSelection()?.toString().trim() ?? '')

  if (selection) {
    entries.push({
      key: 'copy-selection',
      label: '复制',
      icon: CopyOutline,
      action: () => void writeClipboard(selection),
    })
  }

  const cell = target.closest<HTMLElement>('.n-data-table-td:not(.n-data-table-td--selection)')
  if (cell) {
    const cellText = cellTextOf(cell)
    if (cellText) {
      entries.push({
        key: 'copy-cell',
        label: '复制单元格',
        icon: CopyOutline,
        action: () => void writeClipboard(cellText),
      })
    }
    const rowText = rowTextOf(cell.closest('tr'))
    if (rowText) {
      entries.push({
        key: 'copy-row',
        label: '复制整行',
        icon: DuplicateOutline,
        action: () => void writeClipboard(rowText),
      })
    }
  } else {
    const card = target.closest<HTMLElement>('.mobile-card')
    const cardText = card ? mobileCardTextOf(card) : ''
    if (cardText) {
      entries.push({
        key: 'copy-record',
        label: '复制本条记录',
        icon: ReaderOutline,
        action: () => void writeClipboard(cardText),
      })
    }
  }

  if (entries.length > 0) entries.push({ type: 'separator', key: 'separator-copy' })

  entries.push({
    key: 'copy-page-link',
    label: '复制页面链接',
    icon: LinkOutline,
    action: () => void writeClipboard(window.location.href),
  })

  // 未滚动到阈值时不出现「回到顶部」：上下文菜单只列当前可用的命令，不做置灰占位。
  if (useBackToTop().showBackToTop.value) {
    entries.push({
      key: 'back-to-top',
      label: '回到顶部',
      icon: ArrowUpOutline,
      action: () => useBackToTop().scrollToTop(),
    })
  }

  if (providers.size === 0) return entries
  const custom: ContextMenuEntry[] = []
  for (const provider of providers) {
    const provided = provider(target)
    if (provided?.length) custom.push(...provided)
  }
  if (custom.length === 0) return entries
  const customKeys = new Set(custom.map((entry) => entry.key))
  return [...custom, ...entries.filter((entry) => !customKeys.has(entry.key))]
}

/** 在指针位置打开菜单；`entries` 为空时不打开。 */
export function openContextMenu(
  entries: ContextMenuEntry[],
  point: { x: number; y: number },
): void {
  if (entries.length === 0) return
  previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
  contextMenuState.entries = entries
  contextMenuState.x = point.x
  contextMenuState.y = point.y
  contextMenuState.visible = true
}

export function closeContextMenu(restoreFocus = true): void {
  if (!contextMenuState.visible) return
  contextMenuState.visible = false
  contextMenuState.entries = []
  if (restoreFocus) previousFocus?.focus({ preventScroll: true })
  previousFocus = null
}

export function runContextMenuAction(entry: ContextMenuEntry): void {
  if ('type' in entry && entry.type === 'separator') return
  const item = entry as ContextMenuItem
  // 命令执行完把焦点还给触发前的元素：菜单里的命令都不会打开新的窗口 / 弹窗，
  // 焦点留在 body 上会让键盘用户丢掉位置。
  closeContextMenu(true)
  item.action?.()
}

/**
 * 安装全局右键接管，返回卸载函数。
 *
 * 只接管 `#app` 内的右键，且跳过保留原生菜单的元素；滚动 / 缩放 / 失焦时关闭菜单
 * （菜单锚定在指针位置，页面一动就不再对应原目标）。
 */
export function installContextMenu(): () => void {
  if (typeof document === 'undefined') return () => {}

  function onContextMenu(event: MouseEvent): void {
    const target = event.target
    if (!(target instanceof Element)) return
    if (!target.closest('#app')) return
    if (target.closest(NATIVE_MENU_SELECTOR)) return
    const element = target instanceof HTMLElement ? target : target.parentElement
    if (!element) return
    const entries = buildContextMenuEntries(element)
    if (entries.length === 0) return
    event.preventDefault()
    // 键盘唤起（Shift+F10 / 菜单键）没有指针坐标：以目标元素左下角为锚点
    const fromKeyboard = event.clientX === 0 && event.clientY === 0
    const rect = element.getBoundingClientRect()
    const point = fromKeyboard
      ? { x: Math.round(rect.left + 8), y: Math.round(rect.bottom) }
      : { x: event.clientX, y: event.clientY }
    openContextMenu(entries, point)
  }

  function onPointerDown(event: PointerEvent): void {
    if (!contextMenuState.visible) return
    const target = event.target
    if (target instanceof Element && target.closest('.context-menu')) return
    closeContextMenu(false)
  }

  function onDismiss(): void {
    closeContextMenu(false)
  }

  function onKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape' && contextMenuState.visible) {
      event.preventDefault()
      closeContextMenu()
    }
  }

  document.addEventListener('contextmenu', onContextMenu)
  document.addEventListener('pointerdown', onPointerDown, true)
  document.addEventListener('keydown', onKeydown)
  window.addEventListener('resize', onDismiss)
  window.addEventListener('scroll', onDismiss, true)
  window.addEventListener('blur', onDismiss)

  return () => {
    document.removeEventListener('contextmenu', onContextMenu)
    document.removeEventListener('pointerdown', onPointerDown, true)
    document.removeEventListener('keydown', onKeydown)
    window.removeEventListener('resize', onDismiss)
    window.removeEventListener('scroll', onDismiss, true)
    window.removeEventListener('blur', onDismiss)
    contextMenuState.visible = false
  }
}
