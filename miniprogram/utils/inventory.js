const { apiBaseUrl } = require('../config/api');
const { getLocale, t } = require('./i18n');
const { formatDateTime } = require('./time');

// 库存状态 → t-tag 主题色。全局已统一为蓝色分级（见 app.wxss 语义变量）：
// success=中浅蓝（正常）、warning=主蓝（低库存）、danger=深蓝（无库存）。
const stockStatusMeta = {
  normal: { labelKey: 'normalStock', theme: 'success' },
  out_of_stock: { labelKey: 'outOfStock', theme: 'danger' },
  low_stock: { labelKey: 'lowStock', theme: 'warning' },
};

/** 物资名称本地化：印尼语环境优先 name_id，其它环境在中文名后附别名（与旧接口口径一致）。 */
function localizeName(item) {
  const locale = String(getLocale() || '').toLowerCase();
  const name = item.name || '';
  const nameId = item.name_id;
  const alias = item.alias;
  if (locale.indexOf('id') === 0 || locale.indexOf('in') === 0) {
    return nameId ? nameId : name;
  }
  return alias ? `${name}（${alias}）` : name;
}

/**
 * 统一物资读模型 → 小程序展示 / 提交需要的字段。
 * - name：按当前语言本地化（名称 / 印尼语名称 / 别名）；
 * - minimum_qty：补库策略启用时的下限，供摘要卡展示；
 * - stock_status 由后端统一给出。
 */
function normalizeMaterial(item) {
  if (!item) return item;
  const policy = item.replenishment_policy;
  const minimumQty =
    item.minimum_qty !== undefined && item.minimum_qty !== null
      ? item.minimum_qty
      : policy && policy.enabled
        ? policy.minimum_qty
        : null;
  return { ...item, name: localizeName(item), minimum_qty: minimumQty };
}

/**
 * 库存读模型 → 列表卡展示字段。
 *
 * first_inbound_label 是二级库 Pro 卡片左上角的「首次入库时间」（后端 first_inbound_at）；
 * 没有入库流水时为空串，卡片顶栏该格不渲染。Lite 条目没有该字段，不受影响。
 */
function decorateStock(item) {
  const meta = stockStatusMeta[item.stock_status] || stockStatusMeta.normal;
  return {
    ...item,
    name: localizeName(item),
    stock_status_label: t(meta.labelKey),
    stock_status_theme: meta.theme,
    first_inbound_label: item.first_inbound_at ? formatDateTime(item.first_inbound_at) : '',
  };
}

/** 统一出入库流水 → 单行扁平展示结构（第一行明细；多行单据的记录页用 operationsToRows 展开）。 */
function flattenOperation(op) {
  const line = (op && op.lines && op.lines[0]) || {};
  return {
    ...op,
    operation_id: op && op.id,
    material_name: line.material_name || '',
    model_spec: line.model_spec || '',
    unit_name: line.unit_name || '',
    quantity: line.quantity,
    before_qty: line.before_qty,
    after_qty: line.after_qty,
    executed_by: (op && (op.mini_program_user_name || op.receiver_name)) || '',
  };
}

/** 分页的出入库流水 → 按行展平（记录页沿用「一行明细一张卡」的展示结构）。 */
function operationsToRows(page) {
  const items = [];
  for (const op of (page && page.items) || []) {
    (op.lines || [{}]).forEach((line, index) => {
      items.push({
        operation_id: op.id,
        row_key: `${op.id}-${index}`,
        operation_no: op.operation_no,
        operation_type: op.operation_type,
        source_type: op.source_type,
        is_reversed: op.is_reversed === true,
        reversal_of_id: op.reversal_of_id || null,
        material_name: line.material_name || '',
        model_spec: line.model_spec || '',
        unit_name: line.unit_name || '',
        quantity: line.quantity,
        before_qty: line.before_qty,
        after_qty: line.after_qty,
        occurred_at: op.occurred_at,
        business_reason: op.business_reason,
        receiver_unit: op.receiver_unit,
        receiver_name: op.receiver_name,
        subitem_no: op.subitem_no,
        executed_by: op.mini_program_user_name || op.receiver_name || '',
      });
    });
  }
  return { ...(page || {}), items };
}

function imageUrl(fileId, size) {
  const url = `${apiBaseUrl}/files/images/${fileId}`;
  return size ? `${url}?size=${size}` : url;
}

module.exports = {
  decorateStock,
  flattenOperation,
  imageUrl,
  localizeName,
  normalizeMaterial,
  operationsToRows,
};
