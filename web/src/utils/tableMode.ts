/** 全局表格显示模式：表格模式（Excel 网格）/ 紧凑列表 / 舒适列表。 */
export const TABLE_MODE_OPTIONS = ['grid', 'compact', 'comfortable'] as const

export type TableMode = (typeof TABLE_MODE_OPTIONS)[number]

export const TABLE_MODE_LABELS: Record<TableMode, string> = {
  grid: '表格模式',
  compact: '紧凑列表',
  comfortable: '舒适列表',
}

/** 全局偏好键：所有列表共用同一个模式，不再按页面分别保存密度 / 视图。 */
export const TABLE_MODE_STORAGE_KEY = 'table.mode.v1'

export function isTableMode(value: unknown): value is TableMode {
  return typeof value === 'string' && (TABLE_MODE_OPTIONS as readonly string[]).includes(value)
}

export function readTableMode(): TableMode {
  try {
    const raw = localStorage.getItem(TABLE_MODE_STORAGE_KEY)
    if (isTableMode(raw)) return raw
  } catch {
    // 隐私模式 / 存储禁用时使用默认值
  }
  return 'comfortable'
}

export function writeTableMode(value: TableMode): TableMode {
  const next = isTableMode(value) ? value : 'comfortable'
  try {
    localStorage.setItem(TABLE_MODE_STORAGE_KEY, next)
  } catch {
    // 持久化失败只影响下次进入，当前渲染已生效
  }
  return next
}
