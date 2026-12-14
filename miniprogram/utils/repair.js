/**
 * 检修作业（报修 → 接单 → 完成 → 验收）：状态配色、日期时间拆分 / 合并与列表卡派生字段。
 *
 * 与网页端 `web/src/utils/repair.ts` 同一套口径：状态值直接使用接口里的中文值，
 * 日期按本机时区展示，提交时用带时区的 ISO 字符串（后端按 UTC 落库、按上海时区统计自然月）。
 */
const { t } = require('./i18n');
const { imageUrl } = require('./inventory');
const { formatDateTime } = require('./time');

const STATUSES = ['待接单', '维修中', '待验收', '已关闭', '已取消'];

const STATUS_LABEL_KEYS = {
  待接单: 'repairStatusPending',
  维修中: 'repairStatusProcessing',
  待验收: 'repairStatusPendingAcceptance',
  已关闭: 'repairStatusClosed',
  已取消: 'repairStatusCancelled',
};

// 状态标签配色：待接单 / 待验收警示、维修中信息色、已关闭成功、已取消默认。
const STATUS_THEMES = {
  待接单: 'warning',
  维修中: 'primary',
  待验收: 'warning',
  已关闭: 'success',
  已取消: 'default',
};

const CHECK_DEFS = [
  { key: 'personnel_evacuated', labelKey: 'repairCheckPersonnelEvacuated' },
  { key: 'materials_checked', labelKey: 'repairCheckMaterials' },
  { key: 'temporary_facilities_removed', labelKey: 'repairCheckTemporaryFacilities' },
  { key: 'site_cleaned', labelKey: 'repairCheckSiteCleaned' },
  { key: 'trial_run', labelKey: 'repairCheckTrialRun' },
  { key: 'delivered', labelKey: 'repairCheckDelivered' },
];

function pad(value) {
  return String(value).padStart(2, '0');
}

function statusTheme(status) {
  return STATUS_THEMES[status] || 'default';
}

/** 状态值（接口中文）→ 当前语言的显示文案。 */
function statusLabel(status) {
  const key = STATUS_LABEL_KEYS[status];
  return key ? t(key) : status;
}

/** 日期展示：`YYYY-MM-DD` → `YYYY/MM/DD`（空值留空）。 */
function formatDate(value) {
  return String(value || '').replace(/-/g, '/');
}

/** ISO 时间 → 本机 `YYYY/MM/DD HH:mm`（空值留空）。 */
function formatDateTimeLabel(value) {
  return value ? formatDateTime(value) : '';
}

/** 当前本机日期与时间（报修 / 完成 / 验收时间默认值）。 */
function nowParts() {
  const now = new Date();
  return {
    date: `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`,
    time: `${pad(now.getHours())}:${pad(now.getMinutes())}`,
  };
}

/**
 * 日期 + 时间 → 带时区的 ISO 字符串（后端 jtype.UTCTime 可直接解析）。
 *
 * 用本机时区构造时间再 `toISOString()`，提交的是同一时刻；不带时区的裸字符串
 * 会被后端按 UTC 解释，东八区用户的报修时间会整体早 8 小时。
 */
function toIsoDateTime(date, time) {
  if (!date) return '';
  const [year, month, day] = String(date).split('-').map(Number);
  const [hour, minute] = String(time || '00:00').split(':').map(Number);
  const value = new Date(year, month - 1, day, hour || 0, minute || 0, 0, 0);
  if (Number.isNaN(value.getTime())) return '';
  return value.toISOString();
}

/** ISO 时间 → 本机 `{ date: 'YYYY-MM-DD', time: 'HH:mm' }`（编辑报修回填用）。 */
function splitIsoDateTime(value) {
  if (!value) return nowParts();
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return nowParts();
  return {
    date: `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`,
    time: `${pad(date.getHours())}:${pad(date.getMinutes())}`,
  };
}

function decorateImage(image) {
  return {
    ...image,
    preview_url: imageUrl(image.id, 192),
    original_url: imageUrl(image.id),
  };
}

/** 任务单读模型 → 列表卡 / 详情页展示字段（空字段留空，由模板决定是否渲染）。 */
function decorateRepair(item) {
  const checks = CHECK_DEFS.map((def) => ({
    key: def.key,
    label: t(def.labelKey),
    done: Boolean(item[def.key]),
  }));
  const done = checks.filter((check) => check.done).map((check) => check.label);
  return {
    ...item,
    status_theme: statusTheme(item.status),
    status_label: statusLabel(item.status),
    reported_label: formatDateTimeLabel(item.reported_at),
    reported_date_label: formatDate(String(item.reported_at || '').slice(0, 10)),
    accepted_label: formatDateTimeLabel(item.accepted_at),
    finished_label: formatDateTimeLabel(item.finished_at),
    verified_label: formatDateTimeLabel(item.verified_at),
    cancelled_label: formatDateTimeLabel(item.cancelled_at),
    report_images: (item.report_images || []).map(decorateImage),
    completion_images: (item.completion_images || []).map(decorateImage),
    checks,
    check_summary: done.join('、'),
    check_done_count: done.length,
    sub_item_label: [item.sub_item_no, item.sub_item_name].filter(Boolean).join(' / '),
    equipment_label: [item.equipment_no, item.equipment_name].filter(Boolean).join(' / '),
    leader_label: item.maintenance_leader_name || '',
    maintenance_department_label: item.maintenance_department || '',
    report_department_label: item.report_department || '',
    reporter_phone_label: item.reporter_phone || '',
    risk_control_label: item.risk_control || '',
    fault_phenomenon_label: item.fault_phenomenon || '',
    fault_cause_label: item.fault_cause || '',
    handling_method_label: item.handling_method || '',
    maintenance_result_label: item.maintenance_result || '',
    fault_category_label: item.fault_category || '',
    leader_signature_label: item.leader_signature || '',
    acceptance_result_label: item.acceptance_result || '',
    service_quality_label: item.service_quality || '',
    acceptor_signature_label: item.acceptor_signature || '',
    cancel_reason_label: item.cancel_reason || '',
    maintenance_workshop_label: item.maintenance_workshop || '',
    maintenance_participants_label: item.maintenance_participants || '',
    workshop_support_label: item.workshop_support || '',
    leader_phone_label: item.maintenance_leader_phone || '',
  };
}

module.exports = {
  CHECK_DEFS,
  STATUSES,
  STATUS_THEMES,
  decorateImage,
  decorateRepair,
  formatDate,
  formatDateTimeLabel,
  nowParts,
  splitIsoDateTime,
  statusLabel,
  statusTheme,
  toIsoDateTime,
};