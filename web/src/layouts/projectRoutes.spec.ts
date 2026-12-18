import { describe, expect, it } from 'vitest'
import { isProjectScopedRoute } from './projectRoutes'

describe('projectRoutes（项目切换仅在申购管理模块内）', () => {
  it('申购管理模块的列表页展示项目切换，智能体与全局页面不展示', () => {
    for (const name of [
      'purchase-materials',
      'purchase-plan-templates',
      'uncoded-materials',
      'material-code-library',
      'purchase-records',
    ]) {
      expect(isProjectScopedRoute(name), name).toBe(true)
    }
    for (const name of [
      undefined,
      null,
      '',
      'agents',
      'dashboard',
      'stock',
      'hazard-records',
      'ledger-items',
    ]) {
      expect(isProjectScopedRoute(name), String(name)).toBe(false)
    }
  })
})
