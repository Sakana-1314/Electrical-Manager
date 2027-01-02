/**
 * 列表字段 rich-text 渲染与搜索关键词标红。
 *
 * 列表卡片里的文本字段统一改用内置 rich-text 组件渲染：每个字段的 nodes 是一个
 * `<div style="...">…</div>` HTML 字符串，命中的搜索词再包一层红色 `<span>`。
 * 关键词口径与后端一致：
 * - 综合搜索词（keyword）与分字段搜索值都参与高亮（不同输入之间是 AND）；
 * - 单个值按 `|` / `｜` 拆成多个「任一匹配」的关键词（与后端 SplitOrSearchTerms 一致）；
 * - 匹配不区分大小写；文本先转义 `< > & " '`，避免被 rich-text 当成标签解析。
 *
 * 注意：nodes HTML 里的样式不会被 WXSS 二次处理，统一用 em / 继承属性，不写 rpx。
 */
// rich-text 内部的 div 不继承外层 class 的字号 / 颜色 / 行高，显式声明 inherit。
const FIELD_STYLE =
  'display:inline;color:inherit;font-size:inherit;font-weight:inherit;line-height:inherit;word-break:inherit;';
// 命中词标红：优先取主题危险色（深色模式自动跟随），不支持 CSS 变量的客户端回落到浅色档红色。
const MATCH_STYLE = 'color:#c62828;color:var(--app-status-danger,#c62828);';
// 数量后的单位后缀（原 `.quantity-unit` 样式）：字号 24rpx / 34rpx ≈ 0.7em，间距 6rpx ≈ 0.15em。
const UNIT_STYLE =
  'margin-left:0.15em;color:var(--app-text-secondary,#5c5c61);font-size:0.7em;font-weight:400;';

/** 按 | / ｜ 拆分搜索词：去空白、去重并保持顺序（与后端 SplitOrSearchTerms 一致）。 */
function splitTerms(value) {
  if (value === undefined || value === null) return [];
  const seen = {};
  const out = [];
  String(value)
    .split(/[|｜]/)
    .forEach((part) => {
      const term = part.trim();
      if (!term || seen[term]) return;
      seen[term] = true;
      out.push(term);
    });
  return out;
}

/** 汇总当前生效的搜索词：综合搜索关键词 + 分字段搜索已填值。 */
function collectTerms(keyword, fieldValues) {
  const terms = [];
  const add = (value) => {
    splitTerms(value).forEach((term) => {
      if (terms.indexOf(term) < 0) terms.push(term);
    });
  };
  add(keyword);
  Object.keys(fieldValues || {}).forEach((key) => add(fieldValues[key]));
  return terms;
}

function escapeHtml(value) {
  return String(value === undefined || value === null ? '' : value)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function escapeRegExp(value) {
  return String(value).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** 关键词归一：去空白、去重（不区分大小写），长词优先避免短词吃掉长词的一部分。 */
function normalizeTerms(terms) {
  const out = [];
  const seen = {};
  (terms || []).forEach((term) => {
    const text = String(term === undefined || term === null ? '' : term).trim();
    if (!text) return;
    const key = text.toLowerCase();
    if (seen[key]) return;
    seen[key] = true;
    out.push(text);
  });
  return out.sort((a, b) => b.length - a.length);
}

/** 文本 → 命中片段标红的内联 HTML（未命中文本转义后原样保留）。 */
function highlightHtml(text, terms) {
  const source = text === undefined || text === null ? '' : String(text);
  const words = normalizeTerms(terms);
  if (!source || !words.length) return escapeHtml(source);
  const pattern = new RegExp(words.map(escapeRegExp).join('|'), 'gi');
  let out = '';
  let last = 0;
  let match;
  while ((match = pattern.exec(source))) {
    if (!match[0]) {
      pattern.lastIndex += 1;
      continue;
    }
    if (match.index > last) out += escapeHtml(source.slice(last, match.index));
    out += `<span style="${MATCH_STYLE}">${escapeHtml(match[0])}</span>`;
    last = match.index + match[0].length;
  }
  out += escapeHtml(source.slice(last));
  return out;
}

/** 一个字段的展示片段：纯字符串按关键词高亮；`{ text, plain, style }` 可控制不参与高亮或追加样式。 */
function quoteAttr(value) {
  return String(value === undefined || value === null ? '' : value).replace(/"/g, '&quot;');
}

function renderSegments(segments, terms) {
  const list = Array.isArray(segments) ? segments : [segments];
  return list
    .map((segment) => {
      if (segment && typeof segment === 'object') {
        const text = segment.text === undefined || segment.text === null ? '' : String(segment.text);
        if (!text) return '';
        const content = segment.plain ? escapeHtml(text) : highlightHtml(text, terms);
        return segment.style ? `<span style="${segment.style}">${content}</span>` : content;
      }
      return highlightHtml(segment, terms);
    })
    .join('');
}

/** 单个字段 → rich-text 节点 HTML（固定包成带样式的 div）。 */
function fieldHtml(def, item, terms) {
  let value;
  let style = '';
  if (typeof def === 'function') value = def(item);
  else if (def && typeof def === 'object') {
    value = def.value !== undefined ? def.value : item ? item[def.key] : '';
    style = def.style || '';
  } else value = item ? item[def] : '';
  return `<div style="${FIELD_STYLE}${quoteAttr(style)}">${renderSegments(value, terms)}</div>`;
}

/**
 * 给列表项批量生成 rich-text 节点字段（返回新数组 / 新对象，不改原数据）。
 *
 * `defs` 形如 `{ name: 'name', purchaser: (item) => item.purchaser || t('notSet') }`：
 * 字符串取该项同名字段，函数可返回字符串或片段数组；生成的 HTML 统一挂在 `item.rich[key]`，
 * WXML 里用 `<rich-text nodes="{{item.rich.name}}" />` 渲染。
 */
function attachRichText(items, terms, defs) {
  const keys = Object.keys(defs || {});
  return (items || []).map((item) => {
    const rich = {};
    keys.forEach((key) => {
      rich[key] = fieldHtml(defs[key], item, terms);
    });
    return { ...(item || {}), rich };
  });
}

/** 数量 + 单位 → 片段数组（单位沿用 `.quantity-unit` 的小字号次要色样式）。 */
function quantitySegments(quantity, unitName) {
  const segments = [quantity === undefined || quantity === null ? '' : String(quantity)];
  const unit = String(unitName === undefined || unitName === null ? '' : unitName);
  if (unit) segments.push({ text: unit, style: UNIT_STYLE });
  return segments;
}

module.exports = {
  FIELD_STYLE,
  MATCH_STYLE,
  UNIT_STYLE,
  attachRichText,
  collectTerms,
  escapeHtml,
  fieldHtml,
  highlightHtml,
  quantitySegments,
  splitTerms,
};
