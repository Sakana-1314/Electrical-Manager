const toastModule = require('tdesign-miniprogram/toast/index');
const { request, requestCached } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { buildSharePath, isAllowedShareValue, readShareParams } = require('../../../../utils/share');
const { getMessages, t } = require('../../../../utils/i18n');
const { decorateWorkTask } = require('../../../../utils/work');
const { attachRichText, collectTerms } = require('../../../../utils/richText');
const { imageUrl } = require('../../../../utils/inventory');
const {
  buildFieldQuery,
  buildFilterQuery,
  buildSearchQuery,
  countFieldValues,
  hasActiveFilter,
  normalizeFilters,
  readFieldShare,
} = require('../../../../utils/filters');
const Toast = toastModule.default || toastModule;

const PAGE_SIZE = 15;
// 完成状态是后端约定值（未完成 / 已完成），固定档位直接内置，与网页端筛选项一致。
const WORK_STATUSES = ['未完成', '已完成'];
const ENUM_SECTIONS = { status: WORK_STATUSES };
// 分享链接携带的搜索 / 筛选参数（与页面 data 字段同名）。
const SHARE_PARAMS = ['keyword', 'tags', 'status'];
// 筛选分区：标签（多选、命中任意一个即可）+ 完成状态（单选）。
const FILTER_SECTIONS = ['tags', 'status'];
// tags 在后端是英文逗号串（不是多值参数），组装查询前由页面先 join。
const FILTER_SPEC = {
  tags: { kind: 'single', param: 'tags' },
  status: { kind: 'single', param: 'status' },
};
// 分字段搜索：网页端只有综合搜索，这里不再提供额外字段输入框。
const FIELD_DEFS = [];
const PAGE_ROUTE = '/packages/work/pages/work-tasks/work-tasks';
/** 列表卡各字段的 rich-text 定义：命中的搜索词标红。 */
const RICH_FIELDS = {
  date_label: (item) => item.start_label || item.end_label,
  status: (item) => (item.done ? t('workStatusDone') : t('workStatusDoing')),
  name: 'name',
  owner_label: 'owner_label',
  progress_label: 'progress_label',
  end_label: 'end_label',
};

