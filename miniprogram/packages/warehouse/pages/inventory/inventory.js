const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { decorateStock } = require('../../../../utils/inventory');
const { attachRichText, collectTerms, quantitySegments } = require('../../../../utils/richText');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { buildSharePath, isAllowedShareValue, readShareParams } = require('../../../../utils/share');
const { resolveInventorySource } = require('../../../../utils/features');
const { getMessages, t } = require('../../../../utils/i18n');
const { importTimeLabel } = require('../../../../utils/time');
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

// 分享链接携带的搜索词与筛选（与页面 data 字段同名，便于直接回填）。
// source 也带上：二级库 Pro / Lite 共用本页，分享回跳后仍落在同一套数据源。
const SHARE_PARAMS = ['source', 'keyword', 'stockStatus', 'name', 'modelSpec', 'stockQtyFrom', 'stockQtyTo'];
const PAGE_ROUTE = '/packages/warehouse/pages/inventory/inventory';
// 库存状态是固定两档（空串表示不限，与筛选面板的「全部」一致）：非法值直接忽略。
const STOCK_STATUSES = ['out_of_stock', 'low_stock'];
// 筛选面板的分区；精简模式下整个面板退化为纯搜索。
const FILTER_SECTIONS = ['stockStatus', 'stockQty'];
const FILTER_SPEC = {
  stockStatus: { kind: 'single', param: 'stock_status' },
  stockQty: { kind: 'range', fromParam: 'min_qty', toParam: 'max_qty' },
};
// 分字段搜索：与网页端「名称、别名或型号规格」对齐，拆成名称 / 型号两个字段。
// 分字段组合搜索：每个字段一个输入框，填多个即同时满足（AND），与网页端一致。
const FIELD_DEFS = [
  { key: 'name', labelKey: 'filterSearchName', param: 'name' },
  { key: 'modelSpec', labelKey: 'filterSearchModelSpec', param: 'model_spec' },
];
/** 列表卡各字段的 rich-text 定义：命中的搜索词标红。 */
const RICH_FIELDS = {
  name: 'name',
  model_spec: 'model_spec',
  quantity: (item) => quantitySegments(item.current_qty, item.unit_name),
  first_inbound_label: 'first_inbound_label',
  stock_status_label: 'stock_status_label',
};

