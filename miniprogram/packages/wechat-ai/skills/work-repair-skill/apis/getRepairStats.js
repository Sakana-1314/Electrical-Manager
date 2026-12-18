const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { successReply } = require('../../../shared/result');

/** 检修作业统计概览：需要 repair:read_all 权限。 */
module.exports = defineApi({
  permission: 'repair:read_all',
  label: '检修统计',
  async run() {
    const stats = (await request({ url: '/repairs/stats' })) || {};
    const structuredContent = {
      pending: Number(stats.pending) || 0,
      processing: Number(stats.processing) || 0,
      pendingAcceptance: Number(stats.pending_acceptance) || 0,
      monthClosed: Number(stats.month_closed) || 0,
      monthReported: Number(stats.month_reported) || 0,
    };
    const summary = `检修作业统计：待接单 ${structuredContent.pending} 条，维修中 ${structuredContent.processing} 条，待验收 ${structuredContent.pendingAcceptance} 条，本月报修 ${structuredContent.monthReported} 条，本月关闭 ${structuredContent.monthClosed} 条。请向用户展示概览；点击卡片可进入检修统计页查看任务明细。`;
    return successReply({
      text: summary,
      structuredContent,
      handoffQuery: {},
    });
  },
});
