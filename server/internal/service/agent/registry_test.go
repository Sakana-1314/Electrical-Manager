package agent

import (
	"encoding/json"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
)

func TestToolRegistryIsConsistent(t *testing.T) {
	tools := ListTools()
	if len(tools) != 13 {
		t.Fatalf("expected 13 tools, got %d", len(tools))
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		if tool.Name == "" || tool.Title == "" || tool.Description == "" || tool.Module == "" || tool.ModuleKey == "" {
			t.Errorf("tool %q has empty metadata", tool.Name)
		}
		if seen[tool.Name] {
			t.Errorf("duplicate tool name %s", tool.Name)
		}
		seen[tool.Name] = true
		if tool.handler == nil {
			t.Errorf("tool %s has no handler", tool.Name)
		}
		if tool.InputSchema == nil || tool.InputSchema["type"] != "object" {
			t.Errorf("tool %s input schema is not an object schema", tool.Name)
		}
		if tool.OutputSchema == nil {
			t.Errorf("tool %s has no output schema", tool.Name)
		}
		if tool.PermissionKey != "" {
			if _, ok := domain.PermissionForKey(tool.PermissionKey); !ok {
				t.Errorf("tool %s references unknown permission %q", tool.Name, tool.PermissionKey)
			}
			if tool.Permission == 0 {
				t.Errorf("tool %s permission not resolved", tool.Name)
			}
		}
	}
	if ToolByName("search_purchase_plans") == nil || ToolByName("missing") != nil {
		t.Fatal("ToolByName lookup failed")
	}
}

func TestToolPermissionChecks(t *testing.T) {
	readTool := ToolByName("search_purchase_plans")
	writeTool := ToolByName("create_purchase_plan")
	readonly := Caller{Permissions: domain.PermPurchaseRead}
	if !ToolAllowed(readonly, readTool) || ToolAllowed(readonly, writeTool) {
		t.Fatal("readonly purchase caller should only see read tools")
	}
	writer := Caller{Permissions: domain.PermPurchaseRead | domain.PermPurchaseWrite}
	if !ToolAllowed(writer, writeTool) {
		t.Fatal("purchase writer should see write tools")
	}
	if !ToolAllowed(Caller{}, ToolByName("get_current_user")) {
		t.Fatal("general tools should not require a permission")
	}
}

func TestSearchPlansRejectsArchivedForNonAdmin(t *testing.T) {
	caller := Caller{Permissions: domain.PermPurchaseRead}
	args, _ := json.Marshal(map[string]any{"status": []string{"已归档"}})
	if _, err := searchPurchasePlans(nil, caller, args); err == nil {
		t.Fatal("non-admin should not be able to search archived plans")
	} else if te, ok := err.(*ToolError); !ok || te.Code != "ARCHIVED_PURCHASE_PLAN_FORBIDDEN" {
		t.Fatalf("unexpected error: %#v", err)
	}
	status, err := checkPlanStatusFilter(caller, nil)
	if err != nil || len(status) != 1 || status[0] != domain.PlanStatusNormal {
		t.Fatalf("default status = %v, err = %v", status, err)
	}
	admin := Caller{Permissions: domain.PermSystemAdmin}
	if status, err := checkPlanStatusFilter(admin, []string{"已归档"}); err != nil || status[0] != "已归档" {
		t.Fatalf("admin should be allowed to query archived plans: %v %v", status, err)
	}
}

