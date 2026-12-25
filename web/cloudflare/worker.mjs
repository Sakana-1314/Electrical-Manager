/**
 * Cloudflare Workers 入口脚本：仅处理需要回写到站点根目录的校验文件。
 *
 * 微信等平台的域名校验会请求任意前缀目录下的校验文件（如 /share/tSwWPSAZlo.txt），
 * 这里统一回写到根目录的 /tSwWPSAZlo.txt，仓库只需在 web/public/ 保留一份。
 * 其余请求不经过本脚本（wrangler.jsonc 的 assets.run_worker_first 只匹配该文件名），
 * 仍由 Workers Static Assets 直接返回。
 */
const REWRITE_FILES = ['/tSwWPSAZlo.txt']

export default {
  async fetch(request, env) {
    const url = new URL(request.url)
    for (const file of REWRITE_FILES) {
      if (url.pathname !== file && url.pathname.endsWith(file)) {
        return env.ASSETS.fetch(new Request(new URL(file, url), request))
      }
    }
    return env.ASSETS.fetch(request)
  },
}
