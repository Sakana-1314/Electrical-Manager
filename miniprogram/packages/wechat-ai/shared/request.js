const { apiBaseUrl } = require('./env');

/**
 * 微信 AI 独立分包里的轻量请求封装（只读业务接口 + 登录/刷新 POST）。
 *
 * 主包 utils/request.js 不能在这里 require（独立分包不能依赖主包），
 * 这里只保留原子接口需要的部分：统一 /api/v1 域名、Bearer 令牌、写请求幂等键、
 * 20s 超时、网络/网关抖动单次重试，以及 401 时刷新令牌 / 静默重登后重试一次。
 * 域名由 config/index.js 经 scripts/sync-ai-config.js 生成到 ./env.js。
 */
const REQUEST_TIMEOUT_MS = 20000;
const MAX_ATTEMPTS = 2;
const RETRY_DELAY_MS = 400;
const RETRYABLE_STATUS = [408, 502, 503, 504];
const SAFE_METHODS = ['GET', 'HEAD', 'OPTIONS'];

function storageToken() {
  try {
    return wx.getStorageSync('miniProgramAccessToken') || '';
  } catch (_error) {
    return '';
  }
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function encodeQuery(data) {
  if (!data || typeof data !== 'object') return '';
  const parts = [];
  Object.keys(data).forEach((key) => {
    const value = data[key];
    if (value === undefined || value === null || value === '') return;
    if (Array.isArray(value)) {
      value.forEach((item) => {
        if (item !== undefined && item !== null && item !== '') {
          parts.push(`${encodeURIComponent(key)}=${encodeURIComponent(String(item))}`);
        }
      });
      return;
    }
    parts.push(`${encodeURIComponent(key)}=${encodeURIComponent(String(value))}`);
  });
  return parts.length ? `?${parts.join('&')}` : '';
}

function idempotencyKey() {
  return `skill-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function requestOnce(options) {
  const method = options.method;
  const token = options.token || (options.auth !== false ? storageToken() : '');
  const header = {
    'content-type': 'application/json',
    'Accept-Language': 'zh-CN',
    ...(options.header || {}),
  };
  if (token && options.auth !== false) header.Authorization = `Bearer ${token}`;
  if (SAFE_METHODS.indexOf(method) === -1 && !header['Idempotency-Key']) {
    header['Idempotency-Key'] = idempotencyKey();
  }
  const safeMethod = SAFE_METHODS.indexOf(method) !== -1;
  const url = `${apiBaseUrl}${options.url}${safeMethod ? encodeQuery(options.data) : ''}`;

  return new Promise((resolve, reject) => {
    wx.request({
      url,
      method,
      data: safeMethod ? undefined : options.data,
      header,
      timeout: options.timeout || REQUEST_TIMEOUT_MS,
      success(response) {
        const statusCode = response && response.statusCode;
        if (statusCode >= 200 && statusCode < 300) {
          resolve(response.data);
          return;
        }
        const body = (response && response.data) || {};
        const error = new Error(body.message || body.msg || '请求失败');
        error.code = body.code || body.error || 'REQUEST_FAILED';
        error.statusCode = statusCode || 0;
        reject(error);
      },
      fail(failure) {
        const error = new Error((failure && failure.errMsg) || '网络异常');
        error.code = 'NETWORK_ERROR';
        error.statusCode = 0;
        reject(error);
      },
    });
  });
}

/**
 * 发起请求。
 * @param {{url:string, method?:string, data?:object, auth?:boolean, authRecovery?:boolean, retry?:boolean, header?:object, timeout?:number}} options
 */
async function request(options = {}) {
  const method = String(options.method || 'GET').toUpperCase();
  const auth = options.auth !== false;
  const authRecovery = options.authRecovery !== false;
  const canRetry = options.retry !== false && SAFE_METHODS.indexOf(method) !== -1;
  const attempts = canRetry ? MAX_ATTEMPTS : 1;
  let attempt = 0;
  let authRetried = false;

  while (true) {
    attempt += 1;
    try {
      return await requestOnce({ ...options, method, auth });
    } catch (error) {
      if (
        error &&
        error.statusCode === 401 &&
        auth &&
        authRecovery &&
        !authRetried &&
        (error.code === 'UNAUTHORIZED' || error.code === 'INVALID_TOKEN')
      ) {
        authRetried = true;
        // 懒加载避免 request <-> session 顶层循环依赖。
        const { recoverSession } = require('./session');
        await recoverSession();
        attempt -= 1;
        continue;
      }
      const retryable = error && (error.code === 'NETWORK_ERROR' || RETRYABLE_STATUS.indexOf(error.statusCode) !== -1);
      if (retryable && attempt < attempts) {
        await sleep(RETRY_DELAY_MS);
        continue;
      }
      throw error;
    }
  }
}

module.exports = {
  encodeQuery,
  request,
};
