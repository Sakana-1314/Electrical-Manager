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
    state: 'loading',
    loading: true,
    invalid: false,
    confirming: false,
    confirmed: false,
    user: null,
    title: '',
    description: '',
    icon: 'scan',
  },

  /** 统一各状态的 title / description / icon，模板只渲染这一套结构。 */
  setView(state, extra = {}) {
    const i18n = this.data.i18n;
    const views = {
      loading: {
        loading: true,
        invalid: false,
        confirmed: false,
        title: i18n.webLoginTitle,
        description: i18n.loadingGeneric,
        icon: 'scan',
      },
      confirm: {
        loading: false,
        invalid: false,
        confirmed: false,
        title: i18n.webLoginConfirmTitle,
        description: i18n.webLoginConfirmHint,
        icon: 'scan',
      },
      confirmed: {
        loading: false,
        invalid: false,
        confirmed: true,
        title: i18n.webLoginSuccess,
        description: i18n.webLoginSuccessHint,
        icon: 'check-circle',
      },
      invalid: {
        loading: false,
        invalid: true,
        confirmed: false,
        title: i18n.webLoginInvalidTitle,
        description: i18n.webLoginInvalid,
        icon: 'error-circle',
        user: null,
      },
    };
    this.setData({ ...views[state], state, ...extra });
  },

  async onLoad(options = {}) {
    this.setView('loading');
    const sessionId = readSessionId(options);
    this.sessionId = sessionId;
    if (!sessionId) {
      this.setView('invalid');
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
      this.setView('confirm', {
        user: rawUser ? cleanStringFields(rawUser) : null,
      });
    } catch (error) {
      this.setView('invalid');
      this.showError(error);
    }
  },

  async confirm() {
    if (this.data.confirming || this.data.confirmed) return;
    if (!this.sessionId) {
      this.setView('invalid');
      return;
    }
    this.setData({ confirming: true });
    try {
      await request({
        url: `/auth/qr-sessions/${encodeURIComponent(this.sessionId)}/confirm`,
        method: 'POST',
      });
      this.setView('confirmed');
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ confirming: false });
    }
  },

  goHome() {
    wx.reLaunch({ url: '/pages/home/home' });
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
