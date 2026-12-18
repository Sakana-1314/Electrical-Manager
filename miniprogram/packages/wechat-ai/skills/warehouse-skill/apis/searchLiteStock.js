const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { limitOf, present, text, truncate } = require('../../../shared/format');

/**
 * 二级库 Lite（Excel 导入只读台账）库存查询：仅按关键词搜索。
 * Lite 没有物资详情页，条目的 pagePath 指向带关键词的库存列表页（source=lite）。
 */
module.exports = defineApi({
  permission: 'lite:read',
  label: '二级库 Lite 库存',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const limit = limitOf(args.limit);
    const query = { page: 1, page_size: limit };
    if (keyword) query.keyword = keyword;

    const page = await request({ url: '/warehouse/lite-inventory', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      id: item.id,
      name: present(item.name),
      modelSpec: present(item.model_spec),
      unitName: present(item.unit_name),
      quantity: item.quantity === undefined || item.quantity === null ? '' : String(item.quantity),
      remark: truncate(item.remark, 120),
      pagePath: pagePath(PAGES.INVENTORY, { source: 'lite', keyword: present(item.name) }),
    }));
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `在二级库 Lite 库存中查到 ${total} 条符合条件的记录，已返回前 ${items.length} 条。请向用户展示库存明细；如需查看全部结果，可引导用户点击卡片进入库存页（已带入关键词）。`
      : '没有查到符合条件的二级库 Lite 库存。可以换一个关键词后重试，或点击卡片进入库存页查看全部；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: { source: 'lite', keyword },
    });
  },
});
