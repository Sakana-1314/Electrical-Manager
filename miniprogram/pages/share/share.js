// 公开分享查看页（独立于「进入网页版」的 web-open 页面）：
// 小程序码的 scene 是去掉连字符的分享 token；普通链接二维码会把原始分享链接放在 q 参数里。
// 两种入口都还原后直接用 web-view 打开公开分享页，不需要登录态、不申请登录交接码。
const toastModule = require('tdesign-miniprogram/toast/index');
const { getMessages, t } = require('../../utils/i18n');
const { shareViewUrlFromLink, shareViewUrlFromScene } = require('../../utils/share');
const Toast = toastModule.default || toastModule;

Page({
  data: {
    url: '',
    failed: false,
    i18n: getMessages(),
  },

  onLoad(options = {}) {
    const url = shareViewUrlFromLink(options.q) || shareViewUrlFromScene(options.scene);
    if (!url) {
      this.setData({ url: '', failed: true });
      return;
    }
    this.setData({ url, failed: false });
  },

  onError() {
    this.setData({ failed: true });
    Toast({
      context: this,
      selector: '#share-toast',
      message: t('shareOpenFailed'),
      theme: 'error',
      direction: 'column',
    });
  },

  goHome() {
    wx.reLaunch({ url: '/pages/home/home' });
  },
});
