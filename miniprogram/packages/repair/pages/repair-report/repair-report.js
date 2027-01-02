const toastModule = require('tdesign-miniprogram/toast/index');
const { request, requestCached } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { buildSharePath, isAllowedShareValue, readShareParams } = require('../../../../utils/share');
const { getMessages, t } = require('../../../../utils/i18n');
const { canCreateRepairs, canWriteRepairs } = require('../../../../utils/features');
const { STATUSES, decorateRepair, statusLabel } = require('../../../../utils/repair');
const { attachRichText, collectTerms } = require('../../../../utils/richText');
const {
  buildFilterQuery,
  buildSearchQuery,
  hasActiveFilter,
  normalizeFilters,
  sameFilters,
} = require('../../../../utils/filters');
const Toast = toastModule.default || toastModule;

const PAGE_SIZE = 15;
// 分享链接携带的搜索 / 筛选参数（与页面 data 字段同名，日期区间用两个 key）。
const SHARE_PARAMS = ['keyword', 'status', 'organization', 'reportedFrom', 'reportedTo'];
// 筛选分区：任务单状态、报修车间、报修日期区间。
const FILTER_SECTIONS = ['status', 'organization', 'reportedDate'];
const FILTER_SPEC = {
  status: { kind: 'single', param: 'status' },
  organization: { kind: 'single', param: 'organization_id' },
  reportedDate: { kind: 'dateRange', fromParam: 'date_from', toParam: 'date_to' },
};
const PAGE_ROUTE = '/packages/repair/pages/repair-report/repair-report';
/** 列表卡各字段的 rich-text 定义：命中的搜索词标红。 */
const RICH_FIELDS = {
  reported_label: 'reported_label',
  status_label: 'status_label',
  equipment_name: 'equipment_name',
  organization_name: 'organization_name',
  fault_description: 'fault_description',
  order_no: 'order_no',
  leader_label: (item) => item.leader_label || t('repairWaitingAccept'),
};

