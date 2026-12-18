const { SkillError } = require('./errors');

const PLACEHOLDER_VALUES = ['-', '\\', '/', '—', '–', '－'];

/** 转成去首尾空白的字符串；null / undefined → ''。 */
function text(value) {
  return value === undefined || value === null ? '' : String(value).trim();
}

/** 展示值清洗：空值与单一占位符视为无内容（与主包 utils/display 口径一致）。 */
function present(value) {
  const valueText = text(value);
  if (!valueText || PLACEHOLDER_VALUES.indexOf(valueText) !== -1) return '';
  return valueText;
}

/** 截断长文本，避免大段描述进入模型上下文与 200KB 返回上限。 */
function truncate(value, max = 160) {
  const valueText = text(value);
  if (!valueText) return '';
  const limit = Math.max(1, Number(max) || 160);
  return valueText.length > limit ? `${valueText.slice(0, limit - 1)}…` : valueText;
}

function optionalNumber(value) {
  if (value === undefined || value === null || value === '') return null;
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

/** 必填正整数 ID；AI 可能传字符串或误传自然语言，无法解析时给出可执行指引。 */
function requireId(value, label) {
  const number = Number(value);
  if (!Number.isInteger(number) || number <= 0) {
    throw new SkillError(
      `缺少有效的${label}。请先调用对应的搜索接口取得真实 ID 后再查询，不要用示例值或自行猜测；如果用户没有提供编号，请先询问或先搜索。`,
      { code: 'INVALID_ARGUMENT' },
    );
  }
  return number;
}

/** 可选正整数 ID：未提供返回 0。 */
function optionalId(value, label) {
  if (value === undefined || value === null || text(value) === '') return 0;
  return requireId(value, label);
}

/** 可选日期（YYYY-MM-DD）；格式不对时明确提示并阻止继续调用。 */
function optionalDate(value, label) {
  const valueText = text(value);
  if (!valueText) return '';
  if (!/^\d{4}-\d{2}-\d{2}$/.test(valueText)) {
    throw new SkillError(
      `${label}格式应为 YYYY-MM-DD（例如 2026-12-18）。请先向用户确认具体日期后再查询，不要重复使用当前参数。`,
      { code: 'INVALID_ARGUMENT' },
    );
  }
  return valueText;
}

/** 条数限制：默认 5，最大 20；避免一次返回过多记录。 */
function limitOf(value, defaultValue = 5, maxValue = 20) {
  const number = Number(value);
  if (value === undefined || value === null || value === '' || !Number.isFinite(number) || number <= 0) {
    return defaultValue;
  }
  return Math.min(maxValue, Math.max(1, Math.floor(number)));
}

/** 固定枚举校验：传了非法值时返回允许取值，避免后端返回 422 后模型反复重试。 */
function optionalEnum(value, allowed, label) {
  const valueText = text(value);
  if (!valueText) return '';
  if (allowed.indexOf(valueText) === -1) {
    throw new SkillError(
      `${label}只能是：${allowed.join('、')}。请向用户确认正确的取值后再查询，不要重复使用当前取值。`,
      { code: 'INVALID_ARGUMENT' },
    );
  }
  return valueText;
}

/** 可选数值范围参数（如库存数量区间）；非法值提示后终止。 */
function optionalQty(value, label) {
  if (value === undefined || value === null || text(value) === '') return '';
  const number = Number(value);
  if (!Number.isFinite(number) || number < 0) {
    throw new SkillError(`${label}应为不小于 0 的数字。请向用户确认后重试。`, { code: 'INVALID_ARGUMENT' });
  }
  return String(number);
}

/** 布尔参数：兼容 true / 'true' / '是'。 */
function boolValue(value) {
  if (value === true) return true;
  const valueText = text(value).toLowerCase();
  return valueText === 'true' || valueText === '1' || valueText === '是';
}

function todayString() {
  const now = new Date();
  const pad = (value) => String(value).padStart(2, '0');
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

/** 逾期判定：要求完成时间早于今天且未整改（今天到期不算逾期）。 */
function isOverdue(dueDate, status) {
  if (status === '已整改') return false;
  const due = text(dueDate);
  return !!due && due < todayString();
}

/** 标签串拆分（英文 / 中文逗号），去空白、去重保序。 */
function splitTags(value) {
  const out = [];
  const seen = {};
  String(value || '')
    .split(/[,，]/)
    .forEach((part) => {
      const tag = part.trim();
      if (!tag || seen[tag]) return;
      seen[tag] = true;
      out.push(tag);
    });
  return out;
}

/** 数组或逗号串 → 后端 tags 字段需要的英文逗号串。 */
function joinTags(value) {
  const parts = Array.isArray(value) ? value : String(value || '').split(/[,，]/);
  return splitTags(parts.join(',')).join(',');
}

function isDoneProgress(progress) {
  const number = Number(progress);
  return Number.isFinite(number) && Math.round(number) >= 100;
}

module.exports = {
  PLACEHOLDER_VALUES,
  boolValue,
  isDoneProgress,
  isOverdue,
  joinTags,
  limitOf,
  optionalDate,
  optionalEnum,
  optionalId,
  optionalNumber,
  optionalQty,
  present,
  requireId,
  splitTags,
  text,
  todayString,
  truncate,
};
