const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { present, text, truncate } = require('../../../shared/format');
const { SkillError } = require('../../../shared/errors');

/** 物资详情（二级库 Pro）：uuid 必须来自搜索接口真实返回。 */
module.exports = defineApi({
  permission: 'warehouse:read',
  label: '物资详情',
  async run(args = {}) {
    const uuid = text(args.uuid);
    if (!uuid) {
      throw new SkillError(
        '缺少物资 uuid。请先调用 searchWarehouseStock 搜索并取得结果中的 uuid 后再查询，不要自行编造或使用示例值。',
        { code: 'INVALID_ARGUMENT' },
      );
    }
    const item = await request({ url: `/warehouse/materials/by-uuid/${encodeURIComponent(uuid)}` });
    const policy = item.replenishment_policy || {};
    const minimumQty =
      item.minimum_qty !== undefined && item.minimum_qty !== null
        ? item.minimum_qty
        : policy.enabled
          ? policy.minimum_qty
          : null;
    const detailPath = pagePath(PAGES.MATERIAL_DETAIL, { uuid: item.uuid || uuid });
    const name = present(item.name);
    const structuredContent = {
      id: item.id,
      uuid: present(item.uuid) || uuid,
      name,
      alias: present(item.alias),
      modelSpec: present(item.model_spec),
      unitName: present(item.unit_name),
      currentQty: item.current_qty === undefined || item.current_qty === null ? '' : String(item.current_qty),
      minimumQty: minimumQty === null || minimumQty === undefined ? '' : String(minimumQty),
      stockStatus: present(item.stock_status),
      remark: truncate(item.remark, 200),
      hasOperationRecords: item.has_operation_records === true,
      imagesCount: (item.images || []).length,
      updatedAt: present(item.updated_at),
      detailPath,
    };
    const textBody = name
      ? `已查到物资「${name}」的详情（型号规格：${present(item.model_spec) || '未填写'}，当前库存：${item.current_qty} ${present(item.unit_name) || ''}，库存状态：${present(item.stock_status) || '未知'}）。请向用户展示摘要；点击卡片可查看完整物资详情与图片。`
      : '已查到该物资的详情，请向用户展示摘要；点击卡片可查看完整物资详情与图片。';
    return successReply({
      text: textBody,
      structuredContent,
      handoffQuery: { uuid: item.uuid || uuid },
    });
  },
});
