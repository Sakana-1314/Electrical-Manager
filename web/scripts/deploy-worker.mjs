#!/usr/bin/env node
import { cpSync, existsSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

/**
 * 构建并部署网页端到 Cloudflare Workers（Workers Static Assets）。
 *
 * 用法：
 *   node scripts/deploy-worker.mjs --prepare-only   # 只构建并准备 dist/_headers（CI 的 PR 校验）
 *   node scripts/deploy-worker.mjs                  # 构建后执行 wrangler deploy
 *
 * 构建时注入的生产后端地址默认 https://electrical.797966.xyz（与线上一致），
 * 需要覆盖时设置 VITE_API_BASE_URLS（或兼容旧变量 VITE_API_BASE_URL）。
 */

const webDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const prepareOnly = process.argv.includes('--prepare-only')
const isWindows = process.platform === 'win32'

// 与线上 Worker 构建保持一致：未显式指定时指向生产后端。
// 只设置默认值，不影响本地开发（npm run dev 不经过本脚本）。
const apiBaseUrls =
  process.env.VITE_API_BASE_URLS?.trim() ||
  process.env.VITE_API_BASE_URL?.trim() ||
  'https://electrical.797966.xyz'

const buildEnv = {
  ...process.env,
  VITE_API_BASE_URLS: apiBaseUrls,
}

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

console.log(`构建网页端（VITE_API_BASE_URLS=${apiBaseUrls}）`)
run(isWindows ? 'npm.cmd' : 'npm', ['run', 'build'], {
  env: buildEnv,
  shell: isWindows,
})

const distDir = path.join(webDir, 'dist')
if (!existsSync(path.join(distDir, 'index.html'))) {
  console.error('构建产物缺少 dist/index.html，无法部署到 Cloudflare Workers')
  process.exit(1)
}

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
