const fs = require('fs');
const path = require('path');

const root = path.resolve(__dirname, '..');

function read(relativePath) {
  return fs.readFileSync(path.join(root, relativePath), 'utf8');
}

// 接口域名不进版本库：本地从 config/index.example.js 复制，CI 上传前由工作流用 Secret 生成。
// 配置只填域名（origin），/api/v1 前缀由 config/api.js 统一追加。
const apiConfigPath = path.join(root, 'config/index.js');
if (!fs.existsSync(apiConfigPath)) {
  throw new Error(
    '缺少 config/index.js：请复制 config/index.example.js 为 config/index.js 并填写接口域名（CI 由 MINIPROGRAM_API_BASE_URL 生成）。',
  );
}
const { apiBaseUrl: configuredApiBaseUrl } = require(apiConfigPath);
if (!/^https:\/\/[^/]+$/.test(configuredApiBaseUrl) || /example\.com/i.test(configuredApiBaseUrl)) {
  throw new Error(
    'config/index.js 的 apiBaseUrl 只填接口域名（https://<域名>，不带路径与结尾斜杠，不能是模板占位值）。',
  );
}
const { apiBaseUrl } = require(path.join(root, 'config/api.js'));
if (apiBaseUrl !== `${configuredApiBaseUrl}/api/v1`) {
  throw new Error('/api/v1 前缀必须由 config/api.js 统一追加。');
}
// 独立分包不能 require 主包 config：每次 check 前同步生成 AI 分包自己的接口配置。
const { syncAiConfig } = require('./sync-ai-config');
syncAiConfig();

const appConfig = JSON.parse(read('app.json'));
JSON.parse(read('project.config.json'));

// 弱网策略与网页端保持同一套参数（600ms × 1.5、首次 + 5 次重试、只重试网络类失败），
// 并给写请求带幂等键；这些常量被误改时不会报错，只会静默改变重试行为，所以在这里守住。
const requestSource = read('utils/request.js');
for (const [pattern, message] of [
  [/const MAX_ATTEMPTS = 6;/, '弱网重试次数必须是首次 + 5 次（MAX_ATTEMPTS = 6）'],
  [/const BASE_DELAY_MS = 600;/, '弱网退避必须从 600ms 起步'],
  [/const DELAY_FACTOR = 1\.5;/, '弱网退避必须每次 ×1.5'],
  [/const RETRYABLE_STATUS = \[408, 502, 503, 504\];/, '只允许重试网络类状态码 408/502/503/504'],
  [/Idempotency-Key/, '写请求必须带 Idempotency-Key'],
  [/miniProgramAccessToken/, '请求必须使用统一登录令牌'],
]) {
  if (!pattern.test(requestSource)) throw new Error(message);
}
if (requestSource.includes('tokenType')) {
  throw new Error('小程序只使用统一登录令牌，不能再按接口区分 tokenType。');
}

