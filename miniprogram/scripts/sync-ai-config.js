const fs = require('fs');
const path = require('path');

const root = path.resolve(__dirname, '..');

/**
 * 把主包 config/index.js 里的接口域名同步到微信 AI 独立分包（packages/wechat-ai/shared/env.js）。
 *
 * 独立分包不能 require 主包文件，所以原子接口运行时需要一份自己的接口地址；
 * 仓库不提交真实域名（与 config/index.js 同一约定），本地与 CI 都由本脚本生成。
 * 在 check / test / upload 前调用，文件名被 .gitignore 忽略。
 */
function syncAiConfig() {
  const configPath = path.join(root, 'config/index.js');
  if (!fs.existsSync(configPath)) {
    throw new Error(
      '缺少 config/index.js：请复制 config/index.example.js 为 config/index.js 并填写接口域名（CI 由 MINIPROGRAM_API_BASE_URL 生成）。',
    );
  }
  const configured = String(require(configPath).apiBaseUrl || '').trim().replace(/\/+$/, '');
  if (!/^https:\/\/[^/]+$/.test(configured) || /example\.com/i.test(configured)) {
    throw new Error(
      'config/index.js 的 apiBaseUrl 只填接口域名（https://<域名>，不带路径与结尾斜杠，不能是模板占位值）。',
    );
  }
  const apiBaseUrl = `${configured}/api/v1`;
  const targetDir = path.join(root, 'packages/wechat-ai/shared');
  const target = path.join(targetDir, 'env.js');
  fs.mkdirSync(targetDir, { recursive: true });
  const content = [
    '// 由 scripts/sync-ai-config.js 根据 config/index.js 生成，请勿提交或手改。',
    `module.exports = { apiBaseUrl: ${JSON.stringify(apiBaseUrl)} };`,
    '',
  ].join('\n');
  fs.writeFileSync(target, content, 'utf8');
  return apiBaseUrl;
}

if (require.main === module) {
  try {
    const apiBaseUrl = syncAiConfig();
    console.log(`已生成微信 AI 接口配置：${apiBaseUrl}`);
  } catch (error) {
    console.error(error.message);
    process.exit(1);
  }
}

module.exports = { syncAiConfig };
