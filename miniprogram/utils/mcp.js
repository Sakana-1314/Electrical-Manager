/**
 * MCP 地址 / 客户端 JSON 配置：与网页端 `web/src/config/env.ts` 的
 * `resolveMcpUrl` / `resolveMcpJson` 保持同一份格式，方便同一用户在多端复制使用。
 *
 * - MCP 地址只携带接口令牌（`?token=`），不带项目参数；申购工具固定使用系统默认项目。
 * - MCP JSON 的地址不带令牌，令牌放在 `X-API-Token` 请求头。
 */
const { apiBaseUrl } = require('../config/api');

function resolveMcpEndpointUrl(baseUrl = apiBaseUrl) {
  return `${String(baseUrl || '').replace(/\/+$/, '')}/mcp/`;
}

function resolveMcpUrl(token, baseUrl = apiBaseUrl) {
  return `${resolveMcpEndpointUrl(baseUrl)}?token=${encodeURIComponent(String(token || ''))}`;
}

function resolveMcpJson(token, baseUrl = apiBaseUrl) {
  return JSON.stringify(
    {
      mcpServers: {
        电气无忧: {
          type: 'http',
          url: resolveMcpEndpointUrl(baseUrl),
          headers: { 'X-API-Token': String(token || '') },
        },
      },
    },
    null,
    2,
  );
}

module.exports = { resolveMcpJson, resolveMcpUrl };
