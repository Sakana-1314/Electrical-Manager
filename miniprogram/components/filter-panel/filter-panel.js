/**
 * 列表页筛选面板：搜索框 + 「筛选」按钮 + 已选条件 + 底部筛选面板。
 *
 * 小程序列表页的筛选维度一多，常驻一行下拉就会把首屏挤满。这里把筛选收进底部弹层：
 * 收起态只占一行「搜索 + 筛选按钮（带已选数量）」。
 *
 * 分字段搜索 = **多个字段组合搜索**（与网页端「每个字段一个输入框」完全一致）：
 * 面板顶部把该页的每个字段都列成一个输入框，填哪几个就同时满足哪几个（AND），
 * 留空的字段不参与过滤。字段全部显式可见，不存在「看起来像多字段、实际只有一个生效」。
 *
 * 收起态的搜索框只做综合搜索（跨字段 OR），不放字段选择器——组合搜索统一在面板里做，
 * 避免两个入口语义重叠。
 *
 * 组件只管交互，取数仍由页面负责：
 * - `sections` 由页面按自己的维度组装，见 buildSection；
 * - 面板里改的值都进草稿，点「确定」才发 `change`；「重置」清空并立即发 `change`。
 * - 搜索框只在回车提交 / 清空 / 点历史记录时发 `search`，输入过程不发请求；
 *   提交的非空关键词按 `historyKey` 写入本地搜索历史，聚焦时展示可点选、可清除。
 */
const { getMessages } = require('../../utils/i18n');
const searchHistory = require('../../utils/searchHistory');

/** 分区类型：单选胶囊 / 多选下拉 / 数值区间 / 日期区间。 */
const KIND_SINGLE = 'single';
const KIND_MULTI = 'multi';
const KIND_RANGE = 'range';
const KIND_DATE_RANGE = 'dateRange';

