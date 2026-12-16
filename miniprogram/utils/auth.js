const { request } = require('./request');
const { t } = require('./i18n');

function wxLogin() {
  return new Promise((resolve, reject) => {
    wx.login({
      success(result) {
        if (result.code) {
          resolve(result.code);
          return;
        }
        reject(new Error(t('wxLoginFailed')));
      },
      fail(error) {
        reject(new Error(error.errMsg || t('wxLoginFailed')));
      },
    });
  });
}

async function loginSilently() {
  const code = await wxLogin();
  let appId = '';
  try {
    appId = wx.getAccountInfoSync().miniProgram.appId;
  } catch (error) {
    appId = '';
  }
  const session = await request({
    url: '/auth/wechat/login',
    method: 'POST',
    data: appId && appId !== 'touristappid' ? { code, app_id: appId } : { code },
    auth: false,
  });
  storeSession(session);
  return session;
}

/**
 * 统一登录态续期：用 refresh token 调 /auth/refresh 换取同款 access + refresh 令牌对。
 * 登录响应里的 user / web_base_url 一并保留，供页面继续使用。
 */
async function refreshAccessToken() {
  const refreshToken = wx.getStorageSync('miniProgramRefreshToken');
  if (!refreshToken) throw new Error(t('loginRequired'));
  const tokens = await request({
    url: '/auth/refresh',
    method: 'POST',
    data: { refresh_token: refreshToken },
    auth: false,
  });
  const storedUser = wx.getStorageSync('miniProgramUser') || null;
  const session = storeSession({
    access_token: tokens.access_token,
    refresh_token: tokens.refresh_token,
    token_type: tokens.token_type,
    user: storedUser,
    requires_profile: false,
  });
  return session;
}

/**
 * 写入会话：所有登录方式（密码 / 扫码 / 微信登录 / 注册完成 / 刷新令牌）都使用
 * 同一套 access_token + refresh_token + user 结构。
 */
function storeSession(session) {
  if (session.access_token) {
    wx.setStorageSync('miniProgramAccessToken', session.access_token);
  } else {
    wx.removeStorageSync('miniProgramAccessToken');
  }
  if (session.refresh_token) {
    wx.setStorageSync('miniProgramRefreshToken', session.refresh_token);
  } else {
    wx.removeStorageSync('miniProgramRefreshToken');
  }
  if (session.registration_token) {
    wx.setStorageSync('miniProgramRegistrationToken', session.registration_token);
  } else {
    wx.removeStorageSync('miniProgramRegistrationToken');
  }
  if (session.web_base_url) {
    wx.setStorageSync('miniProgramWebBaseUrl', session.web_base_url);
  }
  if (session.user) {
    wx.setStorageSync('miniProgramUser', session.user);
  } else {
    wx.removeStorageSync('miniProgramUser');
  }
  const app = typeof getApp === 'function' ? getApp() : null;
  const user = session.user || wx.getStorageSync('miniProgramUser') || null;
  const webBaseUrl = session.web_base_url || wx.getStorageSync('miniProgramWebBaseUrl') || '';
  const normalized = { ...session, user, web_base_url: webBaseUrl };
  if (app) {
    app.globalData.user = user;
    app.globalData.authPromise = Promise.resolve(normalized);
  }
  return normalized;
}

module.exports = {
  loginSilently,
  refreshAccessToken,
  storeSession,
};
