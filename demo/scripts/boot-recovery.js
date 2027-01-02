/*
 * 首屏资源加载失败自愈（必须在入口模块之前加载）。
 *
 * 静态托管（EdgeOne Pages 等）对找不到的路径会回退返回 index.html（200 text/html）。
 * 发版后旧页面 / 旧 index.html 引用已被替换的哈希代码块时，浏览器会把 HTML 当成
 * 模块脚本加载并报「Expected a JavaScript-or-Wasm module script ... MIME type of "text/html"」，
 * 此时入口模块根本没执行，main.ts 里的 staleChunk 自愈还没来得及安装。
 *
 * 这里在入口模块之前捕获同源代码块（/yangrucheng-assets/）的加载错误与模块加载类 Promise 拒绝，
 * 带时间闸门（与 utils/staleChunk.ts 共用 stale_chunk_reload_at）整页刷新一次拿最新 index.html；
 * 若短时间内再次失败（例如托管侧还没更新完），则把启动占位改成手动刷新入口，避免无限重载。
 */
;(function () {
  var GUARD_KEY = 'stale_chunk_reload_at'
  var GUARD_MS = 15000
  var recovering = false

  function isAppAsset(url) {
    if (!url) return false
    try {
      var parsed = new URL(url, window.location.href)
      if (parsed.origin !== window.location.origin) return false
      return parsed.pathname.indexOf('/yangrucheng-assets/') !== -1
    } catch {
      return false
    }
  }

  function failedAssetUrl(target) {
    if (!target || !target.tagName) return ''
    var tag = target.tagName.toUpperCase()
    if (tag === 'SCRIPT') return target.src || ''
    if (tag === 'LINK') {
      var rel = (target.rel || '').toLowerCase()
      if (rel === 'modulepreload' || rel === 'stylesheet' || rel === 'preload') {
        return target.href || ''
      }
    }
    return ''
  }

  function gateOpen() {
    try {
      var last = Number(sessionStorage.getItem(GUARD_KEY) || 0)
      if (last > 0 && Date.now() - last < GUARD_MS) return false
      sessionStorage.setItem(GUARD_KEY, String(Date.now()))
      return true
    } catch {
      return true
    }
  }

  function whenReady(fn) {
    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', fn, { once: true })
    } else {
      fn()
    }
  }

  function showManualReload() {
    whenReady(function () {
      var splash = document.querySelector('.boot-splash')
      if (!splash || splash.querySelector('.boot-splash__retry')) return
      var text = splash.querySelector('span')
      if (text) text.textContent = '页面已更新，请刷新后重试'
      var button = document.createElement('button')
      button.type = 'button'
      button.className = 'boot-splash__retry'
      button.textContent = '刷新页面'
      button.style.cssText =
        'padding:8px 20px;border:0;border-radius:8px;background:#3f63d8;color:#fff;font:inherit;cursor:pointer;'
      button.addEventListener('click', function () {
        try {
          sessionStorage.removeItem(GUARD_KEY)
        } catch {
          // 存储不可用时直接刷新即可
        }
        window.location.reload()
      })
      splash.appendChild(button)
    })
  }

  function recover() {
    if (recovering) return
    recovering = true
    if (!gateOpen()) {
      showManualReload()
      return
    }
    window.location.reload()
  }

  window.addEventListener(
    'error',
    function (event) {
      if (isAppAsset(failedAssetUrl(event && event.target))) recover()
    },
    true,
  )

  window.addEventListener('unhandledrejection', function (event) {
    var reason = event && event.reason
    var message =
      typeof reason === 'string'
        ? reason
        : reason && typeof reason.message === 'string'
          ? reason.message
          : ''
    if (
      /Failed to load module script|Expected a JavaScript-or-Wasm module script|Failed to fetch dynamically imported module|error loading dynamically imported module|Importing a module script failed|Unable to preload CSS/i.test(
        message,
      )
    ) {
      recover()
    }
  })
})()
