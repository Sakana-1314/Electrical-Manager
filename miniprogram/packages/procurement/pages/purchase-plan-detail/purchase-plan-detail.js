const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { imageUrl } = require('../../../../utils/inventory');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { cleanStringFields, present } = require('../../../../utils/display');
const { ensureProject } = require('../../../../utils/project');
const { projectLabel } = require('../../../../utils/purchase');
const { prepareShareCard, shareCardPayload } = require('../../../../utils/shareCard');
const Toast = toastModule.default || toastModule;

function parseProjectId(value) {
  const id = Number(value);
  return Number.isInteger(id) && id > 0 ? id : 0;
}

Page({
  data: {
    plan: null,
    loading: true,
    failed: false,
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    this.planId = Number(options.id || 0);
    this.projectId = parseProjectId(options.project_id);
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) return;
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(this.detailPath());
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      // 项目列表用于把 project_id 显示成项目名称；失败不阻塞详情读取。
      await ensureProject();
      await this.loadPlan(this.planId);
    } catch (error) {
      this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  detailPath() {
    const base = `/packages/procurement/pages/purchase-plan-detail/purchase-plan-detail?id=${this.planId}`;
    return this.projectId ? `${base}&project_id=${this.projectId}` : base;
  },

  async loadPlan(id) {
    if (!Number.isInteger(id) || id <= 0) {
      this.setData({ loading: false, failed: true });
      this.showError(new Error(t('invalidPurchasePlan')));
      return;
    }
    this.setData({ loading: true, failed: false });
    try {
      const result = await request({
        url: `/procurement/plans/${id}`,
        data: this.projectId ? { project_id: this.projectId } : undefined,
      });
      const plan = cleanStringFields({
        ...result,
        plan_date_label: String(result.plan_date || '').replace(/-/g, '/'),
        quantity_label: `${result.planned_qty} ${result.unit_name}`,
        urgency_theme: result.urgency === '紧急' ? 'warning' : 'default',
        project_label: projectLabel(result.project_id),
        material_code_label: present(result.material_code),
        category_label: present(result.category),
        status_label: present(result.status),
        actual_demand_person_label: present(result.actual_demand_person),
        purchase_responsible_label: present(result.purchase_responsible),
        demand_department_label: present(result.demand_department),
        usage_label: present(result.usage),
        subitem_no_label: present(result.subitem_no),
        remark_label: present(result.remark),
        image_count_label: t('imageCount', { count: (result.images || []).length }),
        images: (result.images || []).map((image) => ({
          ...image,
          preview_url: imageUrl(image.id, 192),
          original_url: imageUrl(image.id),
        })),
      });
      this.planId = id;
      this.setData({ plan });
      prepareShareCard(this, `/procurement/plans/${id}/share-image`);
      wx.pageScrollTo({ scrollTop: 0, duration: 0 });
    } catch (error) {
      this.setData({ failed: true });
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  previewImage(event) {
    const urls = this.data.plan.images.map((image) => image.original_url);
    wx.previewImage({ current: urls[event.currentTarget.dataset.index], urls });
  },

  onShareAppMessage() {
    const plan = this.data.plan;
    return shareCardPayload(
      {
        title: plan ? `${t('sharePurchasePlan')} · ${plan.name}` : t('sharePurchasePlan'),
        path: this.detailPath(),
      },
      this,
    );
  },

  retry() {
    void this.loadPlan(this.planId);
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#purchase-plan-detail-toast',
      message: error.message || t('purchasePlanDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
