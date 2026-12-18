const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const {
  limitOf,
  optionalDate,
  optionalEnum,
  present,
  text,
  truncate,
} = require('../../../shared/format');

const STATUSES = ['待接单', '维修中', '待验收', '已关闭', '已取消'];

function mapRepair(item) {
  return {
    id: item.id,
    orderNo: present(item.order_no),
    equipmentName: present(item.equipment_name),
    equipmentNo: present(item.equipment_no),
    subItemName: present(item.sub_item_name),
    faultDescription: truncate(item.fault_description, 160),
    status: present(item.status),
    reportedAt: present(item.reported_at),
    organizationName: present(item.organization_name),
    reporterName: present(item.reporter_name),
    pagePath: pagePath(PAGES.REPAIR_DETAIL, { id: item.id }),
  };
}

/** 我的报修查询：只看当前用户提交的报修单（与小程序报修页固定 mine=true 一致）。 */
module.exports = defineApi({
  permission: 'repair:read',
  label: '我的报修',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const status = optionalEnum(args.status, STATUSES, '任务单状态');
    const dateFrom = optionalDate(args.dateFrom, '开始日期');
    const dateTo = optionalDate(args.dateTo, '结束日期');
    const limit = limitOf(args.limit);
    const query = { page: 1, page_size: limit, mine: true };
    if (keyword) query.keyword = keyword;
    if (status) query.status = status;
    if (dateFrom) query.date_from = dateFrom;
    if (dateTo) query.date_to = dateTo;

    const page = await request({ url: '/repairs', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map(mapRepair);
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `在您提交的报修单中查到 ${total} 条符合条件的记录，已返回前 ${items.length} 条。请向用户展示报修摘要；如需查看全部结果，可引导用户点击卡片进入报修列表（已带入筛选）。`
      : '没有查到符合条件的本人报修单。可以放宽关键词、状态或日期条件后重试，或点击卡片进入报修列表查看；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: {
        keyword,
        status,
        reportedFrom: dateFrom,
        reportedTo: dateTo,
      },
    });
  },
});
