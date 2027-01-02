const toastModule = require('tdesign-miniprogram/toast/index');
const {
  syncInventory,
  loadSnapshot,
  isSnapshotStale,
  querySnapshot,
  onSnapshotChange,
} = require('../../../../utils/huaxing');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { buildSharePath, readShareParams } = require('../../../../utils/share');
const { getMessages, t } = require('../../../../utils/i18n');
const { formatDateTime, importTimeLabel } = require('../../../../utils/time');
const { attachRichText, collectTerms, quantitySegments } = require('../../../../utils/richText');
const {
  buildFieldQuery,
  buildFilterQuery,
  buildSearchQuery,
  countFieldValues,
  hasActiveFilter,
  normalizeFilters,
  readFieldShare,
  sameFilters,
} = require('../../../../utils/filters');
const Toast = toastModule.default || toastModule;

// 分享链接携带的搜索 / 筛选参数（与页面 data 字段同名，便于直接回填）。
const SHARE_PARAMS = [
  'keyword',
  'purchaseDepartment',
  'purchaser',
  'name',
  'modelSpec',
  'materialCode',
  'inboundFrom',
  'inboundTo',
];
// 筛选分区：申购部门 / 申购人是多选（网页端可多选），首次入库日期是区间。
const FILTER_SECTIONS = ['purchaseDepartment', 'purchaser', 'firstInboundDate'];
const FILTER_SPEC = {
  purchaseDepartment: { kind: 'multi', param: 'purchase_department' },
  purchaser: { kind: 'multi', param: 'purchaser' },
  firstInboundDate: { kind: 'dateRange', fromParam: 'date_from', toParam: 'date_to' },
};
// 分字段搜索：网页端「货品名称 / 型号 / 货品编码」三个输入框。
// 分字段组合搜索：每个字段一个输入框，填多个即同时满足（AND），与网页端一致。
const FIELD_DEFS = [
  { key: 'name', labelKey: 'filterSearchName', param: 'name' },
  { key: 'modelSpec', labelKey: 'filterSearchModelSpec', param: 'model_spec' },
  { key: 'materialCode', labelKey: 'filterSearchMaterialCode', param: 'material_code' },
];
/** 列表卡各字段的 rich-text 定义：命中的搜索词标红。 */
const RICH_FIELDS = {
  first_inbound_date_label: 'first_inbound_date_label',
  material_code: 'material_code',
  name: (item) => item.name || t('notSet'),
  model_spec: 'model_spec',
  quantity: (item) => quantitySegments(item.quantity, item.quantity_unit),
  purchaser: (item) => item.purchaser || t('notSet'),
};
const PAGE_ROUTE = '/packages/warehouse/pages/huaxing-inventory/huaxing-inventory';

/** 分享里的多选值用 | 分隔（与后端「任一」匹配一致），还原成数组。 */
function splitSharedList(value) {
  if (!value) return [];
  return String(value)
    .split(/[|｜]/)
    .map((item) => item.trim())
    .filter(Boolean);
}

function decorateItem(item) {
  return {
    ...item,
    // 数量与单位拆开存：卡片上数值用主文本大字、单位做次要小字后缀（与其它列表页同一形态）。
    quantity: item.quantity != null ? String(item.quantity) : '',
    quantity_unit: item.unit_name || '',
    // 首次入库日期：后端给 YYYY-MM-DD，卡片顶栏统一显示 YYYY/MM/DD（与申购日期等一致）。
    first_inbound_date_label: String(item.first_inbound_date || '').replace(/-/g, '/'),
  };
}

/** 把字段定义转成组件要的 `{ key, label, placeholder }`（label 走 i18n）。 */
function toFieldDefs() {
  return FIELD_DEFS.map((field) => ({
    key: field.key,
    label: t(field.labelKey),
    placeholder: t('filterFieldValuePlaceholder'),
  }));
}

/** 有 huaxing:read 权限才允许读微信周期性更新缓存（没权限时走接口由后端按旧逻辑返回 403）。 */
function canReadHuaxing(user) {
  if (!user || !Array.isArray(user.permissions)) return true;
  return user.permissions.indexOf('huaxing:read') >= 0;
}

