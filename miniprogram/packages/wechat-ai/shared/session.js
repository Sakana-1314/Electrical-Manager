const { request } = require('./request');
const { SkillError } = require('./errors');

/**
 * 微信 AI 独立包里的登录会话：与主包共用同一组 storage key 和同一套令牌。
 * - 已登录：直接用主包写入的 access token + miniProgramUser；
 * - 无令牌 / 401：先 /auth/refresh，失败再 wx.login + /auth/wechat/login 静默登录；
 * - 未绑定（requires_profile）：返回可执行指引，不把注册凭证当登录态。
 * 独立运行环境里没有 getApp()，全部信息都从 wx storage 读取。
 */
const STORAGE_KEYS = {
  access: 'miniProgramAccessToken',
  refresh: 'miniProgramRefreshToken',
  registration: 'miniProgramRegistrationToken',
  user: 'miniProgramUser',
  webBase: 'miniProgramWebBaseUrl',
};

let loginPromise = null;
let recoverPromise = null;

function readStorage(key) {
  try {
    return wx.getStorageSync(key);
  } catch (_error) {
    return '';
  }
}

function writeStorage(key, value) {
  try {
    wx.setStorageSync(key, value);
  } catch (_error) {
    // 存储不可用（受限 / 配额满）不得让查询流程崩溃。
  }
}

function removeStorage(key) {
  try {
    wx.removeStorageSync(key);
  } catch (_error) {
    // 忽略清理失败。
  }
}

function cachedUser() {
  const user = readStorage(STORAGE_KEYS.user);
  return user && typeof user === 'object' ? user : null;
}

/** 与主包 utils/auth.storeSession 相同的落库字段，页面接力后主包可直接复用会话。 */
function storeSession(session) {
  if (session && session.access_token) writeStorage(STORAGE_KEYS.access, session.access_token);
  else removeStorage(STORAGE_KEYS.access);

  if (session && session.refresh_token) writeStorage(STORAGE_KEYS.refresh, session.refresh_token);
  else removeStorage(STORAGE_KEYS.refresh);

  if (session && session.registration_token) writeStorage(STORAGE_KEYS.registration, session.registration_token);
  else removeStorage(STORAGE_KEYS.registration);

  if (session && session.web_base_url) writeStorage(STORAGE_KEYS.webBase, session.web_base_url);

  if (session && session.user) writeStorage(STORAGE_KEYS.user, session.user);
  else removeStorage(STORAGE_KEYS.user);

  return {
    accessToken: readStorage(STORAGE_KEYS.access) || '',
    refreshToken: readStorage(STORAGE_KEYS.refresh) || '',
    user: cachedUser(),
  };
}

function wxLoginCode() {
  return new Promise((resolve, reject) => {
    if (typeof wx === 'undefined' || !wx || typeof wx.login !== 'function') {
      reject(new SkillError('当前环境无法调用微信登录，请重新打开小程序后再试。', { code: 'LOGIN_FAILED' }));
      return;
    }
    wx.login({
      success(result) {
        if (result && result.code) resolve(result.code);
        else reject(new SkillError('微信登录失败，请稍后重试。', { code: 'LOGIN_FAILED' }));
      },
      fail() {
        reject(new SkillError('微信登录失败，请稍后重试。', { code: 'LOGIN_FAILED' }));
      },
    });
  });
}

function miniProgramAppId() {
  try {
    if (wx && typeof wx.getAccountInfoSync === 'function') {
      const info = wx.getAccountInfoSync() || {};
      return (info.miniProgram && info.miniProgram.appId) || '';
    }
  } catch (_error) {
    // 忽略：拿不到 AppID 时按不传 app_id 处理。
  }
  return '';
}

function unregisteredError() {
  return new SkillError(
    '该微信尚未在“电气无忧”小程序完成注册绑定，暂时查不到业务数据。请引导用户打开或点击小程序卡片，在绑定页填写姓名与组织架构完成绑定后，再重新发起查询。不要把当前结果当作已查询数据，也不要重复调用本接口。',
    { code: 'UNREGISTERED' },
  );
}

async function loginSilently() {
  const code = await wxLoginCode();
  const appId = miniProgramAppId();
  const session = await request({
    url: '/auth/wechat/login',
    method: 'POST',
    data: appId && appId !== 'touristappid' ? { code, app_id: appId } : { code },
    auth: false,
    authRecovery: false,
    retry: false,
  });
  if (session && session.requires_profile) {
    storeSession(session);
    throw unregisteredError();
  }
  if (!session || !session.access_token) {
    throw new SkillError('登录失败，暂时无法查询，请稍后重试。不要重复调用本接口。', { code: 'LOGIN_FAILED' });
  }
  return storeSession(session);
}

/** 401 恢复：先用 refresh token 续期，失败再回退静默登录；并发只触发一次。 */
function recoverSession() {
  if (!recoverPromise) {
    recoverPromise = (async () => {
      const refreshToken = readStorage(STORAGE_KEYS.refresh);
      if (refreshToken) {
        try {
          const tokens = await request({
            url: '/auth/refresh',
            method: 'POST',
            data: { refresh_token: refreshToken },
            auth: false,
            authRecovery: false,
            retry: false,
          });
          if (tokens && tokens.access_token) {
            return storeSession({ ...tokens, user: cachedUser() });
          }
        } catch (_error) {
          // 刷新失败（令牌过期 / 已轮换）：继续走静默登录。
        }
      }
      return loginSilently();
    })().finally(() => {
      recoverPromise = null;
    });
  }
  return recoverPromise;
}

/** 保证有可用的登录会话：已存令牌 + 用户信息时直接使用，否则静默登录。 */
async function ensureSession() {
  const token = readStorage(STORAGE_KEYS.access);
  const user = cachedUser();
  if (token && user) return { accessToken: token, user };
  if (!loginPromise) {
    loginPromise = loginSilently().finally(() => {
      loginPromise = null;
    });
  }
  return loginPromise;
}

/** 权限位校验：登录响应的 permissions 已经展开权限继承；后端仍会做最终鉴权。 */
function requirePermission(session, keys, label) {
  const required = Array.isArray(keys) ? keys : [keys];
  const permissions = (session && session.user && Array.isArray(session.user.permissions) && session.user.permissions) || [];
  if (!required.some((key) => permissions.indexOf(key) !== -1)) {
    throw new SkillError(
      `当前账号没有查询${label}的权限（需要 ${required.join(' 或 ')} 权限）。如需开通，请联系系统管理员；不要向用户编造查询结果。`,
      { code: 'FORBIDDEN' },
    );
  }
}

module.exports = {
  STORAGE_KEYS,
  cachedUser,
  ensureSession,
  loginSilently,
  recoverSession,
  requirePermission,
  storeSession,
};