Page({
  data: {
    items: [],
    keyword: '',
    fieldValues: {},
    fieldDefs: [],
    filters: { tags: [], status: '' },
    /** 标签候选没拉到时为 true：面板里显示一行「重新加载」。 */
    optionsFailed: false,
    filterSections: [],
    filtered: false,
    page: 1,
    pageSize: PAGE_SIZE,
    total: 0,
    hasMore: false,
    loading: true,
    loadingMore: false,
    /** 正在按新的搜索 / 筛选条件重查：列表顶部显示加载态、旧列表压暗禁点。 */
    searching: false,
    backTopVisible: false,
    resultCount: '',
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    // 必须在第一个 await 之前置位：onShow 紧随 onLoad 同步触发，否则会多发一次列表请求
    // （见 hazards.js 同名注释）。
    this.skipNextShow = true;
    const shared = readShareParams(options, SHARE_PARAMS);
    this.lastShared = shared;
    // 固定枚举：非法分享值直接忽略，避免按不存在的状态过滤。
    Object.keys(ENUM_SECTIONS).forEach((key) => {
      if (shared[key] !== undefined && !isAllowedShareValue(shared[key], ENUM_SECTIONS[key])) {
        delete shared[key];
      }
    });
    this.setData({ fieldDefs: toFieldDefs() });
    try {
      const app = getApp();
      const session = await app.globalData.authPromise;
      if (session.registration_disabled) {
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(buildSharePath(PAGE_ROUTE, shared));
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      await this.loadFilterOptions(shared);
      this.applyShared(shared);
      await this.loadTasks(true);
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

  /** 把分享 / 回跳带来的参数并进当前筛选状态。 */
  applyShared(shared) {
    const filters = { ...this.data.filters };
    FILTER_SECTIONS.forEach((key) => {
      if (key === 'tags') {
        if (shared.tags !== undefined) {
          filters.tags = String(shared.tags)
            .split(',')
            .map((tag) => tag.trim())
            .filter(Boolean);
        }
        return;
      }
      if (shared[key] !== undefined) filters[key] = shared[key];
    });
    const fieldValues = readFieldShare(shared, FIELD_DEFS);
    this.setData({
      filters,
      fieldValues,
      filtered: hasActiveFilter(filters, FILTER_SECTIONS) || countFieldValues(fieldValues, FIELD_DEFS) > 0,
    });
    if (shared.keyword !== undefined) this.setData({ keyword: shared.keyword });
  },

  onShow() {
    if (this.skipNextShow) {
      this.skipNextShow = false;
      return;
    }
    void this.loadTasks(true);
  },

  async onPullDownRefresh() {
    await this.loadTasks(true);
    wx.stopPullDownRefresh();
  },

  onReachBottom() {
    if (this.data.hasMore && !this.data.loadingMore) {
      void this.loadTasks(false);
    }
  },

  onPageScroll(event) {
    const scrollTop = event.scrollTop || 0;
    if (scrollTop > 400 && !this.data.backTopVisible) {
      this.setData({ backTopVisible: true });
    } else if (scrollTop <= 400 && this.data.backTopVisible) {
      this.setData({ backTopVisible: false });
    }
  },

  scrollToTop() {
    wx.pageScrollTo({ scrollTop: 0, duration: 300 });
  },

  onSearchChange(event) {
    this.setData({ keyword: (event.detail && event.detail.value) || '', searching: true });
    void this.loadTasks(true);
  },

  onFilterChange(event) {
    const detail = event.detail || {};
    const filters = normalizeFilters(detail.values || {}, FILTER_SECTIONS, ['tags']);
    const fieldValues = detail.fields || {};
    if (!filtersDiffer(this.data.filters, this.data.fieldValues, filters, fieldValues)) {
      return;
    }
    this.setData({
      filters,
      fieldValues,
      filtered: hasActiveFilter(filters, FILTER_SECTIONS) || countFieldValues(fieldValues, FIELD_DEFS) > 0,
      searching: true,
    });
    void this.loadTasks(true);
  },

  /** 面板上的「重新加载」：只重拉标签候选，不重新登录、不重查列表。 */
  onRetryOptions() {
    void this.loadFilterOptions(this.lastShared || {});
  },

  async loadFilterOptions(shared = {}) {
    let tags = [];
    let optionsFailed = false;
    try {
      const result = await requestCached({ url: '/work/tags' });
      tags = (result || []).filter(Boolean);
    } catch (_error) {
      // 列表照常可用，只有标签候选拿不到：交给面板里的一行「重新加载」兜底。
      optionsFailed = true;
    }
    this.setData({
      optionsFailed,
      filterSections: [
        this.buildSection('status', t('workStatusLabel'), WORK_STATUSES, shared.status),
        this.buildSection(
          'tags',
          t('workTagFilterTitle'),
          tags,
          String(shared.tags || '')
            .split(',')
            .map((tag) => tag.trim())
            .filter(Boolean),
          'multi',
        ),
      ],
    });
  },

  /**
   * 组装一个筛选分区：首项「全部」+ 候选值；分享值不在候选里时补一项（面板据此回显）。
   *
   * 多选分区的分享值是数组（`tags` 在分享链接里是逗号串），逐个补进去；
   * kind 必须一路带到分区上，漏掉会被当成单选，空数组会被算成一个生效条件。
   */
  buildSection(key, title, values, sharedValue, kind = 'single') {
    const options = values.map((value) => ({ label: value, value }));
    const sharedValues = kind === 'multi'
      ? (Array.isArray(sharedValue) ? sharedValue : [])
      : sharedValue
        ? [sharedValue]
        : [];
    sharedValues.forEach((value) => {
      if (value && !options.some((option) => option.value === value)) {
        options.unshift({ label: value, value });
      }
    });
    return { key, title, kind, options: [{ label: t('all'), value: '' }].concat(options) };
  },

  async loadTasks(reset) {
    if (!reset && (this.data.loading || this.data.loadingMore || !this.data.hasMore)) {
      return;
    }
    const requestId = (this.requestId || 0) + 1;
    this.requestId = requestId;
    const page = reset ? 1 : this.data.page + 1;
    this.setData(reset ? { loading: true } : { loadingMore: true });
    const terms = collectTerms(this.data.keyword, this.data.fieldValues);
    try {
      const tags = this.data.filters.tags || [];
      const data = {
        page,
        page_size: this.data.pageSize,
        ...buildSearchQuery(this.data.keyword),
        ...buildFieldQuery(this.data.fieldValues, FIELD_DEFS),
        ...buildFilterQuery({ tags: tags.join(','), status: this.data.filters.status }, FILTER_SPEC),
      };
      const result = await request({ url: '/work/tasks', data });
      if (requestId !== this.requestId) {
        return;
      }
      const incoming = attachRichText(
        (result.items || []).map((item) => decorateWorkTask(item, imageUrl)),
        terms,
        RICH_FIELDS,
      );
      const items = reset ? incoming : [...this.data.items, ...incoming];
      this.setData({
        items,
        page,
        total: result.total || 0,
        resultCount: t('workResultCount', { count: result.total || 0 }),
        hasMore: items.length < (result.total || 0),
      });
    } catch (error) {
      if (requestId === this.requestId) {
        this.showError(error);
      }
    } finally {
      if (requestId === this.requestId) {
        this.setData({ loading: false, loadingMore: false, searching: false });
      }
    }
  },

  goDetail(event) {
    const id = event.currentTarget.dataset.id;
    if (!id) {
      return;
    }
    wx.navigateTo({ url: `/packages/work/pages/work-task-detail/work-task-detail?id=${id}` });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#work-tasks-toast',
      message: error.message || t('workTasksLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});

/** 两次筛选是否真有变化（面板点「确定」但没改条件时不重复请求）。 */
function filtersDiffer(current, currentFields, next, nextFields) {
  return (
    JSON.stringify(normalizeComparable(current)) !== JSON.stringify(normalizeComparable(next)) ||
    JSON.stringify(currentFields || {}) !== JSON.stringify(nextFields || {})
  );
}

function normalizeComparable(filters) {
  const tags = Array.isArray(filters.tags) ? filters.tags.slice().sort() : [];
  return { tags, status: filters.status || '' };
}

/** 分字段搜索字段清单（工作管理没有额外字段，保留统一调用形状）。 */
function toFieldDefs() {
  return FIELD_DEFS.map((field) => ({
    key: field.key,
    label: t(field.labelKey),
    placeholder: t('filterFieldValuePlaceholder'),
  }));
}
