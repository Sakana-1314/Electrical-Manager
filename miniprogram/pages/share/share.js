// 公开分享查看页（独立于「进入网页版」的 web-open 页面）：
// 小程序码 scene 是去掉连字符的分享 token；还原后直接用 web-view 打开公开分享页，
// 不需要登录态、不申请登录交接码。
const toastModule = require('tdesign-miniprogram/toast/index');
const { getMessages, t } = require('../../utils/i18n');
const { shareViewUrlFromScene } = require('../../utils/share');
const Toast = toastModule.default || toastModule;

Page({
  data: {
    url: '',
    failed: false,
    i18n: getMessages(),
  },

  onLoad(options = {}) {
    const url = shareViewUrlFromScene(options.scene);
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
