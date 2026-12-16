/**
 * 纯增量 SSE（Server-Sent Events）解析器。
 *
 * 只负责把网络分片文本还原成事件，不依赖 fetch / DOM，便于单测：
 * - 支持事件被任意字符边界切断（行内、字段名与值之间、多字节字符由调用方 TextDecoder 处理）；
 * - 支持 LF / CRLF / CR 三种行结束符（包括 CRLF 在第两个字符前被切开）；
 * - 多条 `data:` 行按规范用 `\n` 连接；
 * - 以 `:` 开头的注释行忽略；`event:` / `id:` / `retry:` 按规范解析。
 */
export interface SseEvent {
  /** 事件名，缺省为 `message` */
  event: string
  /** 数据内容（多行 data 已合并） */
  data: string
  /** 服务端最近一次下发的 id（若提供） */
  id?: string
}

const DEFAULT_EVENT = 'message'

export class SseParser {
  private buffer = ''
  private eventName = ''
  private dataLines: string[] = []
  private lastEventId = ''
  private started = false

  /** 喂入一段新的文本分片，返回本次可完整解析出的事件。 */
  feed(chunk: string): SseEvent[] {
    if (!chunk) return []
    let text = chunk
    if (!this.started) {
      this.started = true
      // UTF-8 BOM 只在流开头忽略
      if (text.charCodeAt(0) === 0xfeff) text = text.slice(1)
    }
    this.buffer += text
    const events: SseEvent[] = []
    let index = 0
    while (index < this.buffer.length) {
      const lf = this.buffer.indexOf('\n', index)
      const cr = this.buffer.indexOf('\r', index)
      let end = -1
      let consume = 0
      if (cr !== -1 && (lf === -1 || cr < lf)) {
        // 行尾是 CR：如果它正好在末尾，可能是被分片切开的 CRLF，等下一片再判断
        if (cr === this.buffer.length - 1) break
        end = cr
        consume = this.buffer[cr + 1] === '\n' ? 2 : 1
      } else if (lf !== -1) {
        end = lf
        consume = 1
      } else {
        break
      }
      const line = this.buffer.slice(index, end)
      index = end + consume
      const event = this.processLine(line)
      if (event) events.push(event)
    }
    this.buffer = this.buffer.slice(index)
    return events
  }

  /**
   * 流结束时调用：处理缓冲区里最后一段没有换行符的残行，并派发尚未以空行结束的完整事件
   * （对服务端漏发末尾空行的情况保持宽容；不完整的 JSON 由上层解析失败后忽略）。
   */
  finish(): SseEvent[] {
    const events: SseEvent[] = []
    if (this.buffer.length > 0) {
      let line = this.buffer
      this.buffer = ''
      if (line.endsWith('\r')) line = line.slice(0, -1)
      if (line) {
        const event = this.processLine(line)
        if (event) events.push(event)
      }
    }
    const event = this.dispatch()
    if (event) events.push(event)
    this.eventName = ''
    this.dataLines = []
    this.lastEventId = ''
    this.started = false
    return events
  }

  private processLine(line: string): SseEvent | null {
    if (line === '') return this.dispatch()
    if (line.startsWith(':')) return null
    const colon = line.indexOf(':')
    const field = colon === -1 ? line : line.slice(0, colon)
    let value = colon === -1 ? '' : line.slice(colon + 1)
    if (value.startsWith(' ')) value = value.slice(1)
    switch (field) {
      case 'event':
        this.eventName = value
        break
      case 'data':
        this.dataLines.push(value)
        break
      case 'id':
        if (!value.includes('\0')) this.lastEventId = value
        break
      case 'retry':
        // 浏览器 EventSource 的自动重连间隔，本项目手动处理流，无需保存
        break
      default:
        // 未知字段按规范忽略
        break
    }
    return null
  }

  private dispatch(): SseEvent | null {
    const event = this.eventName || DEFAULT_EVENT
    this.eventName = ''
    if (this.dataLines.length === 0) return null
    const data = this.dataLines.join('\n')
    this.dataLines = []
    const payload: SseEvent = { event, data }
    if (this.lastEventId) payload.id = this.lastEventId
    return payload
  }
}

/** 一次性解析已知完整文本（测试 / 非流式场景）。 */
export function parseSseText(text: string): SseEvent[] {
  const parser = new SseParser()
  return [...parser.feed(text), ...parser.finish()]
}
