const { SkillError } = require('./errors');

/** 把对象拼成 query 字符串：省略 undefined / null / 空串，逐项 encodeURIComponent。 */
function buildQuery(params = {}) {
  if (!params || typeof params !== 'object') return '';
  return Object.keys(params)
    .filter((key) => params[key] !== undefined && params[key] !== null && String(params[key]) !== '')
    .map((key) => `${encodeURIComponent(key)}=${encodeURIComponent(String(params[key]))}`)
    .join('&');
}

/** 页面路径 + query（与主包 utils/share.buildSharePath 编码口径一致）。 */
function pagePath(path, params) {
  const query = buildQuery(params);
  return query ? `${path}?${query}` : path;
}

/**
 * 原子接口成功返回：content 写「本次结果 + 下一步动作」，structuredContent 放精简业务数据。
 * handoff 按当前微信文档要求返回解析函数（data => ({ query, payload })），
 * 页面路径由 mcp.json 的 `_meta.ui.pagePath` 静态声明，query 用现有页面 onLoad 参数名。
 */
function successReply({ text, structuredContent, handoffQuery }) {
  const result = {
    isError: false,
    content: [{ type: 'text', text: String(text || '') }],
  };
  if (structuredContent && typeof structuredContent === 'object') {
    result.structuredContent = structuredContent;
  }
  result.handoff = () => ({ query: buildQuery(handoffQuery || {}) });
  return result;
}

/** 原子接口失败返回：不返回 structuredContent（平台会忽略），content 说明原因与下一步。 */
function errorReply(text) {
  return {
    isError: true,
    content: [{ type: 'text', text: String(text || '查询失败，请稍后重试。') }],
  };
}

function describeRequestError(error, label) {
  if (error instanceof SkillError) return error.message;
  const code = error && error.code;
  const statusCode = error && error.statusCode;
  if (code === 'NETWORK_ERROR') {
    return `网络异常，暂时无法查询${label}，请稍后重试。不要立即用相同参数反复调用。`;
  }
  if (statusCode === 401 || code === 'UNAUTHORIZED' || code === 'INVALID_TOKEN') {
    return `登录状态已失效，暂时无法查询${label}。请重新打开“电气无忧”小程序后再试，不要重复相同调用。`;
  }
  if (statusCode === 403 || code === 'FORBIDDEN') {
    return `当前账号没有查询${label}的权限。如需开通，请联系系统管理员；不要向用户编造查询结果。`;
  }
  if (statusCode === 400 || statusCode === 404 || statusCode === 422 || code === 'VALIDATION_ERROR' || code === 'DATA_CONFLICT') {
    const reason = (error && error.message) || '查询条件不正确';
    return `${reason}。请检查编号、日期或筛选条件后重试；不要用相同参数重复调用。`;
  }
  if (code === 'MINI_PROGRAM_REGISTRATION_DISABLED') {
    return '该小程序已关闭新用户注册，暂时无法查询。请不要重复调用，也不要编造数据。';
  }
  const reason = (error && error.message) || '服务暂不可用';
  return `查询${label}失败：${reason}。请稍后重试；不要用相同参数反复调用。`;
}

module.exports = {
  SkillError,
  buildQuery,
  describeRequestError,
  errorReply,
  pagePath,
  successReply,
};
