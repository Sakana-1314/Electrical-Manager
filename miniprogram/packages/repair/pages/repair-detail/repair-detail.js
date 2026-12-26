const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { cleanStringFields } = require('../../../../utils/display');
const {
  canWriteAllRepairs,
  canWriteRepairs,
} = require('../../../../utils/features');
const {
  decorateRepair,
  nowParts,
  splitIsoDateTime,
  toIsoDateTime,
} = require('../../../../utils/repair');
const { prepareShareCard, shareCardPayload } = require('../../../../utils/shareCard');
const Toast = toastModule.default || toastModule;

const PAGE_ROUTE = '/packages/repair/pages/repair-detail/repair-detail';

function trim(value) {
  return String(value || '').trim();
}

Page({
  data: {
    repairId: 0,
    repair: null,
    loading: true,
    failed: false,
    canWrite: false,
    canWriteAll: false,
    isOwner: false,
    canAccept: false,
    canComplete: false,
    canVerify: false,
    canCancel: false,
    canEditReport: false,
    acting: false,
    acceptVisible: false,
    acceptForm: {
      maintenanceDepartment: '',
      maintenanceWorkshop: '',
      maintenanceLeaderPhone: '',
    },
    verifyVisible: false,
    verifyForm: {
      acceptanceResult: '',
      serviceQuality: '',
      acceptorSignature: '',
      verifiedDate: '',
      verifiedTime: '',
    },
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    const repairId = Number(options.id || 0);
    this.setData({ repairId });
    try {
      const app = getApp();
      const session = await app.globalData.authPromise;
      if (session.registration_disabled) {
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(`${PAGE_ROUTE}?id=${repairId}`);
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      if (!repairId) {
        this.setData({ loading: false, failed: true });
        this.showError(new Error(t('invalidRepair')));
        return;
      }
      this.user = (session && session.user) || app.globalData.user || {};
      this.setData({
        canWrite: canWriteRepairs(),
        canWriteAll: canWriteAllRepairs(),
      });
      await this.loadRepair(repairId);
    } catch (error) {
      this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  /** 从编辑 / 完成页返回时刷新（保存成功都走 navigateBack）。 */
  onShow() {
    if (!this.loaded) {
      this.loaded = true;
      return;
    }
    if (this.data.failed || !this.data.repairId) return;
    void this.loadRepair(this.data.repairId, { silent: true });
  },

  async loadRepair(id, options = {}) {
    if (!options.silent) this.setData({ loading: true, failed: false });
    try {
      const result = await request({ url: `/repairs/${id}` });
      const repair = cleanStringFields(decorateRepair(result));
      prepareShareCard(this, `/repairs/${id}/share-image`);
      const user = this.user || {};
      const isOwner = Boolean(repair.reporter_id && repair.reporter_id === user.id);
      const canWrite = this.data.canWrite;
      const canWriteAll = this.data.canWriteAll;
      const status = repair.status;
      const now = nowParts();
      const verified = splitIsoDateTime(repair.verified_at || '');
      this.setData({
        repair,
        loading: false,
        failed: false,
        isOwner,
        canAccept: canWriteAll && status === '待接单',
        canComplete: canWriteAll && status === '维修中',
        canVerify: (isOwner || canWriteAll) && canWrite && status === '待验收',
        canCancel: ((isOwner && canWrite) || canWriteAll) && status === '待接单',
        canEditReport: isOwner && canWrite && status === '待接单',
        acceptForm: {
          maintenanceDepartment:
            repair.maintenance_department || user.organization_name || '',
          maintenanceWorkshop: repair.maintenance_workshop || '',
          maintenanceLeaderPhone: repair.maintenance_leader_phone || '',
        },
        verifyForm: {
          acceptanceResult: repair.acceptance_result || '',
          serviceQuality: repair.service_quality || '',
          acceptorSignature: repair.acceptor_signature || user.display_name || '',
          verifiedDate: repair.verified_at ? verified.date : now.date,
          verifiedTime: repair.verified_at ? verified.time : now.time,
        },
      });
    } catch (error) {
      if (!options.silent) this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  retry() {
    if (this.data.repairId) void this.loadRepair(this.data.repairId);
  },

  goEdit() {
    if (!this.data.repairId) return;
    wx.navigateTo({
      url: `/packages/repair/pages/repair-form/repair-form?id=${this.data.repairId}`,
    });
  },

  goComplete() {
    if (!this.data.repairId) return;
    wx.navigateTo({
      url: `/packages/repair/pages/repair-complete/repair-complete?id=${this.data.repairId}`,
    });
  },

  // ---------------- 接单 ----------------

  openAccept() {
    this.setData({ acceptVisible: true });
  },

  closeAccept() {
    this.setData({ acceptVisible: false });
  },

  onAcceptFieldChange(event) {
    const field = event.currentTarget.dataset.field;
    if (!field) return;
    this.setData({ [`acceptForm.${field}`]: event.detail.value });
  },

  async acceptRepair() {
    const repair = this.data.repair;
    if (!repair || this.data.acting) return;
    this.setData({ acting: true });
    try {
      await request({
        url: `/repairs/${repair.id}/accept`,
        method: 'POST',
        data: {
          maintenance_department: trim(this.data.acceptForm.maintenanceDepartment) || null,
          maintenance_workshop: trim(this.data.acceptForm.maintenanceWorkshop) || null,
          maintenance_leader_phone: trim(this.data.acceptForm.maintenanceLeaderPhone) || null,
          version: repair.version,
        },
      });
      this.setData({ acceptVisible: false });
      Toast({
        context: this,
        selector: '#repair-detail-toast',
        message: t('repairAcceptSuccess'),
        theme: 'success',
        direction: 'column',
      });
      await this.loadRepair(repair.id, { silent: true });
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ acting: false });
    }
  },

  // ---------------- 验收 ----------------

  openVerify() {
    this.setData({ verifyVisible: true });
  },

  closeVerify() {
    this.setData({ verifyVisible: false });
  },

  onVerifyFieldChange(event) {
    const field = event.currentTarget.dataset.field;
    if (!field) return;
    this.setData({ [`verifyForm.${field}`]: event.detail.value });
  },

  onVerifiedDateChange(event) {
    this.setData({ 'verifyForm.verifiedDate': event.detail.value || '' });
  },

  onVerifiedTimeChange(event) {
    this.setData({ 'verifyForm.verifiedTime': event.detail.value || '' });
  },

  async verifyRepair() {
    const repair = this.data.repair;
    if (!repair || this.data.acting) return;
    const acceptanceResult = trim(this.data.verifyForm.acceptanceResult);
    if (!acceptanceResult) {
      this.warn(t('repairAcceptanceRequired'));
      return;
    }
    this.setData({ acting: true });
    try {
      const payload = {
        acceptance_result: acceptanceResult,
        service_quality: trim(this.data.verifyForm.serviceQuality) || null,
        acceptor_signature: trim(this.data.verifyForm.acceptorSignature) || null,
        version: repair.version,
      };
      // 验收时间留空时交给后端取当前时间（空字符串不是合法 datetime）。
      const verifiedAt = toIsoDateTime(
        this.data.verifyForm.verifiedDate,
        this.data.verifyForm.verifiedTime,
      );
      if (verifiedAt) payload.verified_at = verifiedAt;
      await request({
        url: `/repairs/${repair.id}/verify`,
        method: 'POST',
        data: payload,
      });
      this.setData({ verifyVisible: false });
      Toast({
        context: this,
        selector: '#repair-detail-toast',
        message: t('repairVerifySuccess'),
        theme: 'success',
        direction: 'column',
      });
      await this.loadRepair(repair.id, { silent: true });
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ acting: false });
    }
  },

  // ---------------- 撤销 ----------------

  confirmCancel() {
    const repair = this.data.repair;
    if (!repair || this.data.acting) return;
    wx.showModal({
      title: t('repairCancelConfirmTitle'),
      editable: true,
      placeholderText: t('repairCancelReasonPlaceholder'),
      confirmText: t('repairCancelAction'),
      cancelText: t('cancel'),
      success: (result) => {
        if (!result.confirm) return;
        const reason = trim(result.content);
        if (!reason) {
          this.warn(t('repairCancelReasonRequired'));
          return;
        }
        void this.cancelRepair(reason);
      },
    });
  },

  async cancelRepair(cancelReason) {
    const repair = this.data.repair;
    if (!repair) return;
    this.setData({ acting: true });
    try {
      await request({
        url: `/repairs/${repair.id}/cancel`,
        method: 'POST',
        data: { cancel_reason: cancelReason, version: repair.version },
      });
      Toast({
        context: this,
        selector: '#repair-detail-toast',
        message: t('repairCancelSuccess'),
        theme: 'success',
        direction: 'column',
      });
      await this.loadRepair(repair.id, { silent: true });
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ acting: false });
    }
  },

  previewImage(event) {
    const group = event.currentTarget.dataset.group;
    const index = Number(event.currentTarget.dataset.index);
    const repair = this.data.repair;
    if (!repair) return;
    const images = group === 'completion' ? repair.completion_images : repair.report_images;
    const urls = (images || []).map((image) => image.original_url);
    if (!urls.length) return;
    wx.previewImage({ current: urls[index], urls });
  },

  warn(message) {
    Toast({
      context: this,
      selector: '#repair-detail-toast',
      message,
      theme: 'warning',
      direction: 'column',
    });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#repair-detail-toast',
      message: error.message || t('repairDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },

  onShareAppMessage() {
    const repair = this.data.repair;
    return shareCardPayload(
      {
        title: repair ? `${t('shareRepairDetail')} · ${repair.equipment_name}` : t('shareRepairDetail'),
        path: `${PAGE_ROUTE}?id=${this.data.repairId}`,
      },
      this,
    );
  },
});