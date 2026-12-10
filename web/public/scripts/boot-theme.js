/*
 * 首屏预置界面外观（自动 / 浅色 / 深色）：在样式与入口脚本执行前把解析结果写到 <html>，
 * 避免刷新或首访时先渲染浅色再跳深色的闪烁。
 *
 * 与 stores/theme.ts 保持一致：
 * - 本地键统一为 'theme.mode'，取值 auto / light / dark，缺省与非法值都按 auto 处理；
 * - auto 用 prefers-color-scheme 判断系统深浅色；
 * - 解析结果同时写 data-theme（styles.css 的令牌按它切换）与 color-scheme（滚动条、原生控件）。
 * 存储不可用（隐私模式）时静默按系统外观渲染，应用启动后 store 会再校正一次。
 *
 * 独立成文件而不是内联在 index.html：静态站 CSP 的 script-src 只允许 'self'，
 * 内联脚本会被浏览器拦截；本文件由 <head> 中的 <script src> 阻塞加载，执行时机与原来一致。
 */
;(function () {
  var mode = 'auto'
  try {
    mode = localStorage.getItem('theme.mode') || 'auto'
  } catch {
    mode = 'auto'
  }
  if (mode !== 'light' && mode !== 'dark') {
    mode =
      window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches
        ? 'dark'
        : 'light'
  }
  var root = document.documentElement
  root.dataset.theme = mode
  root.style.colorScheme = mode
})()
