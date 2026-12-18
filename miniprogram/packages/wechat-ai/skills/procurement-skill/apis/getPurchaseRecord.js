const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { optionalId, present, requireId, truncate } = require('../../../shared/format');

/** 申购记录详情：lineId 必须来自 searchPurchaseRecords 的真实返回。 */
module.exports = defineApi({
  permission: 'purchase:read',
  label: '申购记录',
  async run(args = {}) {
    const lineId = requireId(args.lineId !== undefined ? args.lineId : args.line_id, '申购记录 line_id');
    const projectId = optionalId(args.projectId, '项目 id');
    const item = await request({
      url: `/procurement/records/${lineId}`,
      data: projectId ? { project_id: projectId } : undefined,
    });
    const itemProjectId = Number(item.project_id) || projectId;
    const materialName = present(item.material_name);
    const detailPath = pagePath(PAGES.PURCHASE_RECORD_DETAIL, {
      line_id: item.line_id || lineId,
      project_id: itemProjectId || undefined,
    });
    const structuredContent = {
      lineId: item.line_id,
      projectId: item.project_id,
      materialName,
      modelSpec: present(item.model_spec),
      materialCode: present(item.material_code),
      category: present(item.category),
      status: present(item.status),
      purchaseQty: item.purchase_qty === undefined || item.purchase_qty === null ? '' : String(item.purchase_qty),
      unitName: present(item.unit_name),
      actualDemandPerson: present(item.actual_demand_person),
      purchaseResponsible: present(item.purchase_responsible),
      salesperson: present(item.salesperson),
      subitemNo: present(item.subitem_no),
      traceNo: present(item.trace_no),
      purchaseOrderNo: present(item.purchase_order_no),
      contractNo: present(item.contract_no),
      vesselNo: present(item.vessel_no),
      consolidationDate: present(item.consolidation_date),
      consolidationPort: present(item.consolidation_port),
      sailingDate: present(item.sailing_date),
      contractSignDate: present(item.contract_sign_date),
      planDate: present(item.plan_date),
      purchaseDate: present(item.purchase_date),
      usage: truncate(item.usage, 200),
      planRemark: truncate(item.plan_remark, 160),
      recordRemark: truncate(item.record_remark, 160),
      imagesCount: (item.images || []).length,
      detailPath,
    };
    const summary = materialName
      ? `已查到申购记录「${materialName}」的详情（状态：${present(item.status) || '未知'}，采购数量：${item.purchase_qty} ${present(item.unit_name) || ''}）。请向用户展示摘要；点击卡片可查看完整详情与图片。`
      : '已查到该申购记录的详情，请向用户展示摘要；点击卡片可查看完整详情与图片。';
    return successReply({
      text: summary,
      structuredContent,
      handoffQuery: { line_id: item.line_id || lineId, project_id: itemProjectId || undefined },
    });
  },
});
