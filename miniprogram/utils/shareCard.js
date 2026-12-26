const request = require('./request');

function userDataPath() {
  return (wx.env && wx.env.USER_DATA_PATH) || '';
}

function fileManager() {
  return typeof wx.getFileSystemManager === 'function' ? wx.getFileSystemManager() : null;
}

/** 同一张卡片 URL 复用同一个本地文件，重新打开详情时覆盖为最新渲染结果。 */
function cardFilePath(url) {
  const base = userDataPath();
  if (!base) return '';
  const key = String(url || '').replace(/[^a-zA-Z0-9_-]/g, '_').slice(-140) || 'card';
  return `${base}/share-card-${key}.png`;
}

function writeCardFile(filePath, data) {
  return new Promise((resolve, reject) => {
    const manager = fileManager();
    if (!manager || typeof manager.writeFile !== 'function') {
      reject(new Error('file system unavailable'));
      return;
    }
    manager.writeFile({
      filePath,
      data,
      success: () => resolve(filePath),
      fail: (error) => reject(error || new Error('write failed')),
    });
  });
}

/**
 * 下载详情顶部摘要卡图并写入本地临时文件，返回本地路径；失败时返回空串（不阻塞详情加载）。
 * 卡片 URL 只携带实体 id，服务端按 id 实时读取最新内容渲染。
 */
function prefetchShareCard(url) {
  if (!url || typeof request.downloadBinary !== 'function') return Promise.resolve('');
  const filePath = cardFilePath(url);
  if (!filePath) return Promise.resolve('');
  return request
    .downloadBinary(url)
    .then((buffer) => {
      if (!buffer) throw new Error('empty share image');
      return writeCardFile(filePath, buffer);
    })
    .then((path) => path || '')
    .catch(() => '');
}

/** 详情数据加载后调用：记录在途下载，完成后缓存本地路径供 onShareAppMessage 同步使用。 */
function prepareShareCard(page, url) {
  if (!page || !url) return Promise.resolve('');
  const pending = prefetchShareCard(url).then((path) => {
    if (path) page._shareCardPath = path;
    return path;
  });
  page._shareCardPromise = pending;
  return pending;
}

/**
 * 组装转发卡片：优先使用已下载的顶部卡片图；尚未完成时返回兜底 Logo 与限时 promise，
 * 避免微信在未提供 imageUrl 时默认截取页面。
 */
function shareCardPayload(base, page) {
  const fallback = require('./assets').shareLogoUrl();
  const readyPath = page && page._shareCardPath;
  if (readyPath) return Object.assign({}, base, { imageUrl: readyPath });
  const pending = (page && page._shareCardPromise) || Promise.resolve('');
  let timer = null;
  const timeout = new Promise((resolve) => {
    timer = setTimeout(() => resolve(''), 2200);
  });
  const promise = Promise.race([pending.catch(() => ''), timeout]).then((path) => {
    if (timer) clearTimeout(timer);
    return Object.assign({}, base, { imageUrl: path || fallback });
  });
  return Object.assign({}, base, { imageUrl: fallback, promise });
}

module.exports = {
  cardFilePath,
  prefetchShareCard,
  prepareShareCard,
  shareCardPayload,
};
