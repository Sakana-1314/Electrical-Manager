const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { present, requireId, truncate } = require('../../../shared/format');

/** 台账详情：id 必须来自 searchLedgerItems 的真实返回。 */
module.exports = defineApi({
  permission: 'ledger:read',
  label: '台账记录',
  async run(args = {}) {
    const id = requireId(args.id, '台账 id');
    const item = await request({ url: `/ledger/items/${id}` });
    const detailPath = pagePath(PAGES.LEDGER_DETAIL, { id: item.id || id });
    const structuredContent = {
      id: item.id,
      name: present(item.name),
      modelSpec: present(item.model_spec),
      subitemNo: present(item.subitem_no),
      quantity: item.quantity,
      unitName: present(item.unit_name),
      usage: truncate(item.usage, 300),
      remark: truncate(item.remark, 300),
      tags: (item.tags || []).map((ref) => present(ref.name) || present(ref.path)).filter(Boolean),
      imagesCount: (item.images || []).length,
      detailPath,
    };
    const name = present(item.name);
    const summary = name
      ? `已查到台账「${name}」的详情（型号规格：${present(item.model_spec) || '未填写'}，数量：${item.quantity} ${present(item.unit_name) || ''}）。请向用户展示摘要；点击卡片可查看完整台账详情与图片。`
      : '已查到该台账记录的详情，请向用户展示摘要；点击卡片可查看完整台账详情与图片。';
    return successReply({
      text: summary,
      structuredContent,
      handoffQuery: { id: item.id || id },
    });
  },
});
