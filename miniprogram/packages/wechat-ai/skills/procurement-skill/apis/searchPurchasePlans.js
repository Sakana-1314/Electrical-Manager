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
const { resolveProjectFilter } = require('../lib/project');

/** 申购计划查询：支持关键词、项目名称、紧急程度、类别与分字段筛选。 */
module.exports = defineApi({
  permission: 'purchase:read',
  label: '申购计划',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const project = await resolveProjectFilter(args.projectName);
    const urgency = text(args.urgency);
    const category = text(args.category);
    const name = text(args.name);
    const modelSpec = text(args.modelSpec);
    const materialCode = text(args.materialCode);
    const actualDemandPerson = text(args.actualDemandPerson);
    const demandDepartment = text(args.demandDepartment);
    const purchaseResponsible = text(args.purchaseResponsible);
    const subitemNo = text(args.subitemNo);
    const planDateFrom = optionalDate(args.planDateFrom, '计划开始日期');
    const planDateTo = optionalDate(args.planDateTo, '计划结束日期');
    const limit = limitOf(args.limit);

    const query = { page: 1, page_size: limit, project_id: project.projectId };
    if (keyword) query.keyword = keyword;
    if (urgency) query.urgency = urgency;
    if (category) query.category = category;
    if (name) query.name = name;
    if (modelSpec) query.model_spec = modelSpec;
    if (materialCode) query.material_code = materialCode;
    if (actualDemandPerson) query.actual_demand_person = actualDemandPerson;
    if (demandDepartment) query.demand_department = demandDepartment;
    if (purchaseResponsible) query.purchase_responsible = purchaseResponsible;
    if (subitemNo) query.subitem_no = subitemNo;
    if (planDateFrom) query.plan_date_from = planDateFrom;
    if (planDateTo) query.plan_date_to = planDateTo;

    const page = await request({ url: '/procurement/plans', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      id: item.id,
      projectId: item.project_id,
      name: present(item.name),
      modelSpec: present(item.model_spec),
      materialCode: present(item.material_code),
      category: present(item.category),
      urgency: present(item.urgency),
      plannedQty: item.planned_qty === undefined || item.planned_qty === null ? '' : String(item.planned_qty),
      unitName: present(item.unit_name),
      actualDemandPerson: present(item.actual_demand_person),
      demandDepartment: present(item.demand_department),
      purchaseResponsible: present(item.purchase_responsible),
      subitemNo: present(item.subitem_no),
      planDate: present(item.plan_date),
      status: present(item.status),
      pagePath: pagePath(PAGES.PURCHASE_PLAN_DETAIL, {
        id: item.id,
        project_id: item.project_id,
      }),
    }));
    const total = Number((page && page.total) || 0);
    const scope = project.projectName ? `（项目：${project.projectName}）` : '（全部项目）';
    const summary = items.length
      ? `在申购计划中查到 ${total} 条符合条件的记录${scope}，已返回前 ${items.length} 条。请向用户展示计划摘要；如需查看全部结果，可引导用户点击卡片进入申购计划列表（已带入筛选）。`
      : `没有查到符合条件的申购计划${scope}。可以放宽关键词或筛选条件后重试，或点击卡片进入申购计划列表查看全部；不要用相同条件重复调用。`;
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: {
        project: project.projectId,
        keyword,
        urgency,
        category,
        actualDemandPerson,
        purchaseResponsible,
        demandDepartment,
        subitemNo,
        name,
        modelSpec,
        materialCode,
        planDateFrom,
        planDateTo,
      },
    });
  },
});
