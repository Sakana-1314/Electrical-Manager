/**
 * 工作管理的小程序文案块（中 / 印尼），由 utils/i18n.js 合并进两套词典。
 *
 * 单独成文件是因为字典已经很长：新增模块只追加自己的一块，`scripts/check.js`
 * 会校验两套词典的 key 集合完全一致。
 */
const ZH_CN = {
  workTasksTitle: '工作管理',
  workTasksDescription: '工作任务与完成进度',
  workSearchPlaceholder: '搜索工作任务、步骤、责任人或备注',
  workResultCount: '共 {count} 个任务',
  loadingWorkTasks: '正在加载工作任务',
  workTasksEmpty: '暂无工作任务',
  workTasksEmptyFiltered: '没有找到符合条件的工作任务，试试减少筛选条件',
  workTasksLoadFailed: '工作任务加载失败，请重试',
  workDetailTitle: '任务详情',
  shareWorkDetail: '工作任务详情',
  loadingWorkDetail: '正在加载任务详情',
  workDetailFailed: '任务详情加载失败，请重试',
  invalidWorkTask: '任务标识无效',
  workInfo: '任务信息',
  workStepsLabel: '事项或步骤',
  workStartDateLabel: '开始时间',
  workEndDateLabel: '完成时间',
  workOwnerLabel: '责任人',
  workProgressLabel: '完成度',
  workRemarkLabel: '备注',
  workTagsLabel: '标签',
  workImagesLabel: '图片附件',
  workNoImages: '暂无图片',
  workStatusLabel: '完成状态',
  workStatusDone: '已完成',
  workStatusDoing: '未完成',
  workTagFilterTitle: '标签',
};

const ID_ID = {
  workTasksTitle: 'Manajemen Pekerjaan',
  workTasksDescription: 'Tugas pekerjaan dan kemajuannya',
  workSearchPlaceholder: 'Cari tugas, langkah, penanggung jawab, atau catatan',
  workResultCount: '{count} tugas',
  loadingWorkTasks: 'Memuat tugas pekerjaan',
  workTasksEmpty: 'Belum ada tugas pekerjaan',
  workTasksEmptyFiltered: 'Tidak ada tugas yang cocok, coba kurangi filter',
  workTasksLoadFailed: 'Gagal memuat tugas, silakan coba lagi',
  workDetailTitle: 'Detail Tugas',
  shareWorkDetail: 'Detail Tugas',
  loadingWorkDetail: 'Memuat detail tugas',
  workDetailFailed: 'Gagal memuat detail tugas, silakan coba lagi',
  invalidWorkTask: 'Identitas tugas tidak valid',
  workInfo: 'Informasi Tugas',
  workStepsLabel: 'Rincian atau Langkah',
  workStartDateLabel: 'Tanggal Mulai',
  workEndDateLabel: 'Tanggal Selesai',
  workOwnerLabel: 'Penanggung Jawab',
  workProgressLabel: 'Kemajuan',
  workRemarkLabel: 'Catatan',
  workTagsLabel: 'Tag',
  workImagesLabel: 'Lampiran Foto',
  workNoImages: 'Belum ada foto',
  workStatusLabel: 'Status',
  workStatusDone: 'Selesai',
  workStatusDoing: 'Belum selesai',
  workTagFilterTitle: 'Tag',
};

module.exports = { ID_ID, ZH_CN };
