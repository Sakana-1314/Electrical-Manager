// 接口地址解析：config/index.js 只配置域名（origin），/api/v1 前缀由这里统一追加。
const { apiBaseUrl: configured } = require('./index');

const origin = String(configured || '').trim().replace(/\/+$/, '');
if (origin && !/^https?:\/\/[^/]+$/i.test(origin)) {
  throw new Error('config/index.js 的 apiBaseUrl 只允许填写接口域名（形如 https://api.example.com）');
}

module.exports = {
  apiBaseUrl: origin ? `${origin}/api/v1` : '',
};
