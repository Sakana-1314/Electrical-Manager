/**
 * 华星总库存数据源（微信数据周期性更新）。
 *
 * 华星库存是外部导入的只读数据（约 4000 行）。不再由小程序分页拉取后模拟本地缓存，
 * 改为接入微信「数据周期性更新」：
 * - 后端 `/warehouse/huaxing-inventory/periodic-token` 签发令牌，小程序登录后通过
 *   `wx.setBackgroundFetchToken` 写入；微信客户端每 12 小时带 token GET 配置的下载地址
 *   （`/warehouse/huaxing-inventory/periodic-feed`）并缓存整个响应体；
 * - 小程序通过 `wx.getBackgroundFetchData({ fetchType: 'periodic' })` 读取微信缓存的紧凑数据，
 *   在内存中解码成全量库存，供本地搜索 / 筛选 / 分页与详情使用；
 * - 没有微信缓存（首次使用）或缓存超过 12 小时、下拉刷新时，凭令牌直接请求同一个下载地址
 *   重新获取（不落小程序存储）；离线时继续读微信缓存。
 *
 * 本地筛选规则与后端 Search 保持一致：综合搜索 / 分字段搜索都是「|」拆词后跨列 OR（字段之间 AND），
 * 申购部门 / 申购人精确匹配，首次入库日期闭区间，结果按 id 升序并本地分页。
 */
const { request } = require('./request');
const { t } = require('./i18n');

const FEED_VERSION = 1;
const SYNC_INTERVAL_MS = 12 * 60 * 60 * 1000;
const FEED_MAX_BYTES = 256 * 1024;
const PERIODIC_TOKEN_URL = '/warehouse/huaxing-inventory/periodic-token';
const PERIODIC_FEED_URL = '/warehouse/huaxing-inventory/periodic-feed';

/** 与后端 feed.go 一致的位流字母表（URL 安全 base64 字母表，无填充）。 */
const FEED_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';
/** front-coding 前缀长度的安全单字节标记（与后端 prefixAlphabet 完全一致）。 */
const PREFIX_ALPHABET = "!#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[]^_`abcdefghijklmnopqrstuvwxyz{|}~";
const PREFIX_ESCAPE = 91;

function buildLookup(alphabet) {
  const table = new Array(128).fill(-1);
  for (let i = 0; i < alphabet.length; i += 1) {
    table[alphabet.charCodeAt(i)] = i;
  }
  return table;
}

const FEED_ALPHABET_INDEX = buildLookup(FEED_ALPHABET);
const PREFIX_ALPHABET_INDEX = buildLookup(PREFIX_ALPHABET);

let memorySnapshot = null;
let syncPromise = null;
let tokenPromise = null;
let periodicToken = '';
let periodicTokenExpiresAt = 0;
let periodicTokenSet = false;
let listenerInstalled = false;
const snapshotListeners = [];

function invalidFeed() {
  throw new Error('invalid huaxing periodic feed');
}

/** 解码一列的 front-coding 字典：索引 0 固定为 null，其余项为「前缀长度标记 + 后缀」。 */
function decodeFrontCodedDict(entries) {
  if (!Array.isArray(entries)) invalidFeed();
  const dict = [null];
  let prev = '';
  for (let i = 0; i < entries.length; i += 1) {
    const entry = entries[i];
    if (typeof entry !== 'string' || entry.length === 0) invalidFeed();
    const first = PREFIX_ALPHABET_INDEX[entry.charCodeAt(0)];
    if (first === undefined || first < 0) invalidFeed();
    let prefixLen;
    let pos = 1;
    if (first === PREFIX_ESCAPE) {
      if (entry.length < 3) invalidFeed();
      const q = PREFIX_ALPHABET_INDEX[entry.charCodeAt(1)];
      const r = PREFIX_ALPHABET_INDEX[entry.charCodeAt(2)];
      if (q === undefined || q < 0 || r === undefined || r < 0) invalidFeed();
      prefixLen = PREFIX_ESCAPE + q * PREFIX_ALPHABET.length + r;
      pos = 3;
    } else {
      prefixLen = first;
    }
    if (prefixLen > prev.length) invalidFeed();
    const value = prev.slice(0, prefixLen) + entry.slice(pos);
    dict.push(value);
    prev = value;
  }
  return dict;
}

