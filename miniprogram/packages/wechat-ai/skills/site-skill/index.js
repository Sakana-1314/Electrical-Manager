const skill = wx.modelContext.createSkill('packages/wechat-ai/skills/site-skill');

skill.registerAPI('searchHazards', require('./apis/searchHazards'));
skill.registerAPI('getHazard', require('./apis/getHazard'));
skill.registerAPI('searchLedgerItems', require('./apis/searchLedgerItems'));
skill.registerAPI('getLedgerItem', require('./apis/getLedgerItem'));

module.exports = skill;
