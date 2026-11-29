const toastModule = require('tdesign-miniprogram/toast/index');
const { request, uploadImage, requestCached, clearRequestCache } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { canWriteWorkTasks } = require('../../../../utils/features');
const { decorateImage } = require('../../../../utils/hazard');
const { joinWorkTags, splitWorkTags } = require('../../../../utils/work');
const Toast = toastModule.default || toastModule;

const PAGE_ROUTE = '/packages/work/pages/work-task-form/work-task-form';
const MAX_IMAGES = 9;
const MAX_TAGS = 20;
const TAG_MAX_LENGTH = 24;

Page({
  data: {
    taskId: 0,
    loading: true,
    submitting: false,
    canWrite: false,
    /** 编辑模式：任务名用于删除确认文案。 */
    taskName: '',
    version: 1,
    tagOptions: [],
    tagPickerVisible: false,
    images: [],
    form: {
      name: '',
      steps: '',
      startDate: '',
      endDate: '',
      owner: '',
      progress: 0,
      remark: '',
      tags: [],
      tagInput: '',
    },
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
        const target = taskId ? `${PAGE_ROUTE}?id=${taskId}` : PAGE_ROUTE;
        const redirect = buildRedirectQuery(target);
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      const canWrite = canWriteWorkTasks();
      this.setData({ canWrite });
      if (!canWrite) {
        // 无写权限直接退回详情（编辑入口本身也按写权限展示，这里兜底深链）。
        this.setData({ loading: false });
        if (taskId) {
          wx.redirectTo({ url: `/packages/work/pages/work-task-detail/work-task-detail?id=${taskId}` });
        } else {
          wx.navigateBack();
        }
        return;
      }
      await this.loadTagOptions();
      if (taskId) {
        await this.loadTask(taskId);
      }
    } catch (error) {
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  async loadTagOptions() {
    try {
      const tags = await requestCached({ url: '/mini-program/work-task-tags' });
      this.setData({ tagOptions: (tags || []).filter(Boolean) });
    } catch (_error) {
      // 标签候选加载失败不阻塞编辑：已选标签仍随任务提交。
    }
  },

  async loadTask(taskId) {
    const task = await request({ url: `/mini-program/work-tasks/${taskId}` });
    this.setData({
      taskName: task.name,
      version: task.version,
      images: (task.images || []).map(decorateImage),
      form: {
        name: task.name || '',
        steps: task.steps || '',
        startDate: task.start_date || '',
        endDate: task.end_date || '',
        owner: task.owner || '',
        progress: Number(task.progress) || 0,
        remark: task.remark || '',
        tags: splitWorkTags(task.tags),
        tagInput: '',
      },
    });
  },

  onFieldChange(event) {
    const field = event.currentTarget.dataset.field;
    if (!field) return;
    this.setData({ [`form.${field}`]: event.detail.value });
  },

  onStartDateChange(event) {
    this.setData({ 'form.startDate': event.detail.value || '' });
  },

  onEndDateChange(event) {
    this.setData({ 'form.endDate': event.detail.value || '' });
  },

  onProgressChange(event) {
    this.setData({ 'form.progress': Number(event.detail.value) || 0 });
  },

  // ---------------- 标签 ----------------

  openTagPicker() {
    this.setData({ tagPickerVisible: true });
  },

  closeTagPicker() {
    this.setData({ tagPickerVisible: false });
  },

  /** 从候选里点选：已选则取消，未选则加入（最多 20 个）。 */
  toggleTag(event) {
    const tag = event.currentTarget.dataset.tag;
    if (!tag) return;
    const tags = this.data.form.tags.slice();
    const index = tags.indexOf(tag);
    if (index >= 0) {
      tags.splice(index, 1);
    } else {
      if (tags.length >= MAX_TAGS) {
        this.warn(t('workTagLimit', { count: MAX_TAGS }));
        return;
      }
      tags.push(tag);
    }
    this.setData({ 'form.tags': tags });
  },

  removeTag(event) {
    const tag = event.currentTarget.dataset.tag;
    if (!tag) return;
    this.setData({ 'form.tags': this.data.form.tags.filter((item) => item !== tag) });
  },

  onTagInputChange(event) {
    this.setData({ 'form.tagInput': event.detail.value || '' });
  },

  /** 输入框回车 / 「添加」：新标签直接加入已选（去重、长度与数量上限与后端一致）。 */
  addTagFromInput() {
    const raw = String(this.data.form.tagInput || '').trim();
    if (!raw) return;
    const tags = this.data.form.tags.slice();
    for (const tag of splitWorkTags(raw)) {
      if (tags.indexOf(tag) >= 0) continue;
      if (tags.length >= MAX_TAGS) {
        this.warn(t('workTagLimit', { count: MAX_TAGS }));
        break;
      }
      if (tag.length > TAG_MAX_LENGTH) {
        this.warn(t('workTagTooLong', { count: TAG_MAX_LENGTH }));
        continue;
      }
      tags.push(tag);
    }
    this.setData({ 'form.tags': tags, 'form.tagInput': '' });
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
          fail: (error) => reject(new Error(error.errMsg || t('workUploadFailed'))),
        });
      });
      for (const file of chosen) {
        const uploaded = await uploadImage(file.tempFilePath, {
          url: '/mini-program/work-tasks/images',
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

  // ---------------- 提交 / 删除 ----------------

  async submit() {
    const form = this.data.form;
    const name = form.name.trim();
    if (!name) {
      this.warn(t('workNameRequired'));
      return;
    }
    if (form.startDate && form.endDate && form.endDate < form.startDate) {
      this.warn(t('workDateRangeInvalid'));
      return;
    }
    if (this.data.submitting) return;
    if (this.uploading) {
      this.warn(t('workImageUploading'));
      return;
    }
    this.setData({ submitting: true });
    let saved = false;
    try {
      const payload = {
        name,
        steps: form.steps.trim() || null,
        start_date: form.startDate || null,
        end_date: form.endDate || null,
        owner: form.owner.trim() || null,
        progress: Number(form.progress) || 0,
        remark: form.remark.trim() || null,
        tags: joinWorkTags(form.tags),
        image_ids: this.data.images.map((image) => image.id),
      };
      if (this.data.taskId) {
        await request({
          url: `/mini-program/work-tasks/${this.data.taskId}`,
          method: 'PATCH',
          data: { ...payload, version: this.data.version },
        });
      } else {
        await request({ url: '/mini-program/work-tasks', method: 'POST', data: payload });
      }
      // 标签候选可能因新任务而变化：让列表与标签缓存失效。
      clearRequestCache('/mini-program/work');
      saved = true;
      Toast({
        context: this,
        selector: '#work-task-form-toast',
        message: this.data.taskId ? t('workSaveSuccess') : t('workCreateSuccess'),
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

  confirmDelete() {
    if (!this.data.taskId) return;
    wx.showModal({
      title: t('workDeleteTitle'),
      content: t('workDeleteContent', { name: this.data.taskName }),
      confirmText: t('workDeleteAction'),
      cancelText: t('cancel'),
      success: (result) => {
        if (result.confirm) void this.removeTask();
      },
    });
  },

  async removeTask() {
    if (this.data.submitting) return;
    this.setData({ submitting: true });
    try {
      await request({
        url: `/mini-program/work-tasks/${this.data.taskId}`,
        method: 'DELETE',
        header: { 'If-Match': String(this.data.version) },
      });
      clearRequestCache('/mini-program/work');
      Toast({
        context: this,
        selector: '#work-task-form-toast',
        message: t('workDeleteSuccess'),
        theme: 'success',
        direction: 'column',
      });
      // 删除后回列表：详情页已经不存在，退两层。
      setTimeout(() => wx.navigateBack({ delta: 2, fail: () => wx.navigateBack() }), 600);
    } catch (error) {
      this.setData({ submitting: false });
      this.showError(error);
    }
  },

  warn(message) {
    Toast({
      context: this,
      selector: '#work-task-form-toast',
      message,
      theme: 'warning',
      direction: 'column',
    });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#work-task-form-toast',
      message: error.message || t('workTasksLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
