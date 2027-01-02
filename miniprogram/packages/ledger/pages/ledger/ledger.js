const toastModule = require('tdesign-miniprogram/toast/index');
const { request, requestCached } = require('../../../../utils/request');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { buildSharePath, readShareParams } = require('../../../../utils/share');
const { getMessages, t } = require('../../../../utils/i18n');
const { attachRichText, collectTerms, quantitySegments } = require('../../../../utils/richText');
const Toast = toastModule.default || toastModule;

// 分享链接携带的搜索词与标签筛选（与页面 data 字段同名，便于直接回填）。
const SHARE_PARAMS = ['keyword', 'tagId'];
// 筛选面板的分区：网页端台账只有「关键字 + 标签」两项，这里保持一致。
const FILTER_SECTIONS = ['tagId', 'nodeScope'];
const FILTER_SPEC = { tagId: { kind: 'single', param: 'tag_ids' } };
const NODE_SCOPE_DEFAULT = 'leaf';
const PAGE_ROUTE = '/packages/ledger/pages/ledger/ledger';

const PAGE_SIZE = 15;
/** 列表卡各字段的 rich-text 定义：命中的搜索词标红。 */
const RICH_FIELDS = {
  name: 'name',
  model_spec: 'model_spec',
  parent_label: (item) => (item.parent ? item.parent_label : ''),
  quantity: (item) => quantitySegments(item.quantity, item.quantity_unit),
  subitem_no_label: 'subitem_no_label',
};

/** 列表行装饰：数量与单位拆开存（卡片数值大字 + 单位小字后缀），子项号缺省显示「未设置」。 */
function decorateLedger(item) {
  return {
    ...item,
    quantity: item.quantity != null ? String(item.quantity) : '',
    quantity_unit: item.unit_name || '',
    subitem_no_label: item.subitem_no || t('notSet'),
    parent_label: item.parent
      ? [item.parent.name, item.parent.model_spec].filter(Boolean).join(' ')
      : '',
  };
}

Page({
  data: {
    items: [],
    keyword: '',
    filters: { tagId: '', nodeScope: NODE_SCOPE_DEFAULT },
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
    resultCount: '',
    backTopVisible: false,
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    // 必须在第一个 await 之前置位：onShow 紧随 onLoad 同步触发（见 hazards.js 同名注释）。
    this.skipNextShow = true;
    // 分享链接带来的搜索词：解析后立刻回填，列表与搜索框都按它渲染。
    const shared = readShareParams(options, SHARE_PARAMS);
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) return;
      if (session.requires_profile) {
        // 带上分享参数回跳，未注册用户绑定后仍落在同一份搜索结果上。
        const redirect = buildRedirectQuery(buildSharePath(PAGE_ROUTE, shared));
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      if (Object.keys(shared).length) this.setData(shared);
      await this.loadFilterOptions(shared);
      // 分享带来的标签回填到筛选状态（面板据此显示已选）。
      if (shared.tagId) {
        this.setData({
          filters: { tagId: shared.tagId, nodeScope: NODE_SCOPE_DEFAULT },
          filtered: true,
        });
      }
      await this.loadLedger(true);
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

  onShow() {
    if (this.skipNextShow) {
      this.skipNextShow = false;
      return;
    }
    void this.loadLedger(true);
  },

  async onPullDownRefresh() {
    await this.loadLedger(true);
    wx.stopPullDownRefresh();
  },

  onReachBottom() {
    if (this.data.hasMore && !this.data.loadingMore) void this.loadLedger(false);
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
    void this.loadLedger(true);
  },

  /** 筛选面板确认：标签与台账层级，条件没变时不重复请求。 */
  onFilterChange(event) {
    const values = (event.detail && event.detail.values) || {};
    const tagId = values.tagId || '';
    const nodeScope = values.nodeScope || NODE_SCOPE_DEFAULT;
    if (
      tagId === this.data.filters.tagId &&
      nodeScope === this.data.filters.nodeScope
    ) {
      return;
    }
    this.setData({
      filters: { tagId, nodeScope },
      filtered: !!tagId || nodeScope !== NODE_SCOPE_DEFAULT,
      searching: true,
    });
    void this.loadLedger(true);
  },

  /** 面板上的「重新加载」：重拉标签候选值（不重新登录、不重查列表）。 */
  onRetryOptions() {
    void this.loadFilterOptions(this.lastShared || {});
  },

  /** 标签候选值：平铺 + 层级路径（手机上不画树）。 */
  async loadFilterOptions(shared = {}) {
    this.lastShared = shared;
    let tags = [];
    let optionsFailed = false;
    try {
      const result = await requestCached({ url: '/ledger/tag-options' });
      tags = (result || []).filter((tag) => tag && tag.id);
    } catch (_error) {
      // 列表照常可用，只有标签候选拿不到：交给面板里的一行「重新加载」兜底。
      optionsFailed = true;
    }
    const options = [{ label: t('all'), value: '' }].concat(
      tags.map((tag) => ({ label: tag.path || tag.name, value: String(tag.id) })),
    );
    if (shared.tagId && !options.some((option) => option.value === shared.tagId)) {
      options.splice(1, 0, { label: shared.tagId, value: shared.tagId });
    }
    const scopeOptions = [
      { label: t('ledgerScopeLeaf'), value: 'leaf' },
      { label: t('ledgerScopeParent'), value: 'parent' },
      { label: t('ledgerScopeAll'), value: 'all' },
    ];
    this.setData({
      optionsFailed,
      filterSections: [
        { key: 'tagId', title: t('filterLedgerTag'), kind: 'single', options },
        {
          key: 'nodeScope',
          title: t('filterLedgerScope'),
          kind: 'single',
          defaultValue: NODE_SCOPE_DEFAULT,
          options: scopeOptions,
        },
      ],
    });
  },

  async loadLedger(reset) {
    if (!reset && (this.data.loading || this.data.loadingMore || !this.data.hasMore)) return;
    const requestId = (this.requestId || 0) + 1;
    this.requestId = requestId;
    const page = reset ? 1 : this.data.page + 1;
    this.setData(reset ? { loading: true } : { loadingMore: true });
    const terms = collectTerms(this.data.keyword);
    try {
      const data = { page, page_size: this.data.pageSize };
      const keyword = this.data.keyword.trim();
      if (keyword) data.keyword = keyword;
      if (this.data.filters.tagId) data.tag_ids = this.data.filters.tagId;
      if (this.data.filters.nodeScope) data.node_scope = this.data.filters.nodeScope;
      const result = await request({ url: '/ledger/items', data });
      if (requestId !== this.requestId) return;
      const incoming = attachRichText((result.items || []).map(decorateLedger), terms, RICH_FIELDS);
      const items = reset ? incoming : [...this.data.items, ...incoming];
      this.setData({
        items,
        page,
        total: result.total || 0,
        resultCount: t('ledgerResultCount', { count: result.total || 0 }),
        hasMore: items.length < (result.total || 0),
      });
    } catch (error) {
      if (requestId === this.requestId) this.showError(error);
    } finally {
      if (requestId === this.requestId) this.setData({ loading: false, loadingMore: false, searching: false });
    }
  },

  openDetail(event) {
    wx.navigateTo({
      url: `/packages/ledger/pages/ledger-detail/ledger-detail?id=${event.currentTarget.dataset.id}`,
    });
  },

  openParentFromCard(event) {
    const id = event.currentTarget.dataset.id;
    if (!id) return;
    wx.navigateTo({
      url: `/packages/ledger/pages/ledger-detail/ledger-detail?id=${id}`,
    });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#ledger-toast',
      message: error.message || t('ledgerLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