function stockStatusSection() {
  return {
    key: 'stockStatus',
    title: t('filterStockStatus'),
    kind: 'single',
    options: [
      { label: t('all'), value: '' },
      { label: t('outOfStock'), value: 'out_of_stock' },
      { label: t('lowStock'), value: 'low_stock' },
    ],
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

Page({
  data: {
    items: [],
    keyword: '',
    /** 分字段组合搜索的已生效值：`{ [fieldKey]: value }`，空串表示该字段不参与过滤。 */
    fieldValues: {},
    fieldDefs: [],
    // 筛选值：库存数量是 { from, to } 区间。
    filters: {
      stockStatus: '',
      stockQty: { from: '', to: '' },
    },
    filterSections: [],
    filtered: false,
    liteMode: false,
    /** 页面标题：Pro / Lite 共用本页，按入口的数据源切换（见 resolveInventorySource）。 */
    pageTitle: t('inventoryTitle'),
    page: 1,
    pageSize: 15,
    total: 0,
    hasMore: false,
    loading: true,
    loadingMore: false,
    /** 正在按新的搜索 / 筛选条件重查：列表顶部显示加载态、旧列表压暗禁点。 */
    searching: false,
    backTopVisible: false,
    resultCount: '',
    lastImportAtLabel: '',
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    // onLoad 后的首次 onShow 不重复刷新，之后的返回（如出库后返回）再刷新库存。
    this.skipNextShow = true;
    // 分享链接带来的搜索词 / 筛选；精简数据源下没有筛选，忽略对应参数。
    const shared = readShareParams(options, SHARE_PARAMS);
    this.setData({ fieldDefs: toFieldDefs() });
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session.requires_profile) {
        // 带上分享参数回跳，未注册用户绑定后仍落在同一份筛选结果上。
        const redirect = buildRedirectQuery(buildSharePath(PAGE_ROUTE, shared));
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      // 二级库 Pro / Lite 共用本页：入口用 source 参数决定数据源（见 resolveInventorySource）。
      // 没带 source 的旧链接按权限兜底：有 Pro 用 Pro，否则 Lite。
      const liteMode = resolveInventorySource(shared.source) === 'lite';

      const filters = {
        stockStatus:
          !liteMode && isAllowedShareValue(shared.stockStatus, STOCK_STATUSES) ? shared.stockStatus : '',
        stockQty: { from: shared.stockQtyFrom || '', to: shared.stockQtyTo || '' },
      };
      // 精简模式只按关键字搜，没有分字段组合搜索。
      const fieldValues = liteMode ? {} : readFieldShare(shared, FIELD_DEFS);

      this.setData({
        liteMode,
        pageTitle: liteMode ? t('inventoryLiteTitle') : t('inventoryProTitle'),
        keyword: shared.keyword || '',
        fieldValues,
        filters,
        filterSections: liteMode
          ? []
          : [
              stockStatusSection(),
              {
                key: 'stockQty',
                title: t('filterStockQty'),
                kind: 'range',
                fromLabel: t('filterRangeFrom'),
                toLabel: t('filterRangeTo'),
              },
            ],
        filtered: !liteMode && (hasActiveFilter(filters, FILTER_SECTIONS) || countFieldValues(fieldValues, FIELD_DEFS) > 0),
      });
      if (liteMode) void this.loadLastImport();
      await this.loadInventory(true);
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
    if (this.data.loading) return;
    if (this.data.liteMode) void this.loadLastImport();
    void this.loadInventory(true);
  },

  async onPullDownRefresh() {
    if (this.data.liteMode) void this.loadLastImport();
    await this.loadInventory(true);
    wx.stopPullDownRefresh();
  },

  onReachBottom() {
    if (this.data.hasMore && !this.data.loadingMore) {
      void this.loadInventory(false);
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

  /** 收起态搜索框：只做综合搜索（跨字段），多字段组合在筛选面板里。 */
  onSearchChange(event) {
    this.setData({ keyword: (event.detail && event.detail.value) || '', searching: true });
    void this.loadInventory(true);
  },

  /** 筛选面板确认：整体替换筛选值与分字段条件后重新取第一页。 */
  onFilterChange(event) {
    if (this.data.liteMode) return;
    const detail = event.detail || {};
    const filters = normalizeFilters(detail.values || {}, FILTER_SECTIONS, [], ['stockQty']);
    const fieldValues = detail.fields || {};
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

  /** 二级库 Lite 来自 Excel 导入：读取最近一次成功导入时间，非关键信息，失败静默。 */
  async loadLastImport() {
    try {
      const result = await request({ url: '/warehouse/lite-inventory/last-import' });
      this.setData({ lastImportAtLabel: importTimeLabel(result.last_import_at) });
    } catch (error) {
      // 导入时间非关键，加载失败不影响库存列表。
    }
  },

  async loadInventory(reset) {
    if (!reset && (this.data.loading || this.data.loadingMore || !this.data.hasMore)) {
      return;
    }
    const requestId = (this.requestId || 0) + 1;
    this.requestId = requestId;
    const page = reset ? 1 : this.data.page + 1;
    this.setData(reset ? { loading: true } : { loadingMore: true });
    const terms = collectTerms(this.data.keyword, this.data.fieldValues);
    try {
      // 精简模式只有关键字搜索（后端精简接口只认 keyword）。
      const query = {
        page,
        page_size: this.data.pageSize,
        ...(this.data.liteMode
          ? {}
          : {
              ...buildSearchQuery(this.data.keyword),
              ...buildFieldQuery(this.data.fieldValues, FIELD_DEFS),
              ...buildFilterQuery(this.data.filters, FILTER_SPEC),
            }),
      };
      if (this.data.liteMode) {
        const keyword = String(this.data.keyword || '').trim();
        if (keyword) query.keyword = keyword;
      }
      const url = this.data.liteMode
        ? '/warehouse/lite-inventory'
        : '/warehouse/inventory/balances';
      const result = await request({ url, data: query });
      if (requestId !== this.requestId) {
        return;
      }
      // 精简条目无 uuid/库存状态：统一补 current_qty 与行键，仅展示数量。
      // Pro 条目额外把首次入库时间格式化成卡片顶栏文案（没有入库流水时留空，顶栏该段不渲染）。
      const baseItems = this.data.liteMode
        ? (result.items || []).map((item) => ({
            ...item,
            key: item.id,
            current_qty: item.quantity,
            is_lite: true,
          }))
        : (result.items || []).map((item) => ({ ...item, key: item.uuid, is_lite: false, ...decorateStock(item) }));
      const incoming = attachRichText(baseItems, terms, RICH_FIELDS);
      const items = reset ? incoming : [...this.data.items, ...incoming];
      this.setData({
        items,
        page,
        total: result.total || 0,
        resultCount: t('resultCount', { count: result.total || 0 }),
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

  openDetail(event) {
    const uuid = event.currentTarget.dataset.uuid;
    if (!uuid) {
      return;
    }
    wx.navigateTo({
      url: `/packages/warehouse/pages/material-detail/material-detail?uuid=${uuid}`,
    });
  },

  /** 出入库记录：二级库 Pro 的流水页，入口挂在 Pro 库存页顶部操作条（Lite 不展示）。 */
  openRecords() {
    wx.navigateTo({ url: '/packages/warehouse/pages/records/records' });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#inventory-toast',
      message: error.message || t('inventoryLoadFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
