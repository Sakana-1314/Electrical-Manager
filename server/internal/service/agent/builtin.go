package agent

// AgentLegacyID 是 agent_conversation.agent_id 的历史占位值，仅用于兼容旧数据与回滚。
// 智能体的名称、系统提示词与可用工具范围固定在代码侧（见 profiles.go 的 builtinProfiles）。
const AgentLegacyID = "purchase-assistant"
