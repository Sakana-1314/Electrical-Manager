/**
 * 小程序页面逻辑的离线冒烟测试（不依赖微信开发者工具）。
 *
 * 用最小 wx / App / 组件桩加载页面与 filter-panel 组件，验证：
 *  - 页面把筛选面板的 sections / active 组装正确，面板确认后按 key 拼请求参数；
 *  - 面板内部：草稿、选中态、确定回传、胶囊删除、分享值补齐；
 *  - 首页扫码入口按二级库 Pro 读权限渲染，描述随出库写权限变化。
 * 只读产物，不发网络请求（request 模块被桩替换）。
 */
const path = require('path');
const assert = require('assert');
const Module = require('module');

const root = path.resolve(__dirname, '..');

// TDesign 的 toast 是 npm 包（依赖小程序构建 npm），这里用桩替换掉，其余逻辑照常加载。
const TOAST_STUB = 'tdesign-miniprogram/toast/index';
const resolveFilename = Module._resolveFilename;
Module._resolveFilename = function patchedResolve(request, ...rest) {
  if (request === TOAST_STUB) return TOAST_STUB;
  return resolveFilename.call(this, request, ...rest);
};
require.cache[TOAST_STUB] = {
  id: TOAST_STUB,
  filename: TOAST_STUB,
  loaded: true,
  exports: {
    default: (options) => {
      if (global.__toasts) global.__toasts.push(options);
    },
  },
};

// ---- wx 桩 ----
const storage = new Map();
global.wx = {
  getStorageSync: (key) => (storage.has(key) ? storage.get(key) : ''),
  setStorageSync: (key, value) => storage.set(key, value),
  removeStorageSync: (key) => storage.delete(key),
  getAppBaseInfo: () => ({ theme: 'light' }),
  getSystemInfoSync: () => ({ language: 'zh_CN', theme: 'light' }),
  setNavigationBarTitle: () => {},
  setNavigationBarColor: () => {},
  setBackgroundColor: () => {},
  onThemeChange: () => {},
  reLaunch: () => {},
  navigateTo: () => {},
  scanCode: () => {},
  showModal: () => {},
  setClipboardData: (options = {}) => {
    global.__clipboard = options.data;
    if (options.success) options.success();
  },
  hideToast: () => {},
  pageScrollTo: () => {},
  stopPullDownRefresh: () => {},
  createSelectorQuery: () => {
    const query = {
      in() {
        return query;
      },
      select() {
        return query;
      },
      boundingClientRect() {
        return query;
      },
      exec(callback) {
        if (callback) callback([null, null]);
      },
    };
    return query;
  },
  getNetworkType: (options = {}) => {
    if (options.success) options.success({ networkType: global.__networkType || 'wifi' });
  },
  getBackgroundFetchData: (options = {}) => {
    const payload = global.__periodicFetchData;
    if (payload) {
      if (options.success) {
        options.success({
          fetchType: 'periodic',
          fetchedData: payload.fetchedData,
          timeStamp: payload.timeStamp,
        });
      }
    } else if (options.fail) {
      options.fail({ errMsg: 'getBackgroundFetchData:fail' });
    }
    if (options.complete) options.complete({});
  },
  onBackgroundFetchData: (listener) => {
    if (typeof listener === 'function') global.__backgroundFetchListeners.push(listener);
  },
};

global.__backgroundFetchListeners = [];
global.__periodicFetchData = null;

const i18n = require(path.join(root, 'utils/i18n.js'));
i18n.initializeI18n();

// 记录 Toast 调用：验证筛选项失败时不再弹打断式提示。
const toasts = [];
global.__toasts = toasts;

// ---- request 桩：记录请求并返回空页 ----
const requests = [];
const requestPath = require.resolve(path.join(root, 'utils/request.js'));
require.cache[requestPath] = {
  id: requestPath,
  filename: requestPath,
  loaded: true,
  exports: {
    request: async (options) => {
      requests.push(options);
      if (global.__responses && Object.prototype.hasOwnProperty.call(global.__responses, options.url)) {
        return global.__responses[options.url];
      }
      return { items: [], total: 0 };
    },
    requestCached: async (options) => {
      requests.push(options);
      // 允许按 URL 指定失败，用于验证「筛选项加载失败」的兜底路径。
      if (global.__cachedFail && global.__cachedFail[options.url]) {
        throw new Error('simulated option failure');
      }
      if (typeof global.__cachedResponse === 'function') return global.__cachedResponse(options);
      return global.__cachedResponse || {};
    },
    uploadImage: async () => ({}),
  },
};

// ---- getApp 桩 ----
// globalData 用单例承载：页面中途写的 pendingMaterialUuid 等字段全跑测试共享，
// 也方便单个用例直接改 user.permissions 模拟不同权限（用完记得还原）。
const appGlobalData = {
  authPromise: Promise.resolve({
    user: {
      display_name: '张三',
      organization_id: 2,
      organization_name: '检修维护部',
      created_at: '2026-01-01T00:00:00Z',
      permissions: [
        'warehouse:read',
        'warehouse:write',
        'purchase:read',
        'ai:use',
        'huaxing:read',
        'ledger:read',
        'hazard:read',
        'hazard:write',
        'work:read',
        'repair:read',
        'repair:create',
        'repair:write',
        'repair:read_all',
        'repair:write_all',
      ],
    },
    registration_disabled: false,
    requires_profile: false,
  }),
  user: {
    display_name: '张三',
    organization_id: 2,
    organization_name: '检修维护部',
    created_at: '2026-01-01T00:00:00Z',
    permissions: [
      'warehouse:read',
      'warehouse:write',
      'lite:read',
      'purchase:read',
      'ai:use',
      'huaxing:read',
      'ledger:read',
      'hazard:read',
      'hazard:write',
      'work:read',
      'repair:read',
      'repair:create',
      'repair:write',
      'repair:read_all',
      'repair:write_all',
    ],
  },
  pendingMaterialUuid: '',
};
global.getApp = () => ({ globalData: appGlobalData });

// ---- Page 桩：拿到配置对象，模拟 setData ----
let pageConfig = null;
global.Page = (config) => {
  pageConfig = config;
};
function loadPage(relative) {
  pageConfig = null;
  delete require.cache[require.resolve(path.join(root, relative))];
  require(path.join(root, relative));
  assert(pageConfig, `page config not captured: ${relative}`);
  const page = Object.assign({}, pageConfig);
  page.data = JSON.parse(JSON.stringify(pageConfig.data));
  page.setData = function setData(patch, callback) {
    Object.keys(patch).forEach((key) => {
      // 支持 "form.quantity" / "messages[0].content" 这类路径键
      if (key.indexOf('.') > 0) {
        const parts = key.split('.');
        let target = this.data;
        for (let i = 0; i < parts.length - 1; i += 1) {
          const part = parts[i];
          const match = part.match(/^([A-Za-z0-9_$]+)\[(\d+)\]$/);
          if (match) {
            const head = match[1];
            const index = Number(match[2]);
            if (!Array.isArray(this.data[head])) this.data[head] = [];
            if (!target[head]) target[head] = {};
            target = target[head][index];
          } else {
            if (!target[part]) target[part] = {};
            target = target[part];
          }
        }
        target[parts[parts.length - 1]] = patch[key];
      } else {
        this.data[key] = patch[key];
      }
    });
    // 页面把「写数据后刷新派生状态」的逻辑放在 setData 回调里（如水印文本、预览尺寸），
    // 桩必须同步执行回调，否则这些派生字段永远算不出来。
    if (typeof callback === 'function') callback();
  };
  return page;
}

/**
 * 等页面的一轮异步加载结束。
 *
 * 真机的 onLoad 不需要返回 Promise，所以这里不能 await onLoad 的返回值，
 * 只能轮询页面自己的加载态标志。
 */
function waitFor(predicate, label, timeoutMs = 3000) {
  return new Promise((resolve, reject) => {
    const startedAt = Date.now();
    const tick = () => {
      if (predicate()) return resolve();
      if (Date.now() - startedAt > timeoutMs) return reject(new Error(`timeout waiting for ${label}`));
      setTimeout(tick, 5);
    };
    tick();
  });
}

/** 发起 onLoad 并等首屏加载完成（loading 落回 false）。 */
async function mountPage(relative, options = {}) {
  const page = loadPage(relative);
  void page.onLoad(options);
  await waitFor(() => page.data.loading === false, `${relative} first load`);
  return page;
}

// ---- Component 桩：filter-panel ----
let componentConfig = null;
global.Component = (config) => {
  componentConfig = config;
};
function loadFilterPanel() {
  componentConfig = null;
  const file = path.join(root, 'components/filter-panel/filter-panel.js');
  delete require.cache[require.resolve(file)];
  require(file);
  assert(componentConfig, 'filter-panel component not captured');
  const component = {
    data: JSON.parse(JSON.stringify(componentConfig.data)),
    events: [],
  };
  // properties 的 value 作为初始 data
  Object.keys(componentConfig.properties).forEach((name) => {
    const property = componentConfig.properties[name];
    component.data[name] = property.value;
  });
  component.setData = function setData(patch) {
    Object.assign(this.data, patch);
  };
  // 真实运行时 properties 赋值会触发 observer；桩里手动补一次（面板靠它把 active 同步进草稿）。
  component.setProperty = function setProperty(name, value) {
    this.data[name] = value;
    const property = componentConfig.properties[name];
    if (property && property.observer) property.observer.call(component, value);
  };
  component.triggerEvent = function triggerEvent(name, detail) {
    this.events.push({ name, detail });
  };
  Object.keys(componentConfig.methods).forEach((name) => {
    component[name] = componentConfig.methods[name].bind(component);
  });
  if (componentConfig.lifetimes && componentConfig.lifetimes.attached) {
    componentConfig.lifetimes.attached.call(component);
  }
  return component;
}

function loadCopyText() {
  componentConfig = null;
  const file = path.join(root, 'components/copy-text/copy-text.js');
  delete require.cache[require.resolve(file)];
  require(file);
  assert(componentConfig, 'copy-text component not captured');
  const component = { data: JSON.parse(JSON.stringify(componentConfig.data || {})) };
  Object.keys(componentConfig.properties || {}).forEach((name) => {
    component.data[name] = componentConfig.properties[name].value;
  });
  component.setData = function setData(patch) {
    Object.assign(this.data, patch);
  };
  Object.keys(componentConfig.methods || {}).forEach((name) => {
    component[name] = componentConfig.methods[name].bind(component);
  });
  component.setValue = function setValue(value) {
    this.data.value = value;
    const property = componentConfig.properties.value;
    if (property && property.observer) property.observer.call(this, value);
  };
  if (componentConfig.lifetimes && componentConfig.lifetimes.attached) {
    componentConfig.lifetimes.attached.call(component);
  }
  return component;
}

// 各页筛选分区：选项类分区必须带「全部」首项且 value 唯一；区间类分区没有 options。
function assertSections(page, label) {
  const sections = page.data.filterSections;
  assert(sections.length > 0, `${label}: filterSections must not be empty`);
  sections.forEach((section) => {
    assert(section.key && section.title, `${label}: section needs key/title`);
    if (section.kind === 'range' || section.kind === 'dateRange') {
      assert(section.fromLabel && section.toLabel, `${label}: ${section.key} needs range labels`);
      return;
    }
    // 候选值来自接口，桩里可能为空：只要有默认首项（一般为「全部」）就算结构正确。
    assert(section.options.length >= 1, `${label}: section ${section.key} needs options`);
    const defaultValue = section.defaultValue !== undefined ? section.defaultValue : '';
    assert(section.options[0].value === defaultValue, `${label}: section ${section.key} must start with its default`);
    const values = section.options.map((option) => option.value);
    assert.strictEqual(new Set(values).size, values.length, `${label}: duplicate option values`);
  });
}

