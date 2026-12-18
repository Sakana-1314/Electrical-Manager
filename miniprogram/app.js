const {
  loginSilently,
  cachedUser,
  networkIsOffline,
  offlineSession,
} = require('./utils/auth');
const { getMessages, initializeI18n, t } = require('./utils/i18n');

App({
  globalData: {
    authPromise: null,
    pendingMaterialUuid: '',
    user: null,
    locale: 'zh-CN',
    messages: getMessages(),
    agentHandoffs: {},
  },

  onLaunch() {
    this.globalData.locale = initializeI18n();
    this.globalData.messages = getMessages();
    this.installAuthPromise();
    this.installAgentHandoff();
    this.globalData.authPromise = this.startLogin();
  },

  /**
   * 微信 AI 开发模式页面接力：点击小微回复里的小程序卡片进入接力页时，
   * wx.onAgentHandoff 会带 pageId / path / query / payload；按 pageId 暂存，
   * 由页面 onLoad 通过 takeAgentHandoff(pageId) 取用（取后删除，避免重复消费）。
   * 旧基础库没有该 API，提供空实现不影响原有启动流程。
   */
  installAgentHandoff() {
    this.globalData.agentHandoffs = this.globalData.agentHandoffs || {};
    if (typeof wx === 'undefined' || !wx || typeof wx.onAgentHandoff !== 'function') return;
    wx.onAgentHandoff((event) => {
      if (!event) return;
      this.globalData.agentHandoffs[String(event.pageId)] = {
        path: event.path || '',
        query: event.query || '',
        payload: event.payload === undefined ? null : event.payload,
      };
    });
  },

  takeAgentHandoff(pageId) {
    const handoffs = this.globalData.agentHandoffs || {};
    const key = String(pageId);
    const handoff = handoffs[key];
    if (!handoff) return null;
    delete handoffs[key];
    return handoff;
  },

  /**
   * authPromise 做成访问器：登录失败（弱网、微信接口抖动）后，下一个读取它的页面会自动重新登录。
   * 原来失败的 Promise 会一直留在 globalData 上，登录请求是 POST 不自动重试，
   * 于是一次失败就让所有页面都卡在报错里，直到用户杀掉小程序重进。
   * 页面照旧 `await getApp().globalData.authPromise`，无需改动；storeSession 里的赋值走 setter。
   */
  installAuthPromise() {
    const data = this.globalData;
    let current = null;
    let failed = false;
    const markFailed = (promise) => {
      promise.catch(() => {
        if (current === promise) failed = true;
      });
      return promise;
    };
    Object.defineProperty(data, 'authPromise', {
      configurable: true,
      enumerable: true,
      get: () => {
        if (failed) {
          failed = false;
          current = markFailed(this.startLogin());
        }
        return current;
      },
      set: (value) => {
        failed = false;
        current = value ? markFailed(value) : value;
      },
    });
  },

  startLogin() {
    return networkIsOffline().then((offline) => {
      const cached = cachedUser();
      if (offline) {
        // 明确无网络：有缓存用户时直接进入离线会话（不等待必然失败的网络登录），否则照常报错。
        if (cached) {
          this.globalData.user = cached;
          return offlineSession(cached);
        }
        throw new Error(t('networkFailed'));
      }
      return loginSilently()
        .then((session) => {
          this.globalData.user = session.user;
          this.syncHuaxingCache(session);
          return session;
        })
        .catch((error) => {
          if (error.code === 'MINI_PROGRAM_REGISTRATION_DISABLED') {
            wx.removeStorageSync('miniProgramAccessToken');
            wx.removeStorageSync('miniProgramRefreshToken');
            wx.removeStorageSync('miniProgramRegistrationToken');
            wx.removeStorageSync('miniProgramUser');
            wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
            return { registration_disabled: true, user: null, requires_profile: false };
          }
          // 连接层失败（没有 HTTP 状态码）且本机有缓存用户：降级为离线会话，保证本地快照可读。
          if (!error.statusCode && cached) {
            this.globalData.user = cached;
            return offlineSession(cached);
          }
          throw error;
        });
    });
  },

  /** 登录成功后后台更新华星库存全量快照（过期才真正请求，失败静默，不阻塞启动）。 */
  syncHuaxingCache(session) {
    const user = session && session.user;
    const permissions = (user && Array.isArray(user.permissions) && user.permissions) || [];
    if (permissions.indexOf('huaxing:read') === -1) return;
    try {
      const { syncInventory } = require('./utils/huaxing');
      syncInventory({ force: false }).catch(() => {});
    } catch (_error) {
      // 后台同步失败不影响启动。
    }
  },

  onPageNotFound() {
    wx.reLaunch({ url: '/pages/home/home' });
  },
});
