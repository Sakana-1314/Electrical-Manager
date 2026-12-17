/**
 * 华星总库存本地快照（离线可用）。
 *
 * 华星库存是外部导入的只读数据（约 4000 行），页面按「本地快照 + 本地筛选」工作：
 * - 在线时把全量列表分页拉下来存本机（按块切分，避开单 key 1MB 上限），并记录筛选候选与导入时间；
 * - 列表 / 搜索 / 筛选 / 详情都直接读快照，完全离线也能用；
 * - 打开小程序或进入页面时若快照超过 SYNC_INTERVAL_MS 自动同步一次，下拉刷新强制同步。
 *
 * 本地筛选规则与后端 Search 保持一致：综合搜索 / 分字段搜索都是「|」拆词后跨列 OR（字段之间 AND），
 * 申购部门 / 申购人精确匹配，首次入库日期闭区间，结果按 id 升序并本地分页。
 */
const { request } = require('./request');
const { t } = require('./i18n');

const META_KEY = 'huaxingInventorySnapshotMeta';
const CHUNK_KEY_PREFIX = 'huaxingInventorySnapshotChunk';
/** 单块 200 行：约 70KB，远离微信单 key 1MB 的存储上限。 */
const CHUNK_SIZE = 200;
const PAGE_SIZE = 200;
const MAX_SYNC_PAGES = 500;
const CACHE_VERSION = 1;
/** 快照有效期：超过 12 小时视为过期，下次打开小程序 / 进入页面时自动同步。 */
const SYNC_INTERVAL_MS = 12 * 60 * 60 * 1000;

// 同一时刻只跑一次同步：启动时后台同步与页面进入触发的同步共用同一个在途 Promise。
let syncPromise = null;

function chunkKey(generation, index) {
  return `${CHUNK_KEY_PREFIX}:${generation}:${index}`;
}

function readStorage(key) {
  try {
    return wx.getStorageSync(key);
  } catch (_error) {
    return '';
  }
}

function writeStorage(key, value) {
  wx.setStorageSync(key, value);
}

function removeStorage(key) {
  try {
    wx.removeStorageSync(key);
  } catch (_error) {
    // 清理失败不影响当前快照。
  }
}

function readMeta() {
  const meta = readStorage(META_KEY);
  if (!meta || typeof meta !== 'object' || meta.version !== CACHE_VERSION) return null;
  if (!meta.generation || !Number.isInteger(meta.chunkCount) || meta.chunkCount < 0) return null;
  return meta;
}

/** 当前登录用户 id（用于避免换账号后误读上一个账号在本机的缓存；取不到时不校验）。 */
function currentUserId() {
  try {
    const app = typeof getApp === 'function' ? getApp() : null;
    const user = app && app.globalData && app.globalData.user;
    return user && user.id ? String(user.id) : '';
  } catch (_error) {
    return '';
  }
}

function deriveFilterOptions(items) {
  const collect = (field) => {
    const seen = new Set();
    (items || []).forEach((item) => {
      if (!item) return;
      const value = item[field];
      if (value === null || value === undefined) return;
      const text = String(value);
      if (!text.trim()) return;
      seen.add(text);
    });
    return Array.from(seen).sort();
  };
  return {
    purchase_departments: collect('purchase_department'),
    purchasers: collect('purchaser'),
  };
}

/** 读取本机快照；没有 / 损坏 / 不属于当前登录用户时返回 null。 */
function loadSnapshot() {
  const meta = readMeta();
  if (!meta) return null;
  const owner = currentUserId();
  if (meta.ownerId && owner && String(meta.ownerId) !== owner) return null;
  const items = [];
  for (let index = 0; index < meta.chunkCount; index += 1) {
    const chunk = readStorage(chunkKey(meta.generation, index));
    if (!Array.isArray(chunk)) return null;
    for (let i = 0; i < chunk.length; i += 1) items.push(chunk[i]);
  }
  if (typeof meta.itemCount === 'number' && items.length !== meta.itemCount) return null;
  return {
    ...meta,
    items,
    filterOptions: meta.filterOptions || deriveFilterOptions(items),
    syncedAt: Number(meta.syncedAt || 0),
    lastImportAt: meta.lastImportAt || '',
  };
}

/** 清理旧代次的数据块：先删旧 meta 指向的块，再用 storage 清单兜底清掉其它残留块。 */
function cleanupOldChunks(previousMeta, currentGeneration) {
  if (previousMeta && previousMeta.generation && previousMeta.generation !== currentGeneration) {
    for (let index = 0; index < Number(previousMeta.chunkCount || 0); index += 1) {
      removeStorage(chunkKey(previousMeta.generation, index));
    }
  }
  if (typeof wx.getStorageInfoSync !== 'function') return;
  try {
    const info = wx.getStorageInfoSync();
    const currentPrefix = `${CHUNK_KEY_PREFIX}:${currentGeneration}:`;
    (info.keys || []).forEach((key) => {
      if (key.indexOf(`${CHUNK_KEY_PREFIX}:`) === 0 && key.indexOf(currentPrefix) !== 0) {
        removeStorage(key);
      }
    });
  } catch (_error) {
    // 清单接口失败时，上面的旧 meta 清理已覆盖正常路径。
  }
}

