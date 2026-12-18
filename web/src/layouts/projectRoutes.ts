/**
 * 申购管理模块的路由判定：项目切换只在申购模块内部展示与操作。
 */
export const PROJECT_SCOPED_ROUTE_NAMES = [
  'purchase-materials',
  'purchase-plan-templates',
  'uncoded-materials',
  'material-code-library',
  'purchase-records',
] as const

/** 路由名是否属于申购管理模块（未知 / 非申购路由返回 false）。 */
export function isProjectScopedRoute(name: unknown): boolean {
  return (
    typeof name === 'string' && (PROJECT_SCOPED_ROUTE_NAMES as readonly string[]).includes(name)
  )
}
