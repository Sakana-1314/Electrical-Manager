// @vitest-environment node
/**
 * 「详情弹窗」的接线守卫。
 *
 * 详情页已全部改为列表页表单表面（物资档案 / 操作记录 / 申购计划 / 申购记录），统一以居中弹窗打开，
 * 并且要求**点击遮罩 / 按 ESC 就能关闭**，同时有未保存修改时先二次确认。接线分成两层：
 *
 * 1) `FormSurface.vue` 负责表面本身：禁用 naive 的 `mask-closable` / `close-on-esc`（它们会直接改
 *    show、绕开确认），把遮罩 / ESC / × 分别 emit 给调用方，并带 `data-detail-modal` 标记；
 * 2) 4 个详情组件把 `@mask-click` / `@esc` / `@close` 都转发到 `useMaskCloseGuard` 的
 *    `requestClose`，且 `@close` 的处理函数返回 `false`（保留旧约定，防止以后退回 NModal 时静默失效）。
 *
 * 另外守住「不再有详情页」：视图与组件里不应再出现 4 个详情路由名或硬编码详情路径。
 * 纯读文件，因此用 node 环境（与 mobileDialog.spec.ts 同一思路）。
 */
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const WEB_ROOT = process.cwd()
const ROUTER_PATH = `${WEB_ROOT}/src/router/index.ts`

/** 详情弹窗在模板上的统一标记（只出现在 FormSurface 里）。 */
const MARKER = 'data-detail-modal'

/** 全部详情弹窗（相对 `web/src` 的路径）。 */
const DETAIL_MODAL_FILES = [
  'components/LedgerItemDetailModal.vue', // 台账详情（台账浏览页弹窗）
  'components/StockMaterialFormModal.vue', // 二级库物资详情
  'components/OperationDetailModal.vue', // 出入库流水详情
  'components/PurchaseRecordDetailModal.vue', // 申购记录详情
  'components/PurchasePlanDetailModal.vue', // 申购计划详情
]

/** 已移除的详情路由名与硬编码详情路径。 */
const REMOVED_DETAIL_ROUTES = [
  'stock-material-detail',
  'operation-detail',
  'purchase-material-detail',
  'purchase-record-detail',
]
const REMOVED_DETAIL_PATHS = [
  '/warehouse/materials/',
  '/warehouse/operations/',
  '/procurement/materials/',
  '/procurement/records/',
]

/**
 * 去掉注释后再扫描：视图里有「原 /warehouse/materials/:id 详情页」这类说明性注释，
 * 它们不是导航代码，不该被判为「仍引用详情路径」。
 */
function stripComments(source: string): string {
  return source.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '')
}

function vueFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const path = `${dir}/${entry}`
    if (statSync(path).isDirectory()) return vueFiles(path)
    return path.endsWith('.vue') ? [path] : []
  })
}

const files = [...vueFiles(`${WEB_ROOT}/src/views`), ...vueFiles(`${WEB_ROOT}/src/components`)].map(
  (path) => ({ path, source: stripComments(readFileSync(path, 'utf8')) }),
)

const formSurface = files.find((file) => file.path.endsWith('/src/components/FormSurface.vue'))

describe('详情弹窗的关闭接线', () => {
  it('FormSurface 统一禁用 naive 的遮罩 / ESC 关闭，并带详情标记', () => {
    expect(formSurface, '未找到 FormSurface.vue').toBeDefined()
    expect(formSurface!.source).toContain(MARKER)
    expect(formSurface!.source).toContain(':mask-closable="false"')
    expect(formSurface!.source).toContain(':close-on-esc="false"')
    // 遮罩 / ESC / × 三条路径交给调用方决定是否关闭。
    expect(formSurface!.source).toContain(`@mask-click="emit('mask-click')"`)
    // ESC 由 handleEsc 接：先判断有没有被图片预览 / 下拉面板等上层消费，再决定是否 emit
    expect(formSurface!.source).toContain(`@esc="handleEsc"`)
    expect(formSurface!.source).toContain(`isEscapeHandledByInnerLayer()`)
    expect(formSurface!.source).toContain(`@update:show="emit('update:show', $event)"`)
  })

  it('已知的详情弹窗都改用 FormSurface，且带 detail 标记', () => {
    for (const relative of DETAIL_MODAL_FILES) {
      const file = files.find((item) => item.path.endsWith(`/src/${relative}`))
      expect(file, `未找到详情弹窗 ${relative}`).toBeDefined()
      expect(file!.source, `${relative} 未使用 FormSurface`).toContain('<FormSurface')
      expect(file!.source, `${relative} 缺少 detail 标记`).toMatch(/^ {4}detail$/m)
    }
  })

  it('点遮罩、按 ESC、点 × 三条路径都转发给 requestClose', () => {
    for (const relative of DETAIL_MODAL_FILES) {
      const file = files.find((item) => item.path.endsWith(`/src/${relative}`))
      expect(file, `未找到详情弹窗 ${relative}`).toBeDefined()
      expect(file!.source, relative).toContain('@mask-click="requestClose')
      expect(file!.source, relative).toContain('@esc="requestClose')
      // 关闭按钮走 @close，且处理函数要能返回 false 才能拦住「继续编辑」
      expect(file!.source, relative).toMatch(/@close="handleCloseClick"/)
      expect(file!.source, relative).toMatch(/function handleCloseClick\(\): false/)
    }
  })

  it('不再引用已移除的详情路由名与硬编码详情路径', () => {
    for (const file of files) {
      for (const route of REMOVED_DETAIL_ROUTES) {
        expect(file.source, `${file.path} 仍引用详情路由 ${route}`).not.toContain(route)
      }
      for (const path of REMOVED_DETAIL_PATHS) {
        expect(file.source, `${file.path} 仍引用详情路径 ${path}`).not.toContain(path)
      }
    }
  })

  it('路由表不再保留旧详情路径或详情页组件', () => {
    const router = readFileSync(ROUTER_PATH, 'utf8')
    for (const name of REMOVED_DETAIL_ROUTES) {
      expect(router, `router 仍定义详情路由 ${name}`).not.toContain(name)
    }
    for (const path of [
      'warehouse/materials/:id',
      'warehouse/operations/:id',
      'procurement/materials/:id',
      'procurement/records/:id',
    ]) {
      expect(router, `router 仍保留旧详情路径 ${path}`).not.toContain(path)
    }
    expect(router).not.toContain('DetailView.vue')
  })
})
