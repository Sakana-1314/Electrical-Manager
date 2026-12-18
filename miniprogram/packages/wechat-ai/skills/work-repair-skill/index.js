const skill = wx.modelContext.createSkill('packages/wechat-ai/skills/work-repair-skill');

skill.registerAPI('searchWorkTasks', require('./apis/searchWorkTasks'));
skill.registerAPI('getWorkTask', require('./apis/getWorkTask'));
skill.registerAPI('searchMyRepairs', require('./apis/searchMyRepairs'));
skill.registerAPI('searchRepairQueue', require('./apis/searchRepairQueue'));
skill.registerAPI('getRepairStats', require('./apis/getRepairStats'));
skill.registerAPI('getRepair', require('./apis/getRepair'));

module.exports = skill;