/** 与组件 toDateString 相同的本地日期格式，用于日期选择器默认值断言。 */
function todayString() {
  const now = new Date();
  const pad = (part) => String(part).padStart(2, '0');
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

async function run() {
  // ===== 展示值清洗：单一占位符（- / \ 等）视为空值 =====
  const display = require(path.join(root, 'utils/display.js'));
  ['-', '\\', '/', '—', '–', '－', '  -  '].forEach((placeholder) => {
    assert(display.present(placeholder) === '', `placeholder ${JSON.stringify(placeholder)} must be empty`);
  });
  assert(display.present(' E011 ') === 'E011', 'real values are trimmed but kept');
  const cleaned = display.cleanStringFields({ material_code: 'E011', name: '-', remark: '\\', qty: 3, tags: ['-'] });
  assert(cleaned.name === '' && cleaned.remark === '', 'cleanStringFields drops placeholder strings');
  assert(cleaned.material_code === 'E011' && cleaned.qty === 3, 'cleanStringFields keeps real strings and numbers');
  assert(cleaned.tags.length === 1 && cleaned.tags[0] === '-', 'cleanStringFields leaves arrays untouched');

  // copy-text 对占位符不渲染、不提供下划线复制。
  const copyText = loadCopyText();
  copyText.setValue('E011');
  assert(copyText.data.text === 'E011', 'copy-text renders real values');
  copyText.setValue('-');
  assert(copyText.data.text === '', 'copy-text hides hyphen placeholder');
  copyText.setValue('\\');
  assert(copyText.data.text === '', 'copy-text hides backslash placeholder');
  copyText.setValue('—');
  assert(copyText.data.text === '', 'copy-text hides dash placeholder');

  // ===== filter-panel 组件 =====
  const panel = loadFilterPanel();
  panel.data.sections = [
    {
      key: 'status',
      title: '状态',
      options: [
        { label: '全部', value: '' },
        { label: '待整改', value: '待整改' },
      ],
    },
  ];
  panel.setProperty('active', { status: '待整改' });
  panel.refresh();
  assert(panel.data.activeCount === 1, 'panel should count active filters');
  assert(
    panel.data.sectionsView[0].options.find((option) => option.value === '待整改').selected,
    'panel must mark the active option',
  );

  // 分区声明的默认值（如项目筛选默认全部项目）不算生效条件。
  const defaultPanel = loadFilterPanel();
  defaultPanel.data.sections = [
    {
      key: 'project',
      title: '项目',
      defaultValue: 'all',
      options: [
        { label: '全部项目', value: 'all' },
        { label: '二期项目', value: '2' },
      ],
    },
  ];
  defaultPanel.setProperty('active', { project: 'all' });
  defaultPanel.refresh();
  assert(defaultPanel.data.activeCount === 0, 'default filter value must not show an active badge');
  defaultPanel.setProperty('active', { project: '2' });
  defaultPanel.refresh();
  assert(defaultPanel.data.activeCount === 1, 'non-default filter value must count as active');

  // 打开面板 → 草稿与已生效值一致；点选项只改草稿，不发事件
  panel.openSheet();
  assert(panel.data.visible === true && panel.data.draft.status === '待整改', 'openSheet seeds draft');
  panel.selectOption({ currentTarget: { dataset: { section: 'status', value: '' } } });
  assert(panel.data.draft.status === '', 'selectOption updates draft');
  assert(panel.events.length === 0, 'selectOption must not emit change');
  // 再点同一个已选项 = 取消
  panel.selectOption({ currentTarget: { dataset: { section: 'status', value: '' } } });
  assert(panel.data.draft.status === '', 're-selecting empty keeps 不限');
  panel.selectOption({ currentTarget: { dataset: { section: 'status', value: '待整改' } } });
  panel.confirmSheet();
  const confirmed = panel.events.pop();
  assert(confirmed.name === 'change' && confirmed.detail.values.status === '待整改', 'confirm emits change');
  assert(panel.data.visible === false, 'confirm closes the sheet');

  // ===== 角标：空值绝不能算成生效条件 =====
  // 回归：华星 multi 分区的默认值是 []，而 buildSection 曾漏传 kind 导致退化成 single，
  // `if (value)` 对空数组为真 → 没有任何筛选也显示徽标 2。
  const badgePanel = loadFilterPanel();
  badgePanel.setProperty('sections', [
    { key: 'multiNoKind', title: '多选但没传 kind', options: [] },              // 空数组 + 缺 kind
    { key: 'multiWithKind', title: '多选', kind: 'multi', options: [] },
    { key: 'emptyRange', title: '区间', kind: 'range', fromLabel: 'a', toLabel: 'b' },
    { key: 'emptyDate', title: '日期', kind: 'dateRange', fromLabel: 'a', toLabel: 'b' },
    { key: 'emptySingle', title: '单选', kind: 'single', options: [] },
    { key: 'missingKey', title: '缺失', kind: 'single', options: [] },
  ]);
  badgePanel.setProperty('fieldDefs', [{ key: 'name', label: '名称' }]);
  badgePanel.setProperty('active', {
    multiNoKind: [],
    multiWithKind: [],
    emptyRange: { from: '', to: '' },
    emptyDate: { from: '', to: '' },
    emptySingle: '',
  });
  badgePanel.setProperty('fieldValues', { name: '   ' });
  badgePanel.refresh();
  assert(
    badgePanel.data.activeCount === 0,
    `empty arrays / ranges / blank text must not count, got ${badgePanel.data.activeCount}`,
  );
  // 真正填了值才计数
  badgePanel.setProperty('active', {
    multiNoKind: [],
    multiWithKind: ['A', 'B'],
    emptyRange: { from: '1', to: '' },
    emptyDate: { from: '', to: '' },
    emptySingle: '待整改',
  });
  badgePanel.setProperty('fieldValues', { name: '接触器' });
  badgePanel.refresh();
  assert(badgePanel.data.activeCount === 5, `expected 5 counted conditions, got ${badgePanel.data.activeCount}`);

  // ===== 面板：分字段组合搜索 =====
  // 每个字段一个输入框，填多个后「确定」一次性回传（多字段同时生效）。
  const fieldPanel = loadFilterPanel();
  fieldPanel.setProperty('fieldDefs', [
    { key: 'name', label: '物资名称' },
    { key: 'modelSpec', label: '型号规格' },
  ]);
  fieldPanel.setProperty('fieldValues', { name: '接触器' });
  fieldPanel.refresh();
  assert(fieldPanel.data.fieldRows.length === 2, 'panel must render one input per field');
  assert(
    fieldPanel.data.fieldRows[0].value === '接触器',
    'field input must show the applied value',
  );
  // 打开面板后改两个字段，确定后一起回传
  fieldPanel.openSheet();
  fieldPanel.data.draftFields = {};
  fieldPanel.onFieldInput({ currentTarget: { dataset: { field: 'name' } }, detail: { value: '接触器' } });
  fieldPanel.onFieldInput({ currentTarget: { dataset: { field: 'modelSpec' } }, detail: { value: 'CJX2' } });
  assert(fieldPanel.data.draftFields.name === '接触器', 'typing updates draft only');
  fieldPanel.confirmSheet();
  const fieldChange = fieldPanel.events.pop();
  assert(fieldChange.name === 'change', 'confirm emits change');
  assert(fieldChange.detail.fields.name === '接触器', 'both filled fields must be returned');
  assert(fieldChange.detail.fields.modelSpec === 'CJX2', 'multiple fields returned together');
  // 空字段不参与
  fieldPanel.data.draftFields = { name: '  ', modelSpec: 'CJX2' };
  fieldPanel.confirmSheet();
  const trimmed = fieldPanel.events.pop();
  assert(trimmed.detail.fields.name === undefined, 'blank field must be dropped');
  // 收起态不再铺胶囊，但按钮角标仍要算上分字段条件
  fieldPanel.setProperty('fieldValues', { name: '接触器', modelSpec: 'CJX2' });
  fieldPanel.refresh();
  assert(fieldPanel.data.activeCount === 2, 'field values must count toward the badge');
  assert(fieldPanel.data.chips === undefined, 'collapsed chips must be gone');
  // 面板内的单个清空按钮仍能去掉该字段
  fieldPanel.openSheet();
  fieldPanel.clearField({ currentTarget: { dataset: { field: 'modelSpec' } } });
  assert(fieldPanel.data.draftFields.modelSpec === undefined, 'clearField drops that field only');

  // ===== 多选：下拉框 + 复选列表（不再用 tag / 胶囊选中代替） =====
  const multiPanel = loadFilterPanel();
  multiPanel.setProperty('sections', [
    {
      key: 'tags',
      title: '标签',
      kind: 'multi',
      options: [
        { label: '全部', value: '' },
        { label: '电气', value: '电气' },
        { label: '机械', value: '机械' },
      ],
    },
  ]);
  multiPanel.setProperty('active', { tags: ['电气', '机械'] });
  multiPanel.refresh();
  let multiView = multiPanel.data.sectionsView[0];
  assert(multiView.kind === 'multi', 'multi section must keep its kind');
  assert(!multiView.expanded, 'multi dropdown starts collapsed');
  assert(
    multiView.selectedSummary.indexOf('电气') >= 0 && multiView.selectedSummary.indexOf('机械') >= 0,
    'multi trigger must echo selected labels as text',
  );
  assert(
    !multiView.options.find((option) => option.value === '').selected,
    '全部 must not stay checked while values are selected',
  );
  multiPanel.openSheet();
  multiPanel.toggleMultiSection({ currentTarget: { dataset: { section: 'tags' } } });
  assert(multiPanel.data.sectionsView[0].expanded, 'tapping trigger expands the multi dropdown');
  multiPanel.toggleOption({ currentTarget: { dataset: { section: 'tags', value: '电气' } } });
  assert.deepStrictEqual(multiPanel.data.draft.tags, ['机械'], 'toggling removes one value');
  multiPanel.refresh();
  multiView = multiPanel.data.sectionsView[0];
  assert(multiView.options.find((option) => option.value === '电气').selected === false, 'unselected option unchecked');
  assert(multiView.options.find((option) => option.value === '机械').selected === true, 'selected option checked');
  multiPanel.toggleOption({ currentTarget: { dataset: { section: 'tags', value: '' } } });
  assert.deepStrictEqual(multiPanel.data.draft.tags, [], '全部 clears every multi value');
  multiPanel.refresh();
  multiView = multiPanel.data.sectionsView[0];
  assert(multiView.options.find((option) => option.value === '').selected, '全部 checked when nothing selected');
  assert(multiView.selectedSummary === '全部', 'empty selection shows 全部 in the trigger');
  assert(multiView.hasSelection === false, 'empty selection marked as placeholder state');
  multiPanel.toggleMultiSection({ currentTarget: { dataset: { section: 'tags' } } });
  assert(!multiPanel.data.sectionsView[0].expanded, 'tapping trigger again collapses the dropdown');

  // ===== 日期区间：选择器关闭 / 取消后必须复位，才能再次打开 =====
  const datePanel = loadFilterPanel();
  datePanel.setProperty('sections', [
    {
      key: 'planDate',
      title: '计划日期',
      kind: 'dateRange',
      fromLabel: '开始日期',
      toLabel: '结束日期',
    },
  ]);
  datePanel.setProperty('active', { planDate: { from: '2026-01-01', to: '' } });
  datePanel.openSheet();
  datePanel.openDatePicker({ currentTarget: { dataset: { section: 'planDate', bound: 'to' } } });
  assert(datePanel.data.datePickerVisible === true, 'date picker opens');
  assert(datePanel.data.datePickerValue === todayString(), 'empty endpoint defaults to today');
  datePanel.onDatePickerClose();
  assert(datePanel.data.datePickerVisible === false, 'closing date picker resets visible state');
  datePanel.openDatePicker({ currentTarget: { dataset: { section: 'planDate', bound: 'to' } } });
  assert(datePanel.data.datePickerVisible === true, 'date picker can reopen after cancel / overlay close');
  datePanel.onDatePickerConfirm({ detail: { value: '2026-02-03' } });
  assert(datePanel.data.datePickerVisible === false, 'confirm closes date picker');
  assert(datePanel.data.draft.planDate.to === '2026-02-03', 'confirm writes picked date into draft');
  datePanel.openDatePicker({ currentTarget: { dataset: { section: 'planDate', bound: 'from' } } });
  assert(datePanel.data.datePickerValue === '2026-01-01', 'opening from endpoint uses existing draft value');

  // ===== 重置：清空并立即生效（不留角标） =====
  const resetPanel = loadFilterPanel();
  resetPanel.setProperty('sections', [
    {
      key: 'status',
      title: '状态',
      kind: 'single',
      options: [
        { label: '全部', value: '' },
        { label: '待整改', value: '待整改' },
      ],
    },
    {
      key: 'stockQty',
      title: '数量',
      kind: 'range',
      fromLabel: '最小值',
      toLabel: '最大值',
    },
  ]);
  resetPanel.setProperty('fieldDefs', [{ key: 'name', label: '物资名称' }]);
  resetPanel.setProperty('active', { status: '待整改', stockQty: { from: '1', to: '9' } });
  resetPanel.setProperty('fieldValues', { name: '接触器' });
  resetPanel.refresh();
  assert(resetPanel.data.activeCount === 3, 'three active conditions must count');
  // 打开面板后点「重置」
  resetPanel.openSheet();
  resetPanel.resetDraft();
  const resetEvent = resetPanel.events.pop();
  assert(resetEvent && resetEvent.name === 'change', 'reset must emit change immediately');
  assert(
    Object.keys(resetEvent.detail.values).length === 0,
    'reset must clear every section value',
  );
  assert(
    Object.keys(resetEvent.detail.fields).length === 0,
    'reset must clear every field value',
  );
  assert(resetPanel.data.visible === false, 'reset must close the sheet');
  assert(resetPanel.data.draft.status === undefined, 'reset must clear the draft too');

  // 面板收到 optionsFailed 后点「重新加载」要发出 retryoptions（页面据此重拉）
  panel.setProperty('optionsFailed', true);
  panel.retryOptions();
  const retriedEvent = panel.events.pop();
  assert(retriedEvent && retriedEvent.name === 'retryoptions', 'panel must emit retryoptions');
  panel.setProperty('optionsFailed', false);

  // 分享值不在候选里：收起态虽不再显示胶囊，但打开面板后该项仍要标成已选
  panel.setProperty('active', { status: '待整改' });
  panel.refresh();
  panel.openSheet();
  assert(
    panel.data.sectionsView[0].options.find((option) => option.value === '待整改').selected,
    'applied value must still be marked inside the panel',
  );
  panel.closeSheet();

  // ===== 搜索框：回车才发 search，输入过程只更新文本；搜索历史按页面持久化 =====
  storage.delete('searchHistory:test-panel');
  const searchPanel = loadFilterPanel();
  searchPanel.setProperty('historyKey', 'test-panel');
  searchPanel.events.length = 0;
  searchPanel.onSearchInput({ detail: { value: '接触器' } });
  assert(searchPanel.data.searchValue === '接触器', 'typing must update search text');
  assert(searchPanel.events.length === 0, 'typing must not emit search');
  searchPanel.onSearchSubmit({ detail: { value: '接触器' } });
  let searchEvent = searchPanel.events.pop();
  assert(
    searchEvent.name === 'search' && searchEvent.detail.value === '接触器',
    'enter must emit search with the typed value',
  );
  assert(
    storage.get('searchHistory:test-panel')[0] === '接触器',
    'submitted keyword must be stored in search history',
  );
  assert(searchPanel.data.historyItems[0] === '接触器', 'history list must refresh after submit');
  searchPanel.onSearchSubmit({ detail: { value: '断路器' } });
  searchPanel.onSearchSubmit({ detail: { value: '接触器' } });
  assert.deepStrictEqual(
    searchPanel.data.historyItems,
    ['接触器', '断路器'],
    'search history dedupes and keeps newest first',
  );
  searchPanel.onSearchSubmit({ detail: { value: '   ' } });
  assert.deepStrictEqual(
    searchPanel.data.historyItems,
    ['接触器', '断路器'],
    'blank keyword must not enter search history',
  );
  searchPanel.onSearchFocus();
  assert(
    searchPanel.data.historyVisible === true && searchPanel.data.historyItems.length === 2,
    'focusing search shows saved history',
  );
  searchPanel.events.length = 0;
  searchPanel.onHistoryTap({ currentTarget: { dataset: { value: '断路器' } } });
  searchEvent = searchPanel.events.pop();
  assert(
    searchEvent.name === 'search' && searchEvent.detail.value === '断路器',
    'tapping a history entry searches immediately',
  );
  assert(
    searchPanel.data.searchValue === '断路器' && searchPanel.data.historyVisible === false,
    'history tap fills the box and closes the panel',
  );
  assert.deepStrictEqual(searchPanel.data.historyItems, ['断路器', '接触器'], 'history reorders on reuse');
  searchPanel.onSearchFocus();
  searchPanel.events.length = 0;
  searchPanel.onSearchClear();
  searchEvent = searchPanel.events.pop();
  assert(
    searchEvent.name === 'search' && searchEvent.detail.value === '',
    'clearing must emit an empty search',
  );
  assert(searchPanel.data.searchValue === '' && searchPanel.data.historyVisible === false);
  searchPanel.onSearchFocus();
  searchPanel.clearHistory();
  assert(searchPanel.data.historyItems.length === 0 && searchPanel.data.historyVisible === false);
  assert(!storage.has('searchHistory:test-panel'), 'clearHistory must remove stored history');
  searchPanel.setProperty('keyword', '分享词');
  assert(searchPanel.data.searchValue === '分享词', 'keyword prop must sync into the search box');
  // 页面分区互不串：另一个 key 读不到这个页面的历史
  const otherPanel = loadFilterPanel();
  otherPanel.setProperty('historyKey', 'other-panel');
  assert(otherPanel.data.historyItems.length === 0, 'search history must be isolated per page key');

  // ===== 申购计划页 =====
  global.__responses = {
    '/projects': [
      { id: 1, name: '华星现有项目', enabled: true, is_default: true },
      { id: 2, name: '二期项目', enabled: true, is_default: false },
      { id: 3, name: '停用项目', enabled: false, is_default: false },
    ],
  };
  global.__cachedResponse = {
    actual_demand_persons: ['李建军', '王海涛'],
    subitem_nos: ['201'],
    urgencies: ['正常', '紧急'],
    categories: ['备品备件'],
  };
  requests.length = 0;
  let page = await mountPage('packages/procurement/pages/purchase-plans/purchase-plans.js');
  assertSections(page, 'purchase-plans');
  const planSections = page.data.filterSections.map((section) => section.key);
  assert.deepStrictEqual(planSections, [
    'project', 'urgency', 'category', 'actualDemandPerson', 'purchaseResponsible', 'demandDepartment', 'subitemNo', 'planDate',
  ]);
  // 项目筛选：默认全部项目（value=all），其后是启用项目（停用项目不展示）。
  const projectSection = page.data.filterSections[0];
  assert(projectSection.defaultValue === 'all', 'project section must default to all');
  assert(
    projectSection.options[0].value === 'all' && projectSection.options[0].label === i18n.t('filterAllProjects'),
    'project section must start with 全部项目',
  );
  assert(
    projectSection.options.map((option) => option.value).join(',') === 'all,1,2',
    'project options must list enabled projects after 全部项目',
  );
  assert(page.data.filters.project === 'all', 'project filter must default to all');
  // 默认列表请求必须显式带 project_id=all（跨项目）。
  let initialPlanRequest = requests.filter((item) => item.url === '/procurement/plans').pop();
  assert(initialPlanRequest && initialPlanRequest.data.project_id === 'all', 'default list must send project_id=all');
  const planFilterOptionsRequest = requests.find((item) => item.url === '/procurement/plans/filter-options');
  assert(
    planFilterOptionsRequest && planFilterOptionsRequest.data.project_id === 'all',
    'filter options must follow the project filter',
  );
  // 当前用户固定置顶
  const personOptions = page.data.filterSections[3].options;
  assert(personOptions[1].value === '张三' && personOptions[1].label.indexOf('当前用户') >= 0, 'current user pinned');
  // 确认筛选后请求带上对应参数
  requests.length = 0;
  page.onFilterChange({ detail: { values: { urgency: '紧急', category: '备品备件' } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  const planRequest = requests.find((item) => item.url === '/procurement/plans');
  assert(planRequest, 'purchase-plans request missing');
  assert(planRequest.data.urgency === '紧急', 'urgency must be sent');
  assert(planRequest.data.category === '备品备件', 'category must be sent');
  assert(planRequest.data.project_id === 'all', 'unchanged project filter must send project_id=all');
  assert(page.data.filtered === true, 'filtered flag must be set');
  // 选择具体项目后列表请求带数字 project_id
  requests.length = 0;
  page.onFilterChange({ detail: { values: { project: '2', urgency: '紧急', category: '备品备件' } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  const projectPlanRequest = requests.filter((item) => item.url === '/procurement/plans').pop();
  assert(projectPlanRequest && projectPlanRequest.data.project_id === '2', 'selected project must be sent');
  assert(page.data.filters.project === '2', 'selected project must be kept on the page');
  // 面板点「确定」但条件没变：不重复请求
  requests.length = 0;
  page.onFilterChange({ detail: { values: { project: '2', urgency: '紧急', category: '备品备件' } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert(
    !requests.some((item) => item.url === '/procurement/plans'),
    'unchanged filters must not refetch',
  );

  // ===== 分字段搜索 = 多字段组合搜索（AND） =====
  // 多个字段同时填 => 各自发到自己的参数上（AND），不收窄成一个 keyword。
  // 先清掉上一步留的综合搜索词，避免两套通道互相干扰。
  page.setData({ keyword: '', filters: { project: 'all' } });
  requests.length = 0;
  page.onFilterChange({
    detail: {
      values: { project: 'all', urgency: '紧急' },
      fields: { name: '接触器', materialCode: 'E011' },
    },
  });
  await new Promise((resolve) => setTimeout(resolve, 10));
  let fieldRequest = requests.filter((item) => item.url === '/procurement/plans').pop();
  assert(fieldRequest, 'combined field search request missing');
  assert(fieldRequest.data.name === '接触器', 'each field keeps its own param');
  assert(fieldRequest.data.material_code === 'E011', 'multiple fields must combine');
  assert(fieldRequest.data.urgency === '紧急', 'filters and field search combine');
  assert(fieldRequest.data.keyword === undefined, 'field search must not collapse into keyword');
  assert(page.data.fieldValues.name === '接触器', 'field values must be kept on the page');
  assert(page.data.fieldValues.materialCode === 'E011', 'all filled fields must be kept');

  // 只填一个字段时也只发那一个
  requests.length = 0;
  page.onFilterChange({ detail: { values: { project: 'all' }, fields: { modelSpec: 'CJX2' } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  fieldRequest = requests.filter((item) => item.url === '/procurement/plans').pop();
  assert(fieldRequest.data.model_spec === 'CJX2', 'single field search sends its own param');
  assert(fieldRequest.data.name === undefined, 'unfilled fields must not be sent');

  // 收起态搜索框是综合搜索（keyword），与分字段互不干扰
  requests.length = 0;
  page.setData({ fieldValues: {}, filters: { project: 'all' } });
  page.onSearchChange({ detail: { value: '接触器' } });
  await new Promise((resolve) => setTimeout(resolve, 400));
  fieldRequest = requests.filter((item) => item.url === '/procurement/plans').pop();
  assert(fieldRequest.data.keyword === '接触器', 'combined search box uses keyword');

  // 分享值不在选项里：补进分区
  requests.length = 0;
  global.__cachedResponse = { actual_demand_persons: ['李建军'], subitem_nos: [], urgencies: ['正常'], categories: [] };
  page = await mountPage('packages/procurement/pages/purchase-plans/purchase-plans.js', { urgency: '非常紧急' });
  const sharedUrgencySection = page.data.filterSections.find((section) => section.key === 'urgency');
  assert(
    sharedUrgencySection.options.some((option) => option.value === '非常紧急'),
    'shared value must be appended to options',
  );
  assert(page.data.filters.urgency === '非常紧急', 'shared value must be applied');

  // 搜索必查期间进入 searching（列表顶部加载态、旧结果压暗），请求结束恢复；
  // 列表字段带 rich 节点：外层是带样式的 div，命中关键词包成红色 span。
  global.__responses = {
    '/projects': [
      { id: 1, name: '华星现有项目', enabled: true, is_default: true },
      { id: 2, name: '二期项目', enabled: true, is_default: false },
    ],
    '/procurement/plans': {
      items: [
        { id: 12, project_id: 2, name: '交流接触器', model_spec: 'CJX2-2510', planned_qty: '5', unit_name: '个' },
      ],
      total: 1,
    },
  };
  page.data.items = [];
  page.data.fieldValues = {};
  page.onSearchChange({ detail: { value: '接触器' } });
  assert(page.data.searching === true, 'search must enter the searching state immediately');
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert(page.data.searching === false, 'searching must clear after the list request settles');
  const richPlan = page.data.items[0];
  assert(
    richPlan && richPlan.rich && richPlan.rich.name.startsWith('<div style='),
    'list fields must render through rich-text nodes wrapped in a styled div',
  );
  assert(
    richPlan.rich.name.includes('>接触器</span>'),
    'matched keyword must be wrapped in a red span in the rich-text node',
  );

  // 申购计划行 → 详情页（路由带项目 id，详情请求沿用）
  page.data.items = [{ id: 11, project_id: 2, name: '交流接触器' }];
  let navigatedDetail = '';
  const originalDetailNavigate = global.wx.navigateTo;
  global.wx.navigateTo = (options) => {
    navigatedDetail = options.url;
  };
  page.openDetail({ currentTarget: { dataset: { id: 11, projectId: 2 } } });
  global.wx.navigateTo = originalDetailNavigate;
  assert(
    navigatedDetail.includes('/purchase-plan-detail/purchase-plan-detail?id=11&project_id=2'),
    'plan detail route must carry the item project id',
  );
  global.__responses = {
    ...global.__responses,
    '/procurement/plans/11': {
      id: 11,
      project_id: 2,
      name: '交流接触器',
      plan_date: '2026-08-05',
      planned_qty: '20',
      unit_name: '个',
      urgency: '正常',
      images: [],
    },
  };
  requests.length = 0;
  const planDetailPage = await mountPage(
    'packages/procurement/pages/purchase-plan-detail/purchase-plan-detail.js',
    { id: '11', project_id: '2' },
  );
  const planDetailRequest = requests.find((item) => item.url === '/procurement/plans/11');
  assert(
    planDetailRequest && planDetailRequest.data && planDetailRequest.data.project_id === 2,
    'plan detail read must pass the route project_id',
  );
  assert(
    planDetailPage.onShareAppMessage().path.includes('?id=11&project_id=2'),
    'plan detail share path must keep project_id',
  );
  assert(
    planDetailPage.data.plan.project_label === '二期项目',
    'plan detail must resolve the project name from project_id',
  );

  // ===== 申购记录页 =====
  global.__cachedResponse = {
    statuses: ['已入库'],
    subitem_nos: ['201'],
    categories: ['备品备件'],
    salespersons: ['马晓东'],
    actual_demand_persons: ['李建军'],
  };
  requests.length = 0;
  page = await mountPage('packages/procurement/pages/purchase-records/purchase-records.js');
  assertSections(page, 'purchase-records');
  assert(page.data.filterSections[0].key === 'project', 'records must start with project filter');
  assert(page.data.filterSections[0].options[0].value === 'all', 'records project filter defaults to all');
  let recordListRequest = requests.filter((item) => item.url === '/procurement/records').pop();
  assert(recordListRequest && recordListRequest.data.project_id === 'all', 'records list defaults to project_id=all');
  requests.length = 0;
  page.onFilterChange({
    detail: { values: { status: '已入库', salesperson: '马晓东', actualDemandPerson: '李建军' } },
  });
  await new Promise((resolve) => setTimeout(resolve, 10));
  const recordRequest = requests.find((item) => item.url === '/procurement/records');
  assert(recordRequest, 'purchase-records request missing');
  assert(recordRequest.data.status === '已入库', 'status must be sent');
  assert(recordRequest.data.salesperson === '马晓东', 'salesperson must be sent');
  assert(recordRequest.data.actual_demand_person === '李建军', 'actual_demand_person must be sent');
  assert(recordRequest.data.project_id === 'all', 'records project filter must default to all');
  requests.length = 0;
  page.onFilterChange({ detail: { values: { project: '1', status: '已入库' } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  recordListRequest = requests.filter((item) => item.url === '/procurement/records').pop();
  assert(recordListRequest.data.project_id === '1', 'records selected project must be sent');
  // 记录行 → 详情页带项目 id
  page.data.items = [{ line_id: 21, project_id: 2, material_name: '交流接触器' }];
  let recordDetailUrl = '';
  const originalRecordNavigate = global.wx.navigateTo;
  global.wx.navigateTo = (options) => {
    recordDetailUrl = options.url;
  };
  page.goDetail({ currentTarget: { dataset: { index: 0 } } });
  global.wx.navigateTo = originalRecordNavigate;
  assert(
    recordDetailUrl.includes('/purchase-record-detail/purchase-record-detail?line_id=21&project_id=2'),
    'record detail route must carry the item project id',
  );
  global.__responses = {
    ...global.__responses,
    '/procurement/records/21': {
      line_id: 21,
      project_id: 2,
      material_name: '交流接触器',
      status: '已入库',
      images: [],
    },
  };
  requests.length = 0;
  const recordDetailPage = await mountPage(
    'packages/procurement/pages/purchase-record-detail/purchase-record-detail.js',
    { line_id: '21', project_id: '2' },
  );
  const recordDetailRequest = requests.find((item) => item.url === '/procurement/records/21');
  assert(
    recordDetailRequest && recordDetailRequest.data && recordDetailRequest.data.project_id === 2,
    'record detail read must pass the route project_id',
  );
  assert(
    recordDetailPage.onShareAppMessage().path.includes('?line_id=21&project_id=2'),
    'record detail share path must keep project_id',
  );
  assert(
    recordDetailPage.data.record.project_label === '二期项目',
    'record detail must resolve the project name from project_id',
  );

  // ===== 隐患页：固定枚举 + 仅逾期 =====
  global.__cachedResponse = { rectify_persons: ['孙浩宇'] };
  requests.length = 0;
  page = await mountPage('packages/hazard/pages/hazards/hazards.js', { status: '待整改', level: '一般隐患', overdue: 'overdue' });
  assertSections(page, 'hazards');
  assert(page.data.filters.status === '待整改', 'shared status applied');
  assert(page.data.filters.level === '一般隐患', 'shared level applied');
  assert(page.data.filters.overdue === 'overdue', 'shared overdue applied');
  requests.length = 0;
  page.onFilterChange({ detail: { values: { status: '', level: '重大隐患', rectifyPerson: '', overdue: 'overdue' } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  const hazardRequest = requests.find((item) => item.url === '/hazards');
  assert(hazardRequest, 'hazards request missing');
  assert(hazardRequest.data.level === '重大隐患', 'level must be sent');
  assert(hazardRequest.data.overdue === true, 'overdue must be sent as boolean');
  assert(hazardRequest.data.status === undefined, 'empty status must be omitted');
  // 非法分享值被忽略
  page = await mountPage('packages/hazard/pages/hazards/hazards.js', { status: '不存在的状态', overdue: 'yes' });
  assert(page.data.filters.status === '', 'invalid shared status must be dropped');
  assert(page.data.filters.overdue === '', 'invalid overdue must be dropped');

  // ===== 工作管理页：标签多选 + 完成状态单选 + 分享值回填 =====
  global.__cachedResponse = ['11月第一周', '安全'];
  requests.length = 0;
  page = await mountPage('packages/work/pages/work-tasks/work-tasks.js', {
    status: '已完成',
    tags: '安全,重点工作',
    keyword: '空压机',
  });
  assertSections(page, 'work-tasks');
  assert(page.data.filters.status === '已完成', 'shared work status applied');
  assert(
    JSON.stringify(page.data.filters.tags) === JSON.stringify(['安全', '重点工作']),
    'shared work tags applied',
  );
  assert(page.data.keyword === '空压机', 'shared keyword applied');
  const tagSection = page.data.filterSections.find((section) => section.key === 'tags');
  assert(tagSection && tagSection.kind === 'multi', 'work tags must render as a multi section');
  assert(
    tagSection.options.some((option) => option.value === '重点工作'),
    'shared tags missing from candidates must be appended',
  );
  const workRequest = requests.find((item) => item.url === '/work/tasks');
  assert(workRequest, 'work-tasks request missing');
  assert(workRequest.data.status === '已完成', 'work status must be sent');
  assert(workRequest.data.tags === '安全,重点工作', 'work tags must be comma joined');
  assert(workRequest.data.keyword === '空压机', 'work keyword must be sent');
  // 面板改筛选：清空状态、只留一个标签 → 状态不再出现在参数里
  requests.length = 0;
  page.onFilterChange({ detail: { values: { status: '', tags: ['安全'] } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  const workFiltered = requests.find((item) => item.url === '/work/tasks');
  assert(workFiltered, 'work-tasks refetch missing');
  assert(workFiltered.data.status === undefined, 'empty work status must be omitted');
  assert(workFiltered.data.tags === '安全', 'single work tag must be sent');
  // 非法分享状态被忽略
  page = await mountPage('packages/work/pages/work-tasks/work-tasks.js', { status: '不存在的状态' });
  assert(page.data.filters.status === '', 'invalid shared work status must be dropped');

  // ===== 检修作业：报修 / 接单 / 统计 / 详情 / 报修登记 =====
  const repairOrganizations = [
    { id: 2, parent_id: 1, name: '检修维护部', level: 2, is_default: false },
    { id: 3, parent_id: 1, name: '冶炼厂', level: 2, is_default: false },
  ];
  global.__cachedResponse = repairOrganizations;
  global.__responses = {};
  requests.length = 0;
  page = await mountPage('packages/repair/pages/repair-report/repair-report.js', {
    status: '待接单',
    organization: '3',
    reportedFrom: '2026-09-01',
    reportedTo: '2026-09-30',
    keyword: '电极',
  });
  assertSections(page, 'repair-report');
  assert(page.data.filters.status === '待接单', 'shared repair status applied');
  assert(page.data.filters.organization === '3', 'shared repair organization applied');
  assert(page.data.filters.reportedDate.from === '2026-09-01', 'shared repair date from applied');
  assert(page.data.filters.reportedDate.to === '2026-09-30', 'shared repair date to applied');
  assert(page.data.keyword === '电极', 'shared repair keyword applied');
  assert(page.data.canCreate === true, 'repair:create must show the create action');
  assert(page.data.canEdit === true, 'repair:write must show the edit action');
  const repairRequest = requests.find((item) => item.url === '/repairs');
  assert(repairRequest, 'repairs request missing');
  assert(repairRequest.data.mine === true, 'report list must only show my repairs');
  assert(repairRequest.tokenType === undefined, 'requests must use the single unified access token');
  assert(repairRequest.data.status === '待接单', 'repair status must be sent');
  assert(repairRequest.data.organization_id === '3', 'repair organization_id must be sent');
  assert(repairRequest.data.date_from === '2026-09-01', 'repair date_from must be sent');
  assert(repairRequest.data.date_to === '2026-09-30', 'repair date_to must be sent');
  assert(repairRequest.data.keyword === '电极', 'repair keyword must be sent');
  assert(repairRequest.data.sort_asc === undefined, 'report list must keep default desc order');
  const repairOrgSection = page.data.filterSections.find((section) => section.key === 'organization');
  assert(repairOrgSection && repairOrgSection.options.some((option) => option.value === '3'), 'repair organizations must be candidates');
  // 非法分享状态被忽略
  page = await mountPage('packages/repair/pages/repair-report/repair-report.js', { status: '不存在的状态' });
  assert(page.data.filters.status === '', 'invalid shared repair status must be dropped');

  // 接单队列：默认只看待接单、按报修时间正序；持 write_all 才有行内接单。
  requests.length = 0;
  page = await mountPage('packages/repair/pages/repair-accept/repair-accept.js');
  assert(page.data.canWriteAll === true, 'repair:write_all must enable inline accept');
  const acceptQueue = requests.find((item) => item.url === '/repairs');
  assert(acceptQueue, 'repair accept queue request missing');
  assert(acceptQueue.data.status === '待接单', 'accept queue must default to pending');
  assert(acceptQueue.data.sort_asc === true, 'accept queue must sort by report time ascending');

  // 统计：概览接口与卡片；列表仍按筛选取数。
  global.__responses = {
    '/repairs/stats': {
      pending: 3,
      processing: 2,
      pending_acceptance: 1,
      month_reported: 18,
      month_closed: 12,
    },
  };
  requests.length = 0;
  page = await mountPage('packages/repair/pages/repair-stats/repair-stats.js');
  assert(page.data.stats.pending === 3, 'repair stats pending must load');
  assert(
    page.data.statsView.find((item) => item.key === 'month_closed').value === 12,
    'repair stats must render month_closed',
  );
  assert(
    requests.some((item) => item.url === '/repairs/stats'),
    'repair stats request missing',
  );

  // 详情：write_all 可在待接单时接单；非报修人不能编辑自己的报修。
  global.__responses = {
    '/repairs/1': {
      id: 1,
      order_no: '20260920135404',
      equipment_name: '还原炉电极加热系统',
      organization_name: '冶炼厂',
      reporter_id: 999,
      reporter_name: '其他人',
      reported_at: '2026-09-20T05:54:04+00:00',
      status: '待接单',
      version: 3,
      report_images: [],
      completion_images: [],
      personnel_evacuated: false,
      materials_checked: false,
      temporary_facilities_removed: false,
      site_cleaned: false,
      trial_run: false,
      delivered: false,
    },
  };
  requests.length = 0;
  page = await mountPage('packages/repair/pages/repair-detail/repair-detail.js', { id: '1' });
  assert(page.data.canAccept === true, 'write_all must accept a pending repair');
  assert(page.data.canComplete === false, 'pending repair cannot be completed');
  assert(page.data.canEditReport === false, 'non-owner cannot edit the report');
  await page.acceptRepair();
  const acceptAction = requests.find((item) => item.url === '/repairs/1/accept');
  assert(acceptAction, 'accept action request missing');
  assert(acceptAction.data.version === 3, 'accept action must carry the version');

  // 报修登记：默认报修单位取当前用户组织，报修时间默认今天与当前时间。
  global.__cachedResponse = repairOrganizations;
  page = await mountPage('packages/repair/pages/repair-form/repair-form.js');
  assert(page.data.form.organizationId === 2, 'report form must default to the user organization');
  assert(page.data.form.organizationLabel === '检修维护部', 'report form must show the organization name');
  assert(page.data.form.reportedDate && page.data.form.reportedTime, 'report form must default to now');
  global.__cachedResponse = {};
  global.__responses = {};

  // ===== 库存页：固定三档 + 精简模式无分区 =====
  requests.length = 0;
  page = await mountPage('packages/warehouse/pages/inventory/inventory.js', { stockStatus: 'out_of_stock' });
  assertSections(page, 'inventory');
  assert(page.data.filters.stockStatus === 'out_of_stock', 'shared stock status applied');
  requests.length = 0;
  page.onFilterChange({
    detail: { values: { stockStatus: 'low_stock', stockQty: { from: '1', to: '10' } } },
  });
  await new Promise((resolve) => setTimeout(resolve, 10));
  const inventoryRequest = requests.find((item) => item.url === '/warehouse/inventory/balances');
  assert(inventoryRequest.data.stock_status === 'low_stock', 'stock_status must be sent');
  assert(inventoryRequest.data.min_qty === '1' && inventoryRequest.data.max_qty === '10', 'qty range must be sent');
  // 非法分享值被忽略
  page = await mountPage('packages/warehouse/pages/inventory/inventory.js', { stockStatus: 'weird' });
  assert(page.data.filters.stockStatus === '', 'invalid shared stock status must fall back to all');

  // 数据源由入口的 source 参数决定：Pro / Lite 同时持有时两个入口都能进各自的数据源。
  requests.length = 0;
  page = await mountPage('packages/warehouse/pages/inventory/inventory.js', { source: 'lite' });
  assert(page.data.liteMode === true, 'source=lite must use the Lite data source');
  assert(page.data.pageTitle === i18n.t('inventoryLiteTitle'), 'Lite source must switch the page title');
  assert(page.openInbound === undefined, 'the inbound entry must live in stock management, not inventory');
  assert(
    requests.some((item) => item.url === '/warehouse/lite-inventory'),
    'source=lite must call the lite inventory endpoint even when warehouse:read exists',
  );
  assert(
    !requests.some((item) => item.url === '/warehouse/inventory/balances'),
    'source=lite must not call the Pro inventory endpoint',
  );

  requests.length = 0;
  page = await mountPage('packages/warehouse/pages/inventory/inventory.js', { source: 'pro' });
  assert(page.data.liteMode === false, 'source=pro must use the Pro data source');
  assert(page.data.pageTitle === i18n.t('inventoryProTitle'), 'Pro source must switch the page title');
  assert(
    requests.some((item) => item.url === '/warehouse/inventory/balances'),
    'source=pro must call the Pro inventory endpoint',
  );

  // 没带 source 的旧链接按权限兜底：同时持有两套权限时用 Pro。
  page = await mountPage('packages/warehouse/pages/inventory/inventory.js');
  assert(page.data.liteMode === false, 'legacy links must fall back to Pro when available');
  assert(page.openInbound === undefined, 'the inventory page must not expose the inbound entry');

  // 扫码入库改挂二级库管理：有写权限才显示入口，只读用户看不到。
  const inventoryUser = global.getApp().globalData.user;
  const inventoryPermissions = inventoryUser.permissions;
  page = await mountPage('packages/warehouse/pages/stock-materials/stock-materials.js');
  assert(page.data.canWrite === true, 'stock management must expose write actions for warehouse:write');
  const stockNavigate = global.wx.navigateTo;
  const stockNavigated = [];
  global.wx.navigateTo = (options) => stockNavigated.push(options.url);
  page.openInbound();
  assert(
    stockNavigated.pop() === '/packages/warehouse/pages/stock-inbound/stock-inbound',
    'stock management must open the inbound page',
  );
  global.wx.navigateTo = stockNavigate;
  inventoryUser.permissions = ['warehouse:read'];
  page = await mountPage('packages/warehouse/pages/stock-materials/stock-materials.js');
  assert(page.data.canWrite === false, 'read-only users must not see stock management write actions');
  inventoryUser.permissions = inventoryPermissions;
  page = await mountPage('packages/warehouse/pages/inventory/inventory.js');

  // 首次入库时间：Pro 卡片左上角显示格式化后的时间，空值不渲染。
  const { decorateStock } = require(path.join(root, 'utils/inventory.js'));
  const decorated = decorateStock({
    stock_status: 'normal',
    first_inbound_at: '2026-06-05T09:10:00Z',
  });
  assert(
    /^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}$/.test(decorated.first_inbound_label),
    'Pro inventory rows must format the first inbound time',
  );
  assert(
    decorateStock({ stock_status: 'normal', first_inbound_at: null }).first_inbound_label === '',
    'missing first inbound time must stay empty',
  );

  // 出入库记录入口挂在 Pro 库存页（Lite 不展示），不再放在个人信息页。
  const originalInventoryNavigate = global.wx.navigateTo;
  const inventoryNavigated = [];
  global.wx.navigateTo = (options) => inventoryNavigated.push(options.url);
  page.openRecords();
  assert(
    inventoryNavigated.pop() === '/packages/warehouse/pages/records/records',
    'the Pro inventory page must open the outbound records page',
  );
  global.wx.navigateTo = originalInventoryNavigate;

  // ===== 华星页：微信周期性更新缓存 + 本地筛选 + 离线读取 =====
  const huaxing = require(path.join(root, 'utils/huaxing.js'));
  // 由服务端 Go 编码器生成的真实 v1 紧凑数据体（3 行，含 null 与非常规字符、非连续 id）。
  const HUAXING_FEED_RAW = String.raw`{"v":1,"b":1,"n":3,"t":"2026-12-17T02:00:00+00:00","f":["first_inbound_date","warehouse","material_code","name","model_spec","quantity","unit_name","purchaser","purchase_department","subitem_no_name"],"d":[["!2025-12-20","%6-01-05","(2-10"],["!P03电气仓","$5综合仓"],["!E011-001",")3","!L012-002"],["!交流接触器","!内丝三通","!熔断器芯"],["!CJX2-2510","!DN15","!含\"引号\"与反斜杠"],["!10","!25","!5"],["!个"],["!吴冰","!夏军"],["!生产调度中心","!设备管理部"],["!201-冶炼主厂房","!305-硫酸厂"]],"r":"lVtd1ZVvzA","i":[1,2,4]}`;
  const huaxingFeedPayload = JSON.parse(HUAXING_FEED_RAW);
  huaxing.clearSnapshot();
  global.__responses = {
    '/warehouse/huaxing-inventory/periodic-feed': huaxingFeedPayload,
  };
  global.__cachedResponse = {};
  global.__periodicFetchData = { fetchedData: HUAXING_FEED_RAW, timeStamp: Date.now() };
  requests.length = 0;
  // 登录后预热微信周期性更新缓存并注册后台更新监听（无需令牌 / 网络请求）。
  await huaxing.prepareHuaxing({ user: { permissions: ['huaxing:read'] } });
  assert(requests.length === 0, 'prepareHuaxing must only read the WeChat cache without network requests');
  assert(global.__backgroundFetchListeners.length >= 1, 'periodic background fetch listener must be registered');

  requests.length = 0;
  page = await mountPage('packages/warehouse/pages/huaxing-inventory/huaxing-inventory.js');
  assertSections(page, 'huaxing');
  assert(page.data.items.length === 3 && page.data.total === 3, 'huaxing must render the periodic cache snapshot');
  assert(
    page.data.lastImportAtLabel && page.data.cacheSyncedAtLabel,
    'huaxing must show import time and cache update time',
  );
  assert(
    !requests.some((item) => item.url === '/warehouse/huaxing-inventory'),
    'fresh periodic cache must not page through the list API',
  );
  assert(
    page.data.items[2].id === 4 && page.data.items[2].model_spec === '含"引号"与反斜杠',
    'periodic feed decoder must restore non-contiguous ids and escaped strings',
  );
  const departmentOptions = page.data.filterSections.find((section) => section.key === 'purchaseDepartment');
  assert(
    departmentOptions.options.some((option) => option.value === '设备管理部') &&
      departmentOptions.options.some((option) => option.value === '生产调度中心'),
    'filter options must be derived from the periodic cache snapshot',
  );

  // 多选 / 日期筛选在内存快照上完成，不再发网络请求。
  requests.length = 0;
  page.onFilterChange({
    detail: {
      values: {
        purchaseDepartment: ['设备管理部'],
        purchaser: ['吴冰'],
        firstInboundDate: { from: '2026-01-01', to: '' },
      },
    },
  });
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert(
    page.data.items.length === 1 && page.data.items[0].id === 1,
    'local multi / date filter must narrow the snapshot',
  );
  assert(requests.length === 0, 'local filtering must not request the network');
  // 分字段搜索同样在本地过滤（AND 组合）。
  page.onFilterChange({ detail: { values: {}, fields: { name: '内丝' } } });
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert(
    page.data.items.length === 1 && page.data.items[0].id === 2,
    'local field search must narrow the snapshot',
  );
  page.setData({ keyword: '熔断', fieldValues: {}, filters: {} });
  await page.loadInventory(true);
  assert(
    page.data.items.length === 1 && page.data.items[0].id === 4,
    'local keyword search must narrow the snapshot',
  );
  page.setData({ keyword: '' });
  await page.loadInventory(true);
  assert(page.data.items.length === 3, 'clearing search must restore the snapshot list');

  // 华星库存行 → 打开独立库存详情页
  let huaxingDetailUrl = '';
  let originalNavigateTo = global.wx.navigateTo;
  global.wx.navigateTo = (options) => {
    huaxingDetailUrl = options.url;
  };
  page.openDetail({ currentTarget: { dataset: { index: 0 } } });
  global.wx.navigateTo = originalNavigateTo;
  assert(
    huaxingDetailUrl.includes('/packages/warehouse/pages/huaxing-inventory-detail/huaxing-inventory-detail?id=1'),
    'huaxing inventory row must open its detail page',
  );

  // 详情页离线优先读微信缓存快照，不发网络请求。
  requests.length = 0;
  const huaxingDetailPage = loadPage(
    'packages/warehouse/pages/huaxing-inventory-detail/huaxing-inventory-detail.js',
  );
  void huaxingDetailPage.onLoad({ id: '2' });
  await waitFor(() => huaxingDetailPage.data.loading === false, 'huaxing detail from snapshot');
  assert(
    huaxingDetailPage.data.detail && huaxingDetailPage.data.detail.name === '内丝三通',
    'huaxing detail must read the periodic cache snapshot',
  );
  assert(requests.length === 0, 'huaxing detail must not request the network when cached');

  // 离线 + 缓存过期：继续展示微信缓存数据，后台刷新识别到无网络后静默跳过。
  huaxing.clearSnapshot();
  global.__periodicFetchData = {
    fetchedData: HUAXING_FEED_RAW,
    timeStamp: Date.now() - 13 * 60 * 60 * 1000,
  };
  global.__networkType = 'none';
  requests.length = 0;
  page = await mountPage('packages/warehouse/pages/huaxing-inventory/huaxing-inventory.js');
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert(page.data.items.length === 3, 'offline mode must keep serving the periodic cache snapshot');
  assert(requests.length === 0, 'offline mode must skip the network refresh');
  global.__networkType = 'wifi';

  // 首次进入没有微信缓存：直接在线请求免鉴权下载地址并渲染，不走旧的分页拉取。
  huaxing.clearSnapshot();
  global.__periodicFetchData = null;
  global.__responses = {
    '/warehouse/huaxing-inventory/periodic-feed': huaxingFeedPayload,
  };
  requests.length = 0;
  page = await mountPage('packages/warehouse/pages/huaxing-inventory/huaxing-inventory.js');
  assert(page.data.items.length === 3, 'first load without cache must fetch the periodic feed online');
  const onlineFeedRequest = requests.find((item) => item.url === '/warehouse/huaxing-inventory/periodic-feed');
  assert(
    onlineFeedRequest && onlineFeedRequest.auth === false && !onlineFeedRequest.data,
    'online fallback must request the public periodic feed without auth or token',
  );
  assert(
    requests.length === 1,
    'online fallback must only request the public periodic feed',
  );
  assert(
    !requests.some(
      (item) =>
        item.url === '/warehouse/huaxing-inventory' ||
        item.url === '/warehouse/huaxing-inventory/last-import',
    ),
    'online fallback must not page through the old list API',
  );

  global.__networkType = 'wifi';
  global.__responses = {};

  // 物料编码行 → 打开独立编码详情页
  page = await mountPage('packages/procurement/pages/material-codes/material-codes.js');
  const materialCodeListRequest = requests.filter((item) => item.url === '/procurement/material-codes').pop();
  assert(
    materialCodeListRequest && materialCodeListRequest.data.project_id === undefined,
    'material codes list must stay global without project_id',
  );
  assert(!page.data.filterSections, 'material codes must not add a project filter');
  page.data.items = [{ id: 7, name: '交流接触器', material_code: 'E011' }];
  let codeDetailUrl = '';
  originalNavigateTo = global.wx.navigateTo;
  global.wx.navigateTo = (options) => {
    codeDetailUrl = options.url;
  };
  page.openDetail({ currentTarget: { dataset: { index: 0 } } });
  global.wx.navigateTo = originalNavigateTo;
  assert(
    codeDetailUrl.includes('/packages/procurement/pages/material-code-detail/material-code-detail?id=7'),
    'material code row must open its detail page',
  );

  // 详情页占位符清洗：单一连字符 / 反斜杠不显示成字段值。
  global.__responses = {
    '/procurement/material-codes/7': {
      id: 7,
      material_code: 'E011',
      name: '-',
      model_spec: '\\',
      unit_name: '个',
      unit_price: '46.55',
    },
  };
  const codeDetailPage = await mountPage('packages/procurement/pages/material-code-detail/material-code-detail.js', { id: '7' });
  assert(codeDetailPage.data.detail.material_code === 'E011', 'real detail values must be kept');
  assert(codeDetailPage.data.detail.name === '', 'hyphen placeholder must be cleaned');
  assert(codeDetailPage.data.detail.model_spec === '', 'backslash placeholder must be cleaned');
  assert(codeDetailPage.data.detail.unit_name === '个', 'normal detail values must be kept');
  assert(
    codeDetailPage.data.detail.unit_price_label === '46.55 元',
    'material code detail must format the full-cost unit price',
  );

  // ===== 出入库记录筛选 + 流水详情 / 反向冲销 =====
  {
    const operationFixture = {
      id: 31,
      operation_no: 'OUT20260618000001',
      operation_type: 'OUTBOUND',
      occurred_at: '2026-06-18T01:15:00Z',
      business_reason: '1#回转窑控制柜检修',
      receiver_unit: '电气检修一班',
      receiver_name: '李建军',
      subitem_no: '201',
      source_type: 'MANUAL',
      reversal_of_id: null,
      is_reversed: false,
      mini_program_user_name: null,
      lines: [
        {
          id: 1,
          stock_material_id: 101,
          material_name: '交流接触器',
          model_spec: 'CJX2-2510',
          unit_name: '个',
          quantity: '5',
          remaining_qty: '5',
          before_qty: '10',
          after_qty: '5',
        },
      ],
    };
    global.__responses = {
      '/warehouse/inventory/operations': { items: [operationFixture], total: 1, page: 1, page_size: 15 },
    };
    requests.length = 0;
    let recordsPage = await mountPage('packages/warehouse/pages/records/records.js');
    assert(
      recordsPage.data.filterSections.map((section) => section.key).join(',') ===
        'operationType,mine,dateRange',
      'records page must expose operation type / scope / date filters',
    );
    let operationsRequest = requests.filter((item) => item.url === '/warehouse/inventory/operations').pop();
    assert(operationsRequest && operationsRequest.data.mine === undefined, 'records default to all operations');
    requests.length = 0;
    recordsPage.onFilterChange({
      detail: {
        values: {
          operationType: 'OUTBOUND',
          mine: 'mine',
          dateRange: { from: '2026-06-01', to: '2026-06-30' },
        },
        fields: { materialName: '接触器', operationNo: 'OUT' },
      },
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    operationsRequest = requests.filter((item) => item.url === '/warehouse/inventory/operations').pop();
    assert(operationsRequest.data.operation_type === 'OUTBOUND', 'operation type filter must be sent');
    assert(operationsRequest.data.mine === true, 'scope filter must send mine=true');
    assert(operationsRequest.data.material_name === '接触器', 'material name field must be sent');
    assert(operationsRequest.data.operation_no === 'OUT', 'operation no field must be sent');
    assert(
      operationsRequest.data.start_at === '2026-06-01T00:00:00+08:00' &&
        operationsRequest.data.end_at === '2026-06-30T23:59:59+08:00',
      'date range must be converted to Shanghai-time ISO bounds',
    );
    let operationDetailUrl = '';
    const originalRecordDetailNav = global.wx.navigateTo;
    global.wx.navigateTo = (options) => {
      operationDetailUrl = options.url;
    };
    recordsPage.openDetail({ currentTarget: { dataset: { id: 31 } } });
    global.wx.navigateTo = originalRecordDetailNav;
    assert(
      operationDetailUrl === '/packages/warehouse/pages/operation-detail/operation-detail?id=31',
      'records row must open operation detail',
    );

    global.__responses = { '/warehouse/inventory/operations/31': operationFixture };
    const operationPage = await mountPage(
      'packages/warehouse/pages/operation-detail/operation-detail.js',
      { id: '31' },
    );
    assert(operationPage.data.operation.can_reverse === true, 'warehouse writers can reverse remaining operations');
    assert(
      operationPage.data.operation.lines[0].remaining_label === '5 个',
      'operation line must show remaining reversible quantity',
    );
    operationPage.openReverse();
    assert(
      operationPage.data.reverseVisible === true &&
        operationPage.data.reverseLines.length === 1 &&
        operationPage.data.reverseLines[0].quantity === '5',
      'reverse sheet must default to the remaining quantity',
    );
    operationPage.onReverseInput({ currentTarget: { dataset: { index: 0 } }, detail: { value: '9' } });
    toasts.length = 0;
    await operationPage.submitReverse();
    assert(
      toasts.some((item) => item.message === i18n.t('reverseQtyInvalid')),
      'reverse quantity above remaining must be rejected',
    );
    operationPage.onReverseInput({ currentTarget: { dataset: { index: 0 } }, detail: { value: '2' } });
    global.__responses['/warehouse/inventory/operations/31/reverse'] = {
      ...operationFixture,
      id: 32,
      operation_type: 'INBOUND',
      reversal_of_id: 31,
    };
    requests.length = 0;
    const originalRedirect = global.wx.redirectTo;
    let redirectedUrl = '';
    global.wx.redirectTo = (options) => {
      redirectedUrl = options.url;
    };
    await operationPage.submitReverse();
    global.wx.redirectTo = originalRedirect;
    const reverseRequest = requests.find(
      (item) => item.url === '/warehouse/inventory/operations/31/reverse',
    );
    assert(reverseRequest && reverseRequest.method === 'POST', 'reverse must POST to the operation reverse endpoint');
    assert(
      reverseRequest.data.reason.includes('OUT20260618000001') &&
        reverseRequest.data.lines[0].stock_material_id === 101 &&
        reverseRequest.data.lines[0].quantity === '2' &&
        typeof reverseRequest.data.client_request_id === 'string' &&
        reverseRequest.data.client_request_id.length > 0,
      'reverse payload must include reason, lines and client request id',
    );
    assert(
      redirectedUrl === '/packages/warehouse/pages/operation-detail/operation-detail?id=32',
      'successful reverse must redirect to the generated reverse operation',
    );
  }
  global.__responses = {};

  // ===== 重置后角标归零并重查（页面侧） =====
  requests.length = 0;
  page = await mountPage('packages/procurement/pages/purchase-records/purchase-records.js');
  page.onFilterChange({
    detail: { values: { status: '已入库', category: '备品备件' }, fields: { name: '接触器' } },
  });
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert(page.data.filtered === true, 'conditions must mark the page as filtered');
  // 面板「重置」回传空值：页面必须清空并重查
  requests.length = 0;
  page.onFilterChange({ detail: { values: {}, fields: {} } });
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert(page.data.filtered === false, 'reset must clear the filtered flag');
  assert(
    Object.keys(page.data.fieldValues).length === 0,
    'reset must clear field values on the page',
  );
  const afterReset = requests.filter((item) => item.url === '/procurement/records').pop();
  assert(afterReset, 'reset must refetch the list');
  assert(afterReset.data.status === undefined, 'reset must not send the old status');
  assert(afterReset.data.name === undefined, 'reset must not send the old field value');
  assert(page.data.filters.project === 'all', 'reset must restore the project filter to all');
  assert(afterReset.data.project_id === 'all', 'reset must send project_id=all');

  // ===== 筛选项加载失败：不弹打断式提示，面板给「重新加载」 =====
  global.__cachedFail = { '/hazards/filter-options': true };
  global.__cachedResponse = {};
  requests.length = 0;
  toasts.length = 0;
  page = await mountPage('packages/hazard/pages/hazards/hazards.js');
  assert(page.data.optionsFailed === true, 'hazard option failure must set optionsFailed');
  // 不该再弹「筛选选项加载失败」这类打断式提示
  assert(
    !toasts.some((item) => String(item.message || '').indexOf('筛选选项') >= 0),
    'option failure must not toast an interrupting message',
  );
  // 列表仍然正常请求（失败不影响取数）
  assert(
    requests.some((item) => item.url === '/hazards'),
    'list must still load when filter options fail',
  );
  // 固定枚举分区仍然可用（状态 / 等级 / 仅逾期不依赖接口）
  assertSections(page, 'hazards(failed options)');
  const statusSection = page.data.filterSections.find((section) => section.key === 'status');
  assert(statusSection.options.length > 2, 'built-in enum sections must survive option failure');

  // 重试成功后恢复完整选项并清掉失败标记
  delete global.__cachedFail;
  global.__cachedResponse = { rectify_persons: ['孙浩宇'], units: [], types: [] };
  page.onRetryOptions();
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert(page.data.optionsFailed === false, 'retry must clear optionsFailed');
  const retried = page.data.filterSections.find((section) => section.key === 'rectifyPerson');
  assert(
    retried.options.some((option) => option.value === '孙浩宇'),
    'retry must reload the option values',
  );

  // 华星：没有微信缓存且无网络时进入失败态（不会误读缓存）。
  huaxing.clearSnapshot();
  global.__periodicFetchData = null;
  global.__networkType = 'none';
  global.__responses = {};
  global.__cachedResponse = {};
  requests.length = 0;
  page = await mountPage('packages/warehouse/pages/huaxing-inventory/huaxing-inventory.js');
  assert(page.data.items.length === 0, 'offline without cache must not fabricate inventory rows');
  global.__networkType = 'wifi';

  // 台账：标签候选失败时列表照常
  global.__cachedFail = { '/ledger/tag-options': true };
  global.__cachedResponse = {};
  page = await mountPage('packages/ledger/pages/ledger/ledger.js');
  assert(page.data.optionsFailed === true, 'ledger option failure must set optionsFailed');
  delete global.__cachedFail;

  // ===== 首页：扫一扫是所有扫码类操作的统一入口，不按权限隐藏 =====
  const globalUser = global.getApp().globalData.user;
  const homePermissions = globalUser.permissions;
  const home = loadPage('pages/home/home.js');
  void home.onLoad();
  await waitFor(() => home.data.featureReady || home.data.loadFailed, 'home session');
  assert(home.data.featureReady === true, 'home entries must be ready');
  // 同时持有二级库 Pro / Lite 权限：两个入口都展示（不再只保留 Pro）。
  assert(
    home.data.entryVisible.inventoryPro === true && home.data.entryVisible.inventoryLite === true,
    'both warehouse entries must show when both permissions exist',
  );
  assert(
    home.data.scanDescription === i18n.t('scanDescription'),
    'outbound permission must keep the outbound scan description',
  );
  // AI 入口：持有 ai:use 时才展示。
  assert(home.data.entryVisible.agent === true, 'ai:use must show the AI entry');
  // 工作管理入口：持有 work:read 时展示，点击进入分包列表页。
  assert(home.data.entryVisible.workTasks === true, 'work:read must show the work tasks entry');
  // 检修作业：read 显示报修，read_all 额外显示接单 / 统计；点击进入对应分包页。
  assert(
    home.data.entryVisible.repairReport === true &&
      home.data.entryVisible.repairAccept === true &&
      home.data.entryVisible.repairStats === true,
    'repair permissions must show the report / accept / stats entries',
  );
  // 全部权限下两列网格的可见卡片为偶数（13 张功能卡 + 水印相机），最后一张不拉通。
  assert(
    home.data.lastEntryWide === false,
    'even visible entry count must keep the last card in a half-width column',
  );

  const originalScanCode = global.wx.scanCode;
  const originalHomeNavigate = global.wx.navigateTo;
  const navigatedTo = [];
  global.wx.navigateTo = (options) => navigatedTo.push(options.url);

  home.openWorkTasks();
  assert(
    navigatedTo.pop() === '/packages/work/pages/work-tasks/work-tasks',
    'the work entry must open the work tasks subpackage page',
  );
  home.openRepairReport();
  assert(
    navigatedTo.pop() === '/packages/repair/pages/repair-report/repair-report',
    'the repair report entry must open its subpackage page',
  );
  home.openRepairAccept();
  assert(
    navigatedTo.pop() === '/packages/repair/pages/repair-accept/repair-accept',
    'the repair accept entry must open its subpackage page',
  );
  home.openRepairStats();
  assert(
    navigatedTo.pop() === '/packages/repair/pages/repair-stats/repair-stats',
    'the repair stats entry must open its subpackage page',
  );

  // 物资码：有出库写权限时进入出库确认页
  global.wx.scanCode = ({ success }) =>
    success({ path: 'pages/outbound/outbound?scene=550e8400e29b41d4a716446655440000' });
  await home.startScan();
  assert(
    navigatedTo.pop() === '/pages/outbound/outbound?uuid=550e8400-e29b-41d4-a716-446655440000',
    'scanning with outbound permission must open the outbound page',
  );

  // 网页登录码：scene 与物资 UUID 同为 32 位十六进制，也必须进登录确认页而不是物资页
  global.wx.scanCode = ({ success }) =>
    success({ path: 'pages/web-login/web-login?scene=550e8400e29b41d4a716446655440000' });
  await home.startScan();
  assert(
    navigatedTo.pop() === '/pages/web-login/web-login?scene=550e8400e29b41d4a716446655440000',
    'login codes must open the web login page before material parsing',
  );

  // 只读权限：入口保留，描述换成查看详情，物资码直达物资详情页
  globalUser.permissions = homePermissions.filter((key) => key !== 'warehouse:write');
  const readOnlyHome = loadPage('pages/home/home.js');
  void readOnlyHome.onLoad();
  await waitFor(() => readOnlyHome.data.featureReady || readOnlyHome.data.loadFailed, 'home session (read only)');
  assert(
    readOnlyHome.data.scanDescription === i18n.t('scanDescriptionView'),
    'read-only permission must switch the scan description to viewing details',
  );
  // 少了二级库管理入口后可见卡片为奇数（12 张 + 水印相机），最后一张必须拉满整行补位。
  assert(
    readOnlyHome.data.lastEntryWide === true,
    'odd visible entry count must stretch the last card to fill the row',
  );
  global.wx.scanCode = ({ success }) =>
    success({ path: 'pages/outbound/outbound?scene=550e8400e29b41d4a716446655440000' });
  await readOnlyHome.startScan();
  assert(
    navigatedTo.pop() === '/packages/warehouse/pages/material-detail/material-detail?uuid=550e8400-e29b-41d4-a716-446655440000',
    'scanning without outbound permission must open the material detail page',
  );

  // 只有二级库 Lite 权限：入口仍然展示（扫一扫也用于网页登录），物资码提示无二级库 Pro 权限
  globalUser.permissions = ['lite:read'];
  const liteHome = loadPage('pages/home/home.js');
  void liteHome.onLoad();
  await waitFor(() => liteHome.data.featureReady || liteHome.data.loadFailed, 'home session (lite only)');
  assert(
    liteHome.data.entryVisible.inventoryLite === true && liteHome.data.entryVisible.inventoryPro === false,
    'lite-only users must see only the Lite warehouse entry',
  );
  assert(
    liteHome.data.entryVisible.workTasks === false,
    'users without work:read must not see the work tasks entry',
  );
  assert(
    liteHome.data.entryVisible.repairReport === false &&
      liteHome.data.entryVisible.repairAccept === false &&
      liteHome.data.entryVisible.repairStats === false,
    'users without repair permissions must not see the repair entries',
  );
  assert(
    liteHome.data.scanDescription === i18n.t('scanDescriptionGeneric'),
    'users without standard inventory must see the generic scan description',
  );
  // 只有二级库 Lite 时可见卡片为偶数（1 张 + 水印相机），保持两列布局不拉通。
  assert(
    liteHome.data.lastEntryWide === false,
    'even visible entry count (lite only) must keep two columns',
  );
  global.wx.scanCode = ({ success }) =>
    success({ path: 'pages/outbound/outbound?scene=550e8400e29b41d4a716446655440000' });
  await liteHome.startScan();
  assert(navigatedTo.length === 0, 'material codes must not navigate without warehouse read');
  assert(
    toasts.some((item) => item.message === i18n.t('scanNoWarehousePermission')),
    'material codes without warehouse read must explain the missing permission',
  );

  // 二级库 Lite 用户同样能用扫一扫确认网页登录
  global.wx.scanCode = ({ success }) =>
    success({ path: 'pages/web-login/web-login?scene=550e8400e29b41d4a716446655440000' });
  await liteHome.startScan();
  assert(
    navigatedTo.pop() === '/pages/web-login/web-login?scene=550e8400e29b41d4a716446655440000',
    'the scan entry must confirm web login for lite-only users',
  );

  // 无法识别的码：停在首页明确提示，不乱跳页面
  global.wx.scanCode = ({ success }) => success({ result: 'https://example.com/unknown' });
  await liteHome.startScan();
  assert(navigatedTo.length === 0, 'unknown codes must not navigate');
  assert(
    toasts.some((item) => item.message === i18n.t('scanUnrecognized')),
    'unknown codes must toast the unrecognized message',
  );

  // 权限不完整导致奇数张功能卡（Lite 库存 + 工作管理 + 水印相机 = 3 张）：
  // 最后一张（水印相机）必须拉满整行补位；agent 是悬浮 FAB，不参与网格计数。
  globalUser.permissions = ['lite:read', 'work:read'];
  const oddHome = loadPage('pages/home/home.js');
  void oddHome.onLoad();
  await waitFor(() => oddHome.data.featureReady || oddHome.data.loadFailed, 'home session (odd entries)');
  assert(
    oddHome.data.lastEntryWide === true,
    'odd visible card count must stretch the last card to fill the row',
  );

  globalUser.permissions = homePermissions;
  global.wx.scanCode = originalScanCode;
  global.wx.navigateTo = originalHomeNavigate;

  // ===== 个人信息页：用户 / 功能模式走 getApp().globalData，项目选择器在此页 =====
  global.__cachedResponse = {};
  page = await mountPage('pages/profile/profile.js');
  assert(
    page.data.user && page.data.user.display_name === '张三',
    'profile must read the user from globalData session',
  );
  // 出入库记录入口已挪到二级库 Pro 库存页，个人信息页不再提供。
  assert(
    page.data.recordsVisible === undefined && page.openRecords === undefined,
    'the outbound records entry must not live on the profile page',
  );
  // 项目切换只在申购管理模块内部提供，个人信息页不再有项目选择器。
  assert(
    page.data.currentProjectLabel === undefined &&
      page.openProjectPicker === undefined &&
      page.onProjectPickerConfirm === undefined,
    'profile must not provide project switching',
  );

  // MCP 配置：个人信息页读取接口令牌并生成与网页端一致的 MCP 地址 / JSON，可静默复制。
  {
    const savedResponses = global.__responses;
    global.__responses = {
      '/auth/me/api-token': {
        id: 1,
        username: 'zhangsan',
        display_name: '张三',
        api_token: '11111111-1111-4111-8111-111111111111',
      },
    };
    await page.loadMcpToken();
    const { apiBaseUrl } = require(path.join(root, 'config/api.js'));
    const endpoint = `${apiBaseUrl}/mcp/`;
    assert(
      page.data.mcpUrl === `${endpoint}?token=11111111-1111-4111-8111-111111111111`,
      'profile must build the MCP URL from the API base and echoed token',
    );
    const mcpJson = JSON.parse(page.data.mcpJson);
    assert(
      mcpJson.mcpServers &&
        mcpJson.mcpServers['电气无忧'] &&
        mcpJson.mcpServers['电气无忧'].url === endpoint &&
        mcpJson.mcpServers['电气无忧'].headers['X-API-Token'] ===
          '11111111-1111-4111-8111-111111111111',
      'profile MCP JSON must match the web client config shape',
    );
    assert(!page.data.mcpJson.includes('project_id'), 'MCP config must not carry project_id');
    global.__clipboard = '';
    page.copyMcpUrl();
    assert(global.__clipboard === page.data.mcpUrl, 'copyMcpUrl must write the MCP URL to clipboard');
    page.copyMcpJson();
    assert(global.__clipboard === page.data.mcpJson, 'copyMcpJson must write the MCP JSON to clipboard');

    // 令牌为空或请求失败时不生成半截地址，复制时先重新读取令牌再复制。
    global.__responses = { '/auth/me/api-token': { api_token: null } };
    await page.loadMcpToken();
    assert(
      page.data.mcpFailed === true && page.data.mcpUrl === '',
      'missing token must switch the MCP block to retry state',
    );
    global.__responses = {
      '/auth/me/api-token': { api_token: '22222222-2222-4222-8222-222222222222' },
    };
    global.__clipboard = '';
    await page.copyMcpUrl();
    assert(
      page.data.mcpUrl.endsWith('?token=22222222-2222-4222-8222-222222222222') &&
        global.__clipboard === page.data.mcpUrl,
      'copyMcpUrl must retry loading the MCP config before copying',
    );

    // 重试仍失败时给出错误提示，不往剪贴板写空内容。
    global.__responses = { '/auth/me/api-token': { api_token: null } };
    global.__clipboard = '';
    toasts.length = 0;
    await page.loadMcpToken();
    await page.copyMcpJson();
    assert(
      global.__clipboard === '',
      `failed MCP copy must not write to clipboard: ${JSON.stringify(global.__clipboard)}`,
    );
    assert(
      toasts.some((item) => item.message === i18n.t('mcpConfigLoadFailed')),
      'failed MCP copy must toast the load failure message',
    );
    global.__responses = savedResponses;
  }

  // 进入网页版：在当前小程序 web-view 页打开，并带上已解析的 project_id 与一次性交接码。
  {
    const savedToken = storage.get('miniProgramAccessToken');
    const savedWebBase = storage.get('miniProgramWebBaseUrl');
    const savedProjectId = storage.get('currentProjectId');
    const savedResponses = global.__responses;
    const originalNavigateTo = global.wx.navigateTo;
    storage.set('miniProgramAccessToken', 'access-token');
    storage.set('miniProgramWebBaseUrl', 'https://web.example.com/');
    storage.set('currentProjectId', 2);
    global.__responses = {
      '/projects': [
        { id: 1, name: '默认项目', enabled: true, is_default: true },
        { id: 2, name: '二期项目', enabled: true, is_default: false },
      ],
      '/auth/handoff-codes': { code: 'handoff-code-1' },
    };
    await page.loadProfile();
    assert(
      page.data.webBaseUrl === 'https://web.example.com',
      'profile must resolve the web version base url without trailing slash',
    );
    global.__clipboard = '';
    page.copyWebVersionLink();
    assert(
      global.__clipboard === 'https://web.example.com',
      'copyWebVersionLink must copy the web version base url',
    );
    const navigated = [];
    global.wx.navigateTo = (options) => {
      navigated.push(options.url);
      if (options.success) options.success();
    };
    await page.openWebVersion();
    global.wx.navigateTo = originalNavigateTo;
    assert(navigated.length === 1, 'profile must navigate to the in-app web-open page');
    assert(
      navigated[0].startsWith('/pages/web-open/web-open?url='),
      'web version must open in the Mini Program web-open page',
    );
    const openedUrl = decodeURIComponent(navigated[0].split('url=')[1] || '');
    assert(
      openedUrl.startsWith('https://web.example.com/web-open?') &&
        openedUrl.includes('code=handoff-code-1') &&
        openedUrl.includes('project_id=2'),
      'web-open url must carry handoff code and current project id',
    );
    global.__responses = savedResponses;
    if (savedToken === undefined) storage.delete('miniProgramAccessToken');
    else storage.set('miniProgramAccessToken', savedToken);
    if (savedWebBase === undefined) storage.delete('miniProgramWebBaseUrl');
    else storage.set('miniProgramWebBaseUrl', savedWebBase);
    if (savedProjectId === undefined) storage.delete('currentProjectId');
    else storage.set('currentProjectId', savedProjectId);
  }

  // ===== web-open 页：进入网页版专用，只接受 http(s) 地址，加载失败给出错误态 =====
  {
    const webOpenPage = loadPage('pages/web-open/web-open.js');
    await webOpenPage.onLoad({ url: encodeURIComponent('https://web.example.com/web-open?code=x') });
    assert(
      webOpenPage.data.url === 'https://web.example.com/web-open?code=x' && !webOpenPage.data.failed,
      'web-open page must decode http(s) url',
    );
    webOpenPage.onError();
    assert(webOpenPage.data.failed === true, 'web-open error must switch to failed state');
    const invalidViewPage = loadPage('pages/web-open/web-open.js');
    await invalidViewPage.onLoad({ url: encodeURIComponent('javascript:alert(1)') });
    assert(invalidViewPage.data.failed === true, 'web-open page must reject non-http(s) urls');
  }

  // ===== 分享查看页：scene / 普通链接二维码 q 都还原公开分享地址，不等待登录态 =====
  {
    const originalAuthPromise = global.getApp().globalData.authPromise;
    global.getApp().globalData.authPromise = new Promise(() => {});
    const shareUrl = 'https://electrical.yangrucheng.top/share/0198f3a7-2c00-7000-8000-000000000001';
    const sharePage = loadPage('pages/share/share.js');
    sharePage.onLoad({ scene: '0198f3a72c0070008000000000000001' });
    assert(
      sharePage.data.url === shareUrl && sharePage.data.failed === false,
      'share page must open the public share url without waiting for login',
    );
    sharePage.onError();
    assert(sharePage.data.failed === true, 'share page error must switch to failed state');

    // 普通链接二维码：微信把原始链接编码后放进 q 参数（已解码的值也要兼容）。
    const linkSharePage = loadPage('pages/share/share.js');
    linkSharePage.onLoad({ q: encodeURIComponent(shareUrl) });
    assert(
      linkSharePage.data.url === shareUrl && linkSharePage.data.failed === false,
      'share page must open the public share url from an ordinary QR link',
    );
    const decodedLinkSharePage = loadPage('pages/share/share.js');
    decodedLinkSharePage.onLoad({ q: shareUrl });
    assert(
      decodedLinkSharePage.data.url === shareUrl && decodedLinkSharePage.data.failed === false,
      'share page must tolerate already-decoded q link',
    );
    const invalidLinkSharePage = loadPage('pages/share/share.js');
    invalidLinkSharePage.onLoad({ q: encodeURIComponent('https://evil.example.com/share/0198f3a7-2c00-7000-8000-000000000001') });
    assert(invalidLinkSharePage.data.failed === true, 'share page must reject a foreign q link');
    const invalidLinkPathPage = loadPage('pages/share/share.js');
    invalidLinkPathPage.onLoad({ q: encodeURIComponent('https://electrical.yangrucheng.top/share/not-a-share-token') });
    assert(invalidLinkPathPage.data.failed === true, 'share page must reject invalid q share token');

    const invalidSharePage = loadPage('pages/share/share.js');
    invalidSharePage.onLoad({ scene: 'not-a-share-token' });
    assert(invalidSharePage.data.failed === true, 'share page must reject invalid scene');
    global.getApp().globalData.authPromise = originalAuthPromise;
  }

  // ===== 绑定页：回跳目标 = 显式参数 > 启动参数；首次注册后一键回到分享目的页 =====
  const bindPage = loadPage('pages/bind/bind.js');
  void bindPage.onLoad({});
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert(!storage.get('bindRedirect'), 'no redirect in, no redirect stored');
  // 启动参数兜底：分享卡片冷启动落在详情页时，启动路径就是接收方要去的页面
  global.wx.getLaunchOptionsSync = () => ({
    path: 'packages/warehouse/pages/material-detail/material-detail',
    query: { uuid: 'abc' },
  });
  void bindPage.onLoad({});
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert(
    storage.get('bindRedirect') === '/packages/warehouse/pages/material-detail/material-detail?uuid=abc',
    'launch options must feed the redirect target',
  );
  assert(bindPage.data.buttonLabel === 'continueAfterBind', 'button label must follow the redirect');
  // 显式 redirect 优先于启动参数；首页 / 绑定页自身不算目的地
  void bindPage.onLoad({ redirect: encodeURIComponent('/packages/ledger/pages/ledger-detail/ledger-detail?id=3') });
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert(
    storage.get('bindRedirect') === '/packages/ledger/pages/ledger-detail/ledger-detail?id=3',
    'explicit redirect must win over launch options',
  );
  global.wx.getLaunchOptionsSync = () => ({ path: 'pages/home/home', query: {} });
  void bindPage.onLoad({});
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert(!storage.get('bindRedirect'), 'launch at home must not store a redirect');
  delete global.wx.getLaunchOptionsSync;

  // ===== 绑定页：组织架构用级联选择器（默认组织预选，提交 organization_id） =====
  const originalAuthPromise = appGlobalData.authPromise;
  const originalResponses = global.__responses;
  appGlobalData.authPromise = Promise.resolve({
    requires_profile: true,
    registration_disabled: false,
    user: null,
  });
  storage.set('miniProgramRegistrationToken', 'registration-token');
  global.__responses = {
    '/organizations': [
      { id: 1, name: '波马拉火法事业部', level: 1, is_default: false },
      { id: 2, name: '检修维护部', parent_id: 1, level: 2, is_default: false },
      { id: 3, name: '游客', level: 1, is_default: true },
    ],
    '/auth/registration': {
      access_token: 'token-after-bind',
      user: {
        id: 8,
        display_name: '绑定用户',
        organization_id: 2,
        organization_name: '检修维护部',
        permissions: appGlobalData.user.permissions,
      },
      requires_profile: false,
    },
  };
  const bindOrgPage = loadPage('pages/bind/bind.js');
  void bindOrgPage.onLoad({});
  await waitFor(() => bindOrgPage.data.organizations.length > 0, 'bind organizations loaded');
  assert(bindOrgPage.data.organizationId === 3, 'bind must preselect default organization');
  assert(bindOrgPage.data.organizationLabel === '游客', 'bind must show default organization label');
  assert(bindOrgPage.data.i18n.organizationLabel === '组织架构', 'bind must label the field 组织架构');
  const orgTree = bindOrgPage.data.organizationTree;
  assert(
    orgTree.length === 2 &&
      orgTree[0].value === 1 &&
      Array.isArray(orgTree[0].children) &&
      orgTree[0].children[0].value === 2 &&
      orgTree[0].children[0].label === '检修维护部',
    'bind must build the organization cascader tree',
  );
  assert(
    !Object.prototype.hasOwnProperty.call(orgTree[1], 'children'),
    'leaf organization nodes must not carry an empty children array',
  );
  const orgRequest = requests.filter((item) => item.url === '/organizations').pop();
  assert(
    orgRequest && orgRequest.token === 'registration-token',
    'bind must request organizations with registration token',
  );
  bindOrgPage.onNameChange({ detail: { value: ' 绑定用户 ' } });
  bindOrgPage.onOrganizationChange({ detail: { value: 2 } });
  assert(
    bindOrgPage.data.organizationId === 2 && bindOrgPage.data.organizationLabel === '检修维护部',
    'bind organization cascader must update selection',
  );
  await bindOrgPage.submitProfile();
  const profileRequest = requests.filter((item) => item.url === '/auth/registration').pop();
  assert(profileRequest && profileRequest.data.display_name === '绑定用户', 'bind must trim display name');
  assert(profileRequest.data.organization_id === 2, 'bind must submit selected organization id');
  assert(
    !Object.prototype.hasOwnProperty.call(profileRequest.data, 'department_name'),
    'bind must not submit department_name',
  );
  assert(
    storage.get('miniProgramAccessToken') === 'token-after-bind',
    'bind must store issued access token',
  );
  appGlobalData.authPromise = originalAuthPromise;
  global.__responses = originalResponses;
  storage.delete('miniProgramRegistrationToken');
  storage.delete('miniProgramAccessToken');
  storage.delete('miniProgramUser');

  // ===== 网页扫码登录确认页 =====
  const webLogin = await mountPage('pages/web-login/web-login.js', {
    scene: '0198f3a72c0070008000000000000001',
  });
  assert(webLogin.data.user && webLogin.data.user.display_name === '张三', 'web login reads current user');
  assert(webLogin.data.confirmed === false, 'web login starts unconfirmed');
  assert(
    webLogin.data.title === webLogin.data.i18n.webLoginConfirmTitle &&
      webLogin.data.description === webLogin.data.i18n.webLoginConfirmHint,
    'web login confirm state uses unified title and description',
  );
  await webLogin.confirm();
  const confirmRequest = requests.find(
    (item) => item.url === '/auth/qr-sessions/0198f3a72c0070008000000000000001/confirm',
  );
  assert(confirmRequest && confirmRequest.method === 'POST', 'web login confirm must POST to server');
  assert(
    !confirmRequest.data || !confirmRequest.data.session_id,
    'web login confirm carries session id in the path',
  );
  assert(webLogin.data.confirmed === true, 'web login must switch to confirmed state');
  assert(
    webLogin.data.title === webLogin.data.i18n.webLoginSuccess &&
      webLogin.data.description === webLogin.data.i18n.webLoginSuccessHint,
    'web login confirmed state uses unified title and description',
  );
  let homeRelaunch = '';
  const originalRelaunch = global.wx.reLaunch;
  global.wx.reLaunch = (options) => {
    homeRelaunch = options.url;
  };
  webLogin.goHome();
  global.wx.reLaunch = originalRelaunch;
  assert(homeRelaunch === '/pages/home/home', 'web login confirmed state must offer return home');

  const invalidWebLogin = await mountPage('pages/web-login/web-login.js', { scene: '' });
  assert(invalidWebLogin.data.invalid === true, 'web login without scene must show invalid state');
  assert(
    invalidWebLogin.data.title === invalidWebLogin.data.i18n.webLoginInvalidTitle &&
      invalidWebLogin.data.description === invalidWebLogin.data.i18n.webLoginInvalid,
    'web login invalid state uses unified title and description',
  );

  // ===== 导入时间：绝对时间 + 括号相对时间 =====
  const { importTimeLabel, relativeLabel } = require(path.join(root, 'utils/time.js'));
  const timeNow = new Date('2026-11-10T13:00:00+08:00').getTime();
  assert(
    relativeLabel('2026-11-08T10:00:00+08:00', timeNow) === '2天3时前',
    'relative import time must include days and hours',
  );
  assert(
    importTimeLabel('2026-11-08T10:00:00+08:00', timeNow).endsWith('（2天3时前）'),
    'import time must append the relative label in parentheses',
  );

  // ===== 水印相机：设置归一 / 置顶顺序 / 默认启用开关 =====
  const watermark = require(path.join(root, 'utils/watermark.js'));
  // 空 storage 时回到默认：五项水印都开、没有常用词
  const defaults = watermark.readSettings();
  assert(defaults.words.length === 0 && defaults.pinned.length === 0, 'watermark settings start empty');
  assert(
    watermark.FIELD_KEYS.every((key) => defaults.fields[key] === true),
    'every watermark field must default to enabled',
  );
  // 写入：去空白、去重、丢非字符串；置顶只能指向存在的词
  const savedSettings = watermark.writeSettings({
    words: [' 检修完成 ', '检修完成', '', 42, '待复核'],
    pinned: ['检修完成', '不存在的词'],
    fields: { time: false, date: true },
  });
  assert(
    savedSettings.words.join(',') === '检修完成,待复核',
    'words must be trimmed and deduplicated',
  );
  assert(
    savedSettings.pinned.join(',') === '检修完成',
    'pinned words must be limited to existing words',
  );
  assert(
    savedSettings.fields.time === false && savedSettings.fields.week === true,
    'field toggles must be merged over the defaults',
  );
  // 置顶排序：置顶在前、其余保持原顺序，且不重复出现
  assert(
    watermark.orderedWords({
      words: ['A', 'B', 'C'],
      pinned: ['C', 'A'],
      fields: watermark.defaultFieldEnabled(),
    }).join(',') === 'C,A,B',
    'pinned words must lead in pin order without duplicates',
  );
  // 脏数据（数组 / 非对象 / 非法字段值）必须回落，不能让页面挂掉
  const dirtySettings = watermark.writeSettings({ words: 'oops', pinned: 'oops', fields: ['x'] });
  assert(
    dirtySettings.words.length === 0 && watermark.FIELD_KEYS.every((key) => dirtySettings.fields[key]),
    'corrupt settings must fall back to defaults',
  );
  storage.set(watermark.SETTINGS_STORAGE_KEY, { words: ['甲'], pinned: ['甲'], fields: { time: false } });
  const reread = watermark.readSettings();
  assert(
    reread.words[0] === '甲' && reread.pinned[0] === '甲' && reread.fields.time === false,
    'settings must survive a storage round trip',
  );

  // ===== 水印相机页：四行顺序、开关联动、常用词插入光标处 =====
  storage.set(watermark.SETTINGS_STORAGE_KEY, {
    words: ['例行巡检', '检修完成'],
    pinned: ['检修完成'],
    fields: watermark.defaultFieldEnabled(),
  });
  const cameraPage = loadPage('packages/tools/pages/watermark-camera/watermark-camera.js');
  cameraPage.applySettings();
  cameraPage.refreshClock();
  assert(
    cameraPage.data.words.join(',') === '检修完成,例行巡检',
    'camera must show pinned words first',
  );
  // 时间 → 日期 星期 → 地点 → 文案 的自上而下顺序（buildMarkRows 从下往上落笔，顺序要对上）
  cameraPage.setData({ location: '华星现场', matter: '检修完成' });
  cameraPage.refreshMark();
  const markOrder = cameraPage.buildMarkRows().map((row) => row.text);
  assert(markOrder.length === 4, `four watermark rows expected, got ${markOrder.length}`);
  assert(/^\d{2}:\d{2}:\d{2}$/.test(markOrder[0]), 'time row must come first');
  assert(markOrder[1].includes(cameraPage.data.clock.date), 'date + week row must come second');
  assert(markOrder[2].startsWith('地点'), 'location row must come third');
  assert(markOrder[3] === '检修完成', 'matter row must come last');
  // 拍摄页没有自己的开关入口：项目开关只认「水印设置」页写下的值，
  // 关掉的项目在拍摄页重新读设置后就该消失（对应行的排版顺序不变）。
  assert(typeof cameraPage.toggleField === 'undefined', 'camera page must not keep its own field switches');
  const hiddenSettings = watermark.readSettings();
  hiddenSettings.fields = { time: false, date: true, week: false, location: true, matter: true };
  watermark.writeSettings(hiddenSettings);
  cameraPage.applySettings();
  cameraPage.refreshMark();
  const trimmedRows = cameraPage.buildMarkRows().map((row) => row.text);
  assert(trimmedRows.length === 3, `settings-off fields must drop rows, got ${trimmedRows.length}`);
  assert(
    !trimmedRows[0].includes(cameraPage.data.clock.time) &&
      trimmedRows[0].includes(cameraPage.data.clock.date) &&
      !trimmedRows[0].includes(cameraPage.data.clock.week),
    'settings-off time / week must not reach the date row',
  );
  // 五项全关（脏数据兜底）：没有任何水印行（页面会提示未启用）
  hiddenSettings.fields = { time: false, date: false, week: false, location: false, matter: false };
  storage.set(watermark.SETTINGS_STORAGE_KEY, { words: ['例行巡检'], pinned: [], fields: hiddenSettings.fields });
  cameraPage.applySettings();
  cameraPage.refreshMark();
  assert(cameraPage.buildMarkRows().length === 0, 'all fields off must render no watermark rows');
  // 还原成默认开关，后续用例（常用词插入 / 删除）按四项水印继续
  storage.set(watermark.SETTINGS_STORAGE_KEY, {
    words: ['例行巡检', '检修完成'],
    pinned: ['检修完成'],
    fields: watermark.defaultFieldEnabled(),
  });
  cameraPage.applySettings();
  cameraPage.refreshMark();
  // 常用词插入到光标处，而不是一律追加到末尾
  cameraPage.setData({ matter: 'AB' });
  cameraPage._matterCursor = 1;
  cameraPage.insertWord({ currentTarget: { dataset: { word: 'X' } } });
  assert(cameraPage.data.matter === 'AXB', `insertWord must splice at the caret, got ${cameraPage.data.matter}`);
  assert(cameraPage.data.matterCursor === 2, 'caret must land after the inserted word');
  // 添加常用词：已存在的给出提示、不重复写入
  toasts.length = 0;
  cameraPage.setData({ matter: '检修完成' });
  cameraPage.addWord();
  assert(
    toasts.some((item) => item.message === i18n.t('watermarkWordExisted')),
    'adding an existing word must explain why nothing happened',
  );
  cameraPage.setData({ matter: '新增词语' });
  cameraPage.addWord();
  assert(
    watermark.readSettings().words.includes('新增词语'),
    'adding a new word must persist it to storage',
  );
  // 长按删除：确认后从常用词与置顶里同时移除
  let modalOptions = null;
  const originalShowModal = global.wx.showModal;
  global.wx.showModal = (options) => {
    modalOptions = options;
    options.success({ confirm: true });
  };
  cameraPage.removeWord({ currentTarget: { dataset: { word: '检修完成' } } });
  global.wx.showModal = originalShowModal;
  assert(modalOptions && modalOptions.title === i18n.t('watermarkWordDeleteTitle'), 'delete must confirm first');
  const afterDelete = watermark.readSettings();
  assert(!afterDelete.words.includes('检修完成'), 'deleted word must be gone from words');
  assert(!afterDelete.pinned.includes('检修完成'), 'deleted word must be gone from pinned too');
  // 取消编辑弹层不该顺手切回「先拍后写」：先写后拍下次点快门仍应回到编辑
  cameraPage.setData({ mode: 'write', popupVisible: true });
  cameraPage.onPopupChange({ detail: { visible: false } });
  assert(cameraPage.data.popupVisible === false, 'dismissing the sheet must close it');
  assert(cameraPage.data.mode === 'write', 'dismissing the sheet must keep the current mode');

  // ===== 水印设置页：置顶切换 / 至少保留一项 =====
  storage.set(watermark.SETTINGS_STORAGE_KEY, {
    words: ['甲', '乙'],
    pinned: ['乙'],
    fields: watermark.defaultFieldEnabled(),
  });
  const settingPage = loadPage('packages/tools/pages/watermark-setting/watermark-setting.js');
  settingPage.loadSettings();
  assert(
    settingPage.data.words.map((item) => item.word).join(',') === '乙,甲',
    'settings list must show pinned words first',
  );
  assert(
    settingPage.data.words[0].pinned === true && settingPage.data.words[1].pinned === false,
    'settings rows must expose the pinned flag',
  );
  assert(settingPage.data.fieldRows.length === watermark.FIELD_KEYS.length, 'one switch row per field');
  // 置顶 / 取消置顶
  settingPage.togglePin({ currentTarget: { dataset: { word: '甲' } } });
  assert(watermark.readSettings().pinned.join(',') === '甲,乙', 'pinning must add to the front');
  settingPage.togglePin({ currentTarget: { dataset: { word: '甲' } } });
  assert(watermark.readSettings().pinned.join(',') === '乙', 'unpinning must drop the word');
  // 最后一项不允许关：提示并且状态回退
  const lockedSettings = watermark.readSettings();
  lockedSettings.fields = { time: true, date: false, week: false, location: false, matter: false };
  watermark.writeSettings(lockedSettings);
  settingPage.loadSettings();
  toasts.length = 0;
  settingPage.toggleField({ currentTarget: { dataset: { field: 'time' } }, detail: { value: false } });
  assert(
    toasts.some((item) => item.message === i18n.t('watermarkFieldLockedHint')),
    'turning off the last field must explain why it is blocked',
  );
  assert(watermark.readSettings().fields.time === true, 'the last enabled field must stay on');
  // 恢复默认：五项都开
  settingPage.resetFields();
  assert(
    watermark.FIELD_KEYS.every((key) => watermark.readSettings().fields[key] === true),
    'reset must enable every watermark field again',
  );

  // ===== 智能体：首页 AI 入口 + 独立页面（历史 / 流式 / 停止 / 项目切换 / 不可用态） =====
  {
    const agentApiBaseUrl = require(path.join(root, 'config/api.js')).apiBaseUrl;
    const originalResponses = global.__responses;
    const originalConnectSocket = global.wx.connectSocket;
    const originalShowModal = global.wx.showModal;
    const originalReLaunch = global.wx.reLaunch;
    const originalProjectId = storage.get('currentProjectId');

    const navigatedToAgent = [];
    const originalNavigate = global.wx.navigateTo;
    global.wx.navigateTo = (options) => navigatedToAgent.push(options.url);
    const agentHome = loadPage('pages/home/home.js');
    agentHome.openAgent();
    assert(
      navigatedToAgent.pop() === '/packages/agent/pages/assistant/assistant',
      'home AI FAB must open the assistant page',
    );
    global.wx.navigateTo = originalNavigate;

    storage.set('currentProjectId', 1);
    const nowIso = new Date().toISOString();
    const conversationResponse = {
      id: 5,
      agent_id: 1,
      agent_name: '申购助手',
      title: '查计划',
      created_at: nowIso,
      updated_at: nowIso,
      items: [
        {
          id: 5,
          agent_id: 1,
          agent_name: '申购助手',
          title: '查计划',
          created_at: nowIso,
          updated_at: nowIso,
        },
      ],
      page: 1,
      page_size: 100,
      total: 1,
    };
    const completeDetail = {
      id: 5,
      agent_id: 1,
      agent_name: '申购助手',
      title: '查计划',
      created_at: nowIso,
      updated_at: nowIso,
      messages: [
        {
          id: 1,
          role: 'user',
          content: '查计划',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [],
          created_at: nowIso,
        },
        {
          id: 2,
          role: 'assistant',
          content: '查询完成',
          status: 'COMPLETE',
          error_message: null,
          tool_trace: [
            {
              id: 'call_1',
              name: 'purchase_search_plans',
              title: '按阶段查询申购计划',
              status: 'done',
              duration_ms: 12,
            },
          ],
          created_at: nowIso,
        },
      ],
    };
    global.__responses = {
      '/projects': [
        { id: 1, name: '华星现有项目', enabled: true, is_default: true },
        { id: 2, name: '二期项目', enabled: true, is_default: false },
      ],
      '/agent/agents': {
        items: [
          {
            id: 1,
            name: '申购助手',
            description: '查询申购计划与记录',
            system_prompt: '',
            enabled: true,
            usable: true,
            version: 1,
            updated_at: nowIso,
          },
        ],
        llm_configured: true,
        tool_count: 11,
      },
      '/agent/profile': {
        name: '申购助手',
        description: '查询申购计划与记录',
        available: true,
        unavailable_reason: '',
        tool_count: 11,
        llm_configured: true,
      },
      '/agent/conversations': conversationResponse,
      '/agent/conversations/5': completeDetail,
    };

    const sockets = [];
    let onTurnStart = null;
    global.wx.connectSocket = (options) => {
      const task = {
        url: options.url,
        sent: [],
        closed: false,
        handlers: {},
        onOpen(fn) {
          this.handlers.open = fn;
        },
        onMessage(fn) {
          this.handlers.message = fn;
        },
        onClose(fn) {
          this.handlers.close = fn;
        },
        onError(fn) {
          this.handlers.error = fn;
        },
        emit(frame) {
          if (this.handlers.message) {
            this.handlers.message({ data: JSON.stringify(frame) });
          }
        },
        send(payload) {
          const message = JSON.parse(payload.data);
          this.sent.push(message);
          if (message.type === 'auth') {
            setTimeout(() => this.emit({ type: 'ready', protocol: 1, project_id: 1 }), 0);
          } else if (message.type === 'turn.start') {
            this.turn = message;
            if (onTurnStart) onTurnStart(this, message);
          }
        },
        close() {
          this.closed = true;
        },
      };
      sockets.push(task);
      setTimeout(() => {
        if (task.handlers.open) task.handlers.open();
      }, 0);
      return task;
    };

    const agentPage = await mountPage('packages/agent/pages/assistant/assistant.js');
    assert(agentPage.data.agentName === '申购助手', 'assistant page must load available agents');
    assert(agentPage.data.activeAgentId === 1, 'assistant page must select the first available agent');
    assert(
      agentPage.data.agents.length === 1 && agentPage.data.agents[0].name === '申购助手',
      'assistant page must expose usable agents',
    );
    assert(
      agentPage.data.suggestions === undefined && agentPage.data.unavailableReason === undefined,
      'assistant page must not render prompt templates or tip text',
    );
    assert(
      agentPage.data.projectId === undefined && agentPage.openProjectPicker === undefined,
      'assistant page must not expose project switching or require a project',
    );
    assert(agentPage.data.canSend === true, 'assistant page must allow sending when ready');
    assert(agentPage.data.conversations.length === 1, 'assistant page must load conversation history');

    agentPage.onInput({ detail: { value: '查计划' } });
    assert(agentPage.data.sendDisabled === false, 'typing a message must enable send');
    onTurnStart = (task, message) => {
      setTimeout(() => {
        task.emit({
          type: 'turn.event',
          turn_id: message.turn_id,
          conversation_id: message.conversation_id,
          event: 'tool',
          data: {
            id: 'call_1',
            name: 'purchase_search_plans',
            title: '按阶段查询申购计划',
            status: 'running',
            error: '参数校验失败：ref 无效',
          },
        });
        task.emit({
          type: 'turn.event',
          turn_id: message.turn_id,
          conversation_id: message.conversation_id,
          event: 'delta',
          data: { text: '<think>先想</think>查询' },
        });
      }, 0);
    };
    const firstSend = agentPage.sendMessage();
    await waitFor(() => agentPage.data.streaming === true, 'assistant streaming starts');
    await waitFor(
      () =>
        agentPage.data.messages.length === 2 &&
        agentPage.data.messages[1].content === '查询',
      'assistant delta applied',
    );
    assert(agentPage.data.messages[1].tool_trace[0].status === 'running', 'tool running event shown');
    assert(
      !('error' in agentPage.data.messages[1].tool_trace[0]),
      'tool trace must not expose raw error details',
    );
    assert(
      agentPage.data.messages[1].content === '查询' &&
        agentPage.data.messages[1].thinkingText === '先想' &&
        agentPage.data.messages[1].hasThinking === true,
      'think block must be split from visible content while streaming',
    );
    assert(
      agentPage.data.messages[1].thinkingExpanded === true,
      'thinking process must auto expand while streaming',
    );
    agentPage.toggleThinking({
      currentTarget: { dataset: { id: agentPage.data.messages[1].id } },
    });
    assert(agentPage.data.messages[1].thinkingExpanded === false, 'tapping collapses thinking process');
    agentPage.toggleThinking({
      currentTarget: { dataset: { id: agentPage.data.messages[1].id } } },
    );
    assert(
      agentPage.data.messages[1].thinkingExpanded === true,
      'tapping expands thinking process again',
    );
    const firstSocket = sockets[sockets.length - 1];
    assert(firstSocket.url.includes('/agent/ws?project_id=1'), 'assistant must connect WS with project_id');
    assert(firstSocket.sent[0].type === 'auth', 'assistant WS must authenticate in first frame');
    const turn = firstSocket.turn;
    firstSocket.emit({
      type: 'turn.event',
      turn_id: turn.turn_id,
      conversation_id: turn.conversation_id,
      event: 'tool',
      data: {
        id: 'call_1',
        name: 'purchase_search_plans',
        title: '按阶段查询申购计划',
        status: 'done',
        duration_ms: 12,
      },
    });
    firstSocket.emit({
      type: 'turn.event',
      turn_id: turn.turn_id,
      conversation_id: turn.conversation_id,
      event: 'done',
      data: { conversation_id: 5, message_id: 2, status: 'COMPLETE' },
    });
    assert(
      agentPage.data.messages[1].thinkingExpanded === false,
      'thinking process must auto collapse once the answer completes',
    );
    await firstSend;
    assert(agentPage.data.streaming === false, 'streaming must end after done');
    assert(agentPage.data.messages[1].content === '查询完成', 'after turn must reload persisted messages');
    assert(agentPage.data.messages[1].tool_trace[0].status === 'done', 'persisted tool trace shown');

    // 停止生成：发 turn.cancel，收到 INTERRUPTED 后落库展示
    global.__responses['/agent/conversations/5'] = {
      ...completeDetail,
      messages: [
        completeDetail.messages[0],
        {
          ...completeDetail.messages[1],
          content: '',
          status: 'INTERRUPTED',
          error_message: '已停止生成',
          tool_trace: [],
        },
      ],
    };
    agentPage.newConversation();
    onTurnStart = null;
    agentPage.onInput({ detail: { value: '再查' } });
    const stopSend = agentPage.sendMessage();
    await waitFor(
      () =>
        sockets.filter((item) => item.sent.filter((frame) => frame.type === 'turn.start').length >= 2)
          .length > 0,
      'second turn started',
    );
    const secondSocket = sockets[sockets.length - 1];
    const secondTurn = secondSocket.turn;
    agentPage.onStopTap();
    assert(
      secondSocket.sent.some(
        (frame) => frame.type === 'turn.cancel' && frame.turn_id === secondTurn.turn_id,
      ),
      'stop must send turn.cancel for the active turn',
    );
    secondSocket.emit({
      type: 'turn.event',
      turn_id: secondTurn.turn_id,
      conversation_id: secondTurn.conversation_id,
      event: 'error',
      data: { code: 'AGENT_INTERRUPTED', message: '已停止生成' },
    });
    secondSocket.emit({
      type: 'turn.event',
      turn_id: secondTurn.turn_id,
      conversation_id: secondTurn.conversation_id,
      event: 'done',
      data: { conversation_id: 5, message_id: 4, status: 'INTERRUPTED' },
    });
    await stopSend;
    assert(agentPage.data.messages[1].status === 'INTERRUPTED', 'stopped reply must show interrupted');

    // 历史会话选择 / 删除 / 项目切换
    global.__responses['/agent/conversations/5'] = completeDetail;
    agentPage.openHistory();
    assert(agentPage.data.historyVisible === true, 'history sheet must open');
    agentPage.selectConversation({ currentTarget: { dataset: { id: 5 } } });
    await waitFor(
      () => agentPage.data.detailLoading === false && agentPage.data.messages.length === 2,
      'conversation detail loaded',
    );
    assert(agentPage.data.messages[1].content === '查询完成', 'conversation detail messages shown');
    global.__responses['/agent/conversations/5'] = {
      ...completeDetail,
      messages: [
        completeDetail.messages[0],
        {
          ...completeDetail.messages[1],
          content: '<think>先分析<think>再确认</think>最终回答',
        },
      ],
    };
    agentPage.selectConversation({ currentTarget: { dataset: { id: 5 } } });
    await waitFor(
      () =>
        agentPage.data.detailLoading === false &&
        agentPage.data.messages[1] &&
        agentPage.data.messages[1].content === '最终回答',
      'persisted think content collapsed',
    );
    assert(
      agentPage.data.messages[1].thinkingText === '先分析再确认' &&
        agentPage.data.messages[1].hasThinking === true &&
        agentPage.data.messages[1].thinkingExpanded === false,
      'persisted think blocks must be folded into thinking text',
    );
    // 仅正在生成的最后一条回复自动展开思考过程，历史消息保持折叠
    let followUpTurn = null;
    onTurnStart = (task, message) => {
      followUpTurn = { task, message };
    };
    agentPage.onInput({ detail: { value: '继续查' } });
    const followUpSend = agentPage.sendMessage();
    await waitFor(() => followUpTurn !== null, 'follow-up turn started');
    followUpTurn.task.emit({
      type: 'turn.event',
      turn_id: followUpTurn.message.turn_id,
      conversation_id: followUpTurn.message.conversation_id,
      event: 'delta',
      data: {
        text: '<think>新的思考</think>新的回答\n![示意图](/api/v1/files/images/file-demo)',
      },
    });
    assert(
      agentPage.data.messages.length === 4 &&
        agentPage.data.messages[1].thinkingExpanded === false &&
        agentPage.data.messages[3].thinkingExpanded === true &&
        agentPage.data.messages[3].thinkingText === '新的思考',
      'only the latest streaming reply must auto expand its thinking process',
    );
    assert(
      agentPage.data.messages[3].content.includes(
        `![示意图](${agentApiBaseUrl}/files/images/file-demo)`,
      ),
      'assistant markdown image urls must resolve against the api base',
    );
    followUpTurn.task.emit({
      type: 'turn.event',
      turn_id: followUpTurn.message.turn_id,
      conversation_id: followUpTurn.message.conversation_id,
      event: 'done',
      data: { conversation_id: 5, message_id: 4, status: 'INTERRUPTED' },
    });
    assert(
      agentPage.data.messages[3].thinkingExpanded === false,
      'follow-up thinking process must collapse after the answer ends',
    );
    await followUpSend;
    global.__responses['/agent/conversations/5'] = completeDetail;
    let modalOptions = null;
    global.wx.showModal = (options) => {
      modalOptions = options;
      options.success({ confirm: true });
    };
    agentPage.deleteConversation({ currentTarget: { dataset: { id: 5 } } });
    assert(modalOptions && modalOptions.title === i18n.t('agentDeleteTitle'), 'delete must confirm first');
    await waitFor(() => agentPage.data.conversations.length === 0, 'conversation deleted');
    assert(
      requests.some(
        (item) => item.url === '/agent/conversations/5' && item.method === 'DELETE',
      ),
      'delete must call DELETE conversation endpoint',
    );

    // 语音输入：WechatSI 插件识别结果追加到输入框，再次点击结束录音
    const originalRequirePlugin = global.requirePlugin;
    const originalAuthorize = global.wx.authorize;
    const originalGetSetting = global.wx.getSetting;
    const voiceManager = {
      onStart: null,
      onStop: null,
      onError: null,
      started: null,
      stopCount: 0,
      autoStart: true,
      start(options) {
        this.started = options;
        if (this.autoStart && this.onStart) this.onStart({ msg: 'Ok' });
      },
      stop() {
        this.stopCount += 1;
      },
    };
    global.requirePlugin = (name) => {
      assert(name === 'WechatSI', 'voice input must load the WechatSI plugin');
      return { getRecordRecognitionManager: () => voiceManager };
    };
    global.wx.getSetting = (options) => options.success({ authSetting: {} });
    global.wx.authorize = (options) => options.success();
    agentPage.setData({
      messageInput: '',
      voiceState: 'idle',
      recordPermissionDenied: false,
    });
    await agentPage.onVoiceTap();
    assert(voiceManager.started && voiceManager.started.lang === 'zh_CN', 'voice input must start zh_CN recognition');
    assert(agentPage.data.voiceState === 'recording', 'voice recording state must be visible');
    assert(
      agentPage.data.composerPlaceholder === i18n.t('agentVoiceRecordingHint'),
      'recording placeholder must guide the user to stop',
    );
    assert(agentPage.data.sendDisabled === true, 'send must be disabled while recording');
    voiceManager.onStop({ result: '查一下最近的申购计划' });
    assert(agentPage.data.voiceState === 'idle', 'voice stop must clear recording state');
    assert(agentPage.data.messageInput === '查一下最近的申购计划', 'voice result must append to the input');
    assert(agentPage.data.sendDisabled === false, 'voice result must enable send');

    // 未收到 onStart 就再次点击：先挂起停止，等插件真正开始后立刻停止
    voiceManager.autoStart = false;
    voiceManager.stopCount = 0;
    voiceManager.started = null;
    await agentPage.onVoiceTap();
    assert(agentPage.data.voiceState === 'starting', 'voice start must be observable');
    await agentPage.onVoiceTap();
    assert(agentPage.data.voiceState === 'stopping', 'second tap before onStart must wait to stop');
    assert(voiceManager.stopCount === 0, 'stop must not be sent before the plugin starts');
    voiceManager.onStart({ msg: 'Ok' });
    assert(voiceManager.stopCount === 1, 'pending stop must stop once onStart arrives');
    voiceManager.onStop({ result: '' });
    assert(agentPage.data.voiceState === 'idle', 'empty voice result must reset voice state');

    // 插件报错后恢复空闲，并能再次识别
    voiceManager.autoStart = true;
    await agentPage.onVoiceTap();
    voiceManager.onError({ msg: '识别失败' });
    assert(agentPage.data.voiceState === 'idle', 'voice error must reset voice state');
    await agentPage.onVoiceTap();
    assert(agentPage.data.voiceState === 'recording', 'voice input must be usable after an error');
    voiceManager.onStop({ result: '' });

    // 插件初始化失败不永久禁用，下一次点击可以重试
    agentPage.voiceManager = null;
    global.requirePlugin = () => {
      throw new Error('plugin unavailable');
    };
    toasts.length = 0;
    await agentPage.onVoiceTap();
    assert(agentPage.data.voiceState === 'idle', 'plugin failure must not enter recording state');
    assert(
      toasts.some((item) => item.message === i18n.t('agentVoiceUnavailable')),
      'plugin failure must show an unavailable toast',
    );
    global.requirePlugin = (name) => {
      assert(name === 'WechatSI', 'voice retry must load the WechatSI plugin');
      return { getRecordRecognitionManager: () => voiceManager };
    };
    await agentPage.onVoiceTap();
    assert(agentPage.data.voiceState === 'recording', 'voice plugin failure must allow retry');
    voiceManager.onStop({ result: '' });

    // 权限被拒绝：不启动录音并显示去设置入口；打开设置授权后自动收起提示
    global.wx.getSetting = (options) =>
      options.success({ authSetting: { 'scope.record': false } });
    voiceManager.started = null;
    await agentPage.onVoiceTap();
    assert(agentPage.data.recordPermissionDenied === true, 'denied permission must show settings guidance');
    assert(voiceManager.started === null, 'denied permission must not start recording');
    agentPage.onOpenSetting({ detail: { authSetting: { 'scope.record': true } } });
    assert(agentPage.data.recordPermissionDenied === false, 'granted permission must hide settings guidance');

    global.requirePlugin = originalRequirePlugin;
    global.wx.authorize = originalAuthorize;
    if (originalGetSetting === undefined) {
      delete global.wx.getSetting;
    } else {
      global.wx.getSetting = originalGetSetting;
    }

    agentPage.onUnload();

    // 不可用状态：模型未配置时禁用发送并展示原因
    global.__responses['/agent/agents'] = {
      items: [
        {
          id: 1,
          name: '申购助手',
          description: '',
          system_prompt: '',
          enabled: true,
          usable: true,
          version: 1,
          updated_at: nowIso,
        },
      ],
      llm_configured: false,
      tool_count: 0,
    };
    const unavailablePage = await mountPage('packages/agent/pages/assistant/assistant.js');
    assert(unavailablePage.data.llmConfigured === false, 'unavailable state must reflect model config');
    assert(unavailablePage.data.canSend === false, 'unavailable agent must disable sending');
    unavailablePage.onUnload();

    // 无 ai:use 权限：首页不展示 AI 入口，直接打开智能体页面也只显示无权限提示且不请求接口
    const appData = global.getApp().globalData;
    const authSession = await appData.authPromise;
    const savedUserPermissions = appData.user.permissions;
    const savedSessionPermissions = authSession.user.permissions;
    appData.user.permissions = savedUserPermissions.filter((key) => key !== 'ai:use');
    authSession.user.permissions = savedSessionPermissions.filter((key) => key !== 'ai:use');
    const restrictedHome = loadPage('pages/home/home.js');
    void restrictedHome.onLoad();
    await waitFor(
      () => restrictedHome.data.featureReady || restrictedHome.data.loadFailed,
      'home session without ai permission',
    );
    assert(restrictedHome.data.entryVisible.agent === false, 'missing ai:use must hide the AI entry');
    const homeNavigated = [];
    const savedNavigate = global.wx.navigateTo;
    global.wx.navigateTo = (options) => homeNavigated.push(options.url);
    restrictedHome.openAgent();
    assert(homeNavigated.length === 0, 'missing ai:use must not navigate to the assistant page');
    global.wx.navigateTo = savedNavigate;
    requests.length = 0;
    const restrictedAgentPage = await mountPage('packages/agent/pages/assistant/assistant.js');
    assert(restrictedAgentPage.data.noPermission === true, 'missing ai:use must show noPermission');
    assert(restrictedAgentPage.data.loading === false, 'no-permission state must leave loading');
    assert(
      !requests.some((item) => String(item.url || '').startsWith('/agent/')),
      'no-permission assistant page must not request agent endpoints',
    );
    restrictedAgentPage.openHistory();
    assert(restrictedAgentPage.data.historyVisible === false, 'no-permission page must hide history');
    restrictedAgentPage.onUnload();
    appData.user.permissions = savedUserPermissions;
    authSession.user.permissions = savedSessionPermissions;

    global.__responses = originalResponses;
    global.wx.connectSocket = originalConnectSocket;
    global.wx.showModal = originalShowModal;
    global.wx.reLaunch = originalReLaunch;
    if (originalProjectId === undefined || originalProjectId === '') {
      storage.delete('currentProjectId');
    } else {
      storage.set('currentProjectId', originalProjectId);
    }
  }

  console.log('Mini Program page logic check passed.');
}

run().catch((error) => {
  console.error(error.stack || error.message);
  process.exit(1);
});
