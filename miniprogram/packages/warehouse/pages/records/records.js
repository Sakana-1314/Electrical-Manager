const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { operationsToRows } = require('../../../../utils/inventory');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const Toast = toastModule.default || toastModule;

function formatDateTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return t('unknown');
  }
  const pad = (part) => String(part).padStart(2, '0');
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function decorateRecord(item) {
  return {
    ...item,
    operation_type_label: item.operation_type === 'INBOUND' ? t('operationInbound') : t('operationOutbound'),
    operation_type_theme: item.operation_type === 'INBOUND' ? 'success' : 'warning',
    occurred_at_label: formatDateTime(item.occurred_at),
    receiver_name_label: item.receiver_name || t('notSet'),
    subitem_no_label: item.subitem_no || t('notSet'),
    // 数量与单位拆开存：卡片数值用主色大字、单位做小字后缀（与其它列表页同一形态）。
    quantity: item.quantity != null ? String(item.quantity) : '',
    quantity_unit: item.unit_name || '',
    stock_change_label: `${item.before_qty} → ${item.after_qty} ${item.unit_name}`,
  };
}

Page({
  data: {
    items: [],
    page: 1,
    pageSize: 15,
    total: 0,
    hasMore: false,
    loading: true,
    loadingMore: false,
    backTopVisible: false,
    resultCount: '',
    i18n: getMessages(),
  },

  async onLoad() {
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery('/packages/warehouse/pages/records/records');
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      await this.loadRecords(true);
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

  async onPullDownRefresh() {
    await this.loadRecords(true);
    wx.stopPullDownRefresh();
  },

  onReachBottom() {
    if (this.data.hasMore && !this.data.loadingMore) {
      void this.loadRecords(false);
    }
  },

  onPageScroll(event) {
    const scrollTop = event.scrollTop || 0;
    if (scrollTop > 400 && !this.data.backTopVisible) {
      this.setData({ backTopVisible: true });
    } else if (scrollTop <= 400 && this.data.backTopVisible) {
      this.setData({ backTopVisible: false });
    }
  },

  scrollToTop() {
    wx.pageScrollTo({ scrollTop: 0, duration: 300 });
  },

  async loadRecords(reset) {
    if (!reset && (this.data.loading || this.data.loadingMore || !this.data.hasMore)) {
      return;
    }
    const requestId = (this.requestId || 0) + 1;
    this.requestId = requestId;
    const page = reset ? 1 : this.data.page + 1;
    this.setData(reset ? { loading: true } : { loadingMore: true });
    try {
      const pageResult = await request({
        url: '/warehouse/inventory/operations',
        data: { page, page_size: this.data.pageSize, mine: true },
      });
      const result = operationsToRows(pageResult);
      if (requestId !== this.requestId) {
        return;
      }
      const incoming = (result.items || []).map(decorateRecord);
      const items = reset ? incoming : [...this.data.items, ...incoming];
      const total = result.total || 0;
      this.setData({
        items,
        page,
        total,
        resultCount: t('recordCount', { count: total }),
        // items 是把单据展开成明细行后的行数，total 是单据数，必须按已加载页数判断是否还有下一页。
        hasMore: page * this.data.pageSize < total,
      });
    } catch (error) {
      if (requestId === this.requestId) {
        this.showError(error);
      }
    } finally {
      if (requestId === this.requestId) {
        this.setData({ loading: false, loadingMore: false });
      }
    }
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#records-toast',
      message: error.message || t('actionFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
