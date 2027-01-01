import MarkdownIt, { type Token } from 'markdown-it'
import { h, type VNode, type VNodeChild } from 'vue'
import { resolveMarkdownImageUrl } from './image'

/**
 * 助手消息的安全 Markdown 渲染。
 *
 * 不使用 v-html、不允许原始 HTML（`html: false`），而是把 markdown-it 解析出的 token 流
 * 直接转换成 Vue VNode —— 文本始终由 Vue 文本节点转义输出，杜绝 XSS。
 * 链接统一新窗口打开并带 `rel="noopener noreferrer"`。
 */
const md = new MarkdownIt({
  html: false,
  breaks: true,
  linkify: true,
})

const BLOCK_TAGS: Record<string, string> = {
  paragraph_open: 'p',
  blockquote_open: 'blockquote',
  bullet_list_open: 'ul',
  ordered_list_open: 'ol',
  list_item_open: 'li',
  table_open: 'table',
  thead_open: 'thead',
  tbody_open: 'tbody',
  tr_open: 'tr',
  th_open: 'th',
  td_open: 'td',
}

const INLINE_TAGS: Record<string, string> = {
  em_open: 'em',
  strong_open: 'strong',
  s_open: 's',
  link_open: 'a',
}

interface Frame {
  tag: string | null
  props: Record<string, unknown>
  children: VNodeChild[]
}

function tokenAttr(token: Token, name: string): string | null {
  const value = token.attrGet(name)
  return value == null ? null : String(value)
}

function renderInlineTokens(tokens: Token[]): VNodeChild[] {
  const stack: Frame[] = [{ tag: null, props: {}, children: [] }]
  const push = (child: VNodeChild) => stack[stack.length - 1].children.push(child)
  const open = (tag: string, props: Record<string, unknown> = {}) => {
    stack.push({ tag, props, children: [] })
  }
  const close = () => {
    if (stack.length <= 1) return
    const frame = stack.pop()!
    const node = h(frame.tag ?? 'span', frame.props, frame.children)
    stack[stack.length - 1].children.push(node)
  }

  for (const token of tokens) {
    switch (token.type) {
      case 'text':
      case 'text_special':
      case 'html_inline':
        push(token.content)
        break
      case 'code_inline':
        push(h('code', token.content))
        break
      case 'softbreak':
      case 'hardbreak':
        push(h('br'))
        break
      case 'em_open':
      case 'strong_open':
      case 's_open':
        open(INLINE_TAGS[token.type])
        break
      case 'link_open': {
        const href = tokenAttr(token, 'href')
        const title = tokenAttr(token, 'title')
        const props: Record<string, unknown> = {
          href: href ?? '#',
          target: '_blank',
          rel: 'noopener noreferrer',
        }
        if (title) props.title = title
        open('a', props)
        break
      }
      case 'em_close':
      case 'strong_close':
      case 's_close':
      case 'link_close':
        close()
        break
      case 'image': {
        const src = tokenAttr(token, 'src')
        const alt = token.content || ''
        const title = tokenAttr(token, 'title')
        if (src) {
          const props: Record<string, unknown> = {
            src: resolveMarkdownImageUrl(src),
            alt,
            loading: 'lazy',
            referrerpolicy: 'no-referrer',
          }
          if (title) props.title = title
          push(h('img', props))
        } else {
          push(alt)
        }
        break
      }
      default:
        if (token.children && token.children.length > 0) {
          for (const child of renderInlineTokens(token.children)) push(child)
        } else if (token.content) {
          push(token.content)
        }
        break
    }
  }
  while (stack.length > 1) close()
  return stack[0].children
}

function renderBlockTokens(tokens: Token[]): VNodeChild[] {
  const stack: Frame[] = [{ tag: null, props: {}, children: [] }]
  const push = (child: VNodeChild) => stack[stack.length - 1].children.push(child)
  const open = (tag: string, props: Record<string, unknown> = {}) => {
    stack.push({ tag, props, children: [] })
  }
  const close = () => {
    if (stack.length <= 1) return
    const frame = stack.pop()!
    const node: VNode = h(frame.tag ?? 'span', frame.props, frame.children)
    stack[stack.length - 1].children.push(node)
  }

  for (const token of tokens) {
    switch (token.type) {
      case 'inline':
        for (const child of renderInlineTokens(token.children ?? [])) push(child)
        break
      case 'heading_open':
        open(/^h[1-6]$/.test(token.tag) ? token.tag : 'p')
        break
      case 'heading_close':
      case 'paragraph_close':
      case 'blockquote_close':
      case 'bullet_list_close':
      case 'ordered_list_close':
      case 'list_item_close':
      case 'table_close':
      case 'thead_close':
      case 'tbody_close':
      case 'tr_close':
      case 'th_close':
      case 'td_close':
        close()
        break
      case 'fence':
      case 'code_block': {
        const pre = h('pre', { class: 'md-code-block' }, [h('code', token.content)])
        push(pre)
        break
      }
      case 'hr':
        push(h('hr'))
        break
      case 'html_block':
        // html:false 时不应出现；即使出现也按纯文本输出
        push(h('p', token.content))
        break
      default: {
        const tag = BLOCK_TAGS[token.type]
        if (tag) {
          open(tag)
          break
        }
        if (token.children && token.children.length > 0) {
          for (const child of renderInlineTokens(token.children)) push(child)
        } else if (token.content) {
          push(token.content)
        }
        break
      }
    }
  }
  while (stack.length > 1) close()
  return stack[0].children
}

/** 把 Markdown 文本渲染为可安全传给 Vue 的 VNode 列表。 */
export function renderMarkdown(source: string): VNodeChild[] {
  if (!source.trim()) return []
  const tokens = md.parse(source, {})
  return renderBlockTokens(tokens)
}
