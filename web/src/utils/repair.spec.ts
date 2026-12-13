import { describe, expect, it } from 'vitest'
import type { Repair } from '@/api/generated'
import {
  canAccessRepair,
  canEditOwnRepair,
  initialRepairFilters,
  repairFiltersFromQuery,
  repairQuery,
  repairReportDate,
  repairReportTime,
} from './repair'

function repair(partial: Partial<Repair>): Repair {
  return {
    id: 1,
    order_no: '20260920135404',
    sub_item_no: null,
    sub_item_name: null,
    equipment_no: null,
    equipment_name: '还原炉电极加热系统',
    organization_id: 2,
    organization_name: '冶炼厂',
    reporter_id: 7,
    reporter_name: '张三',
    reporter_phone: null,
    report_department: null,
    reported_at: '2026-09-20T05:54:04+00:00',
    fault_description: '电极不受控制自动下落',
    risk_control: null,
    status: '待接单',
    maintenance_department: null,
    maintenance_workshop: null,
    maintenance_leader_id: null,
    maintenance_leader_name: null,
    maintenance_leader_phone: null,
    accepted_at: null,
    maintenance_participants: null,
    workshop_support: null,
    fault_phenomenon: null,
    fault_cause: null,
    handling_method: null,
    maintenance_result: null,
    fault_category: null,
    personnel_evacuated: false,
    materials_checked: false,
    temporary_facilities_removed: false,
    site_cleaned: false,
    trial_run: false,
    delivered: false,
    leader_signature: null,
    finished_at: null,
    acceptance_result: null,
    service_quality: null,
    acceptor_id: null,
    acceptor_signature: null,
    verified_at: null,
    cancel_reason: null,
    cancelled_at: null,
    report_images: [],
    completion_images: [],
    created_at: '2026-09-20T05:54:04+00:00',
    updated_at: '2026-09-20T05:54:04+00:00',
    version: 1,
    ...partial,
  }
}

describe('检修作业纯逻辑', () => {
  it('筛选条件与查询参数互转（空条件不出现）', () => {
    const filters = {
      status: '待接单' as const,
      organization_id: 2,
      keyword: ' 电极 ',
      dateRange: [
        new Date('2026-09-01T00:00:00+08:00').getTime(),
        new Date('2026-09-20T00:00:00+08:00').getTime(),
      ] as [number, number],
    }
    expect(repairQuery(filters)).toEqual({
      status: '待接单',
      organization_id: 2,
      keyword: '电极',
      date_from: '2026-09-01',
      date_to: '2026-09-20',
    })
    expect(repairQuery(initialRepairFilters())).toEqual({})
    const parsed = repairFiltersFromQuery({
      status: '待接单',
      organization_id: '2',
      keyword: '电极',
      date_from: '2026-09-01',
      date_to: '2026-09-20',
    })
    expect(parsed.status).toBe('待接单')
    expect(parsed.organization_id).toBe(2)
    expect(parsed.keyword).toBe('电极')
    expect(parsed.dateRange).not.toBeNull()
  })

  it('手改 URL 的非法状态 / 日期就地忽略', () => {
    const parsed = repairFiltersFromQuery({ status: '瞎写', date_from: '2026-09-01' })
    expect(parsed.status).toBeNull()
    expect(parsed.dateRange).toBeNull()
  })

  it('报修日期 / 时间按东八区拆分', () => {
    expect(repairReportDate('2026-09-20T05:54:04+00:00')).toBe('2026/09/20')
    expect(repairReportTime('2026-09-20T05:54:04+00:00')).toBe('13:54:04')
    expect(repairReportDate(undefined)).toBe('—')
  })

  it('本人 / 全局范围与「只能编辑自己待接单的单」判定', () => {
    const item = repair({})
    expect(canAccessRepair(item, 7, false)).toBe(true)
    expect(canAccessRepair(item, 8, false)).toBe(false)
    expect(canAccessRepair(item, 8, true)).toBe(true)
    expect(canEditOwnRepair(item, 7, true)).toBe(true)
    expect(canEditOwnRepair(item, 7, false)).toBe(false)
    expect(canEditOwnRepair(repair({ status: '维修中' }), 7, true)).toBe(false)
    expect(canEditOwnRepair(item, 8, true)).toBe(false)
  })
})
