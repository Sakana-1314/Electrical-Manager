const { defineApi } = require('../../../shared/api');
const { request } = require('../../../shared/request');
const { pagePath, successReply } = require('../../../shared/result');
const PAGES = require('../../../shared/pages');
const { SkillError } = require('../../../shared/errors');
const { limitOf, present, text, truncate } = require('../../../shared/format');

async function resolveLedgerTag(tagName) {
  const name = text(tagName);
  if (!name) return null;
  const options = await request({ url: '/ledger/tag-options' });
  const tags = (Array.isArray(options) ? options : []).filter((tag) => tag && Number(tag.id) > 0);
  const lowered = name.toLowerCase();
  const exact = tags.filter((tag) => {
    const tagNameText = text(tag.name).toLowerCase();
    const tagPathText = text(tag.path).toLowerCase();
    return tagNameText === lowered || tagPathText === lowered;
  });
  const matched = exact.length
    ? exact
    : tags.filter((tag) => {
        const tagNameText = text(tag.name).toLowerCase();
        const tagPathText = text(tag.path).toLowerCase();
        return (tagNameText && tagNameText.indexOf(lowered) !== -1) || (tagPathText && tagPathText.indexOf(lowered) !== -1);
      });
  if (matched.length === 1) return matched[0];
  if (matched.length > 1) {
    throw new SkillError(
      `标签「${name}」匹配到多个标签：${matched.map((tag) => text(tag.path) || text(tag.name)).join('、')}。请向用户确认具体标签名称后重试；不要重复使用当前标签名。`,
      { code: 'TAG_AMBIGUOUS' },
    );
  }
  const available = tags.slice(0, 20).map((tag) => text(tag.path) || text(tag.name)).filter(Boolean);
  throw new SkillError(
    `没有找到名为「${name}」的台账标签。当前可用标签示例：${available.length ? available.join('、') : '无'}。请向用户确认；如果用户没有指定标签，请不要填写 tagName。不要重复使用当前标签名。`,
    { code: 'TAG_NOT_FOUND' },
  );
}

/** 台账查询：支持关键词与标签名称筛选（标签名称解析为 tag_ids）。 */
module.exports = defineApi({
  permission: 'ledger:read',
  label: '台账记录',
  async run(args = {}) {
    const keyword = text(args.keyword);
    const limit = limitOf(args.limit);
    const tag = await resolveLedgerTag(args.tagName);
    const query = { page: 1, page_size: limit };
    if (keyword) query.keyword = keyword;
    if (tag) query.tag_ids = String(tag.id);

    const page = await request({ url: '/ledger/items', data: query });
    const items = ((page && page.items) || []).slice(0, limit).map((item) => ({
      id: item.id,
      name: present(item.name),
      modelSpec: present(item.model_spec),
      subitemNo: present(item.subitem_no),
      quantity: item.quantity,
      unitName: present(item.unit_name),
      usage: truncate(item.usage, 120),
      remark: truncate(item.remark, 100),
      tags: (item.tags || []).map((ref) => present(ref.name) || present(ref.path)).filter(Boolean),
      pagePath: pagePath(PAGES.LEDGER_DETAIL, { id: item.id }),
    }));
    const total = Number((page && page.total) || 0);
    const tagLabel = tag ? `（标签：${present(tag.path) || present(tag.name)}）` : '';
    const summary = items.length
      ? `在台账中查到 ${total} 条符合条件的记录${tagLabel}，已返回前 ${items.length} 条。请向用户展示台账摘要；如需查看全部结果，可引导用户点击卡片进入台账列表（已带入筛选）。`
      : `没有查到符合条件的台账记录${tagLabel}。可以放宽关键词或标签条件后重试，或点击卡片进入台账列表查看全部；不要用相同条件重复调用。`;
    return successReply({
      text: summary,
      structuredContent: { total, items },
      handoffQuery: { keyword, tagId: tag ? tag.id : '' },
    });
  },
});
