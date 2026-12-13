import type { SelectOption } from 'naive-ui'
import type { Repair } from '@/api/generated'
import { toShanghaiDate } from '@/utils/time'

/** 任务单状态（接口值 = 中文）；DB 存枚举名，由后端转换。 */
export type RepairStatus = '待接单' | '维修中' | '待验收' | '已关闭' | '已取消'

export const repairStatuses: RepairStatus[] = ['待接单', '维修中', '待验收', '已关闭', '已取消']

export const repairStatusOptions: SelectOption[] = repairStatuses.map((status) => ({
  label: status,
  value: status,
}))

/** 状态标签配色：待接单警示、维修中信息色、待验收警告、已关闭成功、已取消默认。 */
export const repairStatusTypes: Record<
  RepairStatus,
  'default' | 'info' | 'warning' | 'success' | 'error'
> = {
  待接单: 'warning',
  维修中: 'info',
  待验收: 'warning',
  已关闭: 'success',
  已取消: 'default',
}

export function repairStatusType(
  status: string,
): 'default' | 'info' | 'warning' | 'success' | 'error' {
  return repairStatusTypes[status as RepairStatus] ?? 'default'
}

/** 状态过滤下拉：清空即不限（与全站筛选下拉一致，不放「全部」选项）。 */
export function repairStatusFilterOptions(): SelectOption[] {
  return repairStatusOptions
}

/** 列表筛选条件（日期范围为东八区日历日）。 */
export interface RepairFilters {
  status: RepairStatus | null
  organization_id: number | null
  keyword: string
  dateRange: [number, number] | null
}

export function initialRepairFilters(): RepairFilters {
  return { status: null, organization_id: null, keyword: '', dateRange: null }
}

/** 筛选条件 → 查询参数（空条件不出现）。 */
export function repairQuery(filters: RepairFilters): Record<string, string | number> {
  const query: Record<string, string | number> = {}
  if (filters.status) query.status = filters.status
  if (filters.organization_id) query.organization_id = filters.organization_id
  if (filters.keyword.trim()) query.keyword = filters.keyword.trim()
  if (filters.dateRange) {
    query.date_from = toShanghaiDate(filters.dateRange[0])
    query.date_to = toShanghaiDate(filters.dateRange[1])
  }
  return query
}

/** URL query → 筛选条件（手改 URL 的非法状态 / 日期就地忽略）。 */
export function repairFiltersFromQuery(query: Record<string, unknown>): RepairFilters {
  const filters = initialRepairFilters()
  const status = typeof query.status === 'string' ? query.status : ''
  if (repairStatuses.includes(status as RepairStatus)) filters.status = status as RepairStatus
  const organizationID = Number(query.organization_id)
  if (Number.isFinite(organizationID) && organizationID > 0)
    filters.organization_id = organizationID
  filters.keyword = typeof query.keyword === 'string' ? query.keyword : ''
  const from = typeof query.date_from === 'string' ? query.date_from : ''
  const to = typeof query.date_to === 'string' ? query.date_to : ''
  if (from && to) {
    const start = new Date(`${from}T00:00:00+08:00`).getTime()
    const end = new Date(`${to}T00:00:00+08:00`).getTime()
    if (Number.isFinite(start) && Number.isFinite(end)) filters.dateRange = [start, end]
  }
  return filters
}

/** 报修日期（YYYY/MM/DD，东八区）。 */
export function repairReportDate(value?: string): string {
  if (!value) return '—'
  return toShanghaiDate(new Date(value).getTime()).replace(/-/g, '/')
}

/** 报修时间（HH:mm:ss，东八区）。 */
export function repairReportTime(value?: string): string {
  if (!value) return '—'
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: 'Asia/Shanghai',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).formatToParts(new Date(value))
  const valueOf = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value || ''
  return `${valueOf('hour')}:${valueOf('minute')}:${valueOf('second')}`
}

/** 当前登录用户是否可以操作（查看 / 受理）这张单：本人或全局范围。 */
export function canAccessRepair(
  repair: Repair | null | undefined,
  userID: number | null | undefined,
  all: boolean,
): boolean {
  if (!repair) return false
  if (all) return true
  return Boolean(userID && repair.reporter_id === userID)
}

/** 报修人本人且在待接单：可编辑 / 撤销自己的报修。 */
export function canEditOwnRepair(
  repair: Repair | null | undefined,
  userID: number | null | undefined,
  canWrite: boolean,
): boolean {
  if (!repair || !canWrite) return false
  return repair.status === '待接单' && Boolean(userID && repair.reporter_id === userID)
}
