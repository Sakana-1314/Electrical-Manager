const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { optionalId, present, requireId, truncate } = require('../../../shared/format');

/** 申购计划详情：id 必须来自 searchPurchasePlans 的真实返回。 */
module.exports = defineApi({
  permission: 'purchase:read',
  label: '申购计划',
  async run(args = {}) {
    const id = requireId(args.id, '申购计划 id');
    const projectId = optionalId(args.projectId, '项目 id');
    const item = await request({
      url: `/procurement/plans/${id}`,
      data: projectId ? { project_id: projectId } : undefined,
    });
    const itemProjectId = Number(item.project_id) || projectId;
    const name = present(item.name);
    const detailPath = pagePath(PAGES.PURCHASE_PLAN_DETAIL, {
      id: item.id || id,
      project_id: itemProjectId || undefined,
    });
    const structuredContent = {
      id: item.id,
      projectId: item.project_id,
      name,
      modelSpec: present(item.model_spec),
      materialCode: present(item.material_code),
      category: present(item.category),
      urgency: present(item.urgency),
      plannedQty: item.planned_qty === undefined || item.planned_qty === null ? '' : String(item.planned_qty),
      unitName: present(item.unit_name),
      usage: truncate(item.usage, 200),
      actualDemandPerson: present(item.actual_demand_person),
      demandDepartment: present(item.demand_department),
      purchaseResponsible: present(item.purchase_responsible),
      subitemNo: present(item.subitem_no),
      planDate: present(item.plan_date),
      status: present(item.status),
      remark: truncate(item.remark, 200),
      imagesCount: (item.images || []).length,
      detailPath,
    };
    const summary = name
      ? `已查到申购计划「${name}」的详情（项目 ID：${item.project_id}，状态：${present(item.status) || '未知'}，计划数量：${item.planned_qty} ${present(item.unit_name) || ''}）。请向用户展示摘要；点击卡片可查看完整详情与图片。`
      : '已查到该申购计划的详情，请向用户展示摘要；点击卡片可查看完整详情与图片。';
    return successReply({
      text: summary,
      structuredContent,
      handoffQuery: { id: item.id || id, project_id: itemProjectId || undefined },
    });
  },
});