/**
 * 把快照写入本机：先写数据块，再原子切换 meta，最后清旧块。
 * 写块 / meta 失败时保留旧快照，返回 false（调用方仍可用内存里的新快照）。
 */
function persistSnapshot(snapshot) {
  const previousMeta = readMeta();
  const generation = snapshot.generation;
  const chunks = [];
  for (let offset = 0; offset < snapshot.items.length; offset += CHUNK_SIZE) {
    chunks.push(snapshot.items.slice(offset, offset + CHUNK_SIZE));
  }
  try {
    chunks.forEach((chunk, index) => writeStorage(chunkKey(generation, index), chunk));
    const meta = {
      version: CACHE_VERSION,
      generation,
      chunkCount: chunks.length,
      itemCount: snapshot.items.length,
      syncedAt: snapshot.syncedAt,
      lastImportAt: snapshot.lastImportAt || '',
      filterOptions: snapshot.filterOptions || deriveFilterOptions(snapshot.items),
      ownerId: snapshot.ownerId || '',
    };
    writeStorage(META_KEY, meta);
    cleanupOldChunks(previousMeta, generation);
    return true;
  } catch (_error) {
    chunks.forEach((_chunk, index) => removeStorage(chunkKey(generation, index)));
    return false;
  }
}

function clearSnapshot() {
  const meta = readMeta();
  if (meta) {
    for (let index = 0; index < Number(meta.chunkCount || 0); index += 1) {
      removeStorage(chunkKey(meta.generation, index));
    }
  }
  removeStorage(META_KEY);
  if (typeof wx.getStorageInfoSync === 'function') {
    try {
      (wx.getStorageInfoSync().keys || []).forEach((key) => {
        if (key.indexOf(`${CHUNK_KEY_PREFIX}:`) === 0) removeStorage(key);
      });
    } catch (_error) {
      // 忽略
    }
  }
}

function isSnapshotStale(snapshot, now = Date.now()) {
  if (!snapshot || !snapshot.syncedAt) return true;
  return now - Number(snapshot.syncedAt) >= SYNC_INTERVAL_MS;
}

/** 当前是否无网络连接（取不到网络类型时按在线处理）。 */
function networkIsUnavailable() {
  return new Promise((resolve) => {
    if (typeof wx === 'undefined' || !wx || typeof wx.getNetworkType !== 'function') {
      resolve(false);
      return;
    }
    try {
      wx.getNetworkType({
        success: (result) => resolve(!!result && result.networkType === 'none'),
        fail: () => resolve(false),
      });
    } catch (_error) {
      resolve(false);
    }
  });
}

function dataChangedError() {
  const error = new Error('华星库存同步期间数据发生变化');
  error.code = 'HUAXING_SYNC_DATA_CHANGED';
  return error;
}

/** 拉取全量库存（分页循环）；导入替换数据时若条数 / id 对不上，抛可重试错误。 */
async function fetchAllItemsOnce() {
  const items = [];
  const seenIds = new Set();
  let total = 0;
  for (let page = 1; page <= MAX_SYNC_PAGES; page += 1) {
    const result = await request({
      url: '/warehouse/huaxing-inventory',
      data: { page, page_size: PAGE_SIZE },
    });
    const batch = Array.isArray(result && result.items) ? result.items : [];
    const currentTotal = Number((result && result.total) || 0);
    if (page === 1) {
      total = currentTotal;
    } else if (currentTotal !== total) {
      throw dataChangedError();
    }
    for (let i = 0; i < batch.length; i += 1) {
      const item = batch[i];
      if (item && item.id !== null && item.id !== undefined) {
        if (seenIds.has(item.id)) throw dataChangedError();
        seenIds.add(item.id);
      }
      items.push(item);
    }
    if (items.length >= total || batch.length === 0) {
      return { items: total > 0 ? items.slice(0, total) : items, total };
    }
  }
  throw dataChangedError();
}

async function fetchAllItems() {
  let lastError = null;
  for (let attempt = 0; attempt < 2; attempt += 1) {
    try {
      return await fetchAllItemsOnce();
    } catch (error) {
      if (error && error.code === 'HUAXING_SYNC_DATA_CHANGED') {
        lastError = error;
        continue;
      }
      throw error;
    }
  }
  throw lastError;
}