// 页面清单以 app.json 为准，避免检查清单与实际页面漂移。
const pages = appConfig.pages.map((page) => page.replace(/^pages\//, ''));
const requiredFiles = ['app.js', 'app.json', 'app.wxss', 'theme.wxss'];
const mainPages = appConfig.pages;
const subPages = (appConfig.subPackages || []).flatMap((sub) => sub.pages.map((page) => `${sub.root}/${page}`));
const allPages = [...mainPages, ...subPages];
const pageDirs = {};
for (const page of allPages) pageDirs[page.split('/').slice(-2).join('/')] = page;
/** 页面 key（`inventory/inventory` 或完整 `pages/home/home`）→ 相对小程序根的目录。 */
function pageDir(key) {
  const dir = pageDirs[key.split('/').slice(-2).join('/')];
  if (!dir) throw new Error(`Unknown page key: ${key}`);
  return dir;
}
const sharedComponents = [
  'app-navbar/app-navbar',
  'copy-text/copy-text',
  'material-summary-card/material-summary-card',
];
for (const page of allPages) {
  for (const extension of ['js', 'json', 'wxml', 'wxss']) {
    requiredFiles.push(`${page}.${extension}`);
  }
}
for (const component of sharedComponents) {
  for (const extension of ['js', 'json', 'wxml', 'wxss']) {
    requiredFiles.push(`components/${component}.${extension}`);
  }
}

for (const file of requiredFiles) {
  if (!fs.existsSync(path.join(root, file))) {
    throw new Error(`Missing required file: ${file}`);
  }
}

const pageConfigs = allPages.map((page) => JSON.parse(read(`${page}.json`)));

if (appConfig.pages[0] !== 'pages/home/home') {
  throw new Error('Mini Program home page must be pages/home/home.');
}
if (appConfig.pages.some((page) => page.endsWith('/index'))) {
  throw new Error('Mini Program pages must use semantic file names.');
}
if (!appConfig.window || appConfig.window.navigationStyle !== 'custom') {
  throw new Error('Mini Program must use navigationStyle: custom with the shared app-navbar.');
}
{
  const wechatSI = appConfig.plugins && appConfig.plugins.WechatSI;
  if (
    !wechatSI ||
    wechatSI.provider !== 'wx069ba97219f66d99' ||
    wechatSI.version !== '0.3.5'
  ) {
    throw new Error('app.json must configure the WechatSI 0.3.5 voice recognition plugin.');
  }
  const assistantMarkup = read('packages/agent/pages/assistant/assistant.wxml');
  if (
    !assistantMarkup.startsWith('<app-navbar ') ||
    !assistantMarkup.includes('i18n.agentHistoryAction') ||
    !assistantMarkup.includes('bind:action="openHistory"')
  ) {
    throw new Error('The assistant page must expose conversation history from the navbar action.');
  }
  if (!assistantMarkup.includes('noPermission')) {
    throw new Error('The assistant page must hide its content for users without ai:use permission.');
  }
  if (assistantMarkup.includes('assistant-topbar')) {
    throw new Error('The assistant page must not render the redundant identity topbar.');
  }
  const assistantScript = read('packages/agent/pages/assistant/assistant.js');
  if (!assistantScript.includes('canUseAgent')) {
    throw new Error('The assistant page must check ai:use permission before loading.');
  }
  if (
    !assistantScript.includes("requirePlugin('WechatSI')") ||
    !assistantScript.includes("scope: 'scope.record'")
  ) {
    throw new Error('The assistant page must integrate WechatSI voice input with microphone permission.');
  }
  if (!assistantMarkup.includes('open-type="openSetting"')) {
    throw new Error('The assistant page must offer an openSetting button when microphone permission is denied.');
  }
}

const appScript = read('app.js');
if (!appScript.includes('onPageNotFound()') || !appScript.includes("'/pages/home/home'")) {
  throw new Error('Mini Program must redirect missing pages to home.');
}

// ============ 深色模式（外观三档） ============
const themeConfig = JSON.parse(read('theme.json'));
const windowConfig = appConfig.window || {};
const themeVariables = [];
for (const [key, value] of Object.entries(windowConfig)) {
  if (typeof value === 'string' && value.startsWith('@')) themeVariables.push([key, value.slice(1)]);
}
for (const key of ['backgroundColor', 'backgroundTextStyle', 'navigationBarBackgroundColor', 'navigationBarTextStyle']) {
  if (!themeVariables.some(([name]) => name === key)) {
    throw new Error(`Mini Program window.${key} must reference a theme.json variable.`);
  }
}
if (appConfig.darkmode !== true) {
  throw new Error('Mini Program must enable app.json darkmode to read the system theme.');
}
if (appConfig.themeLocation !== 'theme.json') {
  throw new Error('Mini Program themeLocation must point to theme.json.');
}
if (!themeConfig.light || !themeConfig.dark) {
  throw new Error('theme.json must define both light and dark palettes.');
}
const themeKeys = Object.keys(themeConfig.light).sort();
if (JSON.stringify(themeKeys) !== JSON.stringify(Object.keys(themeConfig.dark).sort())) {
  throw new Error('theme.json light and dark palettes must define the same variables.');
}
if (themeConfig.light.bgColor !== '#f3f3f3' || themeConfig.dark.bgColor !== '#181818') {
  throw new Error('Mini Program native background must match the official TDesign page tokens.');
}
for (const [key, name] of themeVariables) {
  if (!(name in themeConfig.light) || !(name in themeConfig.dark)) {
    throw new Error(`Mini Program window.${key} references unknown theme variable: ${name}`);
  }
}

// 地理位置接口必须在 app.json 声明 requiredPrivateInfos，否则真机调用直接失败（开发者工具只告警）。
const locationApiNames = [
  'getFuzzyLocation',
  'getLocation',
  'onLocationChange',
  'startLocationUpdateBackground',
  'startLocationUpdate',
  'chooseLocation',
  'choosePoi',
];
const declaredPrivateInfos = appConfig.requiredPrivateInfos || [];
for (const page of allPages) {
  const pageScript = read(`${page}.js`);
  const missing = locationApiNames.filter(
    (name) =>
      new RegExp(`wx\\.${name}\\s*\\(`).test(pageScript) && !declaredPrivateInfos.includes(name),
  );
  if (missing.length) {
    throw new Error(
      `app.json requiredPrivateInfos is missing ${missing.join(', ')} used by pages/${page}.js.`,
    );
  }
}

/** 取出选择器对应的样式块内容（选择器顶格书写、块以顶格 `}` 结束）。 */
function styleBlock(styles, selector) {
  const start = styles.indexOf(`\n${selector} {`);
  if (start < 0) return null;
  const bodyStart = styles.indexOf('{', start) + 1;
  const end = styles.indexOf('\n}', bodyStart);
  if (end < 0) return null;
  return styles.slice(bodyStart, end);
}

function tokenNames(block) {
  return (block.match(/--[a-z0-9-]+(?=:)/g) || []).sort();
}

const appStyles = read('app.wxss');
const themeStyles = read('theme.wxss');
if (!appStyles.includes('@import "theme.wxss";')) {
  throw new Error('app.wxss must import the official TDesign theme.wxss.');
}
for (const snippet of [
  '@media (prefers-color-scheme: light)',
  '@media (prefers-color-scheme: dark)',
  '--td-brand-color-7',
  '--td-bg-color-page',
  '--td-text-color-primary',
]) {
  if (!themeStyles.includes(snippet)) {
    throw new Error(`theme.wxss must keep the official TDesign theme token: ${snippet}`);
  }
}
const aliasBlock = styleBlock(appStyles, 'page, .page');
if (!aliasBlock) {
  throw new Error('app.wxss must define the project token aliases on page, .page.');
}
const appTokenNames = tokenNames(aliasBlock).filter((name) => name.startsWith('--app-'));
if (appTokenNames.length < 40 || appTokenNames.length !== new Set(appTokenNames).size) {
  throw new Error('app.wxss must define every --app-* alias exactly once.');
}
for (const token of [
  '--app-bg: var(--td-bg-color-page)',
  '--app-surface: var(--td-bg-color-container)',
  '--app-brand: var(--td-brand-color)',
  '--app-text-strong: var(--td-text-color-primary)',
  '--td-picker-transparent-color: var(--app-transparent)',
  '--td-radius-default: 18rpx',
]) {
  if (!appStyles.includes(token)) {
    throw new Error(`app.wxss is missing the theme alias: ${token}`);
  }
}
if (appStyles.includes('.theme-dark') || appStyles.includes('@media (prefers-color-scheme')) {
  throw new Error('app.wxss must not keep manual theme scopes or media queries; use theme.wxss.');
}

function listStyles(dir) {
  return fs
    .readdirSync(path.join(root, dir))
    .flatMap((entry) => {
      const relative = `${dir}/${entry}`;
      if (!fs.statSync(path.join(root, relative)).isDirectory()) return [];
      return fs
        .readdirSync(path.join(root, relative))
        .filter((name) => name.endsWith('.wxss'))
        .map((name) => `${relative}/${name}`);
    });
}

// 页面与组件样式只引用令牌，颜色字面量只允许出现在 theme.wxss 的官方令牌里。
for (const file of listStyles('pages').concat(listStyles('components'))) {
  const styles = read(file);
  const literal = styles.match(/#[0-9a-fA-F]{3,8}\b|rgba?\(/);
  if (literal) {
    throw new Error(`${file} must not hardcode colors, found: ${literal[0]}`);
  }
  if (styles.includes('prefers-color-scheme')) {
    throw new Error(`${file} must not switch themes with media queries; use the theme variables.`);
  }
}
for (const file of ['app.wxss'].concat(listStyles('pages'), listStyles('components'))) {
  if (read(file).includes('tdesign-miniprogram/common/style/theme')) {
    throw new Error(`${file} must not import the TDesign media-query theme files.`);
  }
}

// 引用的 --app-* 令牌必须在 alias 块里定义，避免拼错令牌名后静默失效。
for (const file of ['app.wxss'].concat(listStyles('pages'), listStyles('components'))) {
  for (const name of new Set(read(file).match(/var\((--app-[a-z0-9-]+)/g) || [])) {
    const token = name.replace('var(', '');
    if (!appTokenNames.includes(token)) {
      throw new Error(`${file} references an undefined theme token: ${token}`);
    }
  }
}

// 项目作为列表筛选条件：申购计划 / 申购记录在筛选面板里选项目（默认全部项目），
// 物料编码库是全局数据不带项目筛选；独立的 project-switcher 组件已移除。
{
  const profileScript = read('pages/profile/profile.js');
  const profileMarkup = read('pages/profile/profile.wxml');
  if (
    !profileScript.includes('getApp().globalData.authPromise') ||
    profileScript.includes('openProjectPicker') ||
    profileMarkup.includes('openProjectPicker') ||
    profileMarkup.includes('i18n.currentProject')
  ) {
    throw new Error('The profile page must keep user info and must not host project switching.');
  }
  if (fs.existsSync(path.join(root, 'components/project-switcher'))) {
    throw new Error('components/project-switcher must be removed: project is a list filter.');
  }
  for (const page of [
    'packages/procurement/pages/purchase-plans/purchase-plans',
    'packages/procurement/pages/purchase-records/purchase-records',
    'packages/procurement/pages/material-codes/material-codes',
  ]) {
    const markup = read(`${page}.wxml`);
    const config = JSON.parse(read(`${page}.json`));
    if (
      markup.includes('<project-switcher') ||
      JSON.stringify(config.usingComponents || {}).includes('project-switcher')
    ) {
      throw new Error(`${page} must not host the removed project switcher.`);
    }
  }
  for (const page of [
    'packages/procurement/pages/purchase-plans/purchase-plans',
    'packages/procurement/pages/purchase-records/purchase-records',
  ]) {
    const script = read(`${page}.js`);
    for (const snippet of [
      "require('../../../../utils/project')",
      'ensureProject',
      'getEnabledProjects',
      "key: 'project'",
      "param: 'project_id'",
      'defaultValue: PROJECT_FILTER_ALL',
    ]) {
      if (!script.includes(snippet)) {
        throw new Error(`${page}.js must add the project list filter: ${snippet}`);
      }
    }
  }
  const materialCodesScript = read('packages/procurement/pages/material-codes/material-codes.js');
  if (materialCodesScript.includes('project_id') || materialCodesScript.includes('filterProject')) {
    throw new Error('material-codes must stay global without a project filter.');
  }
  for (const file of [
    'pages/profile/profile.wxml',
    'pages/profile/profile.json',
    'packages/agent/pages/assistant/assistant.wxml',
  ]) {
    if (read(file).includes('project-switcher') || read(file).includes('project-count')) {
      throw new Error(`${file} must not host project switching outside procurement.`);
    }
  }
  if (read('pages/profile/profile.wxml').includes('<t-picker')) {
    throw new Error('The profile page must not keep the project picker.');
  }
  // 首页只保留入口：操作员徽标整块跳转个人信息页，弹窗与页面内选择器退场；
  // 项目解析与「已切换项目」提示仍由首页 onShow 承担。
  const homeScript = read('pages/home/home.js');
  const homeMarkup = read('pages/home/home.wxml');
  if (!homeMarkup.includes('bind:tap="openProfile"') || !homeScript.includes('/pages/profile/profile')) {
    throw new Error('The home operator badge must navigate to the profile page.');
  }
  if (homeMarkup.includes('user-profile-popup') || homeMarkup.includes('<t-popup') || homeMarkup.includes('<t-picker')) {
    throw new Error('The home page must not keep the profile popup or the project picker.');
  }
  if (!homeScript.includes('ensureProject') || !homeScript.includes('takeProjectSwitchNotice')) {
    throw new Error('pages/home/home.js must keep project resolution and the switch notice.');
  }
  if (
    !homeMarkup.includes('class="agent-fab"') ||
    !homeMarkup.includes('name="ai-1"') ||
    !homeMarkup.includes('bind:tap="openAgent"') ||
    !homeScript.includes('/packages/agent/pages/assistant/assistant')
  ) {
    throw new Error('The home bottom-left FAB must be the AI assistant entry.');
  }
  if (homeMarkup.includes('open-type="share"') && homeMarkup.includes('share-fab')) {
    throw new Error('The home share FAB must be replaced by the AI assistant FAB.');
  }
}

// 首页入口要等登录态与功能配置同时返回：加载期间只渲染加载态，不提前铺功能入口。
{
  const homeScript = read('pages/home/home.js');
  const homeMarkup = read('pages/home/home.wxml');
  for (const snippet of ['loadSession', 'loadFailed', 'retryLoad', 'featureReady: false']) {
    if (!homeScript.includes(snippet)) {
      throw new Error(`pages/home/home.js must gate the home entries behind loading: ${snippet}`);
    }
  }
  // 扫一扫与入口网格共用同一段 featureReady 守卫（block），否则加载中仍会先渲染一遍；
  // 扫一扫是功能入口的第一项、整行占满，排在所有功能卡之前。
  const featureGuard = '<block wx:if="{{featureReady}}">';
  if (homeMarkup.split(featureGuard).length - 1 !== 1) {
    throw new Error('The home scan card and entries must share one featureReady guard.');
  }
  const featureStart = homeMarkup.indexOf(featureGuard);
  for (const snippet of ['class="action-card scan-card"', 'class="action-grid"']) {
    if (homeMarkup.indexOf(snippet) < featureStart) {
      throw new Error(`The home scan card / entries must stay inside the featureReady block: ${snippet}`);
    }
  }
  if (homeMarkup.indexOf('class="action-card scan-card"') > homeMarkup.indexOf('entryVisible.huaxing')) {
    throw new Error('The home scan card must be the first entry in the action grid.');
  }
  // 华星总库存排在二级库 Pro / Lite 之前；两列网格的显示顺序就是标记顺序。
  if (homeMarkup.indexOf('entryVisible.huaxing') > homeMarkup.indexOf('entryVisible.inventoryPro') ||
      homeMarkup.indexOf('entryVisible.huaxing') > homeMarkup.indexOf('entryVisible.inventoryLite')) {
    throw new Error('The huaxing inventory entry must come before the secondary warehouse entries.');
  }
  // 二级库 Pro / Lite 是两套独立权限，各自一个入口、可同时展示：
  // 分别导航到同一库存页的不同数据源，不能合并成一个入口。
  for (const snippet of [
    'entryVisible.inventoryPro',
    'entryVisible.inventoryLite',
    'bind:tap="openInventoryPro"',
    'bind:tap="openInventoryLite"',
  ]) {
    if (!homeMarkup.includes(snippet)) {
      throw new Error(`The home page must keep separate Pro / Lite warehouse entries: ${snippet}`);
    }
  }
  for (const snippet of [
    "entryEnabled('inventoryPro')",
    "entryEnabled('inventoryLite')",
    "'/packages/warehouse/pages/inventory/inventory?source=pro'",
    "'/packages/warehouse/pages/inventory/inventory?source=lite'",
  ]) {
    if (!homeScript.includes(snippet)) {
      throw new Error(`The home warehouse entries must map to their own permissions and sources: ${snippet}`);
    }
  }
  if (!read('utils/features.js').includes("inventoryPro: 'warehouse:read'") ||
      !read('utils/features.js').includes("inventoryLite: 'lite:read'")) {
    throw new Error('utils/features.js must map the Pro / Lite entries to warehouse:read / lite:read.');
  }
  // 扫一扫是首页唯一的主动作，也是所有扫码类操作的统一入口（物资码 / 网页登录码）：
  // 整卡可点、不能再嵌套「开始扫码」按钮，且不能按权限隐藏（二级库 Lite 用户也要用它确认网页登录）。
  if (!homeMarkup.includes('aria-label="{{i18n.scanTitle}}"') ||
      !homeMarkup.includes('bind:tap="startScan"')) {
    throw new Error('The home scan card must be tappable as a whole.');
  }
  if (homeMarkup.includes('class="scan-action"')) {
    throw new Error('The home scan card must not nest a separate start-scan button.');
  }
  if (homeMarkup.includes('scan-arrow')) {
    throw new Error('The home scan card must use a plain chevron, not a circled arrow.');
  }
  if (homeMarkup.includes('wx:if="{{canScan}}"')) {
    throw new Error('The home scan card must stay visible for every bound user.');
  }
  if (!homeScript.includes("require('../../utils/scan')")) {
    throw new Error('pages/home/home.js must parse scan results through utils/scan.js.');
  }
  for (const snippet of ["t('scanDescription')", "t('scanDescriptionView')", "t('scanDescriptionGeneric')"]) {
    if (!homeScript.includes(snippet)) {
      throw new Error(`The home scan description must follow the user permissions: ${snippet}`);
    }
  }
  const scanUtil = read('utils/scan.js');
  for (const snippet of ['pages/web-login/web-login', 'extractMaterialUuid']) {
    if (!scanUtil.includes(snippet)) {
      throw new Error(`utils/scan.js must dispatch both login codes and material codes: ${snippet}`);
    }
  }
  for (const snippet of ['!featureReady && !loadFailed', 'bind:tap="retryLoad"']) {
    if (!homeMarkup.includes(snippet)) {
      throw new Error(`pages/home/home.wxml must render the loading / retry panels: ${snippet}`);
    }
  }
  const homeConfig = JSON.parse(read('pages/home/home.json'));
  const components = Object.values(homeConfig.usingComponents || {});
  for (const component of [
    'tdesign-miniprogram/loading/loading',
    'tdesign-miniprogram/empty/empty',
    'tdesign-miniprogram/button/button',
  ]) {
    if (!components.includes(component)) {
      throw new Error(`pages/home/home.json must register ${component} for the loading panel.`);
    }
  }
}

// 二级库 Pro / Lite 共用库存页：由入口的 source 参数决定数据源（resolveInventorySource），
// 页面标题随之切换；出入库记录是 Pro 能力，入口挂在 Pro 库存页、个人信息页不再保留。
{
  const featuresScript = read('utils/features.js');
  for (const snippet of ['function resolveInventorySource', "source === 'lite'", "source === 'pro'"]) {
    if (!featuresScript.includes(snippet)) {
      throw new Error(`utils/features.js must resolve the inventory source from the entry: ${snippet}`);
    }
  }
  const inventoryScript = read('packages/warehouse/pages/inventory/inventory.js');
  for (const snippet of [
    'resolveInventorySource(shared.source)',
    "t('inventoryProTitle')",
    "t('inventoryLiteTitle')",
    'openRecords',
    "'/packages/warehouse/pages/records/records'",
  ]) {
    if (!inventoryScript.includes(snippet)) {
      throw new Error(`packages/warehouse/pages/inventory/inventory.js must wire the Pro / Lite shared page: ${snippet}`);
    }
  }
  // 首次入库时间在 utils/inventory.js 的 decorateStock 里格式化（Pro 卡片左上角）。
  const inventoryUtil = read('utils/inventory.js');
  for (const snippet of ['first_inbound_at', 'first_inbound_label', 'formatDateTime']) {
    if (!inventoryUtil.includes(snippet)) {
      throw new Error(`utils/inventory.js must format the first inbound time: ${snippet}`);
    }
  }
  const inventoryMarkup = read('packages/warehouse/pages/inventory/inventory.wxml');
  for (const snippet of [
    'first_inbound_label',
    'bind:tap="openRecords"',
    'wx:if="{{!liteMode}}"',
    'title="{{pageTitle}}"',
  ]) {
    if (!inventoryMarkup.includes(snippet)) {
      throw new Error(`packages/warehouse/pages/inventory/inventory.wxml must render the Pro / Lite shared page: ${snippet}`);
    }
  }
  if (!inventoryScript.includes("SHARE_PARAMS = ['source'") && !inventoryScript.includes("'source',")) {
    throw new Error('packages/warehouse/pages/inventory/inventory.js must retain the source param in share links.');
  }
  const profileScript = read('pages/profile/profile.js');
  const profileMarkup = read('pages/profile/profile.wxml');
  if (profileScript.includes('openRecords') || profileMarkup.includes('recordsVisible')) {
    throw new Error('The outbound records entry must live on the Pro inventory page, not the profile page.');
  }
}

// 列表页筛选：搜索 + 「筛选」按钮 + 底部面板（共享组件），可选的维度再多也不占首屏。
// 五个列表页（库存 / 华星 / 申购计划 / 申购记录 / 隐患）必须用同一套组件，不能回到常驻下拉。
{
  const componentFiles = ['js', 'json', 'wxml', 'wxss'].map((ext) => `components/filter-panel/filter-panel.${ext}`);
  for (const file of componentFiles) {
    if (!fs.existsSync(path.join(root, file))) {
      throw new Error(`Missing shared filter panel file: ${file}`);
    }
  }
  const panelScript = read('components/filter-panel/filter-panel.js');
  for (const snippet of ['sections', 'active', 'triggerEvent(\'change\'', 'triggerEvent(\'search\'']) {
    if (!panelScript.includes(snippet)) {
      throw new Error(`components/filter-panel must expose the filter contract: ${snippet}`);
    }
  }
  const panelMarkup = read('components/filter-panel/filter-panel.wxml');
  // 收起态只有一行「搜索 + 筛选按钮」，不再铺已选条件胶囊（条件在面板里看）。
  for (const snippet of ['class="filter-bar"', 'placement="bottom"']) {
    if (!panelMarkup.includes(snippet)) {
      throw new Error(`components/filter-panel/filter-panel.wxml must render: ${snippet}`);
    }
  }
  if (panelMarkup.includes('filter-chips') || panelScript.includes('removeChip')) {
    throw new Error('The collapsed filter bar must not render selected-condition chips.');
  }
  // 角标只能按「值里真有内容」计数：多选的默认值 [] 是 truthy，
  // 一旦按 kind 分支 or 直接 `if (value)`，没筛选也会显示徽标（华星曾因此显示 2）。
  if (!panelScript.includes('function countValue(')) {
    throw new Error('components/filter-panel must count active filters with countValue().');
  }
  if (/if \(value\) activeCount \+= 1/.test(panelScript)) {
    throw new Error('The filter badge must not count truthy empty arrays as active filters.');
  }
  // 页面侧的 buildSection 必须把 kind 带到分区上，否则多选会被当成单选渲染。
  // 只检查该函数内的 return 对象有没有 kind（`kind: 'single'` 与形参透传都算）。
  for (const page of [
    'huaxing-inventory/huaxing-inventory',
    'purchase-plans/purchase-plans',
    'purchase-records/purchase-records',
    'hazards/hazards',
  ]) {
    const script = read(`${pageDir(page)}.js`);
    // 用定义签名定位（`buildSection(key, ...` 会命中调用处，所以要求前面是方法名声明形式）。
    const def = script.indexOf('  buildSection(key, title');
    if (def < 0) continue;
    const ret = script.indexOf('return {', def);
    if (ret < 0 || ret - def > 1500) {
      throw new Error(`pages/${page}.js buildSection must return a section object.`);
    }
    const objEnd = script.indexOf('}', ret);
    if (!/\bkind\b/.test(script.slice(ret, objEnd))) {
      throw new Error(`pages/${page}.js buildSection must pass kind through to the section.`);
    }
  }

  // 「重置」必须清空并立即生效：只清草稿会让角标继续挂着已生效的条件，和按钮文案不符。
  // 取 resetDraft 的函数体（到下一个行首的四个空格 + ` },` 为止），要求同时清草稿并发 change。
  const resetStart = panelScript.indexOf('resetDraft() {');
  const resetEnd = resetStart < 0 ? -1 : panelScript.indexOf('\n    },', resetStart);
  if (resetStart < 0 || resetEnd < 0) {
    throw new Error('components/filter-panel must keep a resetDraft handler.');
  }
  const resetBody = panelScript.slice(resetStart, resetEnd);
  for (const snippet of ['draftFields: {}', "triggerEvent('change'"]) {
    if (!resetBody.includes(snippet)) {
      throw new Error(`The filter panel reset must apply immediately: missing ${snippet}`);
    }
  }
  // 面板里点选项只改草稿，必须先点「确定」才回传：草稿与已生效值分两个字段。
  if (!panelScript.includes('draft') || !panelScript.includes('confirmSheet')) {
    throw new Error('The filter panel must keep a draft and apply it on confirm.');
  }
  // 分字段搜索 = 多字段组合搜索：每个字段一个输入框，填多个即 AND。
  for (const snippet of [
    'fieldDefs',
    'fieldValues',
    'onFieldInput',
    'clearField',
    'toggleOption',
    'toggleMultiSection',
    'openDatePicker',
    'onDatePickerClose',
  ]) {
    if (!panelScript.includes(snippet)) {
      throw new Error(`components/filter-panel must support combined field search / multi / range: ${snippet}`);
    }
  }
  // 弹出面板里不放辅助小字提示（tips）：分字段搜索的说明文案已移除。
  if (panelMarkup.includes('filter-field-hint') || panelScript.includes('filterFieldCombineHint')) {
    throw new Error('The filter panel must not render helper tips.');
  }
  // 多选分区必须是下拉框 + 复选列表，不能用 tag / 胶囊代替选中。
  if (!panelMarkup.includes('filter-multi-trigger') || !panelMarkup.includes('filter-multi-option')) {
    throw new Error('Multi filter sections must render a dropdown trigger with a checkbox list.');
  }
  if (!panelMarkup.includes('bind:close="onDatePickerClose"') || !panelMarkup.includes('auto-close="{{true}}"')) {
    throw new Error('Date picker must close and reset its visible state on cancel / overlay / confirm.');
  }
  const panelStyles = read('components/filter-panel/filter-panel.wxss');
  if (!panelStyles.includes('calc(80rpx + env(safe-area-inset-bottom))')) {
    throw new Error('Filter sheet needs at least 80rpx bottom spacing above the safe area.');
  }
  if (!panelStyles.includes('padding-top: 60rpx')) {
    throw new Error('Filter actions need at least 60rpx spacing from the fields above.');
  }
  const actionsStyle = panelStyles.match(/\.filter-sheet-actions\s*\{[^}]*\}/);
  if (!actionsStyle || /border-top/.test(actionsStyle[0])) {
    throw new Error('Filter actions must use spacing instead of a divider line.');
  }
  // 字段值清洗：copy-text 与详情页共用 utils/display，占位符不渲染、不复制。
  const displaySource = read('utils/display.js');
  if (!displaySource.includes('PLACEHOLDER_VALUES') || !displaySource.includes('function present(')) {
    throw new Error('utils/display.js must centralize placeholder cleanup.');
  }
  const copyTextSource = read('components/copy-text/copy-text.js');
  if (!copyTextSource.includes("require('../../utils/display')")) {
    throw new Error('copy-text must reuse utils/display placeholder cleanup.');
  }
  if (!panelMarkup.includes('filter-field-list') || !panelMarkup.includes('onFieldInput')) {
    throw new Error('components/filter-panel/filter-panel.wxml must render one input per search field.');
  }
  // 不允许退回「先选字段再添加」的写法：那是一次只能一个字段，不是组合搜索。
  if (panelMarkup.includes('addCondition') || panelScript.includes('addCondition')) {
    throw new Error('The filter panel must not go back to add-one-condition-at-a-time.');
  }
  for (const kind of ["'multi'", "'range'", "'dateRange'"]) {
    if (!panelMarkup.includes(kind)) {
      throw new Error(`components/filter-panel/filter-panel.wxml must render the ${kind} section kind.`);
    }
  }
  const panelConfig = JSON.parse(read('components/filter-panel/filter-panel.json'));
  const panelComponents = Object.values(panelConfig.usingComponents || {});
  // 分字段用输入框而不是滚轮选择器，所以只需要日期选择器。
  for (const component of [
    'tdesign-miniprogram/date-time-picker/date-time-picker',
  ]) {
    if (!panelComponents.includes(component)) {
      throw new Error(`components/filter-panel/filter-panel.json must register ${component}.`);
    }
  }

  // 筛选项加载失败要落到面板里的「重新加载」，而不是弹打断式 toast：
  // 列表本身是好的，弹错误提示会让人以为页面坏了；而且弹完没有重试入口。
  for (const snippet of ['optionsFailed', 'retryOptions']) {
    if (!(panelScript + panelMarkup).includes(snippet)) {
      throw new Error(`filter options failure must be retryable in the panel: ${snippet}`);
    }
  }
  if (!read('utils/i18n.js').includes('filterOptionsRetry')) {
    throw new Error('utils/i18n.js must translate the filter option retry label.');
  }
  for (const page of [
    'hazards/hazards',
    'huaxing-inventory/huaxing-inventory',
    'purchase-plans/purchase-plans',
    'purchase-records/purchase-records',
    'ledger/ledger',
    'repair-report/repair-report',
    'repair-accept/repair-accept',
    'repair-stats/repair-stats',
  ]) {
    const script = read(`${pageDir(page)}.js`);
    if (!script.includes('optionsFailed')) {
      throw new Error(`pages/${page}.js must surface filter option failures to the panel.`);
    }
    if (/FilterOptionsLoadFailed'\)[\s\S]{0,80}theme: 'warning'/.test(script)) {
      throw new Error(`pages/${page}.js must not toast an interrupting message on option failure.`);
    }
  }

  for (const page of [
    'inventory/inventory',
    'huaxing-inventory/huaxing-inventory',
    'purchase-plans/purchase-plans',
    'purchase-records/purchase-records',
    'hazards/hazards',
  ]) {
    const markup = read(`${pageDir(page)}.wxml`);
    if (!markup.includes('<filter-panel')) {
      throw new Error(`pages/${page}.wxml must use the shared filter panel.`);
    }
    for (const snippet of ['bind:search="onSearchChange"', 'bind:change="onFilterChange"']) {
      if (!markup.includes(snippet)) {
        throw new Error(`pages/${page}.wxml must wire the filter panel: ${snippet}`);
      }
    }
    if (markup.includes('<t-dropdown-menu')) {
      throw new Error(`pages/${page}.wxml must not keep the always-visible dropdown menu.`);
    }
    const config = JSON.parse(read(`${pageDir(page)}.json`));
    if (!Object.values(config.usingComponents || {}).includes('/components/filter-panel/filter-panel')) {
      throw new Error(`pages/${page}.json must register the shared filter panel.`);
    }
    const script = read(`${pageDir(page)}.js`);
    for (const snippet of ['FILTER_SECTIONS', 'onFilterChange', 'filterSections']) {
      if (!script.includes(snippet)) {
        throw new Error(`pages/${page}.js must feed the filter panel: ${snippet}`);
      }
    }
    // 分字段组合搜索要接上：字段定义 / 已填值 / 两个 prop 都要传，否则面板显不出多个输入框。
    for (const snippet of [
      'FIELD_DEFS',
      'fieldValues',
      'buildFieldQuery',
      'buildSearchQuery',
    ]) {
      if (!script.includes(snippet)) {
        throw new Error(`pages/${page} must wire the combined field search: ${snippet}`);
      }
    }
    for (const snippet of ['field-defs="{{fieldDefs}}"', 'field-values="{{fieldValues}}"']) {
      if (!markup.includes(snippet)) {
        throw new Error(`pages/${page}.wxml must pass the field search props: ${snippet}`);
      }
    }
  }

  // 检修作业三个列表页只用共享面板的状态 / 组织 / 日期筛选，没有额外的分字段输入框。
  for (const page of [
    'repair-report/repair-report',
    'repair-accept/repair-accept',
    'repair-stats/repair-stats',
  ]) {
    const markup = read(`${pageDir(page)}.wxml`);
    if (!markup.includes('<filter-panel')) {
      throw new Error(`pages/${page}.wxml must use the shared filter panel.`);
    }
    for (const snippet of ['bind:search="onSearchChange"', 'bind:change="onFilterChange"', 'options-failed="{{optionsFailed}}"']) {
      if (!markup.includes(snippet)) {
        throw new Error(`pages/${page}.wxml must wire the filter panel: ${snippet}`);
      }
    }
    const script = read(`${pageDir(page)}.js`);
    for (const snippet of ['FILTER_SECTIONS', 'onFilterChange', 'filterSections']) {
      if (!script.includes(snippet)) {
        throw new Error(`pages/${page}.js must feed the filter panel: ${snippet}`);
      }
    }
  }

  // 物料编码 / 台账同样用共享面板（前者只有分字段搜索，后者只有标签筛选）。
  for (const page of ['material-codes/material-codes', 'ledger/ledger']) {
    const markup = read(`${pageDir(page)}.wxml`);
    if (!markup.includes('<filter-panel')) {
      throw new Error(`pages/${page}.wxml must use the shared filter panel.`);
    }
    if (markup.includes('<t-search')) {
      throw new Error(`pages/${page}.wxml must not keep a bare t-search outside the panel.`);
    }
    const config = JSON.parse(read(`${pageDir(page)}.json`));
    if (!Object.values(config.usingComponents || {}).includes('/components/filter-panel/filter-panel')) {
      throw new Error(`pages/${page}.json must register the shared filter panel.`);
    }
    if (!read(`${pageDir(page)}.js`).includes('onFilterChange')) {
      throw new Error(`pages/${page}.js must handle filter panel changes.`);
    }
  }

  // 筛选状态的归一 / 判定集中在一处：五页用同一套，避免某页漏掉「条件没变不重查」。
  const filtersUtil = read('utils/filters.js');
  for (const name of ['normalizeFilters', 'hasActiveFilter', 'sameFilters']) {
    if (!filtersUtil.includes(`function ${name}(`)) {
      throw new Error(`utils/filters.js must export ${name}.`);
    }
  }
  for (const page of [
    'purchase-plans/purchase-plans',
    'purchase-records/purchase-records',
    'hazards/hazards',
    'huaxing-inventory/huaxing-inventory',
  ]) {
    const script = read(`${pageDir(page)}.js`);
    for (const snippet of ["require('../../../../utils/filters')", 'sameFilters(this.data.filters']) {
      if (!script.includes(snippet)) {
        throw new Error(`${pageDir(page)}.js must reuse utils/filters: ${snippet}`);
      }
    }
  }
}

// 上传脚本必须把开发文件排除在小程序包外：主包上限 2MB，而 package-lock.json 一项就有 530KB+。
// 这些文件一旦被重新打进包，体积会悄悄顶到上限（线上报 80051 时才知道）。
{
  const uploadScript = read('scripts/upload.js');
  const match = uploadScript.match(/const IGNORES = \[([\s\S]*?)\];/);
  if (!match) {
    throw new Error('scripts/upload.js must declare the packaged-file ignore list.');
  }
  for (const entry of ['node_modules/**/*', 'package-lock.json', 'scripts/**/*', 'README.md']) {
    if (!match[1].includes(`'${entry}'`)) {
      throw new Error(`scripts/upload.js must keep "${entry}" out of the mini program package.`);
    }
  }
  if (!uploadScript.includes('PACKAGE_LIMIT_KB')) {
    throw new Error('scripts/upload.js must check the package size before uploading.');
  }
  // TDesign 组件库不再裁剪：按 usingComponents 裁剪漏掉组件 JS 的 import 依赖
  // （config-provider 曾因此被裁，t-picker 在真机上报 Component is not found，
  // 项目切换弹窗失效）。主包在分包后装得下完整组件库，这里守住「不再裁剪」。
  if (uploadScript.includes('pruneUnusedTDesignComponents')) {
    throw new Error('scripts/upload.js must not prune the TDesign component library.');
  }
}

// 列表页筛选面板（.filter-panel）是页面里唯一的筛选入口：旧的常驻下拉必须彻底退场。
{
  for (const page of [
    'inventory/inventory',
    'huaxing-inventory/huaxing-inventory',
    'purchase-plans/purchase-plans',
    'purchase-records/purchase-records',
    'hazards/hazards',
  ]) {
    const styles = read(`${pageDir(page)}.wxss`);
    for (const legacy of ['.filter-menu', 't-dropdown']) {
      if (styles.includes(legacy)) {
        throw new Error(`pages/${page}.wxss must not keep the legacy dropdown styles: ${legacy}`);
      }
    }
  }
}

// 台账查看（列表 + 详情）：首页入口接功能开关，列表页只读、详情页按 id 取数。
{
  const homeScript = read('pages/home/home.js');
  const homeMarkup = read('pages/home/home.wxml');
  if (!homeScript.includes("entryEnabled('ledger')")) {
    throw new Error('The home page must gate the ledger entry behind the ledger:read permission.');
  }
  if (!read('utils/features.js').includes("ledger: 'ledger:read'")) {
    throw new Error('utils/features.js must map the ledger entry to the ledger:read permission.');
  }
  if (homeScript.includes('isFeatureDisabled') || read('utils/features.js').includes('isFeatureDisabled')) {
    throw new Error('Feature-mode gating is gone: entries must be gated by permissions only.');
  }

  const listScript = read('packages/ledger/pages/ledger/ledger.js');
  for (const snippet of [
    "'/ledger/items'",
    'onSearchChange',
    'loadLedger',
    'onReachBottom',
    'onPullDownRefresh',
    'openDetail',
  ]) {
    if (!listScript.includes(snippet)) {
      throw new Error(`packages/ledger/pages/ledger/ledger.js must support list browsing: ${snippet}`);
    }
  }
  const listMarkup = read('packages/ledger/pages/ledger/ledger.wxml');
  for (const snippet of ['filter-panel', 'i18n.ledgerSearchPlaceholder', 'resultCount', 't-empty']) {
    if (!listMarkup.includes(snippet)) {
      throw new Error(`packages/ledger/pages/ledger/ledger.wxml must render search and results: ${snippet}`);
    }
  }
  if (!listScript.includes('/packages/ledger/pages/ledger-detail/ledger-detail?id=')) {
    throw new Error('The ledger list must open the detail page by id.');
  }

  const detailScript = read('packages/ledger/pages/ledger-detail/ledger-detail.js');
  for (const snippet of [
    '/ledger/items/${id}',
    'invalidLedger',
    'previewImage',
    'retry',
  ]) {
    if (!detailScript.includes(snippet)) {
      throw new Error(`packages/ledger/pages/ledger-detail/ledger-detail.js must support the detail view: ${snippet}`);
    }
  }
  const detailMarkup = read('packages/ledger/pages/ledger-detail/ledger-detail.wxml');
  for (const snippet of ['i18n.ledgerInfo', 'i18n.ledgerTags', 'i18n.imageAttachments']) {
    if (!detailMarkup.includes(snippet)) {
      throw new Error(`packages/ledger/pages/ledger-detail/ledger-detail.wxml must render: ${snippet}`);
    }
  }
  // 台账只有查看能力：列表页与详情页都不应出现写入口。
  for (const [file, markup] of [
    ['packages/ledger/pages/ledger/ledger.wxml', listMarkup],
    ['packages/ledger/pages/ledger-detail/ledger-detail.wxml', detailMarkup],
  ]) {
    if (markup.includes('t-fab')) {
      throw new Error(`${file} must stay read-only (no t-fab write entry).`);
    }
  }
}

// 每个请求（含重试与图片上传）都要带上当前项目，并在项目失效时重新解析后重试一次。
{
  const requestScript = read('utils/request.js');
  for (const snippet of [
    'withProjectQuery(options.url, options.data)',
    'withProjectQuery(url)',
    'hasExplicitProjectId',
    'project_id=',
    'recoverCurrentProject',
    '_projectRetried',
  ]) {
    if (!requestScript.includes(snippet)) {
      throw new Error(`utils/request.js must send and recover the current project: ${snippet}`);
    }
  }
}

// 用最小 wx 桩验证项目状态：id 存取、失效清理与弹窗展示用的项目对象缓存。
{
  const {
    CURRENT_PROJECT_CACHE_KEY,
    CURRENT_PROJECT_STORAGE_KEY,
    clearCurrentProject,
    getCurrentProject,
    getCurrentProjectId,
    setCurrentProjectId,
    switchProject,
    takeProjectSwitchNotice,
  } = require(path.join(root, 'utils/project.js'));
  if (CURRENT_PROJECT_STORAGE_KEY !== 'currentProjectId') {
    throw new Error('Mini Program current project must be stored under currentProjectId.');
  }
  const storage = new Map();
  global.wx = {
    getStorageSync: (key) => (storage.has(key) ? storage.get(key) : ''),
    setStorageSync: (key, value) => storage.set(key, value),
    removeStorageSync: (key) => storage.delete(key),
    reLaunch: (options) => storage.set('relaunch', options.url),
  };

  if (getCurrentProjectId() !== null) {
    throw new Error('Mini Program current project must start unset.');
  }
  if (setCurrentProjectId('7') !== 7 || getCurrentProjectId() !== 7) {
    throw new Error('Mini Program current project id must be persisted as a number.');
  }
  storage.set(CURRENT_PROJECT_CACHE_KEY, { id: 7, name: '默认项目', label: '默认项目' });
  if (!getCurrentProject() || getCurrentProject().name !== '默认项目') {
    throw new Error('Mini Program must show the cached current project.');
  }
  if (setCurrentProjectId(7) !== 7 || storage.has(CURRENT_PROJECT_CACHE_KEY)) {
    throw new Error('Switching the current project must drop the cached project object.');
  }
  if (setCurrentProjectId(0) !== null || getCurrentProjectId() !== 7) {
    throw new Error('Mini Program must reject invalid current project ids.');
  }
  clearCurrentProject();
  if (getCurrentProjectId() !== null || getCurrentProject() !== null) {
    throw new Error('Clearing the current project must drop the id and the cache.');
  }
  if (switchProject(6) !== 6 || storage.get('relaunch') !== '/pages/home/home') {
    throw new Error('Switching the current project must persist and restart the home page.');
  }
  if (!takeProjectSwitchNotice() || takeProjectSwitchNotice()) {
    throw new Error('The project switch notice must be consumed exactly once.');
  }
  delete global.wx;
}

/** 项目解析要等接口：请求层没有 wx.request 时必须返回 null 而不是抛错。 */
function checkProjectResolution() {
  const storage = new Map();
  global.wx = {
    getStorageSync: (key) => (storage.has(key) ? storage.get(key) : ''),
    setStorageSync: (key, value) => storage.set(key, value),
    removeStorageSync: (key) => storage.delete(key),
  };
  const { ensureProject } = require(path.join(root, 'utils/project.js'));
  const done = () => {
    delete global.wx;
  };
  return ensureProject().then(
    (projectId) => {
      done();
      if (projectId !== null) {
        throw new Error('Mini Program must not resolve a project when the API is unavailable.');
      }
    },
    (error) => {
      done();
      throw new Error(`Mini Program project resolution must never throw: ${error && error.message}`);
    },
  );
}

for (const page of pages) {
  const pageScript = read(`${pageDir(page)}.js`);
  if (!pageScript.includes('Page({')) {
    throw new Error(`pages/${page}.js must define a Page({...}) config.`);
  }
  if (pageScript.includes('withTheme') || pageScript.includes('themeClass')) {
    throw new Error(`pages/${page}.js must not keep manual theme wiring.`);
  }
  const markup = read(`${pageDir(page)}.wxml`);
  // 全站使用 navigationStyle: custom，导航栏由共享 app-navbar 承担；
  // 外观由 theme.wxss 的 prefers-color-scheme 自动切换，页面不再绑定主题类。
  const lines = markup.split('\n');
  if (!lines[0].startsWith('<app-navbar ')) {
    throw new Error(`pages/${page}.wxml must render app-navbar.`);
  }
  if (markup.includes('themeClass') || markup.includes('theme-class=')) {
    throw new Error(`pages/${page}.wxml must not bind a manual theme class.`);
  }
  const rootTag = lines[1];
  if (!rootTag.includes('class="page-shell')) {
    throw new Error(`pages/${page}.wxml must use page-shell as its content root.`);
  }
  if (/#[0-9a-fA-F]{3,8}\b|rgba?\(/.test(markup) || /color="#/.test(markup)) {
    throw new Error(`pages/${page}.wxml must not hardcode icon colors.`);
  }
}

const { extractMaterialUuid } = require(path.join(root, 'utils/material.js'));
const {
  LOCALE_ID_ID,
  LOCALE_ZH_CN,
  dictionaries,
  normalizeLocale,
  t,
} = require(path.join(root, 'utils/i18n.js'));
const expectedUuid = '10000000-0000-4000-8000-000000000001';
if (extractMaterialUuid('10000000000040008000000000000001') !== expectedUuid) {
  throw new Error('Mini Program scene must support compact material UUIDs.');
}
if (
  extractMaterialUuid('pages/outbound/outbound?scene=10000000000040008000000000000001') !==
  expectedUuid
) {
  throw new Error('Mini Program scanner must support unlimited code paths.');
}
if (normalizeLocale('id-ID') !== LOCALE_ID_ID || normalizeLocale('in_ID') !== LOCALE_ID_ID) {
  throw new Error('Mini Program must recognize Indonesian system locales.');
}
if (normalizeLocale('zh_CN') !== LOCALE_ZH_CN || normalizeLocale('en-US') !== LOCALE_ZH_CN) {
  throw new Error('Mini Program must fall back to Simplified Chinese.');
}
const localeKeys = Object.keys(dictionaries[LOCALE_ZH_CN]).sort();
if (
  JSON.stringify(localeKeys) !== JSON.stringify(Object.keys(dictionaries[LOCALE_ID_ID]).sort())
) {
  throw new Error('Mini Program locale dictionaries must contain the same keys.');
}
if (t('resultCount', { count: 3 }, LOCALE_ID_ID) !== '3 material') {
  throw new Error('Mini Program translations must support parameter interpolation.');
}
// 项目选择器（t-picker）的取消 / 确认文案：不能沿用 TDesign 自带的 zh_CN 词典，
// 否则印尼语用户在微信里看到的是中文按钮。
for (const key of ['cancel', 'confirm']) {
  if (!dictionaries[LOCALE_ZH_CN][key] || !dictionaries[LOCALE_ID_ID][key]) {
    throw new Error(`Mini Program picker labels must be translated: ${key}`);
  }
}

const requestScript = read('utils/request.js');
if (!requestScript.includes("'Accept-Language': getLocale()")) {
  throw new Error('Mini Program API requests must declare the selected locale.');
}
const { imageUrl } = require(path.join(root, 'utils/inventory.js'));
if (!imageUrl('file-id').endsWith('/files/images/file-id')) {
  throw new Error('Mini Program images must be served from the active API base URL.');
}

for (const pageConfig of pageConfigs) {
  const components = Object.values(pageConfig.usingComponents || {});
  if (
    !components.length ||
    components.some(
      (component) =>
        !component.startsWith('tdesign-miniprogram/') && !component.startsWith('/components/'),
    )
  ) {
    throw new Error('Mini Program pages must use TDesign or shared local components.');
  }
}

for (const page of ['material-detail/material-detail', 'outbound/outbound']) {
  const markup = read(`${pageDir(page)}.wxml`);
  if (!markup.includes('<material-summary-card')) {
    throw new Error(`${page} must reuse the shared material summary card.`);
  }
}

// 分享带参数：各列表页的转发链接必须带上当前搜索 / 筛选，且对方点开后按同一份条件取数。
{
  const share = require(path.join(root, 'utils/share.js'));
  // 编解码：中文与 & = # 必须编码；解码对已解码 / 裸 % 都要容错。
  const encoded = share.buildSharePath('/packages/ledger/pages/ledger/ledger', { keyword: '熔断 & 芯=1#2' });
  if (!encoded.startsWith('/packages/ledger/pages/ledger/ledger?keyword=') || encoded.includes('熔断')) {
    throw new Error('Share paths must percent-encode search keywords.');
  }
  if (share.readShareParams({ keyword: '熔断' }, ['keyword']).keyword !== '熔断') {
    throw new Error('Share params must tolerate already-decoded values.');
  }
  if (share.readShareParams({ keyword: '100%' }, ['keyword']).keyword !== '100%') {
    throw new Error('Share params must tolerate bare percent signs.');
  }
  if (share.buildSharePath('/pages/x/x', { keyword: '', a: null, b: undefined }) !== '/pages/x/x') {
    throw new Error('Empty share values must be omitted from the path.');
  }
  if (
    share.readShareParams({ keyword: 'a', redirect: '/pages/y' }, ['keyword']).redirect !== undefined
  ) {
    throw new Error('Share params must be filtered by the page whitelist.');
  }

  // 列表页不再支持分享（分享入口收口到详情页与首页）：不得出现 onShareAppMessage / sharePath。
  // 旧分享链接的接收方仍按同一份参数解析，未注册用户经 requires_profile 引导绑定后由 redirect
  // 回跳到同一份列表——参数解析与回跳链路必须保留，params 是该页的白名单 key。
  const shareablePages = [
    { page: 'inventory/inventory', params: ['keyword', 'stockStatus'] },
    { page: 'huaxing-inventory/huaxing-inventory', params: ['keyword', 'purchaseDepartment', 'purchaser'] },
    { page: 'material-codes/material-codes', params: ['keyword'] },
    { page: 'ledger/ledger', params: ['keyword'] },
    {
      page: 'purchase-plans/purchase-plans',
      params: ['keyword', 'actualDemandPerson', 'subitemNo', 'urgency', 'category'],
    },
    {
      page: 'purchase-records/purchase-records',
      params: ['keyword', 'status', 'subitemNo', 'category', 'salesperson', 'actualDemandPerson'],
    },
    { page: 'hazards/hazards', params: ['keyword', 'status', 'level', 'rectifyPerson', 'overdue'] },
  ];
  for (const { page, params } of shareablePages) {
    const script = read(`${pageDir(page)}.js`);
    if (script.includes('onShareAppMessage') || script.includes('sharePath()')) {
      throw new Error(`pages/${page}.js must not support sharing; the share entry lives on detail pages.`);
    }
    for (const snippet of [
      "require('../../../../utils/share')",
      'readShareParams(options, SHARE_PARAMS)',
      'buildRedirectQuery(buildSharePath(PAGE_ROUTE, shared))',
    ]) {
      if (!script.includes(snippet)) {
        throw new Error(`pages/${page}.js must keep legacy share params and the bind redirect: ${snippet}`);
      }
    }
    if (!script.includes('SHARE_PARAMS = [')) {
      throw new Error(`pages/${page}.js must declare its share param whitelist.`);
    }
    for (const param of params) {
      if (!script.includes(`'${param}'`)) {
        throw new Error(`pages/${page}.js must keep the "${param}" share param.`);
      }
    }
  }
  // 详情页支持分享：分享卡片带实体参数直达详情；未注册用户由 requires_profile 引导绑定后
  // 一键回到同一详情（bind 页兜底读启动参数，见 pages/bind/bind.js）。
  const detailSharePages = [
    { page: 'material-detail/material-detail', param: 'uuid' },
    { page: 'material-code-detail/material-code-detail', param: 'id' },
    { page: 'huaxing-inventory-detail/huaxing-inventory-detail', param: 'id' },
    { page: 'purchase-plan-detail/purchase-plan-detail', param: 'id' },
    { page: 'purchase-record-detail/purchase-record-detail', param: 'line_id' },
    { page: 'ledger-detail/ledger-detail', param: 'id' },
    { page: 'hazard-detail/hazard-detail', param: 'id' },
    { page: 'repair-detail/repair-detail', param: 'id' },
  ];
  for (const { page, param } of detailSharePages) {
    const script = read(`${pageDir(page)}.js`);
    if (!script.includes('onShareAppMessage()')) {
      throw new Error(`pages/${page}.js must support sharing.`);
    }
    if (!script.includes(`?${param}=`)) {
      throw new Error(`pages/${page}.js share path must carry the ${param} param.`);
    }
    if (!script.includes('buildRedirectQuery(')) {
      throw new Error(`pages/${page}.js must send unregistered users to bind with a redirect.`);
    }
  }
  // 绑定页兜底：显式 redirect 缺席时读小程序启动参数恢复目的页面（分享冷启动等场景）。
  if (!read('pages/bind/bind.js').includes('getLaunchOptionsSync')) {
    throw new Error('pages/bind/bind.js must fall back to the launch options for the redirect target.');
  }

  // 分享值可能已不在候选项里：候选来自库中已有值的分区必须把缺失值补进选项（面板才能回显）；
  // 固定枚举分区（库存状态、隐患状态 / 等级、仅逾期）必须白名单校验后再采用。
  for (const page of [
    'huaxing-inventory/huaxing-inventory',
    'purchase-plans/purchase-plans',
    'purchase-records/purchase-records',
    'hazards/hazards',
    'ledger/ledger',
    'repair-report/repair-report',
    'repair-accept/repair-accept',
    'repair-stats/repair-stats',
  ]) {
    const script = read(`${pageDir(page)}.js`);
    // 补选项的写法可以是 buildSection（统一入口）或 section 内 splice（台账只有一维）。
    if (!script.includes('buildSection(') && !script.includes('buildSections(') && !script.includes('options.splice(1, 0')) {
      throw new Error(`pages/${page}.js must append missing shared filter options.`);
    }
  }
  if (!read('packages/warehouse/pages/inventory/inventory.js').includes('isAllowedShareValue(shared.stockStatus')) {
    throw new Error('packages/warehouse/pages/inventory/inventory.js must validate the shared stock status enum.');
  }
  if (!read('packages/hazard/pages/hazards/hazards.js').includes('isAllowedShareValue(shared[key]')) {
    throw new Error('packages/hazard/pages/hazards/hazards.js must validate the shared status / level enums.');
  }
  if (!read('packages/warehouse/pages/inventory/inventory.js').includes('isAllowedShareValue(shared.stockStatus')) {
    throw new Error('packages/warehouse/pages/inventory/inventory.js must validate the shared stock status enum.');
  }
}

// ============ 微信 AI 开发模式（SKILL + 页面接力） ============
{
  const agent = appConfig.agent;
  const independentRoot = 'packages/wechat-ai';
  if (!agent || typeof agent !== 'object') {
    throw new Error('app.json must declare the agent config for WeChat AI skills.');
  }
  if (appConfig.lazyCodeLoading !== 'requiredComponents') {
    throw new Error('WeChat AI skills require lazyCodeLoading: requiredComponents.');
  }
  const independent = (appConfig.subPackages || []).find((sub) => sub.root === independentRoot);
  if (
    !independent ||
    independent.independent !== true ||
    !Array.isArray(independent.pages) ||
    independent.pages.length > 0
  ) {
    throw new Error('app.json must declare the independent pages/wechat-ai subpackage with pages: [].');
  }

  const allPageSet = new Set(allPages);
  if (typeof agent.instruction !== 'string' || !agent.instruction) {
    throw new Error('app.json agent.instruction must point to the global AGENTS.md.');
  }
  if (!fs.existsSync(path.join(root, agent.instruction))) {
    throw new Error(`Missing AI instruction file: ${agent.instruction}`);
  }
  if (Buffer.byteLength(read(agent.instruction), 'utf8') > 10000) {
    throw new Error(`${agent.instruction} 超过微信限制 10000 字节。`);
  }

  if (typeof agent.pageMetadata !== 'string' || !agent.pageMetadata) {
    throw new Error('app.json agent.pageMetadata must point to the page metadata JSON.');
  }
  if (Buffer.byteLength(read(agent.pageMetadata), 'utf8') > 8000) {
    throw new Error(`${agent.pageMetadata} 超过微信限制 8000 字节。`);
  }
  const pageMeta = JSON.parse(read(agent.pageMetadata));
  if (!Array.isArray(pageMeta.pages) || !pageMeta.pages.length) {
    throw new Error('AI page metadata must declare a non-empty pages list.');
  }
  for (const page of pageMeta.pages) {
    if (!page || typeof page.path !== 'string' || !allPageSet.has(page.path)) {
      throw new Error(`AI page metadata references an unknown page path: ${page && page.path}`);
    }
    if (page.path.startsWith('/') || page.path.includes('?')) {
      throw new Error(`AI page metadata path must be a bare registered route: ${page.path}`);
    }
    if (typeof page.name !== 'string' || !page.name || typeof page.description !== 'string' || !page.description) {
      throw new Error(`AI page metadata entry needs name and description: ${page.path}`);
    }
    if (page.query !== undefined && (!page.query || page.query.type !== 'object' || typeof page.query.properties !== 'object')) {
      throw new Error(`AI page metadata query must be an object JSON Schema: ${page.path}`);
    }
  }

  if (!Array.isArray(agent.skills) || !agent.skills.length) {
    throw new Error('app.json agent.skills must declare at least one skill.');
  }
  const toolNames = new Set();
  const skillPaths = new Set();

  /** 递归检查 JSON Schema：禁止 type 数组（微信扫描器只认简单结构），校验 page-link 标记。 */
  function checkSchemaNode(node, context) {
    if (!node || typeof node !== 'object') return;
    if (Array.isArray(node)) {
      node.forEach((item) => checkSchemaNode(item, context));
      return;
    }
    Object.keys(node).forEach((key) => {
      const value = node[key];
      if (key === 'type' && Array.isArray(value)) {
        throw new Error(`${context}: schema 不支持 type 数组，请使用单一类型。`);
      }
      if (value && typeof value === 'object') {
        if (value.format === 'page-link') {
          if (value.type !== 'string') {
            throw new Error(`${context}: page-link 字段必须是 type: string。`);
          }
          const linkTextField = value['x-link-text-field'];
          if (typeof linkTextField !== 'string' || !linkTextField || !node[linkTextField]) {
            throw new Error(`${context}: page-link 字段必须声明同级 x-link-text-field 文本字段。`);
          }
        }
        checkSchemaNode(value, context);
      }
    });
  }

  function stripOutputSchema(value) {
    if (Array.isArray(value)) return value.map(stripOutputSchema);
    if (value && typeof value === 'object') {
      const out = {};
      Object.keys(value).forEach((key) => {
        if (key === 'outputSchema') return;
        out[key] = stripOutputSchema(value[key]);
      });
      return out;
    }
    return value;
  }

  function assertHandoffPagePath(pagePathValue, context) {
    if (typeof pagePathValue !== 'string' || !pagePathValue) {
      throw new Error(`${context}: meta.ui.pagePath 必填。`);
    }
    if (pagePathValue.startsWith('/') || pagePathValue.includes('?') || pagePathValue.includes('#')) {
      throw new Error(`${context}: pagePath 必须是不带开头斜杠与 query 的已注册页面路径。`);
    }
    if (!allPageSet.has(pagePathValue)) {
      throw new Error(`${context}: pagePath 未在 app.json 中注册：${pagePathValue}`);
    }
  }

  for (const skill of agent.skills) {
    if (!skill || typeof skill.name !== 'string' || !skill.name) {
      throw new Error('agent.skills entry needs a non-empty name.');
    }
    if (typeof skill.description !== 'string' || !skill.description) {
      throw new Error(`Skill ${skill.name} needs a description.`);
    }
    if (typeof skill.path !== 'string' || !skill.path.startsWith(`${independentRoot}/`)) {
      throw new Error(`Skill ${skill.name} must live inside the independent subpackage ${independentRoot}.`);
    }
    if (skillPaths.has(skill.path)) {
      throw new Error(`Duplicate skill path: ${skill.path}`);
    }
    skillPaths.add(skill.path);
    for (const required of ['SKILL.md', 'mcp.json', 'index.js']) {
      if (!fs.existsSync(path.join(root, skill.path, required))) {
        throw new Error(`Missing ${skill.path}/${required}`);
      }
    }
    if (!fs.existsSync(path.join(root, skill.path, 'apis'))) {
      throw new Error(`Missing ${skill.path}/apis directory`);
    }
    if (Buffer.byteLength(read(path.join(skill.path, 'SKILL.md')), 'utf8') > 16000) {
      throw new Error(`${skill.path}/SKILL.md 超过微信限制 16000 字节。`);
    }
    const mcp = JSON.parse(read(path.join(skill.path, 'mcp.json')));
    if (!Array.isArray(mcp.apis) || !mcp.apis.length) {
      throw new Error(`${skill.path}/mcp.json must declare a non-empty apis list.`);
    }
    const compactMcp = JSON.stringify(stripOutputSchema(mcp)).replace(/\s/g, '');
    if (Buffer.byteLength(compactMcp, 'utf8') > 24000) {
      throw new Error(`${skill.path}/mcp.json 去除 outputSchema 与空白后超过 24000 字节。`);
    }
    const indexSource = read(path.join(skill.path, 'index.js'));
    if (!indexSource.includes(`wx.modelContext.createSkill('${skill.path}')`)) {
      throw new Error(`${skill.path}/index.js 的 createSkill 路径必须与 app.json 的 skill.path 一致。`);
    }
    const declaredFiles = [];
    for (const api of mcp.apis) {
      if (!api || typeof api.name !== 'string' || !/^[a-z][A-Za-z0-9]*$/.test(api.name)) {
        throw new Error(`${skill.path}/mcp.json 存在非法接口名：${api && api.name}`);
      }
      if (toolNames.has(api.name)) {
        throw new Error(`Duplicate atomic API name across skills: ${api.name}`);
      }
      toolNames.add(api.name);
      declaredFiles.push(api.name);
      if (!fs.existsSync(path.join(root, skill.path, 'apis', `${api.name}.js`))) {
        throw new Error(`${skill.path}/apis/${api.name}.js 不存在（mcp.json 已声明）。`);
      }
      if (!indexSource.includes(`registerAPI('${api.name}'`)) {
        throw new Error(`${skill.path}/index.js 未注册原子接口：${api.name}`);
      }
      if (typeof api.description !== 'string' || !api.description) {
        throw new Error(`${api.name}: description 必填。`);
      }
      if (!api.inputSchema || api.inputSchema.type !== 'object' || typeof api.inputSchema.properties !== 'object') {
        throw new Error(`${api.name}: inputSchema 必须是 object 且有 properties。`);
      }
      checkSchemaNode(api.inputSchema, `${api.name}.inputSchema`);
      if (api.outputSchema !== undefined) {
        checkSchemaNode(api.outputSchema, `${api.name}.outputSchema`);
      }
      const handoffPage = api._meta && api._meta.ui && api._meta.ui.pagePath;
      assertHandoffPagePath(handoffPage, api.name);
    }
    const apiFiles = fs
      .readdirSync(path.join(root, skill.path, 'apis'))
      .filter((name) => name.endsWith('.js'))
      .map((name) => name.replace(/\.js$/, ''));
    for (const name of apiFiles) {
      if (declaredFiles.indexOf(name) === -1) {
        throw new Error(`${skill.path}/apis/${name}.js 未在 mcp.json 声明。`);
      }
    }
  }

  // 独立分包不能依赖主包或其他分包：所有相对 require 必须落在 packages/wechat-ai 内。
  function walkJsFiles(dir) {
    return fs.readdirSync(dir).flatMap((entry) => {
      const full = path.join(dir, entry);
      const stat = fs.statSync(full);
      if (stat.isDirectory()) return walkJsFiles(full);
      return entry.endsWith('.js') ? [full] : [];
    });
  }
  const independentAbs = path.join(root, independentRoot);
  for (const file of walkJsFiles(independentAbs)) {
    const source = fs.readFileSync(file, 'utf8');
    const relative = path.relative(root, file).replace(/\\/g, '/');
    const requirePattern = /require\(\s*['"]([^'"]+)['"]\s*\)/g;
    let match;
    while ((match = requirePattern.exec(source)) !== null) {
      const target = match[1];
      if (!target.startsWith('.')) {
        throw new Error(`${relative} 不能 require 独立分包外的模块：${target}`);
      }
      const resolved = path.resolve(path.dirname(file), target);
      if (resolved !== independentAbs && !resolved.startsWith(`${independentAbs}${path.sep}`)) {
        throw new Error(`${relative} 的相对 require 越出独立分包：${target}`);
      }
    }
  }

  const appScript = read('app.js');
  if (!appScript.includes('wx.onAgentHandoff') || !appScript.includes('takeAgentHandoff')) {
    throw new Error('app.js must register wx.onAgentHandoff and expose takeAgentHandoff().');
  }
  const envFile = path.join(root, independentRoot, 'shared/env.js');
  if (!fs.existsSync(envFile) || !read(`${independentRoot}/shared/env.js`).includes(apiBaseUrl)) {
    throw new Error('packages/wechat-ai/shared/env.js 未与 config/index.js 同步，请运行 scripts/sync-ai-config.js。');
  }

  const evalData = JSON.parse(read('ai/eval-intents.json'));
  if (!Array.isArray(evalData.cases) || evalData.cases.length < 50 || evalData.cases.length > 100) {
    throw new Error('ai/eval-intents.json 的 cases 数量必须在 50-100 之间（微信评测要求）。');
  }
  const allowedTags = ['time', 'location', 'negative', 'unregistered', 'private_data', 'public_data'];
  let negatives = 0;
  let timeCases = 0;
  let locationCases = 0;
  let unregistered = 0;
  for (const testCase of evalData.cases) {
    if (!testCase || typeof testCase.intent !== 'string' || !testCase.intent.trim()) {
      throw new Error('ai/eval-intents.json 存在空 intent 用例。');
    }
    const tags = testCase.tags === undefined ? [] : testCase.tags;
    if (!Array.isArray(tags)) throw new Error('ai/eval-intents.json 用例 tags 必须是数组。');
    tags.forEach((tag) => {
      if (allowedTags.indexOf(tag) === -1) {
        throw new Error(`ai/eval-intents.json 存在未知标签：${tag}`);
      }
    });
    if (tags.indexOf('unregistered') !== -1) {
      const kinds = ['private_data', 'public_data'].filter((tag) => tags.indexOf(tag) !== -1);
      if (kinds.length !== 1) {
        throw new Error('unregistered 用例必须且只能带 private_data 或 public_data 之一。');
      }
      if (tags.length !== 2) throw new Error('unregistered 用例不能带其他标签。');
      unregistered += 1;
    } else if (tags.length > 1) {
      throw new Error('ai/eval-intents.json 每个普通用例只允许一个标签。');
    }
    if (tags.indexOf('negative') !== -1) negatives += 1;
    if (tags.indexOf('time') !== -1) timeCases += 1;
    if (tags.indexOf('location') !== -1) locationCases += 1;
  }
  if (negatives < 8) throw new Error('ai/eval-intents.json 至少需要 8 条负例用例。');
  if (timeCases < 4) throw new Error('ai/eval-intents.json 至少需要 4 条时间标签用例。');
  if (locationCases < 3) throw new Error('ai/eval-intents.json 至少需要 3 条位置标签用例。');
  if (unregistered < 2) throw new Error('ai/eval-intents.json 至少需要 2 条未注册用例。');
  if (!Array.isArray(evalData.entities) || !evalData.entities.length) {
    throw new Error('ai/eval-intents.json 需要 entities 业务对象列表。');
  }
  const entitySources = new Set();
  for (const entity of evalData.entities) {
    if (!entity || typeof entity.type !== 'string' || !entity.type || typeof entity.content !== 'string' || !entity.content) {
      throw new Error('ai/eval-intents.json entities 需要 type 与 content。');
    }
    if (typeof entity.source !== 'string' || !toolNames.has(entity.source)) {
      throw new Error(`ai/eval-intents.json entity.source 未匹配到原子接口：${entity.source}`);
    }
    entitySources.add(entity.source);
  }
  for (const toolName of toolNames) {
    if (!entitySources.has(toolName)) {
      throw new Error(`ai/eval-intents.json entities 未覆盖原子接口：${toolName}`);
    }
  }
}

// 项目解析是异步的：放在最后，成功才打印通过，失败时报错并以非零码退出。
checkProjectResolution().then(
  () => console.log('Mini Program static structure check passed.'),
  (error) => {
    console.error(error.message);
    process.exit(1);
  },
);
