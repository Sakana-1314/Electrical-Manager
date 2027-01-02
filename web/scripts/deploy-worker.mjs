#!/usr/bin/env node
import { cpSync, existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

/**
 * 构建并部署网页端到 Cloudflare Workers（Workers Static Assets）。
 *
 * 用法：
 *   node scripts/deploy-worker.mjs --prepare-only   # 构建并准备 dist（含运行时配置与 _headers）
 *   node scripts/deploy-worker.mjs --deploy-only    # 复用已有 dist（CI 预构建产物），写入配置后直接部署
 *   node scripts/deploy-worker.mjs                  # 构建后执行 wrangler deploy
 *
 * 后端地址通过 dist/scripts/app-config.js（window.__APP_CONFIG__.apiBaseUrls）在部署期注入，
 * 默认 https://electrical.797966.xyz（与线上一致），可用 VITE_API_BASE_URLS（或兼容旧变量
 * VITE_API_BASE_URL）覆盖。这样同一份构建产物也可直接用于 :web 镜像（默认走同源 /api/v1）。
 */

const webDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const prepareOnly = process.argv.includes('--prepare-only')
const deployOnly = process.argv.includes('--deploy-only')
const isWindows = process.platform === 'win32'

// 生产后端地址：未显式指定时指向线上后端。
const apiBaseUrls =
  process.env.VITE_API_BASE_URLS?.trim() ||
  process.env.VITE_API_BASE_URL?.trim() ||
  'https://electrical.797966.xyz'

// 账号密码登录的 Turnstile site key（公开值）：构建期注入，也支持部署期覆盖。
// 同一个 dist 会复用到 Workers 与 :web 镜像，所以统一写进运行时配置 app-config.js。
const turnstileSiteKey = process.env.VITE_TURNSTILE_SITE_KEY?.trim() || ''
const turnstileScriptUrl = process.env.VITE_TURNSTILE_SCRIPT_URL?.trim() || ''

function run(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: webDir,
    stdio: 'inherit',
    ...options,
  })
  if (result.error) {
    console.error(result.error)
    process.exit(1)
  }
  if (result.status !== 0) {
    process.exit(result.status ?? 1)
  }
}

if (!deployOnly) {
  console.log('构建网页端（同源 /api/v1 默认产物）')
  run(isWindows ? 'npm.cmd' : 'npm', ['run', 'build'], {
    env: process.env,
    shell: isWindows,
  })
}

const distDir = path.join(webDir, 'dist')
if (!existsSync(path.join(distDir, 'index.html'))) {
  console.error('构建产物缺少 dist/index.html，无法部署到 Cloudflare Workers')
  process.exit(1)
}

// 写入运行时配置：不重新构建就能切换同一份产物的后端地址与 Turnstile site key。
const configDir = path.join(distDir, 'scripts')
mkdirSync(configDir, { recursive: true })
const runtimeConfig = { apiBaseUrls }
if (turnstileSiteKey) runtimeConfig.turnstileSiteKey = turnstileSiteKey
if (turnstileScriptUrl) runtimeConfig.turnstileScriptUrl = turnstileScriptUrl
writeFileSync(
  path.join(configDir, 'app-config.js'),
  `window.__APP_CONFIG__ = ${JSON.stringify(runtimeConfig)};\n`,
  'utf8',
)
console.log(
  `已写入运行时配置 dist/scripts/app-config.js（apiBaseUrls=${apiBaseUrls}，turnstileSiteKey=${turnstileSiteKey || '未启用'}）`,
)

const headersSource = path.join(webDir, 'cloudflare', '_headers')
cpSync(headersSource, path.join(distDir, '_headers'))
console.log('已把 cloudflare/_headers 复制为 dist/_headers')

if (prepareOnly) {
  process.exit(0)
}

console.log('执行 wrangler deploy')
// 用 npx 运行最新版 wrangler，不写入 web 依赖，避免影响其它 CI 的 Node 20 任务。
run(isWindows ? 'npx.cmd' : 'npx', ['--yes', 'wrangler@latest', 'deploy'], {
  env: process.env,
  shell: isWindows,
})
