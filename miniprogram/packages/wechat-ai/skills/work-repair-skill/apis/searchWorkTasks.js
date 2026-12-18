const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const {
  isDoneProgress,
  joinTags,
  limitOf,
  optionalEnum,
  present,
  splitTags,
  text,
  truncate,
} = require('../../../shared/format');

const STATUSES = ['未完成', '已完成'];

/** 工作任务查询：支持关键词、完成状态与标签（多选任选其一）筛选。 */
module.exports = defineApi({
  permission: 'work:read',
  label: '工作任务',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const status = optionalEnum(args.status, STATUSES, '完成状态');
    const tags = joinTags(args.tags);
    const limit = limitOf(args.limit);
    const query = { page: 1, page_size: limit };
    if (keyword) query.keyword = keyword;
    if (status) query.status = status;
    if (tags) query.tags = tags;

    const page = await request({ url: '/work/tasks', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => {
      const progress = Number(item.progress) || 0;
      const itemTags = splitTags(item.tags);
      return {
        id: item.id,
        name: present(item.name),
        owner: present(item.owner),
        startDate: present(item.start_date),
        endDate: present(item.end_date),
        progress,
        status: isDoneProgress(progress) ? '已完成' : '未完成',
        tags: itemTags,
        remark: truncate(item.remark, 120),
        pagePath: pagePath(PAGES.WORK_TASK_DETAIL, { id: item.id }),
      };
    });
    const total = Number((page && page.total) || 0);
    const summary = items.length
      ? `在工作任务中查到 ${total} 条符合条件的记录，已返回前 ${items.length} 条。请向用户展示任务摘要；如需查看全部结果，可引导用户点击卡片进入工作管理列表（已带入筛选）。`
      : '没有查到符合条件的工作任务。可以放宽关键词、状态或标签条件后重试，或点击卡片进入工作管理列表查看全部；不要用相同条件重复调用。';
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: { keyword, status, tags },
    });
  },
});
