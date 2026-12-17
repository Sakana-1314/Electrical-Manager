const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { cleanStringFields } = require('../../../../utils/display');
const { canWriteWorkTasks } = require('../../../../utils/features');
const { decorateWorkTask } = require('../../../../utils/work');
const { imageUrl } = require('../../../../utils/inventory');
const Toast = toastModule.default || toastModule;

const PAGE_ROUTE = '/packages/work/pages/work-task-detail/work-task-detail';

Page({
  data: {
    taskId: 0,
    task: null,
    loading: true,
    failed: false,
    canWrite: false,
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    const taskId = Number(options.id || 0);
    this.setData({ taskId });
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) {
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(`${PAGE_ROUTE}?id=${taskId}`);
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      if (!taskId) {
        this.setData({ loading: false, failed: true });
        this.showError(new Error(t('invalidWorkTask')));
        return;
      }
      this.setData({ canWrite: canWriteWorkTasks() });
      await this.loadTask(taskId);
    } catch (error) {
      this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  /** 从编辑页保存 / 删除返回时刷新（编辑页保存成功会 navigateBack）。 */
  onShow() {
    if (!this.loaded) {
      this.loaded = true;
      return;
    }
    if (this.data.failed || !this.data.taskId) {
      return;
    }
    void this.loadTask(this.data.taskId, { silent: true });
  },

  async loadTask(id, options = {}) {
    if (!options.silent) this.setData({ loading: true, failed: false });
    try {
      const result = await request({ url: `/work/tasks/${id}` });
      this.setData({
        task: cleanStringFields(decorateWorkTask(result, imageUrl)),
        loading: false,
        failed: false,
      });
    } catch (error) {
      if (!options.silent) this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  retry() {
    if (this.data.taskId) void this.loadTask(this.data.taskId);
  },

  goEdit() {
    if (!this.data.taskId) return;
    wx.navigateTo({
      url: `/packages/work/pages/work-task-form/work-task-form?id=${this.data.taskId}`,
    });
  },

  previewImage(event) {
    const index = Number(event.currentTarget.dataset.index);
    const urls = (this.data.task && this.data.task.images ? this.data.task.images : []).map(
      (image) => image.original_url,
    );
    if (!urls.length) return;
    wx.previewImage({ current: urls[index], urls });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#work-task-detail-toast',
      message: error.message || t('workDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },

  onShareAppMessage() {
    const task = this.data.task;
    return {
      title: task ? `${t('shareWorkDetail')} · ${task.name}` : t('shareWorkDetail'),
      path: `${PAGE_ROUTE}?id=${this.data.taskId}`,
    };
  },
});