Page({
  data: {
    items: [],
    keyword: '',
    /** 分字段组合搜索的已生效值：`{ [fieldKey]: value }`，空串表示该字段不参与过滤。 */
    fieldValues: {},
    fieldDefs: [],
    // 部门 / 申购人是多选数组，日期是区间对象。
    filters: {
      purchaseDepartment: [],
      purchaser: [],
      firstInboundDate: { from: '', to: '' },
    },
    /** 筛选项没拉到时为 true：面板里显示一行「重新加载」，不弹打断式提示。 */
    optionsFailed: false,
    filterSections: [],
    filtered: false,
    page: 1,
    pageSize: 15,
    total: 0,
    hasMore: false,
    loading: true,
    loadingMore: false,
    /** 正在按新的搜索 / 筛选条件重查：列表顶部显示加载态、旧列表压暗禁点。 */
    searching: false,
    resultCount: '',
    backTopVisible: false,
    lastImportAtLabel: '',
    cacheSyncedAtLabel: '',
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    // 分享链接带来的搜索 / 筛选：先解析，等筛选项加载完再回填（面板要靠选项才能解析出文案）。
    const shared = readShareParams(options, SHARE_PARAMS);
    // 重试筛选项时复用同一份分享值，保证「分享值补进选项」在重试后仍然生效。
    this.lastShared = shared;
    this.setData({ fieldDefs: toFieldDefs() });
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) return;
      if (session.requires_profile) {
        // 带上分享参数回跳，未注册用户绑定后仍落在同一份搜索结果上。
        const redirect = buildRedirectQuery(buildSharePath(PAGE_ROUTE, shared));
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      if (!canReadHuaxing(session.user)) {
        this.setData({ loading: false });
        this.showError(new Error(t('forbidden')));
        return;
      }
      this.applyShared(shared);
      this.unsubscribeSnapshot = onSnapshotChange((snapshot) => {
        if (!this.snapshot) return;
        this.applySnapshot(snapshot, this.lastShared || {});
        void this.loadInventory(true);
      });
      // 先读微信周期性更新缓存：有网没网都能立刻出列表；缓存过期再后台在线刷新。
      const snapshot = await loadSnapshot();
      if (snapshot) {
        this.applySnapshot(snapshot, shared);
        await this.loadInventory(true);
        if (isSnapshotStale(snapshot)) {
          void this.refreshSnapshot(false).catch(() => {});
        }
      } else {
        // 首次进入还没有微信缓存：在线请求下载地址拿到全量数据再渲染列表。
        await this.refreshSnapshot(true);
      }
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

  onShow() {
    if (this.data.loading || this.syncing) return;
    if (this.snapshot && isSnapshotStale(this.snapshot)) {
      void this.refreshSnapshot(false).catch(() => {});
    }
  },

  /**
   * 把分享 / 回跳带来的参数并进当前状态。
   *
   * 多选分区在分享里用 | 分隔（与后端「任一」匹配一致），这里还原成数组；
   * 单字段参数（name / modelSpec / materialCode）还原成分字段条件。
   */
  applyShared(shared) {
    const filters = { ...this.data.filters };
    ['purchaseDepartment', 'purchaser'].forEach((key) => {
      if (shared[key] !== undefined) filters[key] = splitSharedList(shared[key]);
    });
    if (shared.inboundFrom || shared.inboundTo) {
      filters.firstInboundDate = { from: shared.inboundFrom || '', to: shared.inboundTo || '' };
    }
    const fieldValues = readFieldShare(shared, FIELD_DEFS);
    const patch = {
      filters,
      fieldValues,
      filtered: hasActiveFilter(filters, FILTER_SECTIONS) || countFieldValues(fieldValues, FIELD_DEFS) > 0,
    };
    if (shared.keyword !== undefined) patch.keyword = shared.keyword;
    this.setData(patch);
  },

  /** 应用一份快照：保存为当前数据源，并刷新筛选项 / 导入时间 / 同步时间。 */
  applySnapshot(snapshot, shared = {}) {
    this.snapshot = snapshot;
    this.loadFilterOptions(snapshot, shared);
    this.setData({
      lastImportAtLabel: importTimeLabel(snapshot.lastImportAt || ''),
      cacheSyncedAtLabel: snapshot.syncedAt ? formatDateTime(snapshot.syncedAt) : '',
    });
  },

  /** 同步（force=true 忽略有效期）：在线拉取全量数据或读缓存，并刷新当前筛选结果。 */
  refreshSnapshot(force) {
    if (this.syncing) return this.syncing;
    this.syncing = syncInventory({ force: !!force })
      .then((snapshot) => {
        this.applySnapshot(snapshot, this.lastShared || {});
        return this.loadInventory(true).then(() => snapshot);
      })
      .finally(() => {
        this.syncing = null;
      });
    return this.syncing;
  },

  /** 面板上的「重新加载」：强制在线刷新一次全量数据（离线时提示错误，保留旧缓存）。 */
  onRetryOptions() {
    void this.refreshSnapshot(true).catch((error) => this.showError(error));
  },

  /** 申购部门 / 申购人选项直接由本机快照去重得到，离线同样完整可用。 */
  loadFilterOptions(snapshot, shared = {}) {
    const options = (snapshot && snapshot.filterOptions) || {};
    const departments = (options.purchase_departments || []).filter(Boolean);
    const purchasers = (options.purchasers || []).filter(Boolean);
    this.setData({
      optionsFailed: false,
      filterSections: [
        this.buildSection(
          'purchaseDepartment',
          t('filterPurchaseDepartment'),
          departments,
          splitSharedList(shared.purchaseDepartment),
          'multi',
        ),
        this.buildSection('purchaser', t('filterPurchaser'), purchasers, splitSharedList(shared.purchaser), 'multi'),
        {
          key: 'firstInboundDate',
          title: t('filterFirstInboundDate'),
          kind: 'dateRange',
          fromLabel: t('filterDateFrom'),
          toLabel: t('filterDateTo'),
        },
      ],
    });
  },

  /** 组装一个筛选分区：首项「全部」；分享值缺失时补一项，避免面板显示成原值。 */
  buildSection(key, title, values, sharedValue, kind = 'single') {
    const options = values.map((value) => ({ label: value, value }));
    // 多选分区的值是数组：分享值可能是 | 分隔的多个，逐个补进选项。
    const sharedValues = kind === 'multi' ? (Array.isArray(sharedValue) ? sharedValue : []) : sharedValue ? [sharedValue] : [];
    sharedValues.forEach((value) => {
      if (value && !options.some((option) => option.value === value)) {
        options.unshift({ label: value, value });
      }
    });
    const list = [{ label: t('all'), value: '' }].concat(options);
    // kind 必须一路带到分区上：漏掉会被当成单选，空数组（多选默认值）会被算成一个生效条件。
    return { key, title, kind, options: list };
  },

  onUnload() {
    if (this.unsubscribeSnapshot) this.unsubscribeSnapshot();
  },

  async onPullDownRefresh() {
    try {
      await this.refreshSnapshot(true);
    } catch (error) {
      this.showError(error);
    }
    wx.stopPullDownRefresh();
  },

  onReachBottom() {
    if (this.data.hasMore && !this.data.loadingMore) void this.loadInventory(false);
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

  /** 收起态搜索框：只做综合搜索（跨字段），多字段组合在筛选面板里。 */
  onSearchChange(event) {
    this.setData({ keyword: (event.detail && event.detail.value) || '', searching: true });
    void this.loadInventory(true);
  },

  /** 筛选面板确认：整体替换筛选值后重新取第一页。 */
  onFilterChange(event) {
    const detail = event.detail || {};
    const filters = normalizeFilters(detail.values || {}, FILTER_SECTIONS, ['purchaseDepartment', 'purchaser'], ['firstInboundDate']);
    const fieldValues = detail.fields || {};
    // 面板点「确定」但条件没变（含「全部」原地确认）：不重复查询。
    if (
      sameFilters(this.data.filters, filters, FILTER_SECTIONS) &&
      JSON.stringify(this.data.fieldValues) === JSON.stringify(fieldValues)
    ) {
      return;
    }
    this.setData({
      filters,
      fieldValues,
      filtered: hasActiveFilter(filters, FILTER_SECTIONS) || countFieldValues(fieldValues, FIELD_DEFS) > 0,
      searching: true,
    });
    void this.loadInventory(true);
  },

  /** 内存快照筛选 + 分页（与后端 Search 同语义，不发网络请求）。 */
  async loadInventory(reset) {
    if (!reset && (this.data.loading || this.data.loadingMore || !this.data.hasMore)) return;
    if (!this.snapshot) {
      this.setData({ searching: false });
      return;
    }
    const requestId = (this.requestId || 0) + 1;
    this.requestId = requestId;
    const page = reset ? 1 : this.data.page + 1;
    this.setData(reset ? { loading: true } : { loadingMore: true });
    const query = {
      ...buildSearchQuery(this.data.keyword),
      ...buildFieldQuery(this.data.fieldValues, FIELD_DEFS),
      ...buildFilterQuery(this.data.filters, FILTER_SPEC),
    };
    const terms = collectTerms(this.data.keyword, this.data.fieldValues);
    const result = querySnapshot(this.snapshot, query, page, this.data.pageSize);
    if (requestId !== this.requestId) return;
    const incoming = attachRichText(result.items.map(decorateItem), terms, RICH_FIELDS);
    const items = reset ? incoming : [...this.data.items, ...incoming];
    this.setData({
      items,
      page,
      total: result.total,
      resultCount: t('huaxingInventoryResultCount', { count: result.total }),
      hasMore: items.length < result.total,
      loading: false,
      loadingMore: false,
      searching: false,
    });
  },

  openDetail(event) {
    const item = this.data.items[event.currentTarget.dataset.index];
    if (!item) return;
    wx.navigateTo({
      url: `/packages/warehouse/pages/huaxing-inventory-detail/huaxing-inventory-detail?id=${item.id}`,
    });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#huaxing-inventory-toast',
      message: error.message || t('huaxingInventoryLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
