const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const {
  limitOf,
  optionalEnum,
  optionalQty,
  present,
  text,
} = require('../../../shared/format');

const STOCK_STATUSES = ['out_of_stock', 'low_stock'];

/**
 * 二级库 Pro 库存查询：按关键词/名称/型号规格/库存状态/库存数量范围查库存余额。
 * 结果带物资详情页 pagePath，交接页为本页库存列表（source=pro）。
 */
module.exports = defineApi({
  permission: 'warehouse:read',
  label: '二级库 Pro 库存',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const name = text(args.name);
    const modelSpec = text(args.modelSpec);
    const stockStatus = optionalEnum(args.stockStatus, STOCK_STATUSES, '库存状态');
    const minQty = optionalQty(args.minQty, '最小库存数量');
    const maxQty = optionalQty(args.maxQty, '最大库存数量');
    const limit = limitOf(args.limit);
    const query = { page: 1, page_size: limit };
    if (keyword) query.keyword = keyword;
    if (name) query.name = name;
    if (modelSpec) query.model_spec = modelSpec;
    if (stockStatus) query.stock_status = stockStatus;
    if (minQty !== '') query.min_qty = minQty;
    if (maxQty !== '') query.max_qty = maxQty;

    const page = await request({ url: '/warehouse/inventory/balances', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      stockMaterialId: item.stock_material_id,
      uuid: present(item.uuid),
      name: present(item.name),
      alias: present(item.alias),
      modelSpec: present(item.model_spec),
      unitName: present(item.unit_name),
      currentQty: item.current_qty === undefined || item.current_qty === null ? '' : String(item.current_qty),
      minimumQty: item.minimum_qty === undefined || item.minimum_qty === null ? '' : String(item.minimum_qty),
      stockStatus: present(item.stock_status),
      firstInboundAt: present(item.first_inbound_at),
      pagePath: pagePath(PAGES.MATERIAL_DETAIL, { uuid: item.uuid }),
    }));
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `在二级库 Pro 库存中查到 ${total} 条符合条件的记录，已返回前 ${items.length} 条。请向用户展示库存明细；如需查看全部结果，可引导用户点击卡片进入库存页（已带入当前筛选）。`
      : '没有查到符合条件的二级库 Pro 库存。可以放宽关键词或库存筛选条件后重试，或点击卡片进入库存页查看全部；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: {
        source: 'pro',
        keyword,
        name,
        modelSpec,
        stockStatus,
        stockQtyFrom: minQty,
        stockQtyTo: maxQty,
      },
    });
  },
});
