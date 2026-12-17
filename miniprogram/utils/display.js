/**
 * 展示值清洗：把空串与明显的占位符（单一的连字符 / 反斜杠等）当作空值。
 *
 * 详情卡片统一「字段为空时留空」：接口或历史数据里的 `-`、`\`、`/`、`—`
 * 等单一占位符不应显示成真实字段值，也不应获得下划线复制。
 */
const PLACEHOLDER_VALUES = ['\\', '/', '-', '—', '–', '－'];

/** 去掉首尾空白；空串或单一占位符返回空串。 */
function present(value) {
  const text = String(value ?? '').trim();
  return text && !PLACEHOLDER_VALUES.includes(text) ? text : '';
}

/** 对象顶层字符串字段统一清洗占位符（不动数字 / 布尔 / 数组 / 嵌套对象）。 */
function cleanStringFields(target) {
  const out = { ...(target || {}) };
  Object.keys(out).forEach((key) => {
    if (typeof out[key] === 'string') out[key] = present(out[key]);
  });
  return out;
}

module.exports = { PLACEHOLDER_VALUES, cleanStringFields, present };