Page({
  data: {
    items: [],
    keyword: '',
    filters: {
      status: '',
      organization: '',
      reportedDate: { from: '', to: '' },
    },
    /** 报修车间候选没拉到时为 true：面板里显示一行「重新加载」。 */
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
    canCreate: false,
    canEdit: false,
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    // 必须在第一个 await 之前置位：onShow 紧随 onLoad 同步触发，否则会多发一次列表请求。
    this.skipNextShow = true;
    const shared = readShareParams(options, SHARE_PARAMS);
    this.lastShared = shared;
    // 固定枚举：非法分享值直接忽略，避免按不存在的状态过滤。
    if (shared.status !== undefined && !isAllowedShareValue(shared.status, STATUSES)) {
      delete shared.status;
    }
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
      this.setData({ canCreate: canCreateRepairs(), canEdit: canWriteRepairs() });
      await this.loadOrganizations(shared);
      this.applyShared(shared);
      await this.loadRepairs(true);
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

  /** 把分享 / 回跳带来的参数并进当前筛选状态。 */
  applyShared(shared) {
    const filters = { ...this.data.filters };
    if (shared.status !== undefined) filters.status = shared.status;
    if (shared.organization !== undefined) filters.organization = shared.organization;
    if (shared.reportedFrom || shared.reportedTo) {
      filters.reportedDate = {
        from: shared.reportedFrom || '',
        to: shared.reportedTo || '',
      };
    }
    this.setData({
      filters,
      filtered: hasActiveFilter(filters, FILTER_SECTIONS),
    });
    if (shared.keyword !== undefined) this.setData({ keyword: shared.keyword });
  },

  onShow() {
    if (this.skipNextShow) {
      this.skipNextShow = false;
      return;
    }
    void this.loadRepairs(true);
  },

  async onPullDownRefresh() {
    await this.loadRepairs(true);
    wx.stopPullDownRefresh();
  },

  onReachBottom() {
    if (this.data.hasMore && !this.data.loadingMore) {
      void this.loadRepairs(false);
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
    void this.loadRepairs(true);
  },

  onFilterChange(event) {
    const detail = event.detail || {};
    const filters = normalizeFilters(detail.values || {}, FILTER_SECTIONS, [], ['reportedDate']);
    if (sameFilters(this.data.filters, filters, FILTER_SECTIONS)) {
      return;
    }
    this.setData({
      filters,
      filtered: hasActiveFilter(filters, FILTER_SECTIONS),
      searching: true,
    });
    void this.loadRepairs(true);
  },

  /** 面板上的「重新加载」：只重拉报修车间候选，不重新登录、不重查列表。 */
  onRetryOptions() {
    void this.loadOrganizations(this.lastShared || {});
  },

  async loadOrganizations(shared = {}) {
    let organizations = [];
    let optionsFailed = false;
    try {
      const result = await requestCached({ url: '/organizations' });
      organizations = (result || []).filter((item) => item && item.id);
    } catch (_error) {
      // 列表照常可用，只有车间候选拿不到：交给面板里的一行「重新加载」兜底。
      optionsFailed = true;
    }
    this.organizations = organizations;
    this.setData({
      optionsFailed,
      filterSections: this.buildSections(shared),
    });
  },

  buildSections(shared = {}) {
    const statusOptions = [{ label: t('all'), value: '' }].concat(
      STATUSES.map((value) => ({ label: statusLabel(value), value })),
    );
    const organizations = (this.organizations || []).map((item) => ({
      label: `${'　'.repeat(Math.max(0, Number(item.level || 1) - 1))}${item.name}`,
      value: String(item.id),
    }));
    const sharedOrganization = shared.organization ? String(shared.organization) : '';
    if (sharedOrganization && !organizations.some((option) => option.value === sharedOrganization)) {
      organizations.unshift({ label: sharedOrganization, value: sharedOrganization });
    }
    return [
      { key: 'status', title: t('filterStatus'), kind: 'single', options: statusOptions },
      {
        key: 'organization',
        title: t('repairFilterOrganization'),
        kind: 'single',
        options: [{ label: t('all'), value: '' }].concat(organizations),
      },
      {
        key: 'reportedDate',
        title: t('repairFilterReportedDate'),
        kind: 'dateRange',
        fromLabel: t('filterDateFrom'),
        toLabel: t('filterDateTo'),
      },
    ];
  },

  async loadRepairs(reset) {
    if (!reset && (this.data.loading || this.data.loadingMore || !this.data.hasMore)) {
      return;
    }
    const requestId = (this.requestId || 0) + 1;
    this.requestId = requestId;
    const page = reset ? 1 : this.data.page + 1;
    this.setData(reset ? { loading: true } : { loadingMore: true });
    const terms = collectTerms(this.data.keyword);
    try {
      const data = {
        page,
        page_size: this.data.pageSize,
        // 报修页固定只看自己提交的单（read_all 账号也一样，全部工单在接单 / 统计页）。
        mine: true,
        ...buildSearchQuery(this.data.keyword),
        ...buildFilterQuery(this.data.filters, FILTER_SPEC),
      };
      const result = await request({ url: '/repairs', data });
      if (requestId !== this.requestId) {
        return;
      }
      const incoming = attachRichText((result.items || []).map(decorateRepair), terms, RICH_FIELDS);
      const items = reset ? incoming : [...this.data.items, ...incoming];
      this.setData({
        items,
        page,
        total: result.total || 0,
        resultCount: t('repairResultCount', { count: result.total || 0 }),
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
    wx.navigateTo({ url: `/packages/repair/pages/repair-detail/repair-detail?id=${id}` });
  },

  goCreate() {
    wx.navigateTo({ url: '/packages/repair/pages/repair-form/repair-form' });
  },

  /** 本人待接单的报修：从卡片直接进入编辑（与网页端移动版一致）。 */
  goEdit(event) {
    const id = event.currentTarget.dataset.id;
    if (!id) return;
    wx.navigateTo({ url: `/packages/repair/pages/repair-form/repair-form?id=${id}` });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#repair-report-toast',
      message: error.message || t('repairsLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },

  onShareAppMessage() {
    const filters = this.data.filters;
    return {
      title: t('shareRepairs'),
      path: buildSharePath(PAGE_ROUTE, {
        keyword: this.data.keyword,
        status: filters.status,
        organization: filters.organization,
        reportedFrom: filters.reportedDate.from,
        reportedTo: filters.reportedDate.to,
      }),
    };
  },
});