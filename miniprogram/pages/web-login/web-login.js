const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../utils/request');
const { buildRedirectQuery } = require('../../utils/navigation');
const { getMessages, t } = require('../../utils/i18n');
const { cleanStringFields } = require('../../utils/display');
const Toast = toastModule.default || toastModule;

/** 小程序码 scene / 链接参数里的 session 值：可能是 URL 编码的紧凑 UUID。 */
function readSessionId(options = {}) {
  const raw = options.scene || options.session || '';
  try {
    return decodeURIComponent(String(raw)).trim();
  } catch (_error) {
    return '';
  }
}

Page({
  data: {
    i18n: getMessages(),
    loading: true,
    invalid: false,
    confirming: false,
    confirmed: false,
    user: null,
  },

  async onLoad(options = {}) {
    const sessionId = readSessionId(options);
    this.sessionId = sessionId;
    if (!sessionId) {
      this.setData({ loading: false, invalid: true });
      return;
    }
    try {
      const app = getApp();
      const session = await app.globalData.authPromise;
      if (session.registration_disabled) {
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(
          `/pages/web-login/web-login?scene=${encodeURIComponent(sessionId)}`,
        );
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      const rawUser = session.user || app.globalData.user;
      this.setData({
        loading: false,
        user: rawUser ? cleanStringFields(rawUser) : null,
      });
    } catch (error) {
      this.setData({ loading: false, invalid: true });
      this.showError(error);
    }
  },

  async confirm() {
    if (this.data.confirming || this.data.confirmed) return;
    if (!this.sessionId) {
      this.setData({ invalid: true });
      return;
    }
    this.setData({ confirming: true });
    try {
      await request({
        url: `/auth/qr-sessions/${encodeURIComponent(this.sessionId)}/confirm`,
        method: 'POST',
      });
      this.setData({ confirmed: true });
      Toast({
        context: this,
        selector: '#web-login-toast',
        message: t('webLoginSuccess'),
        theme: 'success',
        direction: 'column',
      });
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ confirming: false });
    }
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#web-login-toast',
      message: error.message || t('webLoginFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
