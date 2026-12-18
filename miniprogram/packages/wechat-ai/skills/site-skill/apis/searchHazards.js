const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const {
  boolValue,
  isOverdue,
  limitOf,
  optionalDate,
  optionalEnum,
  present,
  text,
  truncate,
} = require('../../../shared/format');

const STATUSES = ['待整改', '整改受阻', '已整改'];
const LEVELS = ['一般隐患', '重大隐患'];

/** 隐患记录查询：支持关键词、整改状态、等级、检查区域、整改员工、仅逾期与检查日期范围。 */
module.exports = defineApi({
  permission: 'hazard:read',
  label: '隐患记录',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const status = optionalEnum(args.status, STATUSES, '整改状态');
    const level = optionalEnum(args.level, LEVELS, '隐患等级');
    const area = text(args.area);
    const rectifyPerson = text(args.rectifyPerson);
    const overdue = boolValue(args.overdue);
    const dateFrom = optionalDate(args.dateFrom, '开始日期');
    const dateTo = optionalDate(args.dateTo, '结束日期');
    const limit = limitOf(args.limit);

    const query = { page: 1, page_size: limit };
    if (keyword) query.keyword = keyword;
    if (status) query.status = status;
    if (level) query.level = level;
    if (area) query.area = area;
    if (rectifyPerson) query.rectify_person = rectifyPerson;
    if (overdue) query.overdue = true;
    if (dateFrom) query.date_from = dateFrom;
    if (dateTo) query.date_to = dateTo;

    const page = await request({ url: '/hazards', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      id: item.id,
      title: present(item.inspection_area) || `隐患 #${item.id}`,
      inspectionArea: present(item.inspection_area),
      inspectionDate: present(item.inspection_date),
      inspector: present(item.inspector),
      description: truncate(item.description, 160),
      suggestion: truncate(item.suggestion, 100),
      status: present(item.status),
      level: present(item.level),
      hazardType: [present(item.major), present(item.minor)].filter(Boolean).join(' / '),
      hazardUnitName: present(item.hazard_unit_name),
      person: present(item.person),
      rectifyPerson: present(item.rectify_person),
      dueDate: present(item.due_date),
      overdue: isOverdue(item.due_date, item.status),
      pagePath: pagePath(PAGES.HAZARD_DETAIL, { id: item.id }),
    }));
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `在隐患记录中查到 ${total} 条符合条件的记录，已返回前 ${items.length} 条。请向用户展示隐患摘要；如需查看全部结果，可引导用户点击卡片进入隐患管理列表（已带入筛选）。`
      : '没有查到符合条件的隐患记录。可以放宽关键词、状态或日期条件后重试，或点击卡片进入隐患管理列表查看全部；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: {
        keyword,
        status,
        level,
        area,
        rectifyPerson,
        overdue: overdue ? 'overdue' : '',
        inspectionDateFrom: dateFrom,
        inspectionDateTo: dateTo,
      },
    });
  },
});
