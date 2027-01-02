/**
 * 小程序修复点离线测试：错误提示保留服务端 message/details、默认项目兜底、记录分页/隐患幂等键静态守卫。
 */
const fs = require('fs');
const path = require('path');
const assert = require('assert');

const root = path.resolve(__dirname, '..');
const storage = new Map();
global.wx = {
  getStorageSync: (key) => (storage.has(key) ? storage.get(key) : ''),
  setStorageSync: (key, value) => storage.set(key, value),
  removeStorageSync: (key) => storage.delete(key),
  getAppBaseInfo: () => ({ language: 'zh_CN' }),
  getSystemInfoSync: () => ({ language: 'zh_CN' }),
};

async function main() {
  const i18n = require(path.join(root, 'utils/i18n.js'));
  i18n.initializeI18n();
  const { formatApiError } = require(path.join(root, 'utils/request.js'));

  // 搜索历史按页面分区存本地：去重、最新在前、最多 10 条、可清除。
  const searchHistory = require(path.join(root, 'utils/searchHistory.js'));
  assert.deepStrictEqual(searchHistory.load('unit-a'), []);
  searchHistory.add('unit-a', ' 接触器 ');
  searchHistory.add('unit-a', '断路器');
  searchHistory.add('unit-a', '接触器');
  assert.deepStrictEqual(searchHistory.load('unit-a'), ['接触器', '断路器']);
  assert.deepStrictEqual(searchHistory.load('unit-b'), [], 'search history must not leak across keys');
  for (let i = 0; i < 12; i += 1) searchHistory.add('unit-a', `关键词${i}`);
  assert.strictEqual(searchHistory.load('unit-a').length, searchHistory.MAX_ITEMS);
  searchHistory.clear('unit-a');
  assert.deepStrictEqual(searchHistory.load('unit-a'), []);

  // 列表搜索关键词高亮：rich-text 节点 HTML（<div style> 包裹 + 命中词红色 span）。
  const richText = require(path.join(root, 'utils/richText.js'));
  assert.deepStrictEqual(
    richText.collectTerms('熔断|接触器 ｜ 熔断', { name: '接触器' }),
    ['熔断', '接触器'],
    'collectTerms must split | / ｜, dedupe and merge field values',
  );
  const highlighted = richText.highlightHtml('交流接触器 CJX2', ['接触器', 'cjx2']);
  assert(
    highlighted.includes('<span style="') && highlighted.includes('>接触器</span>'),
    'matched keyword must be wrapped in a red span',
  );
  assert(highlighted.includes('>CJX2</span>'), 'matching must be case-insensitive');
  assert(
    richText.highlightHtml('<b>危险</b>', ['危险']).includes('&lt;b&gt;'),
    'field text must be HTML-escaped before wrapping in rich-text nodes',
  );
  assert(
    richText.fieldHtml('普通文本', []).startsWith('<div style="') &&
      richText.fieldHtml('普通文本', []).endsWith('</div>'),
    'every field must be wrapped in a styled div',
  );
  const richItems = richText.attachRichText(
    [{ name: '交流接触器', qty: '5', unit: '个' }],
    ['接触器'],
    { name: 'name', quantity: (item) => richText.quantitySegments(item.qty, item.unit) },
  );
  assert(
    richItems[0].rich.name.includes('接触器</span>') && richItems[0].rich.quantity.includes('个'),
    'attachRichText must attach rich nodes per field',
  );

  // 403 FORBIDDEN 保留服务端具体原因
  const forbidden = formatApiError(
    { code: 'FORBIDDEN', message: '没有操作该报修单的权限' },
    'requestFailed',
  );
  assert.strictEqual(forbidden.message, '没有操作该报修单的权限');

  // 422 附带字段级错误明细
  const validation = formatApiError(
    {
      code: 'VALIDATION_ERROR',
      message: '请求参数校验失败',
      details: { errors: [{ loc: ['body', 'due_date'], msg: 'Field required', input: 'x' }] },
    },
    'requestFailed',
  );
  assert(validation.message.includes('请求参数校验失败'));
  assert(validation.message.includes('due_date: Field required'));
  assert(validation.details && validation.details.errors.length === 1);

  // 认证类错误仍用本地化文案兜底
  const unauthorized = formatApiError({ code: 'UNAUTHORIZED' }, 'requestFailed');
  assert.strictEqual(unauthorized.message, i18n.t('loginRequired'));

  // MCP 地址 / JSON 生成：与网页端同格式（地址只带 token，JSON 走请求头）。
  const mcp = require(path.join(root, 'utils/mcp.js'));
  assert.strictEqual(
    mcp.resolveMcpUrl('a+b/c', 'https://api.example.com/api/v1'),
    'https://api.example.com/api/v1/mcp/?token=a%2Bb%2Fc',
  );
  assert.deepStrictEqual(JSON.parse(mcp.resolveMcpJson('token-value', 'https://api.example.com/api/v1')), {
    mcpServers: {
      电气无忧: {
        type: 'http',
        url: 'https://api.example.com/api/v1/mcp/',
        headers: { 'X-API-Token': 'token-value' },
      },
    },
  });

  // 助手 Markdown 中的后端图片地址按当前接口线路改写，外部地址保持不变。
  const agentThink = require(path.join(root, 'utils/agentThink.js'));
  assert.strictEqual(
    agentThink.resolveAgentImageUrls(
      '![台账图](/api/v1/files/images/file-1)',
      'https://api.example.com/api/v1/',
    ),
    '![台账图](https://api.example.com/api/v1/files/images/file-1)',
  );
  assert.strictEqual(
    agentThink.resolveAgentImageUrls(
      '![外链](https://img.example.com/a.png)',
      'https://api.example.com/api/v1',
    ),
    '![外链](https://img.example.com/a.png)',
  );
  assert.strictEqual(
    agentThink.resolveAgentImageUrls('![图](/api/v1/files/images/file-1)', ''),
    '![图](/api/v1/files/images/file-1)',
  );

  // 默认项目兜底：is_default 不能因 projectSummary 裁剪而丢失（默认项不在列表首位时仍能选对）
  const requestPath = require.resolve(path.join(root, 'utils/request.js'));
  delete require.cache[requestPath];
  require.cache[requestPath] = {
    id: requestPath,
    filename: requestPath,
    loaded: true,
    exports: {
      request: async (options) => {
        if (options.url === '/projects') {
          return [
            { id: 1, name: '一号项目', enabled: true, is_default: false },
            { id: 2, name: '默认项目', enabled: true, is_default: true },
          ];
        }
        return {};
      },
      requestCached: async () => ({}),
      uploadImage: async () => ({}),
    },
  };
  storage.clear();
  const project = require(path.join(root, 'utils/project.js'));
  const resolvedId = await project.ensureProject({ force: true });
  assert.strictEqual(resolvedId, 2);

  // 记录分页按单据页数而不是展开行数判断 hasMore；隐患登记幂等键绑定表单内容
  const recordsSource = fs.readFileSync(
    path.join(root, 'packages/warehouse/pages/records/records.js'),
    'utf8',
  );
  assert(recordsSource.includes('hasMore: page * this.data.pageSize < total'));
  const hazardSource = fs.readFileSync(
    path.join(root, 'packages/hazard/pages/hazard-create/hazard-create.js'),
    'utf8',
  );
  assert(hazardSource.includes('submitFingerprint'));
  assert(hazardSource.includes('JSON.stringify(payload)'));
  const inventorySource = fs.readFileSync(
    path.join(root, 'packages/warehouse/pages/inventory/inventory.js'),
    'utf8',
  );
  assert(inventorySource.includes('onShow()'));

  // 详情分享图：只带 id 下载最新卡片 PNG（不附加 project_id），写入本地文件后供转发卡片使用。
  delete require.cache[requestPath];
  const shareCard = require(path.join(root, 'utils/shareCard.js'));
  const written = {};
  global.wx.env = { USER_DATA_PATH: '/tmp' };
  global.wx.getFileSystemManager = () => ({
    writeFile: ({ filePath, data, success }) => {
      written[filePath] = data;
      success();
    },
  });
  global.wx.request = (options) => {
    assert(options.responseType === 'arraybuffer', 'share image download must use arraybuffer');
    assert(options.method === 'GET', 'share image download must use GET');
    assert(
      options.url.endsWith('/hazards/9/share-image') && !options.url.includes('project_id'),
      'share image URL must only carry the entity id',
    );
    assert(options.header['Accept-Language'], 'share image download must declare locale');
    options.success({ statusCode: 200, data: new ArrayBuffer(8) });
  };
  const shareCardPage = {};
  await shareCard.prepareShareCard(shareCardPage, '/hazards/9/share-image');
  assert(
    shareCardPage._shareCardPath && shareCardPage._shareCardPath.endsWith('.png'),
    'share card image must be saved as a local png path',
  );
  assert(
    written[shareCardPage._shareCardPath] instanceof ArrayBuffer,
    'share card image bytes must be written to the local file',
  );
  const readyPayload = shareCard.shareCardPayload({ title: '隐患', path: '/p' }, shareCardPage);
  assert(readyPayload.imageUrl === shareCardPage._shareCardPath, 'ready share card path must be used as imageUrl');
  const pendingPayload = shareCard.shareCardPayload({ title: '隐患', path: '/p' }, {});
  assert(
    pendingPayload.imageUrl.includes('share-logo.png'),
    'unready share card must fall back to logo instead of an automatic screenshot',
  );
  const resolvedPayload = await pendingPayload.promise;
  assert(resolvedPayload.imageUrl.includes('share-logo.png'), 'promise payload must resolve with a valid imageUrl');

  console.log('Mini Program fix checks passed.');
}

main().catch((error) => {
  console.error(error.stack || error.message);
  process.exit(1);
});
