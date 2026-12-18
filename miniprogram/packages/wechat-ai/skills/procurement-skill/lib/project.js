const { request } = require('../../../shared/request');
const { SkillError } = require('../../../shared/errors');
const { text } = require('../../../shared/format');

/**
 * 申购列表的项目筛选：默认全部项目（project_id=all）。
 * AI 侧允许传项目名称；这里经 /projects 解析成启用项目 id，
 * 找不到 / 命中多个时返回可用项目清单与下一步，不自行猜测项目。
 */
async function resolveProjectFilter(projectName) {
  const name = text(projectName);
  if (!name || name === '全部' || name === '全部项目' || name.toLowerCase() === 'all') {
    return { projectId: 'all', projectName: '' };
  }
  const projects = await request({ url: '/projects' });
  const enabled = (Array.isArray(projects) ? projects : []).filter((project) => {
    return project && Number(project.id) > 0 && project.enabled !== false;
  });
  const lowered = name.toLowerCase();
  const exact = enabled.filter((project) => text(project.name).toLowerCase() === lowered);
  const fuzzy = exact.length
    ? exact
    : enabled.filter((project) => {
        const projectText = text(project.name).toLowerCase();
        return projectText && (projectText.indexOf(lowered) !== -1 || lowered.indexOf(projectText) !== -1);
      });
  if (fuzzy.length === 1) {
    return { projectId: String(fuzzy[0].id), projectName: text(fuzzy[0].name) };
  }
  if (fuzzy.length > 1) {
    throw new SkillError(
      `项目名称「${name}」匹配到多个启用项目：${fuzzy.map((project) => text(project.name)).join('、')}。请向用户确认要查询的具体项目名称后重试；不要重复使用当前项目名称。`,
      { code: 'PROJECT_AMBIGUOUS' },
    );
  }
  const available = enabled.map((project) => text(project.name)).filter(Boolean);
  throw new SkillError(
    `没有找到名为「${name}」的启用项目。当前可用项目：${available.length ? available.join('、') : '无'}。请向用户确认；如果用户想查询全部项目，请不要填写 projectName。不要重复使用当前项目名称。`,
    { code: 'PROJECT_NOT_FOUND' },
  );
}

module.exports = { resolveProjectFilter };
