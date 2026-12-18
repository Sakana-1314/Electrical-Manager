const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { limitOf, present, text, truncate } = require('../../../shared/format');
const { resolveProjectFilter } = require('../lib/project');

/** 申购记录查询：支持关键词、项目名称、状态、类别、业务员与分字段筛选。 */
module.exports = defineApi({
  permission: 'purchase:read',
  label: '申购记录',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const project = await resolveProjectFilter(args.projectName);
    const status = text(args.status);
    const category = text(args.category);
    const salesperson = text(args.salesperson);
    const actualDemandPerson = text(args.actualDemandPerson);
    const purchaseResponsible = text(args.purchaseResponsible);
    const subitemNo = text(args.subitemNo);
    const name = text(args.name);
    const modelSpec = text(args.modelSpec);
    const materialCode = text(args.materialCode);
    const traceNo = text(args.traceNo);
    const purchaseOrderNo = text(args.purchaseOrderNo);
    const usage = text(args.usage);
    const limit = limitOf(args.limit);

    const query = { page: 1, page_size: limit, project_id: project.projectId };
    if (keyword) query.keyword = keyword;
    if (status) query.status = status;
    if (category) query.category = category;
    if (salesperson) query.salesperson = salesperson;
    if (actualDemandPerson) query.actual_demand_person = actualDemandPerson;
    if (purchaseResponsible) query.purchase_responsible = purchaseResponsible;
    if (subitemNo) query.subitem_no = subitemNo;
    if (name) query.name = name;
    if (modelSpec) query.model_spec = modelSpec;
    if (materialCode) query.material_code = materialCode;
    if (traceNo) query.trace_no = traceNo;
    if (purchaseOrderNo) query.purchase_order_no = purchaseOrderNo;
    if (usage) query.usage = usage;

    const page = await request({ url: '/procurement/records', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      lineId: item.line_id,
      projectId: item.project_id,
      materialName: present(item.material_name),
      modelSpec: present(item.model_spec),
      materialCode: present(item.material_code),
      category: present(item.category),
      status: present(item.status),
      purchaseQty: item.purchase_qty === undefined || item.purchase_qty === null ? '' : String(item.purchase_qty),
      unitName: present(item.unit_name),
      salesperson: present(item.salesperson),
      actualDemandPerson: present(item.actual_demand_person),
      purchaseResponsible: present(item.purchase_responsible),
      subitemNo: present(item.subitem_no),
      traceNo: present(item.trace_no),
      purchaseOrderNo: present(item.purchase_order_no),
      usage: truncate(item.usage, 120),
      planDate: present(item.plan_date),
      purchaseDate: present(item.purchase_date),
      pagePath: pagePath(PAGES.PURCHASE_RECORD_DETAIL, {
        line_id: item.line_id,
        project_id: item.project_id,
      }),
    }));
    const total = Number((page && page.total) || 0);
    const scope = project.projectName ? `（项目：${project.projectName}）` : '（全部项目）';
    const summary = items.length
      ? `在申购记录中查到 ${total} 条符合条件的记录${scope}，已返回前 ${items.length} 条。请向用户展示记录摘要；如需查看全部结果，可引导用户点击卡片进入申购记录列表（已带入筛选）。`
      : `没有查到符合条件的申购记录${scope}。可以放宽关键词或筛选条件后重试，或点击卡片进入申购记录列表查看全部；不要用相同条件重复调用。`;
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: {
        project: project.projectId,
        keyword,
        status,
        category,
        subitemNo,
        salesperson,
        actualDemandPerson,
        purchaseResponsible,
        name,
        modelSpec,
        materialCode,
        traceNo,
        purchaseOrderNo,
        usage,
      },
    });
  },
});
