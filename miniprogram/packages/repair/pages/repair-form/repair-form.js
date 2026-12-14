const toastModule = require('tdesign-miniprogram/toast/index');
const { request, uploadImage, requestCached } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { canCreateRepairs, canWriteRepairs } = require('../../../../utils/features');
const {
  decorateImage,
  nowParts,
  splitIsoDateTime,
  toIsoDateTime,
} = require('../../../../utils/repair');
const Toast = toastModule.default || toastModule;

const PAGE_ROUTE = '/packages/repair/pages/repair-form/repair-form';
const MAX_IMAGES = 9;

function trim(value) {
  return String(value || '').trim();
}

Page({
  data: {
    repairId: 0,
    version: 1,
    loading: true,
    submitting: false,
    canWrite: false,
    reporterName: '',
    organizations: [],
    orgOptions: [],
    orgPickerVisible: false,
    images: [],
    form: {
      reportedDate: '',
      reportedTime: '',
      organizationId: 0,
      organizationLabel: '',
      reportDepartment: '',
      reporterPhone: '',
      subItemNo: '',
      subItemName: '',
      equipmentNo: '',
      equipmentName: '',
      faultDescription: '',
      riskControl: '',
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
        const target = repairId ? `${PAGE_ROUTE}?id=${repairId}` : PAGE_ROUTE;
        const redirect = buildRedirectQuery(target);
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      // 新建报修看 repair:create，编辑已有报修看 repair:write（两者是独立权限）。
      const canWrite = repairId ? canWriteRepairs() : canCreateRepairs();
      this.setData({ canWrite });
      if (!canWrite) {
        // 无对应权限直接退回详情（入口本身也按权限展示，这里兜底深链）。
        this.setData({ loading: false });
        if (repairId) {
          wx.redirectTo({ url: `/packages/repair/pages/repair-detail/repair-detail?id=${repairId}` });
        } else {
          wx.navigateBack();
        }
        return;
      }
      const user = (session && session.user) || app.globalData.user || {};
      this.setData({ reporterName: user.display_name || '' });
      await this.loadOrganizations(user);
      if (repairId) {
        await this.loadRepair(repairId);
      } else {
        this.applyDefaults(user);
      }
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  async loadOrganizations(user) {
    let organizations = [];
    try {
      organizations = (await requestCached({ url: '/organizations' })) || [];
    } catch (_error) {
      // 组织候选加载失败不阻塞录入：报修单位留空时由后端落到当前用户所属组织。
      organizations = [];
    }
    organizations = organizations.filter((item) => item && item.id);
    const orgOptions = organizations.map((item) => ({
      label: `${'　'.repeat(Math.max(0, Number(item.level || 1) - 1))}${item.name}`,
      value: item.id,
    }));
    this.userOrganizationID = Number((user && user.organization_id) || 0);
    this.userOrganizationName = (user && user.organization_name) || '';
    this.setData({ organizations, orgOptions });
  },

  applyDefaults(user) {
    const now = nowParts();
    const defaultOrganization = (this.data.organizations || []).find((item) => item.is_default);
    const organizationId =
      this.userOrganizationID || (defaultOrganization ? defaultOrganization.id : 0);
    const organizationName =
      this.organizationLabel(organizationId) ||
      (organizationId === this.userOrganizationID ? this.userOrganizationName : '');
    this.setData({
      form: {
        ...this.data.form,
        reportedDate: now.date,
        reportedTime: now.time,
        organizationId,
        organizationLabel: organizationName,
        reportDepartment:
          this.userOrganizationName || organizationName || (user && user.department_name) || '',
      },
    });
  },

  organizationLabel(id) {
    if (!id) return '';
    const target = (this.data.organizations || []).find((item) => item.id === Number(id));
    return target ? target.name : '';
  },

  async loadRepair(repairId) {
    const repair = await request({ url: `/repairs/${repairId}` });
    const reported = splitIsoDateTime(repair.reported_at);
    const organizationId = Number(repair.organization_id || 0);
    this.setData({
      version: repair.version,
      images: (repair.report_images || []).map(decorateImage),
      form: {
        reportedDate: reported.date,
        reportedTime: reported.time,
        organizationId,
        // 组织被删除 / 不可见时仍回显单据上的名称快照，避免空着。
        organizationLabel: this.organizationLabel(organizationId) || repair.organization_name || '',
        reportDepartment: repair.report_department || '',
        reporterPhone: repair.reporter_phone || '',
        subItemNo: repair.sub_item_no || '',
        subItemName: repair.sub_item_name || '',
        equipmentNo: repair.equipment_no || '',
        equipmentName: repair.equipment_name || '',
        faultDescription: repair.fault_description || '',
        riskControl: repair.risk_control || '',
      },
    });
  },

  onFieldChange(event) {
    const field = event.currentTarget.dataset.field;
    if (!field) return;
    this.setData({ [`form.${field}`]: event.detail.value });
  },

  onReportedDateChange(event) {
    this.setData({ 'form.reportedDate': event.detail.value || '' });
  },

  onReportedTimeChange(event) {
    this.setData({ 'form.reportedTime': event.detail.value || '' });
  },

  openOrgPicker() {
    this.setData({ orgPickerVisible: true });
  },

  closeOrgPicker() {
    this.setData({ orgPickerVisible: false });
  },

  onOrgSelect(event) {
    const organizationId = Number(event.detail.value || 0);
    const organization = (this.data.organizations || []).find((item) => item.id === organizationId);
    const patch = {
      orgPickerVisible: false,
      'form.organizationId': organizationId,
      'form.organizationLabel': organization ? organization.name : '',
    };
    // 报送部门默认同报修车间：用户没手改过时才联动（与网页端「默认同报修车间」一致）。
    if (!trim(this.data.form.reportDepartment)) {
      patch['form.reportDepartment'] = organization ? organization.name : '';
    }
    this.setData(patch);
  },

  // ---------------- 图片 ----------------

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
    if (!form.organizationId) {
      this.warn(t('repairSelectOrgPlaceholder'));
      return;
    }
    const equipmentName = trim(form.equipmentName);
    if (!equipmentName) {
      this.warn(t('repairEquipmentNameRequired'));
      return;
    }
    const faultDescription = trim(form.faultDescription);
    if (!faultDescription) {
      this.warn(t('repairFaultDescriptionRequired'));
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
      const payload = {
        organization_id: form.organizationId,
        report_department: trim(form.reportDepartment) || null,
        reporter_phone: trim(form.reporterPhone) || null,
        sub_item_no: trim(form.subItemNo) || null,
        sub_item_name: trim(form.subItemName) || null,
        equipment_no: trim(form.equipmentNo) || null,
        equipment_name: equipmentName,
        fault_description: faultDescription,
        risk_control: trim(form.riskControl) || null,
        report_image_ids: this.data.images.map((image) => image.id),
      };
      // 报修时间留空时交给后端取当前时间（空字符串不是合法 datetime）。
      const reportedAt = toIsoDateTime(form.reportedDate, form.reportedTime);
      if (reportedAt) payload.reported_at = reportedAt;
      if (this.data.repairId) {
        await request({
          url: `/repairs/${this.data.repairId}`,
          method: 'PATCH',
          data: { ...payload, version: this.data.version },
        });
      } else {
        await request({ url: '/repairs', method: 'POST', data: payload });
      }
      saved = true;
      Toast({
        context: this,
        selector: '#repair-form-toast',
        message: this.data.repairId ? t('repairSaveSuccess') : t('repairCreateSuccess'),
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
      selector: '#repair-form-toast',
      message,
      theme: 'warning',
      direction: 'column',
    });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#repair-form-toast',
      message: error.message || t('repairsLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});