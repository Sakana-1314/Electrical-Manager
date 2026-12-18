const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const {
  limitOf,
  optionalDate,
  present,
  text,
} = require('../../../shared/format');

/**
 * 华星总库存查询：只读，按关键词 / 名称 / 型号规格 / 物料编码 / 申购部门 / 申购人 / 首次入库日期筛选。
 * 结果带华星库存详情页 pagePath，交接页为华星库存列表页（已带入筛选）。
 */
module.exports = defineApi({
  permission: 'huaxing:read',
  label: '华星总库存',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const name = text(args.name);
    const modelSpec = text(args.modelSpec);
    const materialCode = text(args.materialCode);
    const purchaseDepartment = text(args.purchaseDepartment);
    const purchaser = text(args.purchaser);
    const dateFrom = optionalDate(args.dateFrom, '开始日期');
    const dateTo = optionalDate(args.dateTo, '结束日期');
    const limit = limitOf(args.limit);
    const query = { page: 1, page_size: limit };
    if (keyword) query.keyword = keyword;
    if (name) query.name = name;
    if (modelSpec) query.model_spec = modelSpec;
    if (materialCode) query.material_code = materialCode;
    if (purchaseDepartment) query.purchase_department = purchaseDepartment;
    if (purchaser) query.purchaser = purchaser;
    if (dateFrom) query.date_from = dateFrom;
    if (dateTo) query.date_to = dateTo;

    const page = await request({ url: '/warehouse/huaxing-inventory', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      id: item.id,
      materialCode: present(item.material_code),
      name: present(item.name),
      modelSpec: present(item.model_spec),
      warehouse: present(item.warehouse),
      quantity: item.quantity === undefined || item.quantity === null ? '' : String(item.quantity),
      unitName: present(item.unit_name),
      purchaser: present(item.purchaser),
      purchaseDepartment: present(item.purchase_department),
      firstInboundDate: present(item.first_inbound_date),
      pagePath: pagePath(PAGES.HUAXING_DETAIL, { id: item.id }),
    }));
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `在华星总库存中查到 ${total} 条符合条件的记录，已返回前 ${items.length} 条。请向用户展示库存明细；如需查看全部结果，可引导用户点击卡片进入华星总库存页（已带入筛选）。`
      : '没有查到符合条件的华星总库存记录。可以放宽关键词或筛选条件后重试，或点击卡片进入华星总库存页查看全部；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: {
        keyword,
        name,
        modelSpec,
        materialCode,
        purchaseDepartment,
        purchaser,
        inboundFrom: dateFrom,
        inboundTo: dateTo,
      },
    });
  },
});
