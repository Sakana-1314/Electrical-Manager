const { apiBaseUrl } = require('../config/api');
const { getLocale, t } = require('./i18n');
const { buildRedirectQuery, getCurrentPageUrl } = require('./navigation');

const errorMessageKeys = {
  FORBIDDEN: 'forbidden',
  INVALID_TOKEN: 'invalidToken',
  MINI_PROGRAM_REGISTRATION_DISABLED: 'registrationClosed',
  UNAUTHORIZED: 'loginRequired',
};

// 这些认证类错误码优先使用本地化文案；其余错误优先展示服务端 message（保留字段级细节）。
const localizedPriorityCodes = new Set(['INVALID_TOKEN', 'UNAUTHORIZED', 'MINI_PROGRAM_REGISTRATION_DISABLED']);

function formatApiError(payload, fallbackKey) {
  const data = payload && typeof payload === 'object' ? payload : {};
  const code = data.code;
  const details = data.details;
  const localizedKey = errorMessageKeys[code];
  let message = '';
  if (localizedKey && localizedPriorityCodes.has(code)) {
    message = t(localizedKey);
  } else if (typeof data.message === 'string') {
    message = data.message.trim();
  }
  if (!message && localizedKey) message = t(localizedKey);
  if (!message) message = t(fallbackKey || 'requestFailed');

  const fieldErrors = details && Array.isArray(details.errors) ? details.errors : [];
  if (fieldErrors.length) {
    const parts = fieldErrors
      .slice(0, 3)
      .map((item) => {
        const loc = Array.isArray(item.loc) ? item.loc.slice(1).filter(Boolean).join('.') : '';
        const msg = typeof item.msg === 'string' ? item.msg : '';
        if (!msg) return '';
        return loc ? `${loc}: ${msg}` : msg;
      })
      .filter(Boolean);
    if (parts.length) message = `${message}（${parts.join('；')}）`;
  }
  return { message, code, details };
}

function apiError(statusCode, payload, fallbackKey) {
  const info = formatApiError(payload, fallbackKey);
  const error = new Error(info.message);
  error.code = info.code;
  error.statusCode = statusCode;
  if (info.details !== undefined) error.details = info.details;
  return error;
}

// 模块级单例：并发的 401 只触发一次静默重登。
let refreshPromise = null;

// 弱网策略，与 Web 端 `web/src/api/retry.ts` 同一套参数：
// 单次 30s、最多 6 次尝试（首次 + 5 次重试）、600ms 起每次 ×1.5，只重试网络类失败。
const REQUEST_TIMEOUT_MS = 30000;
/** 图片上传包体大又不自动重放，单次给足时间（微信默认 60s）。 */
const UPLOAD_TIMEOUT_MS = 120000;
const MAX_ATTEMPTS = 6;
/** 服务端尚未受理的网络类失败：连接超时 / 网关与上游抖动。429 / 500 不重试。 */
const RETRYABLE_STATUS = [408, 502, 503, 504];
const BASE_DELAY_MS = 600;
const DELAY_FACTOR = 1.5;
const MAX_DELAY_MS = 5000;
/** 安全方法不参与幂等：只有非安全请求必须携带 Idempotency-Key。 */
const IDEMPOTENT_METHODS = ['GET', 'HEAD', 'OPTIONS'];

