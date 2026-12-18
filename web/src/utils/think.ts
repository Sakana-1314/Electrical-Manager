export interface ThinkParts {
  /** 所有 <think>...</think> 内的思考文本（多段用空行连接）。 */
  thinking: string
  /** 去掉思考内容后的可见回答正文。 */
  visible: string
  hasThinking: boolean
}

const THINK_TAG_RE = /<think\s*>|<\/think\s*>/gi
const TAG_PREFIXES = ['<think>', '</think>']

/**
 * 去掉流式输出末尾尚未完整的标签前缀（如 `<thi` / `</think`），避免闪烁成正文。
 * 只在 streaming 时调用，最终完整内容会再按非流式解析一次。
 */
function stripPartialTagSuffix(text: string): string {
  const lower = text.toLowerCase()
  for (const tag of TAG_PREFIXES) {
    for (let len = tag.length - 1; len >= 1; len -= 1) {
      if (lower.endsWith(tag.slice(0, len))) {
        return text.slice(0, text.length - len)
      }
    }
  }
  return text
}

/**
 * 把助手内容拆成思考过程与可见正文。
 * 规则：`<think>` 开始折叠，`</think>` 才结束；开始后重复出现的 `<think>` 忽略，直到遇到 `</think>`。
 * 流式输出尚未出现 `</think>` 时，后续全部内容都归入思考过程。
 */
export function splitThinkContent(content: string, streaming = false): ThinkParts {
  let source = content ?? ''
  if (streaming) source = stripPartialTagSuffix(source)

  const visibleParts: string[] = []
  const thinkingParts: string[] = []
  let currentThinking = ''
  let inside = false
  let lastIndex = 0

  const flushThinking = (): void => {
    const value = currentThinking.trim()
    if (value) thinkingParts.push(value)
    currentThinking = ''
  }

  THINK_TAG_RE.lastIndex = 0
  let match: RegExpExecArray | null = THINK_TAG_RE.exec(source)
  while (match !== null) {
    const text = source.slice(lastIndex, match.index)
    if (inside) currentThinking += text
    else visibleParts.push(text)

    if (match[0].startsWith('</')) {
      if (inside) {
        flushThinking()
        inside = false
      }
    } else {
      // 进入思考；思考过程中再次出现 <think> 时保持在思考状态（不产生新块也不显示标签）。
      inside = true
    }
    lastIndex = THINK_TAG_RE.lastIndex
    match = THINK_TAG_RE.exec(source)
  }

  const tail = source.slice(lastIndex)
  if (inside) {
    currentThinking += tail
    flushThinking()
  } else {
    visibleParts.push(tail)
  }

  const thinking = thinkingParts.join('\n\n')
  return {
    thinking,
    visible: visibleParts.join(''),
    hasThinking: thinking.length > 0,
  }
}
