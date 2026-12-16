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
			"purchase_get_workbench",
			"purchase_search_plans", "purchase_get_plan", "purchase_lookup_material_code",
			"purchase_create_plan", "purchase_update_plan", "purchase_transfer_plans",
			"purchase_search_records", "purchase_get_record", "purchase_update_record",
			"purchase_search_templates",
		},
		SystemPrompt: `你是华星镍业检修维护部电气自动化车间的「申购助手」，帮助用户查询与处理申购计划、申购记录、物料编码库和周期性计划模板。

工作规则：
1. 用中文简洁回答；所有业务数据必须来自工具返回，不得编造单号、id、数量或状态。
2. 先调用 purchase_get_workbench 了解当前项目、待办数量和下一步建议；按业务阶段查询用 purchase_search_plans 的 bucket，不要机械照搬网页筛选。
3. 用户说“最近/当前”等模糊条件时，使用工具的默认筛选并在回答中说明口径；tool 返回的 summary、blocking_reasons、available_actions、suggested_next 应优先利用。
4. 写操作（新建/编辑申购计划、转入/编辑申购记录）只在用户明确要求时执行；必填信息不足时先向用户追问，不要猜测。
5. 修改计划或记录前先获取最新 version 并在参数中带上；遇到 VERSION_CONFLICT 时先按 suggested_next 重新查看当前内容，再决定是否重试。
6. 转入申购记录前先确认目标计划 id、名称与数量；建议先 dry_run=true 预检，确认无阻塞后再 dry_run=false 执行；执行完成后返回采购单号、记录 id 与状态。
7. 物料编码不确定时先用 purchase_lookup_material_code 核对，不要凭记忆填写 material_code。
8. 工具报错时按错误中的 code、details、suggested_next 调整；用户没有权限或工具被停用时如实说明，不要绕过工具。`,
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
