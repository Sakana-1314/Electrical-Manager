const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { successReply } = require('../../../shared/result');
const { SkillError } = require('../../../shared/errors');
const {
  limitOf,
  optionalDate,
  present,
  text,
  truncate,
} = require('../../../shared/format');

const OPERATION_TYPES = ['INBOUND', 'OUTBOUND'];

/** 出入库流水查询（当前登录用户的操作记录，对应小程序记录页口径 mine=true）。 */
module.exports = defineApi({
  permission: 'warehouse:read',
  label: '出入库记录',
  async run(args = {}) {
    const operationType = text(args.operationType).toUpperCase();
    if (operationType && OPERATION_TYPES.indexOf(operationType) === -1) {
      throw new SkillError('出入库类型只能是：INBOUND（入库）或 OUTBOUND（出库）。请向用户确认后重试。', {
        code: 'INVALID_ARGUMENT',
      });
    }
    const materialName = text(args.materialName);
    const dateFrom = optionalDate(args.dateFrom, '开始日期');
    const dateTo = optionalDate(args.dateTo, '结束日期');
    const limit = limitOf(args.limit);
    const query = { page: 1, page_size: limit, mine: true };
    if (operationType) query.operation_type = operationType;
    if (materialName) query.material_name = materialName;
    // 后端按带时区的 ISO 时间解析；日期边界按北京时间当天 00:00:00 ~ 23:59:59 传入。
    if (dateFrom) query.start_at = `${dateFrom}T00:00:00+08:00`;
    if (dateTo) query.end_at = `${dateTo}T23:59:59+08:00`;

    const page = await request({ url: '/warehouse/inventory/operations', data: query });
    const items = [];
    ((page && page.items) || []).forEach((operation) => {
      (operation.lines || [{}]).forEach((line) => {
        if (items.length >= limit) return;
        items.push({
          operationId: operation.id,
          operationNo: present(operation.operation_no),
          operationType: present(operation.operation_type),
          materialName: present(line.material_name),
          modelSpec: present(line.model_spec),
          quantity: line.quantity === undefined || line.quantity === null ? '' : String(line.quantity),
          unitName: present(line.unit_name),
          beforeQty: line.before_qty === undefined || line.before_qty === null ? '' : String(line.before_qty),
          afterQty: line.after_qty === undefined || line.after_qty === null ? '' : String(line.after_qty),
          occurredAt: present(operation.occurred_at),
          businessReason: truncate(operation.business_reason, 160),
          receiverName: present(operation.receiver_name),
          receiverUnit: present(operation.receiver_unit),
          subitemNo: present(operation.subitem_no),
        });
      });
    });
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `查到当前用户的出入库流水（流水单共 ${total} 条），已返回前 ${items.length} 条明细。请向用户展示记录；如需查看全部，可引导用户点击卡片进入出入库记录页。`
      : '没有查到当前用户的出入库流水记录。可以放宽物料名称或出入库类型后重试，或点击卡片进入出入库记录页查看；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: {},
    });
  },
});
