// @vitest-environment node
/**
 * 筛选折叠的接线守卫。
 *
 * 折叠完全靠一套全局样式（`styles.css` 的 `.filter-grid.is-collapsed > .filter-field--folded`）：
 * 只有会换行时 `FilterExpandButton` 才给第一排之后的项加折叠标记（按实际列数测量，见
 * `utils/filterCollapse.ts`），全部项排得下一排时不折叠、按钮隐藏。页面漏绑 `is-collapsed`、
 * 写回旧的分组包裹层、或把折叠改回固定数量硬藏都不会报错，只会静默失效，所以这里直接扫源码
 * 守住接线约定——与后端「文档/契约一致性测试」同一思路。纯读文件，因此用 node 环境
 * （jsdom 下 node builtins 不可用）。
 */
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const WEB_ROOT = process.cwd()
const COLLAPSE_BINDING = `<div class="filter-grid" :class="{ 'is-collapsed': !filterExpanded }">`

function vueFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const path = `${dir}/${entry}`
    if (statSync(path).isDirectory()) return vueFiles(path)
    return path.endsWith('.vue') ? [path] : []
  })
}

const files = vueFiles(`${WEB_ROOT}/src/views`).map((path) => ({
  path,
  source: readFileSync(path, 'utf8'),
}))

const styles = readFileSync(`${WEB_ROOT}/src/styles.css`, 'utf8')
const expandButton = readFileSync(`${WEB_ROOT}/src/components/FilterExpandButton.vue`, 'utf8')

describe('筛选折叠接线', () => {
  it('视图文件已全部读入（兜底）', () => {
    expect(files.length).toBeGreaterThan(5)
    expect(styles.length).toBeGreaterThan(0)
  })

  it('渲染 FilterExpandButton 的页面都给 .filter-grid 绑了 is-collapsed', () => {
    const collapsible = files.filter((file) => file.source.includes('FilterExpandButton'))
    expect(collapsible.length).toBeGreaterThan(0)

    for (const file of collapsible) {
      expect(file.source, file.path).toContain(COLLAPSE_BINDING)
    }
  })

  it('不再使用旧的 .filter-extras-fields 分组包裹层', () => {
    for (const file of files) {
      expect(file.source, file.path).not.toContain('filter-extras-fields')
    }
  })

  it('筛选网格的直接子元素只有筛选项（折叠按子元素顺序标记）', () => {
    const grids = files.filter((file) => file.source.includes('class="filter-grid"'))
    expect(grids.length).toBeGreaterThan(0)

    for (const file of grids) {
      const blocks = [...file.source.matchAll(/<div class="filter-grid"[\s\S]*?\n {8}<\/div>/g)]
      expect(blocks.length, file.path).toBeGreaterThan(0)

      for (const block of blocks) {
        const children = [...block[0].matchAll(/^ {10}<(\w[\w-]*)/gm)].map((match) => match[1])
        expect(children.length, file.path).toBeGreaterThan(0)
        expect(new Set(children), file.path).toEqual(new Set(['label']))
      }
    }
  })

  it('不再按固定数量 / 断点硬藏筛选项，折叠只隐藏实测的第一排之后项', () => {
    expect(styles).toContain('.filter-grid.is-collapsed > .filter-field--folded')
    expect(styles).not.toContain('.filter-grid.is-collapsed > :nth-child')
    expect(styles).not.toContain('.filter-panel:not(:has(.filter-grid >')
    expect(expandButton).toContain('resolveFilterColumns')
    expect(expandButton).toContain('ResizeObserver')
    expect(expandButton).toContain('MutationObserver')
  })
})
