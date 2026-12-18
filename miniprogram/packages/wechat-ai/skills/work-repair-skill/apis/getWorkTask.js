const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const {
  isDoneProgress,
  present,
  requireId,
  splitTags,
  truncate,
} = require('../../../shared/format');

/** 工作任务详情：id 必须来自 searchWorkTasks 的真实返回。 */
module.exports = defineApi({
  permission: 'work:read',
  label: '工作任务',
  async run(args = {}) {
    const id = requireId(args.id, '工作任务 id');
    const item = await request({ url: `/work/tasks/${id}` });
    const progress = Number(item.progress) || 0;
    const detailPath = pagePath(PAGES.WORK_TASK_DETAIL, { id: item.id || id });
    const structuredContent = {
      id: item.id,
      name: present(item.name),
      steps: truncate(item.steps, 400),
      startDate: present(item.start_date),
      endDate: present(item.end_date),
      owner: present(item.owner),
      progress,
      status: isDoneProgress(progress) ? '已完成' : '未完成',
      tags: splitTags(item.tags),
      remark: truncate(item.remark, 300),
      imagesCount: (item.images || []).length,
      detailPath,
    };
    const name = present(item.name);
    const summary = name
      ? `已查到工作任务「${name}」的详情（进度：${progress}%，负责人：${present(item.owner) || '未填写'}，状态：${isDoneProgress(progress) ? '已完成' : '未完成'}）。请向用户展示摘要；点击卡片可查看完整任务详情与图片。`
      : '已查到该工作任务的详情，请向用户展示摘要；点击卡片可查看完整任务详情与图片。';
    return successReply({
      text: summary,
      structuredContent,
      handoffQuery: { id: item.id || id },
    });
  },
});
