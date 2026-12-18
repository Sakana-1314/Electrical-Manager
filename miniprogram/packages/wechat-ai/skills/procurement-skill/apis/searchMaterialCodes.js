const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { limitOf, present, text } = require('../../../shared/format');

/** 物料编码库查询（全局数据，不带项目筛选）：按关键词 / 名称 / 型号规格 / 物料编码。 */
module.exports = defineApi({
  permission: 'purchase:read',
  label: '物料编码库',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const name = text(args.name);
    const modelSpec = text(args.modelSpec);
    const materialCode = text(args.materialCode);
    const limit = limitOf(args.limit);
    const query = { page: 1, page_size: limit };
    if (keyword) query.keyword = keyword;
    if (name) query.name = name;
    if (modelSpec) query.model_spec = modelSpec;
    if (materialCode) query.material_code = materialCode;

    const page = await request({ url: '/procurement/material-codes', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      id: item.id,
      materialCode: present(item.material_code),
      name: present(item.name),
      modelSpec: present(item.model_spec),
      unitName: present(item.unit_name),
      unitPrice: item.unit_price === undefined || item.unit_price === null ? '' : String(item.unit_price),
      pagePath: pagePath(PAGES.MATERIAL_CODE_DETAIL, { id: item.id }),
    }));
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `在物料编码库中查到 ${total} 条符合条件的记录，已返回前 ${items.length} 条。请向用户展示编码、名称、型号规格与单价；如需查看全部结果，可引导用户点击卡片进入物料编码列表（已带入筛选）。`
      : '没有查到符合条件的物料编码。可以换用物料名称、型号规格或编码片段后重试，或点击卡片进入物料编码列表查看；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: { keyword, name, modelSpec, materialCode },
    });
  },
});
