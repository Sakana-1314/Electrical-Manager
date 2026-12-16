const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../utils/request');
const { storeSession } = require('../../utils/auth');
const { REDIRECT_KEY, extractRedirect, takeRedirect } = require('../../utils/navigation');
const { getMessages, t } = require('../../utils/i18n');
const Toast = toastModule.default || toastModule;

Page({
  data: {
    displayName: '',
    organizations: [],
    organizationOptions: [],
    organizationPickerVisible: false,
    organizationPickerValue: [],
    organizationId: 0,
    organizationLabel: '',
    loading: false,
    buttonLabel: 'enterHome',
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    // 回跳目标：显式 redirect 参数优先（各页面在 requires_profile 时带上）；缺席时兜底读
    // 小程序启动参数——分享卡片等冷启动场景，启动路径就是接收方要去的页面。
    const redirect = extractRedirect(options) || this.takeLaunchRedirect();
    if (redirect) {
      wx.setStorageSync(REDIRECT_KEY, redirect);
    } else {
      wx.removeStorageSync(REDIRECT_KEY);
    }
    // 按钮文案随回跳目标变化：扫码出库 / 继续原页面 / 进入首页。
    this.setData({ buttonLabel: this.resolveButtonLabel(redirect) });
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (!session.requires_profile) {
        wx.reLaunch({ url: '/pages/home/home' });
        return;
      }
      await this.loadOrganizations();
    } catch (error) {
      this.showError(error);
    }
  },

  /** 拉取组织架构（注册凭证可读）：默认选中组织架构里的默认组织，用户可改选。 */
  async loadOrganizations() {
    let organizations = [];
    try {
      const result = await request({
        url: '/mini-program/organizations',
        token: wx.getStorageSync('miniProgramRegistrationToken'),
      });
      organizations = Array.isArray(result) ? result : [];
    } catch (_error) {
      // 组织列表加载失败不阻塞绑定：留空提交时后端会落到默认组织。
      organizations = [];
    }
    organizations = organizations.filter((item) => item && item.id);
    const defaultOrganization = organizations.find((item) => item.is_default);
    this.setData({
      organizations,
      organizationOptions: organizations.map((item) => ({
        label: `${'　'.repeat(Math.max(0, Number(item.level || 1) - 1))}${item.name}`,
        value: item.id,
      })),
      organizationId: defaultOrganization ? defaultOrganization.id : 0,
      organizationLabel: defaultOrganization ? defaultOrganization.name : '',
      organizationPickerValue: defaultOrganization ? [defaultOrganization.id] : [],
    });
  },

  /** 从小程序启动参数恢复目的页面：首页 / 绑定页自身不算目的地，其余 /pages/ 路径带回 query。 */
  takeLaunchRedirect() {
    let launch = null;
    try {
      launch = wx.getLaunchOptionsSync();
    } catch (_error) {
      return '';
    }
    const path = launch && launch.path ? `/${launch.path}` : '';
    // 分包页面的启动路径是 /packages/<组>/pages/...，同样可作为回跳目的地；
    // 首页 / 绑定页自身不算目的地。
    const inMainPackage = path.startsWith('/pages/');
    const inSubPackage = path.startsWith('/packages/');
    if (
      (!inMainPackage && !inSubPackage) ||
      path.startsWith('/pages/home/') ||
      path.startsWith('/pages/bind/')
    ) {
      return '';
    }
    const query = Object.keys(launch.query || {})
      .filter((key) => launch.query[key] !== undefined && launch.query[key] !== '')
      .map((key) => `${encodeURIComponent(key)}=${encodeURIComponent(String(launch.query[key]))}`)
      .join('&');
    return query ? `${path}?${query}` : path;
  },

  resolveButtonLabel(redirect) {
    if (getApp().globalData.pendingMaterialUuid) {
      return 'enterOutbound';
    }
    if (redirect) {
      return 'continueAfterBind';
    }
    return 'enterHome';
  },

  onNameChange(event) {
    this.setData({ displayName: event.detail.value });
  },

  openOrganizationPicker() {
    if (!this.data.organizationOptions.length) {
      Toast({
        context: this,
        selector: '#profile-toast',
        message: t('organizationRequired'),
        theme: 'warning',
        direction: 'column',
      });
      return;
    }
    this.setData({ organizationPickerVisible: true });
  },

  closeOrganizationPicker() {
    this.setData({ organizationPickerVisible: false });
  },

  /** 点遮罩或自动收起也会走 visible-change，必须同步回 data，否则下次点开不再弹出。 */
  onOrganizationPickerVisibleChange(event) {
    this.setData({ organizationPickerVisible: event.detail.visible });
  },

  onOrganizationPickerConfirm(event) {
    const [organizationId] = event.detail.value || [];
    const targetId = Number(organizationId || 0);
    const organization = (this.data.organizations || []).find((item) => item.id === targetId);
    this.setData({
      organizationPickerVisible: false,
      organizationId: organization ? organization.id : 0,
      organizationLabel: organization ? organization.name : '',
      organizationPickerValue: organization ? [organization.id] : [],
    });
  },

  async submitProfile() {
    const displayName = this.data.displayName.trim();
    if (!displayName) {
      this.showError(new Error(t('nameRequired')));
      return;
    }
    // 组织列表加载失败时允许留空提交，由后端落到默认组织。
    if (!this.data.organizationId && this.data.organizationOptions.length) {
      this.showError(new Error(t('organizationRequired')));
      return;
    }
    this.setData({ loading: true });
    try {
      const payload = { display_name: displayName };
      if (this.data.organizationId) {
        payload.organization_id = this.data.organizationId;
      }
      const session = await request({
        url: '/mini-program/profile',
        method: 'POST',
        data: payload,
        token: wx.getStorageSync('miniProgramRegistrationToken'),
      });
      storeSession(session);
      const materialUuid = getApp().globalData.pendingMaterialUuid;
      // 回跳优先级：扫码场景（pendingMaterialUuid）→ 分享/直达场景（redirect）→ 首页。
      const redirect = takeRedirect();
      wx.reLaunch({
        url: materialUuid
          ? `/pages/outbound/outbound?uuid=${materialUuid}`
          : redirect || '/pages/home/home',
      });
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#profile-toast',
      message: error.message || t('actionFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
