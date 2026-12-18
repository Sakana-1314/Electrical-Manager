const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../utils/request');
const { getMessages, t } = require('../../utils/i18n');
const { cleanStringFields } = require('../../utils/display');
const { uploadTime: buildUploadTime } = require('../../config/build-info');
const Toast = toastModule.default || toastModule;

// 御坂学习中转小程序的 appId：半屏打开它，由它的 web-view 承载网页版（业务域名已配置）。
const WEB_VERSION_APP_ID = 'wxb42fe32e6e071916';

function formatDateTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return t('unknown');
  }
  const pad = (part) => String(part).padStart(2, '0');
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

Page({
  data: {
    loading: true,
    failed: false,
    user: null,
    // 「进入网页版」按钮的请求中态
    openingWeb: false,
    miniProgramUpdatedAt: buildUploadTime || t('unknown'),
    i18n: getMessages(),
  },

  onLoad() {
    void this.loadProfile();
  },

  /**
   * 用户与功能模式：与首页共用 globalData（登录态 / 功能配置都已在进入前解析），
   * 页面间不经 URL 参数传数据。登录态异常时兜底读 globalData.user。
   */
  async loadProfile() {
    this.setData({ loading: true, failed: false });
    try {
      const app = getApp();
      let session = null;
      try {
        session = await app.globalData.authPromise;
      } catch (_error) {
        // 静默登录失败：退回 globalData.user 渲染，失败态由下方 user 判空兜底。
      }
      if (session && session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session && session.requires_profile) {
        wx.reLaunch({ url: '/pages/bind/bind' });
        return;
      }
      const user = (session && session.user) || getApp().globalData.user;
      if (!user) {
        throw new Error(t('requestFailed'));
      }
      // 权限位数量展示在账号信息里（管理端与小程序端共用同一套权限位）。
      const permissionCountLabel = t('permissionCount', { count: (user.permissions || []).length });
      this.setData({
        user: cleanStringFields({
          ...user,
          registered_at: formatDateTime(user.created_at),
        }),
        permissionCountLabel,
        loading: false,
      });
    } catch (_error) {
      this.setData({ loading: false, failed: true });
    }
  },

  retry() {
    void this.loadProfile();
  },

  /**
   * 进入网页版：先创建一次性登录交接码，再打开 `/web-open?code=…` 由网页兑换完整会话。
   *
   * 小程序与网页端共用同一套登录态令牌（同一用户、同一权限位）；网页用一次性 code
   * 换取与密码登录一致的 access + refresh 令牌对，不把长期令牌放进地址栏。
   * 网页地址来自登录响应（`web_base_url`，后端 `APP_WEB_BASE_URL`）。
   *
   * 为什么走中转小程序：本小程序的主体类型不支持 `web-view` 组件，没法自己内嵌网页；
   * 御坂学习小程序专门用 `web-view` 承载任意已配置域名的 H5，因此用
   * `wx.openEmbeddedMiniProgram` 半屏打开它，由它加载带 code 的 `/web-open` 地址。
   * 中转小程序不可用时直接提示失败（没有 web-view 兜底页）。
   */
  async openWebVersion() {
    if (this.data.openingWeb) return;
    this.setData({ openingWeb: true });
    try {
      const session = await getApp().globalData.authPromise;
      const accessToken = String(
        (session && session.access_token) || wx.getStorageSync('miniProgramAccessToken') || '',
      );
      const webBaseUrl = String(
        (session && session.web_base_url) || wx.getStorageSync('miniProgramWebBaseUrl') || '',
      ).replace(/\/+$/, '');
      if (!accessToken || !webBaseUrl) throw new Error(t('webOpenFailed'));
      const handoff = await request({ url: '/auth/handoff-codes', method: 'POST' });
      const code = String((handoff && handoff.code) || '');
      if (!code) throw new Error(t('webOpenFailed'));
      const projectId = getCurrentProjectId();
      const query = [`code=${encodeURIComponent(code)}`, 'path=/'];
      if (projectId) query.push(`project_id=${projectId}`);
      const url = `${webBaseUrl}/web-open?${query.join('&')}`;
      const webPath = `/packages/static-package/pages/web/web?url=${encodeURIComponent(url)}`;
      const opened = await new Promise((resolve) => {
        wx.openEmbeddedMiniProgram({
          appId: WEB_VERSION_APP_ID,
          path: webPath,
          envVersion: 'release',
          allowFullScreen: true,
          success: () => resolve(true),
          fail: () => resolve(false),
        });
      });
      if (!opened) throw new Error(t('webOpenFailed'));
    } catch (error) {
      Toast({
        context: this,
        selector: '#profile-toast',
        message: (error && error.message) || t('webOpenFailed'),
        theme: 'error',
        direction: 'column',
      });
    } finally {
      this.setData({ openingWeb: false });
    }
  },
});
