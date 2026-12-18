/**
 * 原子接口内部统一错误：message 直接作为给模型的 content 文案（事实 + 下一步 + 禁止重复）。
 * 与微信小程序主包无依赖——本目录位于独立分包，不能 require 主包代码。
 */
class SkillError extends Error {
  constructor(message, options = {}) {
    super(message);
    this.name = 'SkillError';
    this.code = options.code || 'SKILL_ERROR';
  }
}

module.exports = { SkillError };