Component({
  properties: {
    /** 搜索框当前值（综合搜索，页面持有，便于分享参数回填）。 */
    keyword: {
      type: String,
      value: '',
      observer(value) {
        this.setData({ searchValue: value || '' });
      },
    },
    placeholder: { type: String, value: '' },
    /** 搜索历史的页面分区 key（缺省退回当前页面路由）。 */
    historyKey: {
      type: String,
      value: '',
      observer() {
        this.loadHistory();
      },
    },
    /**
     * 分字段搜索的字段清单：[{ key, label, placeholder }]。
     *
     * 每个字段渲染成一个输入框，多字段同时填写即组合搜索（AND）。
     * 为空数组时不渲染该区块（该页没有分字段搜索）。
     */
    fieldDefs: {
      type: Array,
      value: [],
      observer(defs) {
        this.setData({ fieldDefsView: (defs || []).slice() });
        this.refresh();
      },
    },
    /** 已生效的分字段值：`{ [fieldKey]: value }`，空串表示该字段不参与过滤。 */
    fieldValues: {
      type: Object,
      value: {},
      observer(values) {
        if (!this.data.visible) {
          this.setData({ draftFields: { ...(values || {}) } });
        }
        this.refresh();
      },
    },
    /** 筛选分区：[{ key, title, kind, options }]，见 buildSection。 */
    sections: {
      type: Array,
      value: [],
      observer() {
        this.refresh();
      },
    },
    /** 已生效的筛选值：`{ [sectionKey]: string | string[] | {from,to} }`，空值表示不限。 */
    active: {
      type: Object,
      value: {},
      observer(active) {
        // 面板打开时用户正在改草稿：此时外部同步过来的值不能覆盖草稿。
        if (!this.data.visible) {
          this.setData({ draft: cloneFilters(active || {}) });
        }
        this.refresh();
      },
    },
    /**
     * 选项加载失败：由页面在 filter-options 请求失败时置 true。
     *
     * 候选值拉不到时面板只剩「全部」，用户分不清是「没有可选项」还是「加载失败」；
     * 这里在面板里给一行可点重试的提示，而不是弹一个打断式的 toast
     * （列表本身是好的，弹错误提示会让人以为页面坏了）。
     */
    optionsFailed: { type: Boolean, value: false },
  },

  data: {
    visible: false,
    /** 搜索框输入中的文本：输入过程只更新它，回车才发 search。 */
    searchValue: '',
    /** 当前页面的本地搜索历史。 */
    historyItems: [],
    historyVisible: false,
    /** 面板内的草稿值，点「确定」才回传给页面。 */
    draft: {},
    /** 当前展开的多选下拉分区 key（同一时间只展开一个）。 */
    expandedSection: '',
    /** 面板内的分字段草稿：`{ [fieldKey]: value }`。 */
    draftFields: {},
    /** 字段清单 + 当前值（WXML 里直接读）。 */
    fieldDefsView: [],
    fieldRows: [],
    /** 带选中标记的分区视图（WXML 里直接读，避免模板内做对象下标比较）。 */
    sectionsView: [],
    activeCount: 0,
    /** 日期区间选择器的弹层状态与临时值。 */
    datePickerVisible: false,
    datePickerValue: '',
    datePickerSection: '',
    datePickerBound: '',
    // t-picker / date-time-picker 从底部面板内打开，需抬高面板与遮罩层级。
    pickerPopupProps: { zIndex: 11700, overlayProps: { zIndex: 11600 } },
    i18n: getMessages(),
  },

  lifetimes: {
    attached() {
      this.setData({ searchValue: this.data.keyword || '' });
      this.loadHistory();
    },
    detached() {
      this.clearHistoryBlurTimer();
    },
  },

  methods: {
    /** 由 sections / active / draft / 分字段派生视图与胶囊。 */
    refresh() {
      const sections = this.data.sections || [];
      const active = this.data.active || {};
      const draft = this.data.draft || {};
      const fieldValues = this.data.fieldValues || {};
      const draftFields = this.data.draftFields || {};
      const defs = this.data.fieldDefs || [];

      const allLabel = (this.data.i18n && this.data.i18n.all) || '';
      const expandedSection = this.data.expandedSection || '';
      const sectionsView = sections.map((section) => {
        const kind = section.kind || KIND_SINGLE;
        const current = draft[section.key];
        const selectedValues = kind === KIND_MULTI
          ? (Array.isArray(current) ? current : current ? [current] : [])
          : [];
        const options = (section.options || []).map((option) => {
          let selected;
          if (kind === KIND_MULTI) {
            // 多选的「全部」（value: ''）在未选任何值时选中；点它清空已选。
            selected = option.value === ''
              ? selectedValues.length === 0
              : selectedValues.indexOf(option.value) >= 0;
          } else {
            selected = (current || '') === option.value;
          }
          return { label: option.label, value: option.value, selected };
        });
        const selectedLabels = kind === KIND_MULTI
          ? options
            .filter((option) => option.value !== '' && option.selected)
            .map((option) => option.label)
          : [];
        return {
          key: section.key,
          title: section.title,
          kind,
          fromLabel: section.fromLabel || '',
          toLabel: section.toLabel || '',
          rangeFrom: current && current.from !== undefined ? current.from : '',
          rangeTo: current && current.to !== undefined ? current.to : '',
          options,
          selectedSummary: selectedLabels.length ? selectedLabels.join('、') : allLabel,
          hasSelection: selectedLabels.length > 0,
          expanded: kind === KIND_MULTI && expandedSection === section.key,
        };
      });

      // 分字段输入框：组件是受控的，值取自草稿（打开面板后改的就是草稿）。
      const fieldRows = defs.map((def) => ({
        key: def.key,
        label: def.label,
        placeholder: def.placeholder || '',
        value: draftFields[def.key] || '',
      }));

      // 只数生效条件的个数给筛选按钮做角标；具体条件在面板里看（收起态不再铺一行胶囊）。
      // 计数一律以「值里真有内容」为准，不依赖 kind：多选默认的空数组是 truthy，
      // 一旦分区 kind 漏传（退回 single）就会被误算成一个生效条件。
      let activeCount = 0;
      defs.forEach((def) => {
        if (String(fieldValues[def.key] || '').trim()) activeCount += 1;
      });
      sections.forEach((section) => {
        // 分区可声明默认值（如项目筛选默认「全部项目」）：处于默认值不算生效条件。
        if (section.defaultValue !== undefined && active[section.key] === section.defaultValue) return;
        activeCount += countValue(active[section.key]);
      });

      this.setData({ sectionsView, fieldRows, activeCount });
    },

    /** 搜索历史分区 key：页面显式传入，缺省退回当前页面路由。 */
    historyStorageKey() {
      const explicit = String(this.data.historyKey || '').trim();
      if (explicit) return explicit;
      try {
        if (typeof getCurrentPages === 'function') {
          const pages = getCurrentPages();
          const current = pages && pages[pages.length - 1];
          if (current && current.route) return String(current.route);
        }
      } catch (_error) {
        // 取不到页面路由时退回通用分区
      }
      return 'default';
    },

    loadHistory() {
      this.setData({ historyItems: searchHistory.load(this.historyStorageKey()) });
    },

    clearHistoryBlurTimer() {
      if (this._historyBlurTimer) {
        clearTimeout(this._historyBlurTimer);
        this._historyBlurTimer = null;
      }
    },

    /** 输入过程只更新输入框文本，不发请求；按回车才真正搜索。 */
    onSearchInput(event) {
      this.setData({ searchValue: (event.detail && event.detail.value) || '' });
    },

    onSearchSubmit(event) {
      this.clearHistoryBlurTimer();
      const raw = event.detail ? event.detail.value : undefined;
      const value = String(raw !== undefined ? raw : this.data.searchValue || '');
      this.setData({ searchValue: value, historyVisible: false });
      if (value.trim()) {
        this.setData({ historyItems: searchHistory.add(this.historyStorageKey(), value) });
      }
      this.triggerEvent('search', { value });
    },

    /** 点清除按钮：按空关键词立即重查，并收起历史浮层。 */
    onSearchClear() {
      this.clearHistoryBlurTimer();
      this.setData({ searchValue: '', historyVisible: false });
      this.triggerEvent('search', { value: '' });
    },

    onSearchFocus() {
      this.clearHistoryBlurTimer();
      const historyItems = searchHistory.load(this.historyStorageKey());
      this.setData({ historyItems, historyVisible: historyItems.length > 0 });
    },

    onSearchBlur() {
      this.clearHistoryBlurTimer();
      // 延迟收起，避免点到历史记录时 blur 先把浮层藏掉导致 tap 落空。
      this._historyBlurTimer = setTimeout(() => {
        this._historyBlurTimer = null;
        this.setData({ historyVisible: false });
      }, 150);
    },

    onHistoryTap(event) {
      this.clearHistoryBlurTimer();
      const value = String(
        (event.currentTarget && event.currentTarget.dataset && event.currentTarget.dataset.value) || '',
      );
      if (!value) return;
      const historyItems = searchHistory.add(this.historyStorageKey(), value);
      this.setData({ searchValue: value, historyVisible: false, historyItems });
      this.triggerEvent('search', { value });
    },

    clearHistory() {
      this.clearHistoryBlurTimer();
      searchHistory.clear(this.historyStorageKey());
      this.setData({ historyItems: [], historyVisible: false });
    },

    // ---------------- 分字段组合搜索 ----------------

    /** 输入某个字段：只改草稿，点「确定」才生效。 */
    onFieldInput(event) {
      const { field } = event.currentTarget.dataset;
      if (!field) return;
      const draftFields = { ...this.data.draftFields };
      draftFields[field] = (event.detail && event.detail.value) || '';
      this.setData({ draftFields });
      this.refresh();
    },

    /** 清空某个字段（输入框右侧的 ×）。 */
    clearField(event) {
      const { field } = event.currentTarget.dataset;
      if (!field) return;
      const draftFields = { ...this.data.draftFields };
      delete draftFields[field];
      this.setData({ draftFields });
      this.refresh();
    },

    // ---------------- 面板开关 ----------------

    openSheet() {
      this.setData({
        visible: true,
        expandedSection: '',
        draft: cloneFilters(this.data.active || {}),
        draftFields: { ...(this.data.fieldValues || {}) },
      });
      this.refresh();
    },

    closeSheet() {
      this.setData({ visible: false, expandedSection: '', datePickerVisible: false });
    },

    onVisibleChange(event) {
      const visible = !!(event.detail && event.detail.visible);
      this.setData(
        visible
          ? { visible: true }
          : { visible: false, expandedSection: '', datePickerVisible: false },
      );
    },

    /** 多选分区：点击下拉框展开 / 收起复选列表。 */
    toggleMultiSection(event) {
      const { section } = event.currentTarget.dataset;
      if (!section) return;
      this.setData({
        expandedSection: this.data.expandedSection === section ? '' : section,
      });
      this.refresh();
    },

    // ---------------- 单选项 ----------------

    /** 单选：再点同一个已选项等于取消该条件（有默认值的分区回到默认值）。 */
    selectOption(event) {
      const { section, value } = event.currentTarget.dataset;
      if (!section) return;
      const config = (this.data.sections || []).find((item) => item.key === section);
      const fallback = config && config.defaultValue !== undefined ? config.defaultValue : '';
      const draft = { ...this.data.draft };
      draft[section] = draft[section] === value ? fallback : value;
      this.setData({ draft });
      this.refresh();
    },

    /** 多选：点选项加入 / 移出；点「全部」（value: ''）清空已选。 */
    toggleOption(event) {
      const { section, value } = event.currentTarget.dataset;
      if (!section || value === undefined) return;
      const draft = { ...this.data.draft };
      if (value === '') {
        draft[section] = [];
      } else {
        const current = Array.isArray(draft[section]) ? draft[section].slice() : [];
        const index = current.indexOf(value);
        if (index >= 0) current.splice(index, 1);
        else current.push(value);
        draft[section] = current;
      }
      this.setData({ draft });
      this.refresh();
    },

    // ---------------- 区间 ----------------

    onRangeInput(event) {
      const { section, bound } = event.currentTarget.dataset;
      if (!section || !bound) return;
      const draft = { ...this.data.draft };
      const current = { ...(draft[section] || {}) };
      current[bound] = (event.detail && event.detail.value) || '';
      draft[section] = current;
      this.setData({ draft });
      this.refresh();
    },

    // ---------------- 日期区间 ----------------

    /** 打开日期选择器：默认停在该端点已有的值上，没有就停在今天。 */
    openDatePicker(event) {
      const { section, bound } = event.currentTarget.dataset;
      if (!section || !bound) return;
      const current = (this.data.draft || {})[section] || {};
      const existing = current[bound] || toDateString(new Date());
      this.setData({
        datePickerVisible: true,
        datePickerSection: section,
        datePickerBound: bound,
        datePickerValue: existing,
      });
    },

    onDatePickerConfirm(event) {
      const value = (event.detail && event.detail.value) || this.data.datePickerValue;
      const { datePickerSection: section, datePickerBound: bound } = this.data;
      this.setData({ datePickerVisible: false });
      if (!section || !bound) return;
      const draft = { ...this.data.draft };
      const current = { ...(draft[section] || {}) };
      current[bound] = value;
      draft[section] = current;
      this.setData({ draft });
      this.refresh();
    },

    /** 取消 / 点遮罩 / 确认后组件都会触发 close：必须复位，否则日期选择器无法再次打开。 */
    onDatePickerClose() {
      this.setData({ datePickerVisible: false });
    },

    // ---------------- 确认 / 重置 / 胶囊 ----------------

    /**
     * 「重置」：清空全部条件并**立即生效**（不等「确定」）。
     *
     * 之前的实现只清面板草稿，已生效的筛选仍在，收起后角标照样显示——和「重置」的字面意思
     * 冲突（用户以为已经清掉了）。这里改成清空即提交：草稿与已生效值一起归零，
     * 发一次 `change` 让页面重查，面板同时收起。
     */
    resetDraft() {
      this.setData({
        draft: {},
        draftFields: {},
        visible: false,
        expandedSection: '',
        datePickerVisible: false,
      });
      this.triggerEvent('change', { values: {}, fields: {} });
      this.refresh();
    },

    confirmSheet() {
      const values = normalizeDraft(this.data.draft, this.data.sections || []);
      const fields = trimFields(this.data.draftFields, this.data.fieldDefs || []);
      this.setData({ visible: false, expandedSection: '', datePickerVisible: false });
      this.triggerEvent('change', { values, fields });
    },

    /** 选项加载失败时的「重新加载」：页面收到后重拉 filter-options 并重建分区。 */
    retryOptions() {
      this.triggerEvent('retryoptions');
    },
  },
});

