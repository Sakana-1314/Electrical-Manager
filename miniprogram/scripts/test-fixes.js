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

  console.log('Mini Program fix checks passed.');
}

main().catch((error) => {
  console.error(error.stack || error.message);
  process.exit(1);
});
