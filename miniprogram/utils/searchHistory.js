/**
 * 列表页搜索历史：按页面分区存本地缓存（最新在前、去重、最多 10 条）。
 *
 * 只有用户按回车 / 点历史记录真正发起搜索时才写入；分享链接带回的关键词不写入。
 */
const STORAGE_PREFIX = 'searchHistory:';
const MAX_ITEMS = 10;

function storageKey(key) {
  const name = String(key === undefined || key === null ? '' : key).trim() || 'default';
  return `${STORAGE_PREFIX}${name}`;
}

function normalizeText(value) {
  return String(value === undefined || value === null ? '' : value).trim();
}

function load(key) {
  try {
    const raw = wx.getStorageSync(storageKey(key));
    if (!Array.isArray(raw)) return [];
    const seen = {};
    const items = [];
    raw.forEach((item) => {
      const text = normalizeText(item);
      if (!text || seen[text]) return;
      seen[text] = true;
      if (items.length < MAX_ITEMS) items.push(text);
    });
    return items;
  } catch (_error) {
    return [];
  }
}

function add(key, keyword) {
  const text = normalizeText(keyword);
  const current = load(key);
  if (!text) return current;
  const next = [text].concat(current.filter((item) => item !== text)).slice(0, MAX_ITEMS);
  try {
    wx.setStorageSync(storageKey(key), next);
  } catch (_error) {
    // 本地缓存写入失败不影响本次搜索
  }
  return next;
}

function clear(key) {
  try {
    wx.removeStorageSync(storageKey(key));
  } catch (_error) {
    // 忽略清理失败
  }
}

module.exports = { MAX_ITEMS, add, clear, load };
