/*
 * 单页应用在静态托管上的深链回退（只对演示产物生效）：
 * 业务构建不带 data-demo-base，本段直接 return，行为与之前完全一致。
 *
 * 刷新 /demo/.../warehouse/stock 这类深层路由时，静态托管找不到文件，会落到站点 404 页；
 * 404 页把原路径以 ?path= 回传到入口。本脚本在入口脚本执行前把它还原成真实路径，
 * 于是 history 路由照常工作——不改路由配置，也不改变正常访问时的 URL。
 *
 * 独立成文件而不是内联在 index.html：静态站 CSP 的 script-src 只允许 'self'，
 * 内联脚本会被浏览器拦截；本文件由 <head> 中的 <script src> 阻塞加载，执行时机与原来一致。
 */
;(function () {
  var base = document.documentElement.dataset.demoBase
  if (!base) return
  var url = new URL(window.location.href)
  var deep = url.searchParams.get('path')
  if (!deep) return
  var normalizedBase = base.replace(/\/+$/, '')
  if (deep.indexOf(normalizedBase) !== 0) return
  var rest = deep.slice(normalizedBase.length).replace(/^\/+/, '')
  url.searchParams.delete('path')
  var search = url.searchParams.toString()
  window.history.replaceState(
    null,
    '',
    normalizedBase + '/' + rest + (search ? '?' + search : '') + url.hash,
  )
})()
