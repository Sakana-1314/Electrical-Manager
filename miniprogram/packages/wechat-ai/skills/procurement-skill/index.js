const skill = wx.modelContext.createSkill('packages/wechat-ai/skills/procurement-skill');

skill.registerAPI('searchPurchasePlans', require('./apis/searchPurchasePlans'));
skill.registerAPI('getPurchasePlan', require('./apis/getPurchasePlan'));
skill.registerAPI('searchPurchaseRecords', require('./apis/searchPurchaseRecords'));
skill.registerAPI('getPurchaseRecord', require('./apis/getPurchaseRecord'));
skill.registerAPI('searchMaterialCodes', require('./apis/searchMaterialCodes'));

module.exports = skill;
