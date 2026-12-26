// @vitest-environment node
/**
 * 顶部导航条接线守卫。
 *
 * 导航条本体就是标签栏：当前页由激活标签呈现，**不再单独写页面名**，
 * 避免同一页面名在标题与标签上出现两次。导航条在桌面与移动端都渲染同一条
 * （桌面 40px / 移动端 48px），标签撑满整条高度、上下不留白；
 * 各视图也不再渲染 `.page-title` 大标题。
 * 这些约定被改回旧结构时不会报错，只会静默出现「零次 / 两次页面名」，所以直接扫源码守住。
 * 纯读文件，因此用 node 环境。
 */
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const WEB_ROOT = process.cwd()
const layout = readFileSync(`${WEB_ROOT}/src/layouts/AppLayout.vue`, 'utf8')
const tabs = readFileSync(`${WEB_ROOT}/src/layouts/AppTabs.vue`, 'utf8')
const styles = readFileSync(`${WEB_ROOT}/src/styles.css`, 'utf8')
const backToTop = readFileSync(`${WEB_ROOT}/src/composables/useBackToTop.ts`, 'utf8')
const backToTopButton = readFileSync(`${WEB_ROOT}/src/components/BackToTopButton.vue`, 'utf8')

function vueFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const path = `${dir}/${entry}`
    if (statSync(path).isDirectory()) return vueFiles(path)
    return path.endsWith('.vue') ? [path] : []
  })
}

