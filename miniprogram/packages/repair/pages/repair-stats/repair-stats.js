const toastModule = require('tdesign-miniprogram/toast/index');
const { request, requestCached } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { buildSharePath, isAllowedShareValue, readShareParams } = require('../../../../utils/share');
const { getMessages, t } = require('../../../../utils/i18n');
const { canReadAllRepairs } = require('../../../../utils/features');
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
const SHARE_PARAMS = ['keyword', 'status', 'organization', 'reportedFrom', 'reportedTo'];
const FILTER_SECTIONS = ['status', 'organization', 'reportedDate'];
const FILTER_SPEC = {
  status: { kind: 'single', param: 'status' },
  organization: { kind: 'single', param: 'organization_id' },
  reportedDate: { kind: 'dateRange', fromParam: 'date_from', toParam: 'date_to' },
};
const PAGE_ROUTE = '/packages/repair/pages/repair-stats/repair-stats';
/** 列表卡各字段的 rich-text 定义：命中的搜索词标红。 */
const RICH_FIELDS = {
  reported_label: 'reported_label',
  status_label: 'status_label',
  equipment_name: 'equipment_name',
  organization_name: 'organization_name',
  fault_description: 'fault_description',
  order_no: 'order_no',
  leader_label: 'leader_label',
};
// 概览卡片：前三个状态卡片点击后把列表筛到对应状态，本月统计只做展示。
const METRIC_STATUS = {
  pending: '待接单',
  processing: '维修中',
  pending_acceptance: '待验收',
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
    noPermission: false,
    stats: null,
    statsFailed: false,
    statsView: [],
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    this.skipNextShow = true;
    const shared = readShareParams(options, SHARE_PARAMS);
    this.lastShared = shared;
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
      const canReadAll = canReadAllRepairs();
      this.setData({ noPermission: !canReadAll });
      if (!canReadAll) {
        this.setData({ loading: false });
        return;
      }
      await this.loadOrganizations(shared);
      this.applyShared(shared);
      await Promise.all([this.loadStats(), this.loadRepairs(true)]);
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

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
    if (this.data.noPermission) return;
    void this.loadStats();
    void this.loadRepairs(true);
  },

  async onPullDownRefresh() {
    await Promise.all([this.loadStats(), this.loadRepairs(true)]);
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

  statsViewFrom(stats) {
    return [
      {
        key: 'pending',
        label: t('repairStatsPending'),
        value: stats ? stats.pending : '—',
        status: METRIC_STATUS.pending,
        theme: 'warning',
      },
      {
        key: 'processing',
        label: t('repairStatsProcessing'),
        value: stats ? stats.processing : '—',
        status: METRIC_STATUS.processing,
        theme: 'primary',
      },
      {
        key: 'pending_acceptance',
        label: t('repairStatsPendingAcceptance'),
        value: stats ? stats.pending_acceptance : '—',
        status: METRIC_STATUS.pending_acceptance,
        theme: 'warning',
      },
      {
        key: 'month_reported',
        label: t('repairStatsMonthReported'),
        value: stats ? stats.month_reported : '—',
        status: '',
        theme: 'default',
      },
      {
        key: 'month_closed',
        label: t('repairStatsMonthClosed'),
        value: stats ? stats.month_closed : '—',
        status: '',
        theme: 'success',
      },
    ];
  },

  async loadStats() {
    try {
      const stats = await request({ url: '/repairs/stats' });
      this.setData({
        statsFailed: false,
        stats,
        statsView: this.statsViewFrom(stats),
      });
    } catch (_error) {
      // 概览失败不阻塞明细列表：卡片显示「—」，提供一行重试。
      this.setData({ statsFailed: true, statsView: this.statsViewFrom(null) });
    }
  },

  retryStats() {
    void this.loadStats();
  },

  /** 状态卡片：把列表筛到对应状态；本月统计卡片不做筛选。 */
  onMetricTap(event) {
    const status = event.currentTarget.dataset.status;
    if (!status || this.data.filters.status === status) return;
    const filters = { ...this.data.filters, status };
    this.setData({
      filters,
      filtered: hasActiveFilter(filters, FILTER_SECTIONS),
      searching: true,
    });
    void this.loadRepairs(true);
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

  showError(error) {
    Toast({
      context: this,
      selector: '#repair-stats-toast',
      message: error.message || t('repairsLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },

  onShareAppMessage() {
    const filters = this.data.filters;
    return {
      title: t('repairStatsTitle'),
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