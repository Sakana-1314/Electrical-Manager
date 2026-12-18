const skill = wx.modelContext.createSkill('packages/wechat-ai/skills/warehouse-skill');

skill.registerAPI('searchWarehouseStock', require('./apis/searchWarehouseStock'));
skill.registerAPI('searchLiteStock', require('./apis/searchLiteStock'));
skill.registerAPI('searchHuaxingStock', require('./apis/searchHuaxingStock'));
skill.registerAPI('getMaterialDetail', require('./apis/getMaterialDetail'));
skill.registerAPI('searchStockOperations', require('./apis/searchStockOperations'));

module.exports = skill;