func TestToolArgValidationAndDefaults(t *testing.T) {
	args := createPurchasePlanArgs{Urgency: "正常", DemandDepartment: "HXNI 检修维护部", Status: "正常"}
	if err := decodeToolArgs(json.RawMessage(`{"name":"保险丝","model_spec":"RT18-32","unit_name":"只","planned_qty":"2.5","usage":"检修备件"}`), &args); err != nil {
		t.Fatalf("valid args rejected: %v", err)
	}
	if args.Urgency != "正常" || args.Status != "正常" || args.DemandDepartment != "HXNI 检修维护部" {
		t.Fatalf("defaults lost: %+v", args)
	}
	if err := decodeToolArgs(json.RawMessage(`{"name":"保险丝"}`), &createPurchasePlanArgs{}); err == nil {
		t.Fatal("missing required fields should fail validation")
	}
	var upd updatePurchaseRecordArgs
	if err := decodeToolArgs(json.RawMessage(`{"line_id":1,"version":2,"status":"已到货"}`), &upd); err != nil {
		t.Fatalf("update record args rejected: %v", err)
	}
	if upd.Status == nil || *upd.Status != "已到货" {
		t.Fatalf("status not decoded: %+v", upd)
	}
	var updPlan updatePurchasePlanArgs
	if err := decodeToolArgs(json.RawMessage(`{"id":1,"version":1,"status":"不存在的状态"}`), &updPlan); err == nil {
		t.Fatal("invalid plan status should fail validation")
	}
	var priceArgs updatePurchaseRecordArgs
	if err := decodeToolArgs(json.RawMessage(`{"line_id":1,"version":1,"unit_price":"12.50"}`), &priceArgs); err != nil {
		t.Fatalf("decimal unit_price rejected: %v", err)
	}
}

func TestBuiltinAgentsUseRegisteredTools(t *testing.T) {
	for _, def := range BuiltinAgents() {
		for name := range def.AgentToolSet() {
			if ToolByName(name) == nil {
				t.Errorf("agent %s references unknown tool %s", def.ID, name)
			}
		}
	}
	if BuiltinAgentByID("purchase-assistant") == nil || BuiltinAgentByID("nope") != nil {
		t.Fatal("BuiltinAgentByID failed")
	}
	caller := Caller{Permissions: domain.PermPurchaseRead}
	if !AgentAllowed(caller, BuiltinAgentByID("purchase-assistant")) {
		t.Fatal("purchase reader should be allowed to use purchase assistant")
	}
	if AgentAllowed(Caller{}, BuiltinAgentByID("purchase-assistant")) {
		t.Fatal("caller without purchase:read should not use purchase assistant")
	}
}

func modelRowsForTest(n int) []model.AgentMessage {
	rows := make([]model.AgentMessage, 0, n)
	for i := 0; i < n; i++ {
		role := RoleUser
		if i%2 == 1 {
			role = RoleAssistant
		}
		rows = append(rows, model.AgentMessage{Role: role, Content: "消息", Status: MessageComplete})
	}
	return rows
}

func TestBuildLLMMessagesWindowAndTruncation(t *testing.T) {
	rows := modelRowsForTest(30)
	msgs := buildLLMMessages("system", rows)
	if msgs[0].Role != "system" {
		t.Fatal("first message should be system")
	}
	if len(msgs) > maxHistoryMessages+1 {
		t.Fatalf("history not limited: %d", len(msgs))
	}
	if msgs[1].Role != "user" {
		t.Fatalf("history should start with user message: %s", msgs[1].Role)
	}
}

func TestConversationTitle(t *testing.T) {
	if got := conversationTitle("  查一下\n最近计划  "); got != "查一下 最近计划" {
		t.Fatalf("title = %q", got)
	}
	long := ""
	for i := 0; i < 40; i++ {
		long += "字"
	}
	got := []rune(conversationTitle(long))
	if len(got) != 31 || got[30] != '…' {
		t.Fatalf("long title not truncated: %d", len(got))
	}
}

func TestReplayTurnEmitsStoredContent(t *testing.T) {
	trace, _ := json.Marshal([]MessageTraceEntry{{Name: "search_purchase_plans", Title: "查询申购计划", Status: "done"}})
	msg := &model.AgentMessage{ID: 9, ConversationID: 3, Content: "结果", Status: MessageComplete, ToolTrace: trace}
	var events []string
	err := replayTurn(msg, func(event string, data any) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0] != "tool" || events[1] != "delta" || events[2] != "done" {
		t.Fatalf("events = %v", events)
	}
}
