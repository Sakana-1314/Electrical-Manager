const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../utils/request');
const { getMessages, t } = require('../../utils/i18n');
const { cleanStringFields } = require('../../utils/display');
const { resolveMcpJson, resolveMcpUrl } = require('../../utils/mcp');
const { ensureProject, getCurrentProjectId } = require('../../utils/project');
const { uploadTime: buildUploadTime } = require('../../config/build-info');
const Toast = toastModule.default || toastModule;

function formatDateTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return t('unknown');
  }
  const pad = (part) => String(part).padStart(2, '0');
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

/** 网页版站点地址（登录响应 web_base_url 优先，本机缓存兜底），去掉末尾斜杠。 */
function resolveWebBaseUrl(session) {
  return String(
    (session && session.web_base_url) || wx.getStorageSync('miniProgramWebBaseUrl') || '',
  )
    .trim()
    .replace(/\/+$/, '');
}

Page({
  data: {
    loading: true,
    failed: false,
    user: null,
    // MCP 地址 / JSON 配置（令牌读取接口每次回显已保存的接口令牌）
    mcpLoading: false,
    mcpFailed: false,
    mcpUrl: '',
    mcpJson: '',
    /** 网页版站点地址（复制网页版链接用）。 */
    webBaseUrl: '',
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
        webBaseUrl: resolveWebBaseUrl(session),
        loading: false,
      });
      void this.loadMcpToken();
    } catch (_error) {
      this.setData({ loading: false, failed: true });
    }
  },

  retry() {
    void this.loadProfile();
  },

  /** 读取当前用户的接口令牌（首次自动生成，不轮换），生成 MCP 地址与 JSON 配置。 */
  loadMcpToken() {
    if (this.mcpLoadPromise) return this.mcpLoadPromise;
    this.setData({ mcpLoading: true, mcpFailed: false });
    const promise = (async () => {
      try {
        const info = await request({ url: '/auth/me/api-token' });
        const token = String((info && info.api_token) || '');
        if (!token) throw new Error(t('mcpConfigLoadFailed'));
        this.setData({
          mcpUrl: resolveMcpUrl(token),
          mcpJson: resolveMcpJson(token),
          mcpLoading: false,
        });
      } catch (_error) {
        this.setData({ mcpLoading: false, mcpFailed: true, mcpUrl: '', mcpJson: '' });
      } finally {
        this.mcpLoadPromise = null;
      }
    })();
    this.mcpLoadPromise = promise;
    return promise;
  },

  /** 静默写入剪贴板（按既有复制约定不弹提示）。 */
  copyText(value) {
    if (!value) return;
    wx.setClipboardData({
      data: value,
      success: () => {
        if (typeof wx.hideToast === 'function') wx.hideToast();
      },
    });
  },

  showError(message) {
    Toast({
      context: this,
      selector: '#profile-toast',
      message,
      theme: 'error',
      direction: 'column',
    });
  },

  /** 复制 MCP 配置；尚未就绪时先重新读取令牌，仍失败则提示。 */
  async copyMcp(field) {
    if (!this.data[field]) await this.loadMcpToken();
    const value = this.data[field];
    if (!value) {
      this.showError(t('mcpConfigLoadFailed'));
      return;
    }
    this.copyText(value);
  },

  copyMcpUrl() {
    return this.copyMcp('mcpUrl');
  },

  copyMcpJson() {
    return this.copyMcp('mcpJson');
  },

  copyWebVersionLink() {
    this.copyText(this.data.webBaseUrl);
  },

  /**
   * 进入网页版：先创建一次性登录交接码，再在当前小程序内打开 `/web-open?code=…`
   * 由网页兑换完整会话。
   *
   * 小程序与网页端共用同一套登录态令牌（同一用户、同一权限位）；网页用一次性 code
   * 换取与密码登录一致的 access + refresh 令牌对，不把长期令牌放进地址栏。
   * 网页地址来自登录响应（`web_base_url`，后端 `APP_WEB_BASE_URL`）。
   *
   * 用本小程序的 `pages/web-open` 页面承载 `web-view`（需在小程序后台配置业务域名），
   * 不再唤起中转小程序；同时把已解析的当前项目 id 一并带给网页，避免申购写操作缺 project_id。
   */
  async openWebVersion() {
    if (this.data.openingWeb) return;
    this.setData({ openingWeb: true });
    try {
      const session = await getApp().globalData.authPromise;
      const accessToken = String(
        (session && session.access_token) || wx.getStorageSync('miniProgramAccessToken') || '',
      );
      const webBaseUrl = resolveWebBaseUrl(session);
      if (!accessToken || !webBaseUrl) throw new Error(t('webOpenFailed'));
      const [handoff] = await Promise.all([
        request({ url: '/auth/handoff-codes', method: 'POST' }),
        ensureProject(),
      ]);
      const code = String((handoff && handoff.code) || '');
      if (!code) throw new Error(t('webOpenFailed'));
      const projectId = getCurrentProjectId();
      const query = [`code=${encodeURIComponent(code)}`, 'path=/'];
      if (projectId) query.push(`project_id=${projectId}`);
      const url = `${webBaseUrl}/web-open?${query.join('&')}`;
      const opened = await new Promise((resolve) => {
        wx.navigateTo({
          url: `/pages/web-open/web-open?url=${encodeURIComponent(url)}`,
          success: () => resolve(true),
          fail: () => resolve(false),
        });
      });
      if (!opened) throw new Error(t('webOpenFailed'));
    } catch (error) {
      this.showError((error && error.message) || t('webOpenFailed'));
    } finally {
      this.setData({ openingWeb: false });
    }
  },
});