/** 写请求的幂等键：一次逻辑请求一个，自动重试沿用同一个（服务端按键去重）。 */
function idempotencyKeyFor(options) {
  if (!options._idempotencyKey) {
    options._idempotencyKey = `mp-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  }
  return options._idempotencyKey;
}

/** 可重放 = 未被显式关闭（写请求带幂等键，服务端按键去重）。 */
function isReplayable(options) {
  return options.retry !== false;
}

/** 第 n 次重试前的等待时长（n 从 1 起）：600ms × 1.5^(n-1)，单次上限 5s。 */
function retryDelayMs(attempt) {
  return Math.round(Math.min(BASE_DELAY_MS * Math.pow(DELAY_FACTOR, attempt - 1), MAX_DELAY_MS));
}

function clearAuthStorage() {
  wx.removeStorageSync('miniProgramAccessToken');
  wx.removeStorageSync('miniProgramRefreshToken');
  wx.removeStorageSync('miniProgramRegistrationToken');
  wx.removeStorageSync('miniProgramUser');
}

/**
 * 给 URL 带上当前申购项目（?project_id=，业务查询字段，不再放请求头）。
 *
 * 与 token 一样每次尝试都重新读取：项目重新解析后重试才能带上新项目。
 * 调用方显式传了 project_id（GET 查询参数 data 或 URL）时以调用方为准，不再注入当前项目；
 * 列表默认传 project_id=all 表示跨项目，不能回退成当前项目。
 * 物料编码库 / 周期计划模板 / 分享链接 / 导出任务已改为全局数据，不再自动带项目参数。
 * 懒加载 project.js 以打破 request.js <-> project.js 的顶层循环依赖（CommonJS 按调用时机求值）。
 */
const PROJECT_SCOPED_PATH = /^\/procurement\/(plans|records|record-sync)(\/|$)/;

function hasExplicitProjectId(url, data) {
  if (url && /[?&]project_id=/.test(url)) return true;
  return Boolean(
    data &&
      typeof data === 'object' &&
      Object.prototype.hasOwnProperty.call(data, 'project_id') &&
      data.project_id !== undefined &&
      data.project_id !== null,
  );
}

function needsProjectQuery(url) {
  return PROJECT_SCOPED_PATH.test(url);
}

function withProjectQuery(url, data) {
  if (!needsProjectQuery(url)) return url;
  if (hasExplicitProjectId(url, data)) return url;
  const { getCurrentProjectId } = require('./project');
  const projectId = getCurrentProjectId();
  if (!projectId) return url;
  return `${url}${url.indexOf('?') >= 0 ? '&' : '?'}project_id=${encodeURIComponent(projectId)}`;
}

/**
 * 统一登录态续期（并发只触发一次）：先用 refresh token 调 /auth/refresh 续期；
 * 续期失败（令牌过期 / 已轮换 / 缺失）再回退到微信静默登录。request 与 uploadImage 共用。
 * 懒加载 auth.js 以打破 auth.js <-> request.js 顶层循环依赖（CommonJS 按调用时机求值）。
 */
function refreshSessionAndRetry() {
  if (!refreshPromise) {
    const auth = require('./auth');
    refreshPromise = auth
      .refreshAccessToken()
      .catch(() => auth.loginSilently())
      .then((session) => {
        refreshPromise = null;
        // 静默重登后发现账号未绑定：跳绑定页，绑定后回跳原页面。
        if (session && session.requires_profile) {
          const currentPageUrl = getCurrentPageUrl();
          const redirect = currentPageUrl ? buildRedirectQuery(currentPageUrl) : '';
          wx.reLaunch({
            url: redirect ? `/pages/bind/bind?redirect=${redirect}` : '/pages/bind/bind',
          });
        }
        return session;
      })
      .catch((error) => {
        refreshPromise = null;
        if (error.code === 'MINI_PROGRAM_REGISTRATION_DISABLED') {
          clearAuthStorage();
          wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        }
        throw error;
      });
  }
  return refreshPromise;
}

// 模块级单例：并发的 PROJECT_DISABLED / PROJECT_NOT_FOUND 只重新解析一次项目。
let projectRecoveryPromise = null;

/**
 * 项目恢复（并发只触发一次）：清掉失效的当前项目，重新拉项目列表并落到可用项目
 * （通常是默认项目 P05）。与静默重登共用「单次重试」的思路，两者标志位独立
 * （`_retried` / `_projectRetried`），不会互相触发成环。
 *
 * ensureProject 自身吞掉异常，正常不会失败；这里仍兜底重置单例，避免一次意外把后续恢复永久卡住。
 */
function recoverCurrentProject() {
  if (projectRecoveryPromise) return projectRecoveryPromise;
  const { clearCurrentProject, ensureProject } = require('./project');
  clearCurrentProject();
  projectRecoveryPromise = ensureProject({ force: true })
    .then((projectId) => {
      projectRecoveryPromise = null;
      return projectId;
    })
    .catch((error) => {
      projectRecoveryPromise = null;
      throw error;
    });
  return projectRecoveryPromise;
}

function requestOnce(options) {
  // 可恢复的鉴权失败仅发生在：需要鉴权且未显式传入 token。
  // auth:false（登录/设置接口）与显式 options.token（绑定页注册 token）不参与重登重试。
  const canRetry = options.auth !== false && !options.token;
  const method = (options.method || 'GET').toUpperCase();

  return new Promise((resolve, reject) => {
    /** 还有额度就退避后重发一次；返回 false 表示这次失败该抛给调用方了。 */
    function retryIfPossible(response) {
      const attemptsMade = options._attempt || 0;
      if (attemptsMade + 1 >= MAX_ATTEMPTS) return false;
      if (!isReplayable(options)) return false;
      // 有响应时只看状态码；没有响应（fail 回调）即连接层失败，值得换条连接再试。
      if (response && RETRYABLE_STATUS.indexOf(response.statusCode) < 0) return false;
      options._attempt = attemptsMade + 1;
      if (options._attempt >= 2) {
        wx.showToast({ title: '网络不稳定，正在重试', icon: 'none', duration: 1200 });
      }
      setTimeout(doRequest, retryDelayMs(options._attempt));
      return true;
    }

    function doRequest() {
      // 申购接口要求显式 ?project_id=：首次请求前若本机还没有项目，先解析一次再发出。
      // 调用方显式给了 project_id（含 all）时不需要当前项目，跳过解析。
      if (
        needsProjectQuery(options.url) &&
        !options._projectResolved &&
        !hasExplicitProjectId(options.url, options.data)
      ) {
        const { getCurrentProjectId, ensureProject } = require('./project');
        if (!getCurrentProjectId()) {
          options._projectResolved = true;
          ensureProject()
            .catch(() => null)
            .then(() => doRequest());
          return;
        }
      }
      // 每次重试都重新读取 token，重登后自动带上新 token。
      const token = options.token || wx.getStorageSync('miniProgramAccessToken');
      const headers = {
        'content-type': 'application/json',
        'Accept-Language': getLocale(),
        ...(options.header || {}),
      };
      if (token && options.auth !== false) {
        headers.Authorization = `Bearer ${token}`;
      }
      if (IDEMPOTENT_METHODS.indexOf(method) < 0 && !headers['Idempotency-Key']) {
        headers['Idempotency-Key'] = idempotencyKeyFor(options);
      }

      wx.request({
        url: `${apiBaseUrl}${withProjectQuery(options.url, options.data)}`,
        method: options.method || 'GET',
        data: options.data,
        header: headers,
        timeout: REQUEST_TIMEOUT_MS,
        success(response) {
          if (response.statusCode >= 200 && response.statusCode < 300) {
            resolve(response.data);
            return;
          }

          const code = response.data?.code;

          // 注册关闭：全局处理，清空凭证并跳转。
          if (code === 'MINI_PROGRAM_REGISTRATION_DISABLED') {
            clearAuthStorage();
            wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
          }

          // 静默重登 + 单次重试：token 缺失或过期（UNAUTHORIZED / INVALID_TOKEN）。
          if (
            response.statusCode === 401 &&
            canRetry &&
            !options._retried &&
            (code === 'UNAUTHORIZED' || code === 'INVALID_TOKEN')
          ) {
            options._retried = true;
            refreshSessionAndRetry()
              .then((session) => {
                // 重登发现未绑定：已跳绑定页，不再重试，避免弹「请先登录」干扰跳转。
                if (session && session.requires_profile) {
                  const error = new Error(t('loginRequired'));
                  error.code = 'UNAUTHORIZED';
                  error.statusCode = 401;
                  reject(error);
                  return;
                }
                doRequest();
              })
              .catch(reject);
            return;
          }

          // 不可恢复的 401（重试后仍失败等）：仅丢弃已失效的 access token，不循环。
          if (response.statusCode === 401 && canRetry) {
            wx.removeStorageSync('miniProgramAccessToken');
          }

          // 项目被停用 / 已删除：清掉本地项目、重新解析一次后重发。
          // 显式传了 project_id 的请求（如列表 project_id=all）不受当前项目影响，
          // 不触发恢复，也不在重试时注入当前项目。
          if (
            !hasExplicitProjectId(options.url, options.data) &&
            (code === 'PROJECT_DISABLED' || code === 'PROJECT_NOT_FOUND') &&
            !options._projectRetried
          ) {
            options._projectRetried = true;
            recoverCurrentProject()
              .then(() => doRequest())
              .catch(reject);
            return;
          }

          // 服务端尚未受理：可重放的请求换个时机重发，不必让用户手点重试。
          if (retryIfPossible(response)) return;

          reject(apiError(response.statusCode, response.data, 'requestFailed'));        },
        fail(error) {
          // 断网 / 超时 / 连接被重置：换条连接再试，成功概率比直接报错高得多。
          if (retryIfPossible()) return;
          reject(new Error(error.errMsg || t('networkFailed')));
        },
      });
    }

    doRequest();
  });
}

/**
 * 下载受保护图片（详情分享卡片 PNG），返回 ArrayBuffer。
 *
 * 与 request 共用统一登录令牌与 401 静默重登重试；只发 GET，不附带申购项目查询参数。
 */
function downloadBinary(url) {
  return new Promise((resolve, reject) => {
    const state = { retried: false };
    function doRequest() {
      const token = wx.getStorageSync('miniProgramAccessToken');
      const header = { 'Accept-Language': getLocale() };
      if (token) header.Authorization = `Bearer ${token}`;
      wx.request({
        url: `${apiBaseUrl}${url}`,
        method: 'GET',
        responseType: 'arraybuffer',
        header,
        timeout: REQUEST_TIMEOUT_MS,
        success(response) {
          if (response.statusCode >= 200 && response.statusCode < 300 && response.data) {
            resolve(response.data);
            return;
          }
          if (response.statusCode === 401 && !state.retried) {
            state.retried = true;
            refreshSessionAndRetry()
              .then((session) => {
                if (session && session.requires_profile) {
                  reject(new Error(t('loginRequired')));
                  return;
                }
                doRequest();
              })
              .catch(reject);
            return;
          }
          reject(new Error(t('requestFailed')));
        },
        fail(error) {
          reject(new Error(error.errMsg || t('networkFailed')));
        },
      });
    }
    doRequest();
  });
}

/**
 * 上传图片（multipart），返回图片对象。
 *
 * wx.uploadFile 的响应体是字符串，这里统一解析成对象；错误处理与 request 一致
 * （401 静默重登后重试一次，其余按错误码映射成本地化提示）。
 *
 * 小程序与网页端共用同一枚访问令牌，`url` 可以是小程序上传接口或网页端 `/files/images`。
 * 包体大 + 弱网慢，且上传不做自动重放（重发会重复建附件），因此单次给足时间，
 * 与网页端导入类请求的 120s 口径一致；`retry` 对上传无效。
 */
function uploadImage(filePath, options = {}) {
  const url = options.url || '/files/images';
  // 上传同样是写请求：带统一幂等键，401 续期重试时沿用同一个键。
  idempotencyKeyFor(options);

  return new Promise((resolve, reject) => {
    function doUpload() {
      const token = wx.getStorageSync('miniProgramAccessToken');
      const header = {
        'Accept-Language': getLocale(),
        'Idempotency-Key': idempotencyKeyFor(options),
      };
      if (token) {
        header.Authorization = `Bearer ${token}`;
      }
      wx.uploadFile({
        url: `${apiBaseUrl}${withProjectQuery(url)}`,
        filePath,
        name: 'file',
        header,
        timeout: UPLOAD_TIMEOUT_MS,
        success(response) {
          let payload = response.data;
          try {
            payload = JSON.parse(response.data);
          } catch (_error) {
            payload = null;
          }
          if (response.statusCode >= 200 && response.statusCode < 300 && payload) {
            resolve(payload);
            return;
          }
          const code = payload && payload.code;
          if (
            response.statusCode === 401 &&
            !options._retried &&
            (code === 'UNAUTHORIZED' || code === 'INVALID_TOKEN')
          ) {
            options._retried = true;
            refreshSessionAndRetry()
              .then((session) => {
                if (session && session.requires_profile) {
                  const error = new Error(t('loginRequired'));
                  error.code = 'UNAUTHORIZED';
                  error.statusCode = 401;
                  reject(error);
                  return;
                }
                doUpload();
              })
              .catch(reject);
            return;
          }

          // 项目被停用 / 已删除：与 request 同一套恢复，重新解析项目后重传一次。
          if (
            !hasExplicitProjectId(url) &&
            (code === 'PROJECT_DISABLED' || code === 'PROJECT_NOT_FOUND') &&
            !options._projectRetried
          ) {
            options._projectRetried = true;
            recoverCurrentProject()
              .then(() => doUpload())
              .catch(reject);
            return;
          }

          reject(apiError(response.statusCode, payload, 'uploadFailed'));
        },
        fail(error) {
          reject(new Error(error.errMsg || t('networkFailed')));
        },
      });
    }

    doUpload();
  });
}

// 同一时刻完全相同的 GET 只发一次：页面 onLoad / onShow / 下拉刷新叠在一起时共用同一条在途请求。
// 只合并「在途」的，响应一回来就移除，所以不会拿到过期数据；写请求不参与。
const inflightGets = new Map();

function requestKey(options) {
  const { getCurrentProjectId } = require('./project');
  return JSON.stringify([
    options.url,
    options.data || null,
    options.token || wx.getStorageSync('miniProgramAccessToken') || '',
    getCurrentProjectId(),
    getLocale(),
  ]);
}

function request(options) {
  const method = (options.method || 'GET').toUpperCase();
  if (method !== 'GET' || options.dedupe === false) return requestOnce(options);
  const key = requestKey(options);
  const existing = inflightGets.get(key);
  if (existing) return existing;
  const promise = requestOnce(options).finally(() => inflightGets.delete(key));
  inflightGets.set(key, promise);
  return promise;
}

// 筛选项 / 表单选项这类变化很慢的只读数据：会话内短时缓存，进出列表页不再每次都请求。
// 失败不缓存；换项目、换语言、换账号（token）后自然 miss。
const CACHE_TTL_MS = 120000;
const responseCache = new Map();

function requestCached(options, ttlMs = CACHE_TTL_MS) {
  const key = requestKey(options);
  const hit = responseCache.get(key);
  if (hit && Date.now() - hit.at < ttlMs) return hit.promise;
  const promise = request(options);
  responseCache.set(key, { at: Date.now(), promise });
  promise.catch(() => {
    if (responseCache.get(key) && responseCache.get(key).promise === promise) {
      responseCache.delete(key);
    }
  });
  return promise;
}

/** 写操作成功后让相关缓存失效（不传前缀则清空）。 */
function clearRequestCache(urlPrefix) {
  responseCache.forEach((_value, key) => {
    if (!urlPrefix || key.indexOf(`["${urlPrefix}`) === 0) responseCache.delete(key);
  });
}

module.exports = {
  request,
  requestCached,
  clearRequestCache,
  downloadBinary,
  uploadImage,
  formatApiError,
};
