/**
 * 工作管理（一行一个任务）：标签拆分 / 合并、完成度展示与列表卡派生字段。
 *
 * 与网页端 `web/src/utils/work.ts` 同一套口径：标签以英文逗号落库，
 * 完成度是 0~100 的整数百分比，100 即「已完成」（后端按 progress >= 100 判定）。
 */

/** 拆分标签串（英文 / 中文逗号都认），去空白、去空、去重保序。 */
function splitWorkTags(value) {
  const out = [];
  const seen = {};
  String(value || '')
    .split(/[,，]/)
    .forEach((part) => {
      const tag = part.trim();
      if (!tag || seen[tag]) return;
      seen[tag] = true;
      out.push(tag);
    });
  return out;
}

/** 标签列表 → 英文逗号分隔字符串（服务端存储口径）。 */
function joinWorkTags(tags) {
  return splitWorkTags((tags || []).join(',')).join(',');
}

/** 完成度归一：非数字按 0，越界夹到 0~100，四舍五入取整。 */
function normalizeProgress(value) {
  const number = Number(value);
  if (!Number.isFinite(number)) return 0;
  return Math.min(100, Math.max(0, Math.round(number)));
}

/** 是否已完成（与后端 status=已完成 的判定一致）。 */
function isWorkDone(progress) {
  return normalizeProgress(progress) >= 100;
}

/** 日期显示：YYYY-MM-DD → YYYY/MM/DD（空值留空）。 */
function formatWorkDate(value) {
  return String(value || '').replace(/-/g, '/');
}

/**
 * 任务读模型 → 列表卡 / 详情页展示字段。
 *
 * - 空字段一律留空，由模板决定是否渲染（详情页不写「未填写」占位）；
 * - 图片补 preview_url / original_url，点开可直接预览。
 */
function decorateWorkTask(task, imageUrl) {
  const progress = normalizeProgress(task.progress);
  const tags = splitWorkTags(task.tags);
  const images = (task.images || []).map((image) => ({
    ...image,
    preview_url: imageUrl(image.id, 192),
    original_url: imageUrl(image.id),
  }));
  return {
    ...task,
    progress,
    done: progress >= 100,
    progress_label: `${progress}%`,
    tags,
    tags_label: tags.join(' / '),
    tag_count: tags.length,
    images,
    start_label: formatWorkDate(task.start_date),
    end_label: formatWorkDate(task.end_date),
    steps_label: String(task.steps || '').trim(),
    owner_label: String(task.owner || '').trim(),
    remark_label: String(task.remark || '').trim(),
  };
}

module.exports = {
  decorateWorkTask,
  formatWorkDate,
  isWorkDone,
  joinWorkTags,
  normalizeProgress,
  splitWorkTags,
};
