const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { isOverdue, present, requireId, truncate } = require('../../../shared/format');

/** 隐患详情：id 必须来自 searchHazards 的真实返回。 */
module.exports = defineApi({
  permission: 'hazard:read',
  label: '隐患记录',
  async run(args = {}) {
    const id = requireId(args.id, '隐患 id');
    const item = await request({ url: `/hazards/${id}` });
    const detailPath = pagePath(PAGES.HAZARD_DETAIL, { id: item.id || id });
    const area = present(item.inspection_area);
    const structuredContent = {
      id: item.id,
      title: area || `隐患 #${item.id || id}`,
      inspectionArea: area,
      inspectionDate: present(item.inspection_date),
      inspector: present(item.inspector),
      description: truncate(item.description, 400),
      suggestion: truncate(item.suggestion, 300),
      hazardUnitName: present(item.hazard_unit_name),
      hazardType: [present(item.major), present(item.minor)].filter(Boolean).join(' / '),
      level: present(item.level),
      status: present(item.status),
      person: present(item.person),
      rectifyPerson: present(item.rectify_person),
      recheckPerson: present(item.recheck_person),
      dueDate: present(item.due_date),
      overdue: isOverdue(item.due_date, item.status),
      remark: truncate(item.remark, 200),
      beforeImagesCount: (item.before_images || []).length,
      afterImagesCount: (item.after_images || []).length,
      detailPath,
    };
    const summary = area
      ? `已查到检查区域「${area}」的隐患详情（状态：${present(item.status) || '未知'}，等级：${present(item.level) || '未知'}，要求完成时间：${present(item.due_date) || '未填写'}）。请向用户展示摘要；点击卡片可查看完整隐患详情与图片。`
      : '已查到该隐患的详情，请向用户展示摘要；点击卡片可查看完整隐患详情与图片。';
    return successReply({
      text: summary,
      structuredContent,
      handoffQuery: { id: item.id || id },
    });
  },
});
