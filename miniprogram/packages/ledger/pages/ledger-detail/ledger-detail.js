const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { imageUrl } = require('../../../../utils/inventory');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { cleanStringFields, present } = require('../../../../utils/display');
const { prepareShareCard, shareCardPayload } = require('../../../../utils/shareCard');
const Toast = toastModule.default || toastModule;

Page({
  data: {
    record: null,
    loading: true,
    failed: false,
    i18n: getMessages(),
  },

  async onLoad(options) {
    this.recordId = Number(options.id || 0);
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) return;
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(
          `/packages/ledger/pages/ledger-detail/ledger-detail?id=${this.recordId}`,
        );
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      await this.loadRecord(this.recordId);
    } catch (error) {
      this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  async loadRecord(id) {
    if (!Number.isInteger(id) || id <= 0) {
      this.setData({ loading: false, failed: true });
      this.showError(new Error(t('invalidLedger')));
      return;
    }
    this.setData({ loading: true, failed: false });
    try {
      const result = await request({ url: `/ledger/items/${id}` });
      const tags = result.tags || [];
      const images = result.images || [];
      const parent = result.parent || null;
      const children = (result.children || []).map((child) => ({
        ...child,
        quantity_label: `${child.quantity} ${child.unit_name}`,
      }));
      this.setData({
        record: cleanStringFields({
          ...result,
          quantity_label: `${result.quantity} ${result.unit_name}`,
          subitem_no_label: present(result.subitem_no),
          usage: present(result.usage),
          maker_label: present(result.maker),
          reviewer_label: present(result.reviewer),
          remark_label: present(result.remark),
          parent_label: parent
            ? [parent.name, parent.model_spec].filter(Boolean).join(' ')
            : '',
          parent,
          children,
          child_count_label: t('childLedgerCount', { count: children.length }),
          tags,
          tag_count_label: t('tagCount', { count: tags.length }),
          image_count_label: t('imageCount', { count: images.length }),
          images: images.map((image) => ({
            ...image,
            preview_url: imageUrl(image.id, 192),
            original_url: imageUrl(image.id),
          })),
        }),
      });
      prepareShareCard(this, `/ledger/items/${id}/share-image`);
      wx.pageScrollTo({ scrollTop: 0, duration: 0 });
    } catch (error) {
      this.setData({ failed: true });
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  previewImage(event) {
    const urls = this.data.record.images.map((image) => image.original_url);
    wx.previewImage({ current: urls[event.currentTarget.dataset.index], urls });
  },

  openParent() {
    const parent = this.data.record && this.data.record.parent;
    if (!parent || !parent.id) return;
    wx.navigateTo({
      url: `/packages/ledger/pages/ledger-detail/ledger-detail?id=${parent.id}`,
    });
  },

  openChild(event) {
    const id = event.currentTarget.dataset.id;
    if (!id) return;
    wx.navigateTo({
      url: `/packages/ledger/pages/ledger-detail/ledger-detail?id=${id}`,
    });
  },

  onShareAppMessage() {
    const record = this.data.record;
    return shareCardPayload(
      {
        title: record ? `${t('shareLedgerDetail')} · ${record.name}` : t('shareLedgerDetail'),
        path: `/packages/ledger/pages/ledger-detail/ledger-detail?id=${this.recordId}`,
      },
      this,
    );
  },

  retry() {
    void this.loadRecord(this.recordId);
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#ledger-detail-toast',
      message: error.message || t('ledgerDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
