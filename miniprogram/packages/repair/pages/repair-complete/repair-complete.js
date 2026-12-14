const toastModule = require('tdesign-miniprogram/toast/index');
const { request, uploadImage } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { canWriteAllRepairs } = require('../../../../utils/features');
const {
  CHECK_DEFS,
  decorateImage,
  nowParts,
  splitIsoDateTime,
  toIsoDateTime,
} = require('../../../../utils/repair');
const Toast = toastModule.default || toastModule;

const PAGE_ROUTE = '/packages/repair/pages/repair-complete/repair-complete';
const MAX_IMAGES = 9;

function trim(value) {
  return String(value || '').trim();
}

Page({
  data: {
    repairId: 0,
    repair: null,
    version: 1,
    loading: true,
    submitting: false,
    canWriteAll: false,
    checkOptions: [],
    checks: {},
    images: [],
    form: {
      maintenanceDepartment: '',
      maintenanceWorkshop: '',
      maintenanceLeaderPhone: '',
      maintenanceParticipants: '',
      workshopSupport: '',
      faultPhenomenon: '',
      faultCause: '',
      handlingMethod: '',
      maintenanceResult: '',
      faultCategory: '',
      leaderSignature: '',
      finishedDate: '',
      finishedTime: '',
    },
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    const repairId = Number(options.id || 0);
    this.setData({
      repairId,
      checkOptions: CHECK_DEFS.map((def) => ({ key: def.key, label: t(def.labelKey) })),
    });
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
      const canWriteAll = canWriteAllRepairs();
      this.setData({ canWriteAll });
      if (!canWriteAll) {
        this.setData({ loading: false });
        wx.redirectTo({ url: `/packages/repair/pages/repair-detail/repair-detail?id=${repairId}` });
        return;
      }
      if (!repairId) {
        this.setData({ loading: false });
        this.showError(new Error(t('invalidRepair')));
        return;
      }
      await this.loadRepair(repairId, session);
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

  async loadRepair(repairId, session) {
    const repair = await request({ url: `/repairs/${repairId}` });
    if (repair.status !== '维修中') {
      // 只有「维修中」可以完成检修；状态已被其他人推进时退回详情。
      this.setData({ loading: false });
      Toast({
        context: this,
        selector: '#repair-complete-toast',
        message: t('repairDetailFailed'),
        theme: 'warning',
        direction: 'column',
      });
      setTimeout(() => {
        wx.redirectTo({ url: `/packages/repair/pages/repair-detail/repair-detail?id=${repairId}` });
      }, 600);
      return;
    }
    const user = (session && session.user) || {};
    const finished = splitIsoDateTime(repair.finished_at || '');
    const checks = {};
    CHECK_DEFS.forEach((def) => {
      checks[def.key] = Boolean(repair[def.key]);
    });
    this.setData({
      repair,
      version: repair.version,
      loading: false,
      images: (repair.completion_images || []).map(decorateImage),
      checks,
      form: {
        maintenanceDepartment:
          repair.maintenance_department || user.organization_name || '',
        maintenanceWorkshop: repair.maintenance_workshop || '',
        maintenanceLeaderPhone: repair.maintenance_leader_phone || '',
        maintenanceParticipants: repair.maintenance_participants || '',
        workshopSupport: repair.workshop_support || '',
        faultPhenomenon: repair.fault_phenomenon || '',
        faultCause: repair.fault_cause || '',
        handlingMethod: repair.handling_method || '',
        maintenanceResult: repair.maintenance_result || '',
        faultCategory: repair.fault_category || '',
        leaderSignature: repair.leader_signature || repair.maintenance_leader_name || '',
        finishedDate: finished.date,
        finishedTime: finished.time,
      },
    });
  },

  onFieldChange(event) {
    const field = event.currentTarget.dataset.field;
    if (!field) return;
    this.setData({ [`form.${field}`]: event.detail.value });
  },

  onFinishedDateChange(event) {
    this.setData({ 'form.finishedDate': event.detail.value || '' });
  },

  onFinishedTimeChange(event) {
    this.setData({ 'form.finishedTime': event.detail.value || '' });
  },

  toggleCheck(event) {
    const key = event.currentTarget.dataset.key;
    if (!key) return;
    this.setData({ [`checks.${key}`]: !this.data.checks[key] });
  },

  // ---------------- 完工图片 ----------------

  async addImages() {
    const remaining = MAX_IMAGES - this.data.images.length;
    if (remaining <= 0 || this.uploading) return;
    this.uploading = true;
    try {
      const chosen = await new Promise((resolve, reject) => {
        wx.chooseMedia({
          count: remaining,
          mediaType: ['image'],
          sizeType: ['compressed'],
          sourceType: ['album', 'camera'],
          success: (result) => resolve(result.tempFiles || []),
          fail: (error) => reject(new Error(error.errMsg || t('repairUploadFailed'))),
        });
      });
      for (const file of chosen) {
        const uploaded = await uploadImage(file.tempFilePath, {
          url: '/files/images',
        });
        this.setData({ images: [...this.data.images, decorateImage(uploaded)] });
      }
    } catch (error) {
      this.showError(error);
    } finally {
      this.uploading = false;
    }
  },

  removeImage(event) {
    const index = Number(event.currentTarget.dataset.index);
    this.setData({ images: this.data.images.filter((_item, itemIndex) => itemIndex !== index) });
  },

  previewImage(event) {
    const index = Number(event.currentTarget.dataset.index);
    const urls = this.data.images.map((image) => image.original_url);
    if (!urls.length) return;
    wx.previewImage({ current: urls[index], urls });
  },

  // ---------------- 提交 ----------------

  async submit() {
    const form = this.data.form;
    const handlingMethod = trim(form.handlingMethod);
    if (!handlingMethod) {
      this.warn(t('repairHandlingRequired'));
      return;
    }
    if (this.data.submitting) return;
    if (this.uploading) {
      this.warn(t('repairImageUploading'));
      return;
    }
    this.setData({ submitting: true });
    let saved = false;
    try {
      const checks = this.data.checks || {};
      const payload = {
        maintenance_department: trim(form.maintenanceDepartment) || null,
        maintenance_workshop: trim(form.maintenanceWorkshop) || null,
        maintenance_leader_phone: trim(form.maintenanceLeaderPhone) || null,
        maintenance_participants: trim(form.maintenanceParticipants) || null,
        workshop_support: trim(form.workshopSupport) || null,
        fault_phenomenon: trim(form.faultPhenomenon) || null,
        fault_cause: trim(form.faultCause) || null,
        handling_method: handlingMethod,
        maintenance_result: trim(form.maintenanceResult) || null,
        fault_category: trim(form.faultCategory) || null,
        personnel_evacuated: Boolean(checks.personnel_evacuated),
        materials_checked: Boolean(checks.materials_checked),
        temporary_facilities_removed: Boolean(checks.temporary_facilities_removed),
        site_cleaned: Boolean(checks.site_cleaned),
        trial_run: Boolean(checks.trial_run),
        delivered: Boolean(checks.delivered),
        leader_signature: trim(form.leaderSignature) || null,
        completion_image_ids: this.data.images.map((image) => image.id),
        version: this.data.version,
      };
      // 完成时间留空时交给后端取当前时间（空字符串不是合法 datetime）。
      const finishedAt = toIsoDateTime(form.finishedDate, form.finishedTime);
      if (finishedAt) payload.finished_at = finishedAt;
      await request({
        url: `/repairs/${this.data.repairId}/complete`,
        method: 'POST',
        data: payload,
      });
      saved = true;
      Toast({
        context: this,
        selector: '#repair-complete-toast',
        message: t('repairCompleteSuccess'),
        theme: 'success',
        direction: 'column',
      });
      setTimeout(() => wx.navigateBack(), 600);
    } catch (error) {
      this.showError(error);
    } finally {
      if (!saved) this.setData({ submitting: false });
    }
  },

  warn(message) {
    Toast({
      context: this,
      selector: '#repair-complete-toast',
      message,
      theme: 'warning',
      direction: 'column',
    });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#repair-complete-toast',
      message: error.message || t('repairDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});