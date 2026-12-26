const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { imageUrl, normalizeMaterial } = require('../../../../utils/inventory');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { canOutbound } = require('../../../../utils/features');
const { getMessages, t } = require('../../../../utils/i18n');
const { cleanStringFields } = require('../../../../utils/display');
const { prepareShareCard, shareCardPayload } = require('../../../../utils/shareCard');
const Toast = toastModule.default || toastModule;

Page({
  data: {
    material: null,
    loading: true,
    failed: false,
    i18n: getMessages(),
  },

  async onLoad(options) {
    this.materialUuid = options.uuid || '';
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(
          `/packages/warehouse/pages/material-detail/material-detail?uuid=${this.materialUuid}`,
        );
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      await this.loadMaterial();
    } catch (error) {
      this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  async loadMaterial() {
    if (!this.materialUuid) {
      this.setData({ loading: false, failed: true });
      this.showError(new Error(t('invalidMaterial')));
      return;
    }
    this.setData({ loading: true, failed: false });
    try {
      const result = normalizeMaterial(
        await request({
          url: `/warehouse/materials/by-uuid/${this.materialUuid}`,
        }),
      );
      const material = {
        ...result,
        image_count_label: t('imageCount', { count: (result.images || []).length }),
        images: (result.images || []).map((image) => ({
          ...image,
          preview_url: imageUrl(image.id, 192),
          original_url: imageUrl(image.id),
        })),
      };
      this.setData({ material: cleanStringFields(material) });
      prepareShareCard(this, `/warehouse/materials/${result.id}/share-image`);
    } catch (error) {
      this.setData({ failed: true });
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  previewImage(event) {
    const urls = this.data.material.images.map((image) => image.original_url);
    wx.previewImage({
      current: urls[event.currentTarget.dataset.index],
      urls,
    });
  },

  retry() {
    void this.loadMaterial();
  },

  goOutbound() {
    if (!canOutbound()) {
      this.showError(new Error(t('outboundNotOpen')));
      return;
    }
    wx.navigateTo({ url: `/pages/outbound/outbound?uuid=${this.materialUuid}` });
  },

  onShareAppMessage() {
    const material = this.data.material;
    return shareCardPayload(
      {
        title: material ? material.name : t('shareMaterial'),
        path: `/packages/warehouse/pages/material-detail/material-detail?uuid=${this.materialUuid}`,
      },
      this,
    );
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#detail-toast',
      message: error.message || t('materialDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