async function fetchLastImportAt() {
  try {
    const result = await request({ url: '/warehouse/huaxing-inventory/last-import' });
    return result && result.last_import_at ? result.last_import_at : '';
  } catch (_error) {
    // 导入时间非关键：保持上一次快照里的值。
    return null;
  }
}

function makeGeneration() {
  return `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 8)}`;
}

async function doSync() {
  if (await networkIsUnavailable()) {
    const error = new Error(t('networkFailed'));
    error.code = 'NETWORK_OFFLINE';
    throw error;
  }
  const previousMeta = readMeta();
  const [inventory, lastImportAt] = await Promise.all([fetchAllItems(), fetchLastImportAt()]);
  const items = inventory.items || [];
  const snapshot = {
    version: CACHE_VERSION,
    generation: makeGeneration(),
    syncedAt: Date.now(),
    lastImportAt: lastImportAt !== null ? lastImportAt : (previousMeta && previousMeta.lastImportAt) || '',
    filterOptions: deriveFilterOptions(items),
    ownerId: currentUserId(),
    items,
  };
  persistSnapshot(snapshot);
  return snapshot;
}

/**
 * 同步本机快照。
 * - `force=false`：快照未过期直接返回本机快照，不发请求；
 * - `force=true`（下拉刷新 / 手动重试）：忽略有效期强制同步。
 * 并发调用共用同一在途请求，避免重复拉取整表。
 */
function syncInventory(options = {}) {
  const force = options.force === true;
  if (!force) {
    const cached = loadSnapshot();
    if (cached && !isSnapshotStale(cached)) return Promise.resolve(cached);
  }
  if (syncPromise) return syncPromise;
  syncPromise = doSync().finally(() => {
    syncPromise = null;
  });
  return syncPromise;
}

/** 按 | / ｜ 拆词、去空白去重（与后端 SplitOrSearchTerms 一致）。 */
function splitTerms(value) {
  if (value === undefined || value === null) return [];
  const seen = new Set();
  const out = [];
  String(value)
    .split(/[|｜]/)
    .forEach((part) => {
      const term = part.trim();
      if (!term || seen.has(term)) return;
      seen.add(term);
      out.push(term);
    });
  return out;
}

function text(value) {
  return value === undefined || value === null ? '' : String(value);
}

function containsAny(item, columns, terms) {
  if (!terms.length) return true;
  return terms.some((term) => columns.some((column) => text(item[column]).indexOf(term) >= 0));
}

function filterItems(items, query) {
  const keyword = splitTerms(query.keyword);
  const materialCode = splitTerms(query.material_code);
  const name = splitTerms(query.name);
  const modelSpec = splitTerms(query.model_spec);
  const departments = splitTerms(query.purchase_department);
  const purchasers = splitTerms(query.purchaser);
  const dateFrom = text(query.date_from);
  const dateTo = text(query.date_to);

  return (items || []).filter((item) => {
    if (!item) return false;
    if (keyword.length && !containsAny(item, ['material_code', 'name', 'model_spec', 'purchaser'], keyword)) {
      return false;
    }
    if (materialCode.length && !containsAny(item, ['material_code'], materialCode)) return false;
    if (name.length && !containsAny(item, ['name'], name)) return false;
    if (modelSpec.length && !containsAny(item, ['model_spec'], modelSpec)) return false;
    if (departments.length && departments.indexOf(text(item.purchase_department)) < 0) return false;
    if (purchasers.length && purchasers.indexOf(text(item.purchaser)) < 0) return false;
    if (dateFrom) {
      if (!item.first_inbound_date || text(item.first_inbound_date) < dateFrom) return false;
    }
    if (dateTo) {
      if (!item.first_inbound_date || text(item.first_inbound_date) > dateTo) return false;
    }
    return true;
  });
}

/** 本地筛选 + 分页（参数与后端查询参数同名同义）。 */
function querySnapshot(snapshot, query, page = 1, pageSize = 20) {
  if (!snapshot || !Array.isArray(snapshot.items)) return { items: [], total: 0 };
  const filtered = filterItems(snapshot.items, query || {});
  const safePage = Math.max(1, Number(page) || 1);
  const safeSize = Math.max(1, Number(pageSize) || 20);
  const start = (safePage - 1) * safeSize;
  return {
    items: filtered.slice(start, start + safeSize),
    total: filtered.length,
  };
}

/** 按 id 从本机快照取单条详情；没有快照或记录不存在时返回 null。 */
function findSnapshotItem(id) {
  const snapshot = loadSnapshot();
  if (!snapshot) return null;
  const target = Number(id);
  return snapshot.items.find((item) => Number(item.id) === target) || null;
}

module.exports = {
  SYNC_INTERVAL_MS,
  clearSnapshot,
  findSnapshotItem,
  isSnapshotStale,
  loadSnapshot,
  querySnapshot,
  syncInventory,
};