/** 深拷贝筛选值（含数组与区间对象），避免草稿与已生效值共享引用。 */
function cloneFilters(filters) {
  const out = {};
  Object.keys(filters || {}).forEach((key) => {
    const value = filters[key];
    if (Array.isArray(value)) out[key] = value.slice();
    else if (value && typeof value === 'object') out[key] = { ...value };
    else out[key] = value;
  });
  return out;
}

/** 提交前把草稿归一：空的区间对象 / 空数组直接去掉，避免把「没选」当成条件发出去。 */
function normalizeDraft(draft, sections) {
  const out = {};
  sections.forEach((section) => {
    const kind = section.kind || KIND_SINGLE;
    const value = draft[section.key];
    if (kind === KIND_MULTI) {
      if (Array.isArray(value) && value.length) out[section.key] = value.slice();
      return;
    }
    if (kind === KIND_RANGE || kind === KIND_DATE_RANGE) {
      const from = value && value.from ? String(value.from).trim() : '';
      const to = value && value.to ? String(value.to).trim() : '';
      if (from || to) out[section.key] = { from, to };
      return;
    }
    if (value) out[section.key] = value;
  });
  return out;
}

/**
 * 一个筛选值里「有几个生效条件」：空串 / 空数组 / 空区间都算 0。
 *
 * 不按分区 kind 判断，是因为 kind 是页面传进来的元数据，漏传就会退化成单选，
 * 而多选的默认值 `[]` 在 JS 里是 truthy——那会让没有任何筛选时也显示角标。
 */
function countValue(value) {
  if (value === undefined || value === null) return 0;
  if (Array.isArray(value)) return value.filter(Boolean).length;
  if (typeof value === 'object') return value.from || value.to ? 1 : 0;
  return String(value).trim() ? 1 : 0;
}

/** 提交前去掉空字段：只保留真正填了值的，避免空串参与过滤。 */
function trimFields(fieldValues, defs) {
  const out = {};
  defs.forEach((def) => {
    const value = String((fieldValues && fieldValues[def.key]) || '').trim();
    if (value) out[def.key] = value;
  });
  return out;
}

/** 本地日期字符串（YYYY-MM-DD），日期选择器的初始值与提交格式都用它。 */
function toDateString(date) {
  const pad = (part) => String(part).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

module.exports = { KIND_SINGLE, KIND_MULTI, KIND_RANGE, KIND_DATE_RANGE };