/**
 * 解码后端紧凑数据体（v1）：返回 `{ items, lastImportAt }`。
 * 字段顺序写在 payload.f 中；每列字典索引 0 为 null，按字典长度决定位宽后连续位打包。
 */
function decodePeriodicFeed(raw) {
  let payload = raw;
  if (typeof raw === 'string') {
    payload = JSON.parse(raw);
  }
  if (!payload || typeof payload !== 'object' || payload.v !== FEED_VERSION) invalidFeed();
  const fields = payload.f;
  const dictData = payload.d;
  const packed = payload.r;
  const total = Number(payload.n);
  if (
    !Array.isArray(fields) ||
    !Array.isArray(dictData) ||
    fields.length !== dictData.length ||
    typeof packed !== 'string' ||
    !Number.isInteger(total) ||
    total < 0
  ) {
    invalidFeed();
  }
  const dicts = dictData.map(decodeFrontCodedDict);
  const widths = dicts.map((dict) => {
    let width = 1;
    while ((1 << width) < dict.length) width += 1;
    if (width > 24) invalidFeed();
    return width;
  });

  let ids = null;
  if (Array.isArray(payload.i)) {
    if (payload.i.length !== total) invalidFeed();
    ids = payload.i;
  }
  const baseID = Number(payload.b);
  if (!Array.isArray(payload.i) && total > 0 && !Number.isSafeInteger(baseID)) invalidFeed();

  let acc = 0;
  let bitCount = 0;
  let charPos = 0;
  const readBits = (width) => {
    while (bitCount < width) {
      if (charPos >= packed.length) invalidFeed();
      const value = FEED_ALPHABET_INDEX[packed.charCodeAt(charPos)];
      charPos += 1;
      if (value === undefined || value < 0) invalidFeed();
      acc = (acc << 6) | value;
      bitCount += 6;
    }
    bitCount -= width;
    const value = (acc >> bitCount) & ((1 << width) - 1);
    acc = bitCount === 0 ? 0 : acc & ((1 << bitCount) - 1);
    return value;
  };

  const items = new Array(total);
  for (let rowIndex = 0; rowIndex < total; rowIndex += 1) {
    const item = {};
    item.id = ids ? Number(ids[rowIndex]) : baseID + rowIndex;
    for (let fieldIndex = 0; fieldIndex < fields.length; fieldIndex += 1) {
      const dict = dicts[fieldIndex];
      const valueIndex = readBits(widths[fieldIndex]);
      if (valueIndex < 0 || valueIndex >= dict.length) invalidFeed();
      item[fields[fieldIndex]] = dict[valueIndex];
    }
    items[rowIndex] = item;
  }
  return {
    items,
    lastImportAt: typeof payload.t === 'string' ? payload.t : '',
  };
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

function makeSnapshot(decoded, syncedAt) {
  const items = Array.isArray(decoded && decoded.items) ? decoded.items : [];
  const timestamp = Number(syncedAt);
  return {
    items,
    filterOptions: deriveFilterOptions(items),
    syncedAt: Number.isFinite(timestamp) && timestamp > 0 ? timestamp : Date.now(),
    lastImportAt: (decoded && decoded.lastImportAt) || '',
  };
}

function snapshotFromFetchResult(result, fallbackTime) {
  if (!result || typeof result.fetchedData !== 'string' || !result.fetchedData) return null;
  if (result.fetchedData.length > FEED_MAX_BYTES) return null;
  try {
    const decoded = decodePeriodicFeed(result.fetchedData);
    const timestamp = Number(result.timeStamp);
    return makeSnapshot(decoded, Number.isFinite(timestamp) && timestamp > 0 ? timestamp : fallbackTime);
  } catch (_error) {
    return null;
  }
}

function emitSnapshot(snapshot) {
  snapshotListeners.slice().forEach((listener) => {
    try {
      listener(snapshot);
    } catch (_error) {
      // 监听方异常不影响其它页面。
    }
  });
}

function setMemorySnapshot(snapshot, notify) {
  if (memorySnapshot && snapshot.syncedAt < memorySnapshot.syncedAt) return memorySnapshot;
  memorySnapshot = snapshot;
  if (notify) emitSnapshot(snapshot);
  return snapshot;
}

function installBackgroundFetchListener() {
  if (listenerInstalled) return;
  if (typeof wx === 'undefined' || !wx || typeof wx.onBackgroundFetchData !== 'function') return;
  listenerInstalled = true;
  try {
    wx.onBackgroundFetchData((result) => {
      if (!result || result.fetchType !== 'periodic') return;
      const snapshot = snapshotFromFetchResult(result, Date.now());
      if (snapshot) setMemorySnapshot(snapshot, true);
    });
  } catch (_error) {
    listenerInstalled = false;
  }
}

function readPeriodicData() {
  return new Promise((resolve) => {
    if (typeof wx === 'undefined' || !wx || typeof wx.getBackgroundFetchData !== 'function') {
      resolve(null);
      return;
    }
    try {
      wx.getBackgroundFetchData({
        fetchType: 'periodic',
        success: (result) => resolve(result || null),
        fail: () => resolve(null),
      });
    } catch (_error) {
      resolve(null);
    }
  });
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

function setWechatBackgroundToken(token) {
  return new Promise((resolve) => {
    if (typeof wx === 'undefined' || !wx || typeof wx.setBackgroundFetchToken !== 'function') {
      resolve();
      return;
    }
    try {
      wx.setBackgroundFetchToken({
        token,
        complete: () => resolve(),
      });
    } catch (_error) {
      resolve();
    }
  });
}

/**
 * 获取并设置周期性更新令牌（小程序端 wx.setBackgroundFetchToken）。
 * 令牌只在进程内存中复用（30 天有效）；每次启动由 app.js 重新换取并写入微信。
 */
async function ensureBackgroundFetchToken(options = {}) {
  const force = options.force === true;
  if (!force && periodicToken && periodicTokenExpiresAt > Date.now() + 60 * 1000) {
    if (!periodicTokenSet) {
      await setWechatBackgroundToken(periodicToken);
      periodicTokenSet = true;
    }
    return periodicToken;
  }
  if (tokenPromise) return tokenPromise;
  tokenPromise = (async () => {
    const result = await request({ url: PERIODIC_TOKEN_URL });
    const token = result && typeof result.token === 'string' ? result.token : '';
    if (!token) throw new Error(t('huaxingInventoryLoadFailed'));
    periodicToken = token;
    const expiresAt = result.expires_at ? Date.parse(result.expires_at) : NaN;
    periodicTokenExpiresAt = Number.isFinite(expiresAt) ? expiresAt : 0;
    await setWechatBackgroundToken(token);
    periodicTokenSet = true;
    return token;
  })().finally(() => {
    tokenPromise = null;
  });
  return tokenPromise;
}

/** 在线获取全量数据：凭周期性更新令牌请求下载地址（不写小程序本地存储，仅更新内存）。 */
async function fetchSnapshotOnline() {
  if (await networkIsUnavailable()) {
    const error = new Error(t('networkFailed'));
    error.code = 'NETWORK_OFFLINE';
    throw error;
  }
  let token = await ensureBackgroundFetchToken();
  let payload;
  try {
    payload = await request({ url: PERIODIC_FEED_URL, data: { token }, auth: false });
  } catch (error) {
    if (error && error.statusCode === 401) {
      token = await ensureBackgroundFetchToken({ force: true });
      payload = await request({ url: PERIODIC_FEED_URL, data: { token }, auth: false });
    } else {
      throw error;
    }
  }
  const decoded = decodePeriodicFeed(payload);
  const snapshot = makeSnapshot(decoded, Date.now());
  setMemorySnapshot(snapshot, false);
  return snapshot;
}

/**
 * 读取当前快照：优先微信周期性更新缓存（wx.getBackgroundFetchData），
 * 没有或解析失败时回退当前进程内存里的快照；都没有返回 null。
 */
async function loadSnapshot() {
  installBackgroundFetchListener();
  const result = await readPeriodicData();
  if (result) {
    const timestamp = Number(result.timeStamp);
    if (memorySnapshot && (!Number.isFinite(timestamp) || timestamp <= 0 || memorySnapshot.syncedAt >= timestamp)) {
      return memorySnapshot;
    }
    const snapshot = snapshotFromFetchResult(result, Date.now());
    if (snapshot) {
      memorySnapshot = snapshot;
      return snapshot;
    }
  }
  return memorySnapshot;
}

/**
 * 同步全量快照（在线请求下载地址，结果只放内存）。
 * - `force=false`：内存 / 微信缓存里的快照未过期直接返回，不发请求；
 * - `force=true`（下拉刷新 / 手工重试）：强制在线刷新。
 * 并发调用共用同一在途请求，避免重复拉取整表。
 */
async function syncInventory(options = {}) {
  const force = options.force === true;
  if (!force) {
    const cached = await loadSnapshot();
    if (cached && !isSnapshotStale(cached)) return cached;
  }
  if (syncPromise) return syncPromise;
  syncPromise = fetchSnapshotOnline().finally(() => {
    syncPromise = null;
  });
  return syncPromise;
}

/** 登录成功后由 app.js 调用：写入周期性更新令牌并预热微信缓存快照。 */
function prepareHuaxing(session) {
  installBackgroundFetchListener();
  const user = session && session.user;
  const permissions = (user && Array.isArray(user.permissions) && user.permissions) || [];
  if (permissions.indexOf('huaxing:read') < 0) {
    return Promise.resolve(null);
  }
  return ensureBackgroundFetchToken()
    .catch(() => '')
    .then(() => loadSnapshot())
    .catch(() => null);
}

/** 订阅后台更新 / 在线刷新产生的新快照；返回取消订阅函数。 */
function onSnapshotChange(listener) {
  if (typeof listener !== 'function') return () => {};
  snapshotListeners.push(listener);
  return () => {
    const index = snapshotListeners.indexOf(listener);
    if (index >= 0) snapshotListeners.splice(index, 1);
  };
}

/** 清理内存中的快照与令牌状态（测试用；不读写任何本地存储）。 */
function clearSnapshot() {
  memorySnapshot = null;
  syncPromise = null;
  tokenPromise = null;
  periodicToken = '';
  periodicTokenExpiresAt = 0;
  periodicTokenSet = false;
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

/** 按 id 从当前快照（微信周期性缓存 / 内存）取单条详情；没有或不存在返回 null。 */
async function findSnapshotItem(id) {
  const snapshot = await loadSnapshot();
  if (!snapshot || !Array.isArray(snapshot.items)) return null;
  const target = Number(id);
  return snapshot.items.find((item) => Number(item.id) === target) || null;
}

module.exports = {
  FEED_ALPHABET,
  PREFIX_ALPHABET,
  SYNC_INTERVAL_MS,
  clearSnapshot,
  decodePeriodicFeed,
  ensureBackgroundFetchToken,
  fetchSnapshotOnline,
  findSnapshotItem,
  isSnapshotStale,
  loadSnapshot,
  onSnapshotChange,
  prepareHuaxing,
  querySnapshot,
  syncInventory,
};
