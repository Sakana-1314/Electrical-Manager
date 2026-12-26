const { present } = require('../../utils/display');

/**
 * 可点击复制的字段值：值非空时按虚线下划线展示，点击整段写入剪贴板（不弹 Toast）。
 * 空值或明显占位符（单一的 `-`、`\`、`/`、`—` 等）不渲染节点，不提供下划线复制。
 */
Component({
  properties: {
    value: {
      type: String,
      value: '',
      observer(value) {
        this.syncText(value);
      },
    },
  },
  data: {
    text: '',
  },
  lifetimes: {
    attached() {
      this.syncText(this.data.value);
    },
  },
  methods: {
    syncText(value) {
      const text = present(value);
      if (text !== this.data.text) this.setData({ text });
    },
    onCopy() {
      const value = present(this.data.value);
      if (!value) return;
      wx.setClipboardData({
        data: value,
        success: () => {
          // 系统会默认弹出「内容已复制」Toast，按要求不保留任何复制提示。
          if (typeof wx.hideToast === 'function') wx.hideToast();
        },
      });
    },
  },
});
