const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { present, requireId, truncate } = require('../../../shared/format');

/** 检修任务单详情：id 必须来自报修/接单队列搜索结果；不返回联系电话等隐私字段。 */
module.exports = defineApi({
  permission: 'repair:read',
  label: '检修任务单',
  async run(args = {}) {
    const id = requireId(args.id, '检修任务单 id');
    const item = await request({ url: `/repairs/${id}` });
    const detailPath = pagePath(PAGES.REPAIR_DETAIL, { id: item.id || id });
    const structuredContent = {
      id: item.id,
      orderNo: present(item.order_no),
      subItemNo: present(item.sub_item_no),
      subItemName: present(item.sub_item_name),
      equipmentNo: present(item.equipment_no),
      equipmentName: present(item.equipment_name),
      organizationName: present(item.organization_name),
      reporterName: present(item.reporter_name),
      reportDepartment: present(item.report_department),
      reportedAt: present(item.reported_at),
      faultDescription: truncate(item.fault_description, 400),
      riskControl: truncate(item.risk_control, 200),
      status: present(item.status),
      maintenanceDepartment: present(item.maintenance_department),
      maintenanceWorkshop: present(item.maintenance_workshop),
      acceptedAt: present(item.accepted_at),
      maintenanceParticipants: truncate(item.maintenance_participants, 200),
      workshopSupport: truncate(item.workshop_support, 160),
      faultPhenomenon: truncate(item.fault_phenomenon, 200),
      faultCause: truncate(item.fault_cause, 200),
      handlingMethod: truncate(item.handling_method, 300),
      maintenanceResult: truncate(item.maintenance_result, 200),
      faultCategory: present(item.fault_category),
      finishedAt: present(item.finished_at),
      acceptanceResult: truncate(item.acceptance_result, 160),
      serviceQuality: present(item.service_quality),
      verifiedAt: present(item.verified_at),
      cancelReason: truncate(item.cancel_reason, 160),
      cancelledAt: present(item.cancelled_at),
      reportImagesCount: (item.report_images || []).length,
      completionImagesCount: (item.completion_images || []).length,
      detailPath,
    };
    const equipment = present(item.equipment_name);
    const summary = equipment
      ? `已查到检修任务单「${present(item.order_no) || item.id}」的详情（设备：${equipment}，状态：${present(item.status) || '未知'}，报修车间：${present(item.organization_name) || '未填写'}）。请向用户展示摘要；点击卡片可查看完整详情与图片。`
      : '已查到该检修任务单的详情，请向用户展示摘要；点击卡片可查看完整详情与图片。';
    return successReply({
      text: summary,
      structuredContent,
      handoffQuery: { id: item.id || id },
    });
  },
});