describe('顶部导航条', () => {
  it('导航条本体就是标签栏，不再重复显示页面名', () => {
    expect(layout).toContain('class="app-topbar"')
    expect(layout).toMatch(/<n-layout-header[^>]*class="app-topbar"[^>]*>[\s\S]*?<AppTabs \/>/)
    // 标题行已删除：同一页面名只在标签上出现一次
    expect(layout).not.toContain('topbar-title')
    // 菜单按钮只在移动端出现，导航条本身不能被 isMobile 条件包住
    expect(layout).not.toMatch(/<n-layout-header[^>]*v-if="isMobile"/)
    expect(layout).toMatch(/<button\s+v-if="isMobile"/)
  })

  it('导航条高度很矮：桌面 40px、移动端 48px；标签撑满整条高度、上下不留白', () => {
    expect(layout).toMatch(/\.app-topbar \{[^}]*height: 40px;/)
    expect(layout).toMatch(/\.app-topbar\.is-mobile \{[^}]*height: 48px;/)
    expect(tabs).toMatch(/\.app-tabs \{[^}]*height: 100%;/)
    // 扁平标签：纵向不留白（padding 必须是 `0 …` 形式）
    expect(tabs).toMatch(/\.app-tab \{[^}]*padding: 0 [^;]*;/)
    // 标签之间有横向间距（不是连成一片的色块）
    expect(tabs).toMatch(/\.app-tabs \{[^}]*gap: var\(--app-tab-gap\);/)
    expect(tabs).toMatch(/--app-tab-gap: [1-9][0-9]*px;/)
    // 激活态：页面背景色 + 主题色文字，底部 1px 同色阴影盖住导航条下边框，与页面融合
    expect(tabs).toMatch(
      /\.app-tab\.is-active \{[^}]*background: var\(--color-bg\);[^}]*box-shadow: 0 1px 0 var\(--color-bg\);[^}]*color: var\(--color-primary\);/,
    )
    // 形状：上方两角圆、底部直角（不是四角圆角块）；不画下划线
    expect(tabs).toMatch(/\.app-tab \{[^}]*border-radius: 8px 8px 0 0;/)
    expect(tabs).not.toContain('.app-tab.is-active::after')
  })

  it('视图不再渲染页面大标题', () => {
    for (const path of vueFiles(`${WEB_ROOT}/src`)) {
      expect(readFileSync(path, 'utf8'), path).not.toContain('class="page-title"')
    }
    expect(styles).not.toContain('.page-title {')
  })

  it('桌面端导航条固定在内容区上方，页面内容只在 app-content 内部滚动', () => {
    expect(layout).toContain('class="app-main"')
    expect(layout).toMatch(/\.app-main \{[^}]*display: flex;[^}]*flex-direction: column;/)
    expect(layout).toMatch(/\.app-main > \.app-content \{[^}]*flex: 1 1 0;[^}]*min-height: 0;/)
    // 滚动事件不冒泡：在 window 捕获阶段统一接管手机外层滚动、桌面内容区与表体滚动
    expect(layout).toContain("window.addEventListener('scroll', onContentScroll, true)")
    // 导航条在滚动容器（app-content）之外，桌面端滚动时不会跟着内容滚走
    expect(layout.indexOf('class="app-topbar"')).toBeLessThan(layout.indexOf('class="app-content"'))
  })

  it('手机端不做固定顶部：导航条与筛选面板随整页自然滚动', () => {
    expect(layout).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.app-main \{\s*height: auto;\s*min-height: 100%;\s*overflow: visible;/,
    )
    expect(layout).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.app-main > \.app-content \{\s*flex: none;\s*min-height: auto;\s*height: auto;\s*overflow: visible;/,
    )
    expect(styles).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.filter-card \{\s*position: static;/,
    )
  })

  it('搜索 / 筛选操作面板在桌面端吸附在滚动视口顶部（紧贴导航条下方）', () => {
    expect(styles).toMatch(/\.filter-card \{[^}]*position: sticky;[^}]*top: 0;[^}]*z-index: 20;/)
  })

  it('内容区或固定表格区向下滚动后显示一键回顶部悬浮按钮', () => {
    expect(layout).toContain('<BackToTopButton')
    expect(layout).toContain('class="back-to-top"')
    expect(backToTop).toContain('export const BACK_TO_TOP_THRESHOLD = 360')
    expect(layout).toContain('function scrollContentToTop')
    expect(layout).toContain('function refreshBackToTopState')
    expect(layout).toContain('.data-table .n-scrollbar-container, .data-table .mobile-table-cards')
    expect(layout).toContain('outerScrollEl')
    expect(layout).toContain("?.querySelector<HTMLElement>(':scope > .n-layout-scroll-container')")
    expect(backToTopButton).toContain('aria-label="回到顶部"')
    expect(backToTopButton).toMatch(
      /width: var\(--floating-dock-height, 42px\);\s*height: var\(--floating-dock-height, 42px\);/,
    )
    expect(backToTopButton).toContain('border-radius: 50%;')
    // 独立圆钮同样使用磨砂玻璃材质与明确投影
    expect(backToTopButton).toContain('border: 1px solid var(--color-glass-border);')
    expect(backToTopButton).toContain('background: var(--color-glass-surface);')
    expect(backToTopButton).toContain('box-shadow: var(--shadow-floating);')
    expect(backToTopButton).toContain(
      'backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);',
    )
    expect(backToTopButton).toContain(
      '-webkit-backdrop-filter: blur(var(--blur-floating, 18px)) saturate(140%);',
    )
    expect(layout).toMatch(
      /\.back-to-top \{\s*position: fixed;\s*left: 50%;\s*bottom: var\(--floating-dock-bottom/,
    )
    // 选中行后独立圆钮隐藏，由批量悬浮条左侧的圆钮接管
    expect(styles).toMatch(/body:has\(\.data-table-bulk\) \.back-to-top \{\s*display: none;/)
  })

  it('桌面端分页器悬浮固定，窄屏抬高悬浮操作条避让，手机端回到文档流', () => {
    expect(styles).toMatch(
      /\.page:has\(\.data-table\) \.pagination-bar \{\s*position: fixed;\s*right: max\(24px, env\(safe-area-inset-right\)\);\s*bottom: var\(--floating-dock-bottom\);/,
    )
    // 弹窗里的分页器仍走文档流基础样式
    expect(styles).toMatch(
      /\.pagination-bar \{[^}]*margin-top: var\(--list-pagination-margin-top\);[^}]*padding-top: var\(--list-pagination-padding-top\);/,
    )
    // 窄屏分页居中，回顶圆钮 / 批量条与分页器分行避让
    expect(styles).toMatch(
      /@media \(max-width: 1023px\) \{\s*body:has\(\.page \.pagination-bar\) \.back-to-top,\s*\n\s*\.page:has\(\.pagination-bar\) \.data-table-bulk-dock \{\s*bottom: calc\(var\(--floating-dock-bottom\) \+ 58px\);/,
    )
    // 手机端分页器回到列表卡片底部文档流，不再悬浮遮挡内容
    expect(styles).toMatch(
      /@media \(max-width: 768px\) \{[\s\S]*?\.page:has\(\.data-table\) \.pagination-bar \{\s*position: static;[\s\S]*?justify-content: center;/,
    )
  })
})
