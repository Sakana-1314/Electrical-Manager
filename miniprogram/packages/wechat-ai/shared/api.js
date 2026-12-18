const { ensureSession, requirePermission } = require('./session');
const { SkillError } = require('./errors');
const { describeRequestError, errorReply } = require('./result');

/**
 * 原子接口统一外壳：确保登录 → 校验权限位 → 执行 handler → 把异常转成模型的 isError 结果。
 * handler 返回 successReply(...)；抛出的 SkillError / 请求错误都会转成
 * 「原因 + 下一步 + 不要重复调用」的 content，不向平台暴露异常堆栈。
 */
function defineApi(options = {}) {
  const label = options.label || options.name || '数据';
  return async function handler(args = {}, context = {}) {
    try {
      const input = args && typeof args === 'object' ? args : {};
      const session = await ensureSession();
      if (options.permission) requirePermission(session, options.permission, label);
      return await options.run(input, session, context);
    } catch (error) {
      if (error instanceof SkillError) return errorReply(error.message);
      return errorReply(describeRequestError(error, label));
    }
  };
}

module.exports = { defineApi };
