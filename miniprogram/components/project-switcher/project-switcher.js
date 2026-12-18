const toastModule = require('tdesign-miniprogram/toast/index');
const { getMessages, t } = require('../../utils/i18n');
const {
  ensureProject,
  getEnabledProjects,
  getCurrentProject,
  getCurrentProjectId,
  switchProject,
} = require('../../utils/project');
const { getCurrentPageUrl } = require('../../utils/navigation');

const Toast = toastModule.default || toastModule;

/**
 * 申购管理模块内部的项目切换条：仅放在申购列表页顶部。
 * 切换后整页重启回当前申购页面（保留筛选查询串），其他模块不提供项目切换。
 */
Component({
  data: {
    i18n: getMessages(),
    visible: false,
    options: [],
    pickerValue: [],
    currentId: 0,
    label: t('projectNotSelected'),
  },

  lifetimes: {
    attached() {
      void this.syncProject();
    },
  },

  pageLifetimes: {
    show() {
      void this.syncProject();
    },
  },

  methods: {
    async syncProject() {
      try {
        const app = getApp();
        if (app && app.globalData && app.globalData.authPromise) {
          await app.globalData.authPromise;
        }
      } catch (_error) {
        // 登录态异常时沿用本机缓存项目展示。
      }
      await ensureProject();
      const currentProject = getCurrentProject();
      const currentId = getCurrentProjectId() || 0;
      const options = getEnabledProjects().map((project) => ({
        label: project.label,
        value: project.id,
      }));
      this.setData({
        currentId,
        label: currentProject ? currentProject.label : t('projectNotSelected'),
        options,
        pickerValue: options.some((option) => option.value === currentId) ? [currentId] : [],
      });
    },

    openPicker() {
      if (!this.data.options.length) {
        Toast({
          context: this,
          selector: '#project-switcher-toast',
          message: t('noAvailableProject'),
          theme: 'warning',
          direction: 'column',
        });
        return;
      }
      this.setData({ visible: true });
    },

    closePicker() {
      this.setData({ visible: false });
    },

    onVisibleChange(event) {
      this.setData({ visible: Boolean(event.detail && event.detail.visible) });
    },

    onConfirm(event) {
      const [projectId] = event.detail.value || [];
      this.setData({ visible: false });
      if (!projectId || projectId === this.data.currentId) return;
      switchProject(projectId, { reLaunchUrl: getCurrentPageUrl() || '/pages/home/home' });
    },
  },
});
