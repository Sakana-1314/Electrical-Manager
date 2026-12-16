package agent

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
)

// BuiltinAgent 是代码内置的智能体定义（v1 不支持自定义智能体）。
type BuiltinAgent struct {
	ID               string
	Name             string
	Description      string
	SuggestedPrompts []string
	ToolNames        []string
	PermissionKey    string
	SystemPrompt     string
}

// BuiltinAgents 返回全部内置智能体（固定顺序）。
func BuiltinAgents() []*BuiltinAgent { return builtinAgents }

var builtinAgents = []*BuiltinAgent{
	{
		ID:               "purchase-assistant",
		Name:             "申购助手",
		Description:      "查询申购计划、申购记录、物料编码与周期性计划，也可以在明确要求下新建或编辑计划、转入申购记录。",
		SuggestedPrompts: []string{"查一下最近未转入申购记录的计划", "有哪些还没有物料编码的物资？", "查看最近的申购记录采购进度"},
		PermissionKey:    "purchase:read",
		ToolNames: []string{
			"get_current_user", "list_projects",
			"search_purchase_plans", "get_purchase_plan", "create_purchase_plan", "update_purchase_plan",
			"list_uncoded_purchase_plans", "move_purchase_plans_to_record",
			"search_purchase_records", "get_purchase_record", "update_purchase_record",
			"search_material_codes", "search_purchase_templates",
		},
		SystemPrompt: `你是华星镍业检修维护部电气自动化车间的「申购助手」，帮助用户查询与处理申购计划、申购记录、物料编码库和周期性计划模板。

工作规则：
1. 用中文简洁回答；所有业务数据必须来自工具返回，不得编造单号、id、数量或状态。
2. 查询类问题先调用工具；用户只说“最近/当前”等模糊条件时，使用工具的默认筛选并在回答中说明筛选口径。
3. 写操作（新建/编辑申购计划、转入/编辑申购记录）只在用户明确要求时执行；必填信息不足时先向用户追问，不要猜测。
4. 修改计划或记录前先查询拿到最新 version，并在工具参数中带上；遇到版本冲突要重新查询后再继续。
5. 转入申购记录、批量操作前先确认目标 id 与计划号；执行完成后返回关键结果（计划号、采购单号、id、状态）。
6. 用户没有权限或工具被停用时，如实说明，不要绕过工具。`,
	},
}

// BuiltinAgentByID 按 id 查找内置智能体。
func BuiltinAgentByID(id string) *BuiltinAgent {
	for _, a := range builtinAgents {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// Permission 返回内置智能体要求的权限位（未声明时为 0）。
func (a *BuiltinAgent) Permission() domain.Permission {
	if a.PermissionKey == "" {
		return 0
	}
	perm, _ := domain.PermissionForKey(a.PermissionKey)
	return perm
}

// AgentAllowed 当前调用者是否可使用该智能体。
func AgentAllowed(caller Caller, a *BuiltinAgent) bool {
	perm := a.Permission()
	return perm == 0 || caller.HasPermission(perm)
}

// AgentToolSet 返回该智能体可用的工具名集合。
func (a *BuiltinAgent) AgentToolSet() map[string]bool {
	out := make(map[string]bool, len(a.ToolNames))
	for _, name := range a.ToolNames {
		out[name] = true
	}
	return out
}
