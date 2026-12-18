/**
 * 页面接力目标页（与 app.json 注册路径一致，不带开头斜杠）。
 * 列表 / 详情页 onLoad 已支持这些页面参数（分享筛选参数、id / uuid / line_id / project_id）。
 */
module.exports = {
  HOME: 'pages/home/home',
  BIND: 'pages/bind/bind',
  INVENTORY: 'packages/warehouse/pages/inventory/inventory',
  MATERIAL_DETAIL: 'packages/warehouse/pages/material-detail/material-detail',
  HUAXING_INVENTORY: 'packages/warehouse/pages/huaxing-inventory/huaxing-inventory',
  HUAXING_DETAIL: 'packages/warehouse/pages/huaxing-inventory-detail/huaxing-inventory-detail',
  RECORDS: 'packages/warehouse/pages/records/records',
  PURCHASE_PLANS: 'packages/procurement/pages/purchase-plans/purchase-plans',
  PURCHASE_PLAN_DETAIL: 'packages/procurement/pages/purchase-plan-detail/purchase-plan-detail',
  PURCHASE_RECORDS: 'packages/procurement/pages/purchase-records/purchase-records',
  PURCHASE_RECORD_DETAIL: 'packages/procurement/pages/purchase-record-detail/purchase-record-detail',
  MATERIAL_CODES: 'packages/procurement/pages/material-codes/material-codes',
  MATERIAL_CODE_DETAIL: 'packages/procurement/pages/material-code-detail/material-code-detail',
  LEDGER: 'packages/ledger/pages/ledger/ledger',
  LEDGER_DETAIL: 'packages/ledger/pages/ledger-detail/ledger-detail',
  HAZARDS: 'packages/hazard/pages/hazards/hazards',
  HAZARD_DETAIL: 'packages/hazard/pages/hazard-detail/hazard-detail',
  WORK_TASKS: 'packages/work/pages/work-tasks/work-tasks',
  WORK_TASK_DETAIL: 'packages/work/pages/work-task-detail/work-task-detail',
  REPAIR_REPORT: 'packages/repair/pages/repair-report/repair-report',
  REPAIR_ACCEPT: 'packages/repair/pages/repair-accept/repair-accept',
  REPAIR_STATS: 'packages/repair/pages/repair-stats/repair-stats',
  REPAIR_DETAIL: 'packages/repair/pages/repair-detail/repair-detail',
};
