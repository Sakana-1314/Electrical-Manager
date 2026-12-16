import { describe, expect, it } from 'vitest'
import { parseSseText, SseParser } from './sse'

describe('SseParser', () => {
  it('解析基本事件（event + data + 空行结束）', () => {
    const parser = new SseParser()
    const events = parser.feed('event: delta\ndata: {"text":"你好"}\n\n')
    expect(events).toEqual([{ event: 'delta', data: '{"text":"你好"}' }])
  })

  it('一块数据里包含多个事件', () => {
    const events = parseSseText(
      'event: delta\ndata: {"text":"a"}\n\nevent: done\ndata: {"status":"COMPLETE"}\n\n',
    )
    expect(events).toEqual([
      { event: 'delta', data: '{"text":"a"}' },
      { event: 'done', data: '{"status":"COMPLETE"}' },
    ])
  })

  it('事件在任意行位置被分片切开也能正确拼回', () => {
    const parser = new SseParser()
    const events = [
      ...parser.feed('event: del'),
      ...parser.feed('ta\nda'),
      ...parser.feed('ta: {"text":"分'),
      ...parser.feed('片"}\n'),
      ...parser.feed('\n'),
    ]
    expect(events).toEqual([{ event: 'delta', data: '{"text":"分片"}' }])
  })

  it('CRLF 行结束符，且 CRLF 被切在两个分片之间', () => {
    const parser = new SseParser()
    const events = [
      ...parser.feed('event: delta\r'),
      ...parser.feed('\ndata: {"text":"a"}\r'),
      ...parser.feed('\n\r\n'),
    ]
    expect(events).toEqual([{ event: 'delta', data: '{"text":"a"}' }])
  })

  it('支持单独的 CR 行结束符', () => {
    expect(parseSseText('event: done\rdata: {}\r\r')).toEqual([{ event: 'done', data: '{}' }])
  })

  it('多行 data 按换行合并', () => {
    const events = parseSseText('event: delta\ndata: line1\ndata: line2\n\n')
    expect(events).toEqual([{ event: 'delta', data: 'line1\nline2' }])
  })

  it('忽略注释行、缺省事件名与无 data 的事件', () => {
    const events = parseSseText(
      ': keep-alive\n\ndata: plain\n\nevent: empty\n\n: comment\ndata: leading space is stripped\n\n',
    )
    expect(events).toEqual([
      { event: 'message', data: 'plain' },
      { event: 'message', data: 'leading space is stripped' },
    ])
  })

  it('id 字段随事件返回，并在后续事件中保持', () => {
    const events = parseSseText('id: 7\nevent: delta\ndata: a\n\nevent: delta\ndata: b\n\n')
    expect(events).toEqual([
      { event: 'delta', data: 'a', id: '7' },
      { event: 'delta', data: 'b', id: '7' },
    ])
  })

  it('字段值没有冒号或 data 后无空格时按规范处理', () => {
    let events = parseSseText('event: delta\ndata:{"x":1}\n\n')
    expect(events).toEqual([{ event: 'delta', data: '{"x":1}' }])
    events = parseSseText('event\ndata\n\n')
    expect(events).toEqual([{ event: 'message', data: '' }])
  })

  it('空分片不产生事件', () => {
    const parser = new SseParser()
    expect(parser.feed('')).toEqual([])
  })

  it('finish 派发结尾缺少空行的完整事件', () => {
    const parser = new SseParser()
    const events = [...parser.feed('event: done\ndata: {"status":"COMPLETE"}'), ...parser.finish()]
    expect(events).toEqual([{ event: 'done', data: '{"status":"COMPLETE"}' }])
  })

  it('首字符 BOM 不进入字段名', () => {
    expect(parseSseText('\ufeffevent: delta\ndata: x\n\n')).toEqual([{ event: 'delta', data: 'x' }])
  })
})
