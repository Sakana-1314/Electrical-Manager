/**
 * 全站统一导航栏：TDesign t-navbar 的薄封装。
 *
 * - 页面统一 `navigationStyle: custom`，由本组件承担状态栏、胶囊避让与标题渲染；
 * - 无历史可返回时（分享 / 直接打开）回首页，避免停在无法退出的死页面；
 * - 标题默认靠左（放进 t-navbar 的 left 插槽，紧挨返回箭头）；只有首页传
 *   `title-align="center"` 走 TDesign 的居中标题盒；
 * - 需要右侧文字操作时传 `action-text`，点击触发 `action` 事件；它排在
 *   标题右侧、微信胶囊左侧，不额外占一行也不引入图标。
 */
Component({
  properties: {
    title: { type: String, value: '' },
    back: { type: Boolean, value: true },
    delta: { type: Number, value: 1 },
    titleAlign: { type: String, value: 'left' },
    actionText: { type: String, value: '' },
    actionDisabled: { type: Boolean, value: false },
  },

  methods: {
    onBackFail() {
      wx.reLaunch({ url: '/pages/home/home' });
    },

    onActionTap() {
      if (this.data.actionDisabled) return;
      this.triggerEvent('action');
    },
  },
});
