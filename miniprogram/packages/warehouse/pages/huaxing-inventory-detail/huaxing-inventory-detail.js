const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { findSnapshotItem } = require('../../../../utils/huaxing');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { cleanStringFields } = require('../../../../utils/display');
const { prepareShareCard, shareCardPayload } = require('../../../../utils/shareCard');
const Toast = toastModule.default || toastModule;

/** 有 huaxing:read 权限才允许读微信周期性更新缓存（没权限时走接口由后端拒绝）。 */
function canReadHuaxing(user) {
  if (!user || !Array.isArray(user.permissions)) return true;
  return user.permissions.indexOf('huaxing:read') >= 0;
}

/** 数量 + 单位：数量为空时留空（不拼孤立单位，也不写占位文案）。 */
function quantityLabel(item) {
  const quantity = item.quantity != null ? String(item.quantity) : '';
  if (!quantity) return '';
  return item.unit_name ? `${quantity} ${item.unit_name}` : quantity;
}

/** 首次入库日期：后端给 YYYY-MM-DD，页面统一显示 YYYY/MM/DD；空值留空。 */
function dateLabel(value) {
  return String(value || '').trim().replace(/-/g, '/');
}

Page({
  data: {
    detail: null,
    loading: true,
    failed: false,
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    this.detailId = Number(options.id || 0);
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(
          `/packages/warehouse/pages/huaxing-inventory-detail/huaxing-inventory-detail?id=${this.detailId}`,
        );
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      this.useCache = canReadHuaxing(session.user);
      await this.loadDetail(this.detailId);
    } catch (error) {
      this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  async loadDetail(id) {
    if (!Number.isInteger(id) || id <= 0) {
      this.setData({ loading: false, failed: true });
      this.showError(new Error(t('invalidHuaxingInventory')));
      return;
    }
    this.setData({ loading: true, failed: false });
    // 详情字段与列表快照相同：优先读微信周期性更新缓存，离线也能打开；没有快照再走接口。
    const cached = this.useCache === false ? null : await findSnapshotItem(id);
    if (cached) {
      this.applyDetail(cached);
      return;
    }
    try {
      const result = await request({ url: `/warehouse/huaxing-inventory/${id}` });
      this.applyDetail(result);
    } catch (error) {
      this.setData({ failed: true });
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  applyDetail(result) {
    const hasQuantity =
      result.quantity !== undefined && result.quantity !== null && String(result.quantity) !== '';
    this.setData({
      detail: cleanStringFields({
        ...result,
        quantity_label: quantityLabel(result),
        quantity_value: hasQuantity ? String(result.quantity) : '',
        quantity_unit: hasQuantity && result.unit_name ? result.unit_name : '',
        first_inbound_date_label: dateLabel(result.first_inbound_date),
      }),
      loading: false,
      failed: false,
    });
    prepareShareCard(this, `/warehouse/huaxing-inventory/${this.detailId}/share-image`);
    wx.pageScrollTo({ scrollTop: 0, duration: 0 });
  },

  retry() {
    void this.loadDetail(this.detailId);
  },

  copyNameAndCode() {
    const detail = this.data.detail;
    if (!detail) return;
    wx.setClipboardData({
      data: `${detail.name || ''} ${detail.material_code || ''}`.trim(),
      success: () => {
        if (typeof wx.hideToast === 'function') wx.hideToast();
      },
    });
  },

  onShareAppMessage() {
    const detail = this.data.detail;
    return shareCardPayload(
      {
        title: detail ? `${t('shareHuaxingInventoryDetail')} · ${detail.name || detail.material_code}` : t('shareHuaxingInventoryDetail'),
        path: `/packages/warehouse/pages/huaxing-inventory-detail/huaxing-inventory-detail?id=${this.detailId}`,
      },
      this,
    );
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#huaxing-inventory-detail-toast',
      message: error.message || t('huaxingInventoryDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
