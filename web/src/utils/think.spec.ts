import { describe, expect, it } from 'vitest'
import { splitThinkContent } from './think'

describe('splitThinkContent', () => {
  it('普通回答不产生思考过程', () => {
    expect(splitThinkContent('最近有 4 条申购计划')).toEqual({
      thinking: '',
      visible: '最近有 4 条申购计划',
      hasThinking: false,
    })
  })

  it('折叠 <think> 到 </think> 之间的思考过程', () => {
    const result = splitThinkContent(
      '<think>先查一下工作台\n再调用 search</think>\n\n最近有 4 条申购计划',
    )
    expect(result.thinking).toBe('先查一下工作台\n再调用 search')
    expect(result.visible).toBe('\n\n最近有 4 条申购计划')
    expect(result.hasThinking).toBe(true)
  })

  it('多个 <think> 直到 </think> 为止都折叠', () => {
    const result = splitThinkContent('<think>第一段<think>第二段</think>回答正文')
    expect(result.thinking).toBe('第一段第二段')
    expect(result.visible).toBe('回答正文')
  })

  it('多个思考块分别折叠且保留正文顺序', () => {
    const result = splitThinkContent('<think>思考一</think>正文一<think>思考二</think>正文二')
    expect(result.thinking).toBe('思考一\n\n思考二')
    expect(result.visible).toBe('正文一正文二')
    expect(result.hasThinking).toBe(true)
  })

  it('流式输出未闭合时把后续内容归入思考过程', () => {
    expect(splitThinkContent('<think>正在分析', true)).toEqual({
      thinking: '正在分析',
      visible: '',
      hasThinking: true,
    })
  })

  it('流式输出末尾的半个标签不显示为正文', () => {
    expect(splitThinkContent('答案<thi', true)).toEqual({
      thinking: '',
      visible: '答案',
      hasThinking: false,
    })
    expect(splitThinkContent('<think>分析</thi', true)).toEqual({
      thinking: '分析',
      visible: '',
      hasThinking: true,
    })
  })

  it('正文中的孤立 </think> 被忽略', () => {
    const result = splitThinkContent('正文</think>继续')
    expect(result.thinking).toBe('')
    expect(result.visible).toBe('正文继续')
  })
})
