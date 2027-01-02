const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { operationsToRows } = require('../../../../utils/inventory');
const { attachRichText, collectTerms, quantitySegments } = require('../../../../utils/richText');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const {
  buildFieldQuery,
  countFieldValues,
  hasActiveFilter,
  normalizeFilters,
  sameFilters,
} = require('../../../../utils/filters');
const Toast = toastModule.default || toastModule;

function formatDateTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return t('unknown');
  }
  const pad = (part) => String(part).padStart(2, '0');
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

const FILTER_SECTIONS = ['operationType', 'mine', 'dateRange'];
const FIELD_DEFS = [
  { key: 'materialName', labelKey: 'filterSearchName', param: 'material_name' },
  { key: 'operationNo', labelKey: 'filterSearchOperationNo', param: 'operation_no' },
];
/** 列表卡各字段的 rich-text 定义：命中的搜索词标红。 */
const RICH_FIELDS = {
  occurred_at_label: 'occurred_at_label',
  operation_type_label: 'operation_type_label',
  reversed_label: (item) => (item.is_reversed ? t('operationReversed') : ''),
  material_name: 'material_name',
  model_spec: 'model_spec',
  quantity: (item) => quantitySegments(item.quantity, item.quantity_unit),
  stock_change_label: 'stock_change_label',
  business_reason: 'business_reason',
  receiver_name_label: 'receiver_name_label',
  subitem_no_label: 'subitem_no_label',
  operation_no: 'operation_no',
};

function toFieldDefs() {
  return FIELD_DEFS.map((field) => ({
    key: field.key,
    label: t(field.labelKey),
    placeholder: t('filterFieldValuePlaceholder'),
  }));
}

function buildSections() {
  return [
    {
      key: 'operationType',
      title: t('filterOperationType'),
      kind: 'single',
      options: [
        { label: t('all'), value: '' },
        { label: t('operationInbound'), value: 'INBOUND' },
        { label: t('operationOutbound'), value: 'OUTBOUND' },
      ],
    },
    {
      key: 'mine',
      title: t('filterOperationScope'),
      kind: 'single',
      options: [
        { label: t('all'), value: '' },
        { label: t('filterOnlyMine'), value: 'mine' },
      ],
    },
    {
      key: 'dateRange',
      title: t('filterOccurredDate'),
      kind: 'dateRange',
      fromLabel: t('filterDateFrom'),
      toLabel: t('filterDateTo'),
    },
  ];
}

/** 日期区间按上海时区自然日转成带时区的 ISO 时间，后端按 occurred_at 闭区间筛选。 */
function buildQuery(filters, fieldValues, keyword) {
  const data = {};
  const keywordText = String(keyword || '').trim();
  if (keywordText) data.material_name = keywordText;
  Object.assign(data, buildFieldQuery(fieldValues, FIELD_DEFS));
  if (filters.operationType) data.operation_type = filters.operationType;
  if (filters.mine === 'mine') data.mine = true;
  if (filters.dateRange && filters.dateRange.from) {
    data.start_at = `${filters.dateRange.from}T00:00:00+08:00`;
  }
  if (filters.dateRange && filters.dateRange.to) {
    data.end_at = `${filters.dateRange.to}T23:59:59+08:00`;
  }
  return data;
}

function decorateRecord(item) {
  return {
    ...item,
    operation_type_label: item.operation_type === 'INBOUND' ? t('operationInbound') : t('operationOutbound'),
    operation_type_theme: item.operation_type === 'INBOUND' ? 'success' : 'warning',
    occurred_at_label: formatDateTime(item.occurred_at),
    receiver_name_label: item.receiver_name || t('notSet'),
    subitem_no_label: item.subitem_no || t('notSet'),
    quantity: item.quantity != null ? String(item.quantity) : '',
    quantity_unit: item.unit_name || '',
    stock_change_label: `${item.before_qty} → ${item.after_qty} ${item.unit_name}`,
  };
}

Page({
  data: {
    items: [],
    keyword: '',
    fieldValues: {},
    fieldDefs: [],
    filters: {
      operationType: '',
      mine: '',
      dateRange: { from: '', to: '' },
    },
    filterSections: [],
    filtered: false,
    optionsFailed: false,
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
    i18n: getMessages(),
  },

  async onLoad() {
    this.setData({
      fieldDefs: toFieldDefs(),
      filterSections: buildSections(),
    });
    try {
      const session = await getApp().globalData.authPromise;
      if (session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery('/packages/warehouse/pages/records/records');
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      await this.loadRecords(true);
    } catch (error) {
      this.setData({ loading: false });
      this.showError(error);
    }
  },

  async onPullDownRefresh() {
    await this.loadRecords(true);
    wx.stopPullDownRefresh();
  },

  onReachBottom() {
    if (this.data.hasMore && !this.data.loadingMore) {
      void this.loadRecords(false);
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
    void this.loadRecords(true);
  },

  onFilterChange(event) {
    const detail = event.detail || {};
    const values = detail.values || {};
    const filters = normalizeFilters(values, FILTER_SECTIONS, [], ['dateRange']);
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
      filtered:
        hasActiveFilter(filters, FILTER_SECTIONS) || countFieldValues(fieldValues, FIELD_DEFS) > 0,
      searching: true,
    });
    void this.loadRecords(true);
  },

  async loadRecords(reset) {
    if (!reset && (this.data.loading || this.data.loadingMore || !this.data.hasMore)) {
      return;
    }
    const requestId = (this.requestId || 0) + 1;
    this.requestId = requestId;
    const page = reset ? 1 : this.data.page + 1;
    this.setData(reset ? { loading: true } : { loadingMore: true });
    const terms = collectTerms(this.data.keyword, this.data.fieldValues);
    try {
      const data = {
        page,
        page_size: this.data.pageSize,
        ...buildQuery(this.data.filters, this.data.fieldValues, this.data.keyword),
      };
      const pageResult = await request({
        url: '/warehouse/inventory/operations',
        data,
      });
      const result = operationsToRows(pageResult);
      if (requestId !== this.requestId) {
        return;
      }
      const incoming = attachRichText((result.items || []).map(decorateRecord), terms, RICH_FIELDS);
      const items = reset ? incoming : [...this.data.items, ...incoming];
      const total = result.total || 0;
      this.setData({
        items,
        page,
        total,
        resultCount: t('recordCount', { count: total }),
        // items 是把单据展开成明细行后的行数，total 是单据数，必须按已加载页数判断是否还有下一页。
        hasMore: page * this.data.pageSize < total,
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
    const id = Number(event.currentTarget.dataset.id || 0);
    if (!id) return;
    wx.navigateTo({
      url: `/packages/warehouse/pages/operation-detail/operation-detail?id=${id}`,
    });
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#records-toast',
      message: error.message || t('actionFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
