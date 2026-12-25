package agent

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
)

func containsText(items []string, target string) bool { return slices.Contains(items, target) }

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
		if tool.ReadOnly && !tool.Idempotent {
			t.Errorf("read-only tool %s should be idempotent", tool.Name)
		}
	}
	expected := []string{
		"purchase_get_workbench", "purchase_search_plans", "purchase_get_plan", "purchase_lookup_material_code",
		"purchase_create_plan", "purchase_update_plan", "purchase_transfer_plans",
		"purchase_search_records", "purchase_get_record", "purchase_update_record", "purchase_search_templates",
	}
	for _, name := range expected {
		if !seen[name] {
			t.Errorf("missing tool %s", name)
		}
	}
	if ToolByName("purchase_search_plans") == nil || ToolByName("missing") != nil {
		t.Fatal("ToolByName lookup failed")
	}
}

func TestToolPermissionChecks(t *testing.T) {
	readTool := ToolByName("purchase_search_plans")
	writeTool := ToolByName("purchase_create_plan")
	readonly := Caller{Permissions: domain.PermPurchaseRead}
	if !ToolAllowed(readonly, readTool) || ToolAllowed(readonly, writeTool) {
		t.Fatal("readonly purchase caller should only see read tools")
	}
	writer := Caller{Permissions: domain.PermPurchaseRead | domain.PermPurchaseWrite}
	if !ToolAllowed(writer, writeTool) {
		t.Fatal("purchase writer should see write tools")
	}
	if ToolAllowed(Caller{}, readTool) {
		t.Fatal("caller without purchase:read should not see purchase tools")
	}
}

func TestPlanBucketFiltersAndArchivedRestriction(t *testing.T) {
	readonly := Caller{Permissions: domain.PermPurchaseRead}
	if _, _, err := planBucketFilter(readonly, planStageArchive); err == nil {
		t.Fatal("non-admin should not be able to query archived plans")
	} else if te, ok := err.(*ToolError); !ok || te.Code != "ARCHIVED_PURCHASE_PLAN_FORBIDDEN" {
		t.Fatalf("unexpected error: %#v", err)
	}
	admin := Caller{Permissions: domain.PermPurchaseRead | domain.PermSystemAdmin}
	statuses, coded, err := planBucketFilter(admin, planStageArchive)
	if err != nil || len(statuses) != 1 || statuses[0] != domain.PlanStatusArchived || coded != nil {
		t.Fatalf("admin archived filter = %v %v %v", statuses, coded, err)
	}
	statuses, coded, err = planBucketFilter(readonly, planStageUncoded)
	if err != nil || len(statuses) != 1 || statuses[0] != domain.PlanStatusNormal || coded == nil || *coded {
		t.Fatalf("uncoded filter = %v %v %v", statuses, coded, err)
	}
	statuses, coded, err = planBucketFilter(readonly, "all")
	if err != nil || len(statuses) != 2 || coded != nil {
		t.Fatalf("all filter = %v %v %v", statuses, coded, err)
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
	if err := decodeToolArgs(json.RawMessage(`{"record":{"material_name":"保险丝"},"version":2,"status":"已到货"}`), &upd); err != nil {
		t.Fatalf("update record args rejected: %v", err)
	}
	if upd.Status == nil || *upd.Status != "已到货" {
		t.Fatalf("status not decoded: %+v", upd)
	}
	var updPlan updatePurchasePlanArgs
	if err := decodeToolArgs(json.RawMessage(`{"plan":{"name":"保险丝"},"version":1,"status":"不存在的状态"}`), &updPlan); err == nil {
		t.Fatal("invalid plan status should fail validation")
	}
	var priceArgs updatePurchaseRecordArgs
	if err := decodeToolArgs(json.RawMessage(`{"record":{"material_name":"保险丝"},"version":1,"unit_price":"12.50"}`), &priceArgs); err != nil {
		t.Fatalf("decimal unit_price rejected: %v", err)
	}
	var searchArgs searchPlansArgs
	if err := decodeToolArgs(json.RawMessage(`{"bucket":"bogus"}`), &searchArgs); err == nil {
		t.Fatal("invalid bucket should fail validation")
	}
	var clearArgs updatePurchasePlanArgs
	if err := decodeToolArgs(json.RawMessage(`{"plan":{"name":"保险丝"},"version":1,"material_code":""}`), &clearArgs); err != nil {
		t.Fatalf("blank material_code should decode for clearing: %v", err)
	}
	if clearArgs.MaterialCode == nil || len(clearArgs.changedFields()) != 1 || clearArgs.changedFields()[0] != "material_code" {
		t.Fatalf("blank material_code should count as a change: %+v", clearArgs)
	}
}

func TestSelectorsReplaceDatabaseIDs(t *testing.T) {
	var upd updatePurchasePlanArgs
	if err := decodeToolArgs(json.RawMessage(`{"plan":{"name":"保险丝","model_spec":"RT18-32"},"version":1,"remark":"补充备注"}`), &upd); err != nil {
		t.Fatalf("valid plan selector rejected: %v", err)
	}
	if upd.Plan.Name == nil || *upd.Plan.Name != "保险丝" || upd.Plan.ModelSpec == nil || *upd.Plan.ModelSpec != "RT18-32" {
		t.Fatalf("plan selector decoded wrong: %+v", upd.Plan)
	}
	if err := decodeToolArgs(json.RawMessage(`{"plan":{"plan_date":"2026-12-25"},"version":1,"remark":"x"}`), &updatePurchasePlanArgs{}); err == nil {
		t.Fatal("plan selector without identifying field should fail validation")
	}
	transfer := transferPlansArgs{Status: "已申购"}
	if err := decodeToolArgs(json.RawMessage(`{"plans":[{"name":"保险丝","model_spec":"RT18-32"},{"name":"继电器","model_spec":"MY2N"}],"dry_run":true}`), &transfer); err != nil {
		t.Fatalf("transfer plans rejected: %v", err)
	}
	if len(transfer.Plans) != 2 || transfer.Status != "已申购" {
		t.Fatalf("transfer defaults/plans wrong: %+v", transfer)
	}
	if err := decodeToolArgs(json.RawMessage(`{"plans":[{}]}`), &transferPlansArgs{}); err == nil {
		t.Fatal("empty plan selector in plans should fail validation")
	}
	var getRec getRecordArgs
	if err := decodeToolArgs(json.RawMessage(`{"record":{"purchase_order_no":"申购 2026/12/25","material_name":"保险丝"}}`), &getRec); err != nil {
		t.Fatalf("record selector rejected: %v", err)
	}
	if getRec.Record == nil || getRec.Record.PurchaseOrderNo == nil || getRec.Record.MaterialName == nil {
		t.Fatalf("record selector not decoded: %+v", getRec)
	}
	if err := decodeToolArgs(json.RawMessage(`{"record":{"model_spec":"RT18-32"}}`), &getRecordArgs{}); err == nil {
		t.Fatal("record selector without identifying field should fail validation")
	}
}

func TestToolViewsAndOutputsExcludeDatabaseIDs(t *testing.T) {
	code := "M-1"
	plan := schema.PurchaseMaterialRead{
		ID: 7, Version: 2, Name: "保险丝", ModelSpec: "RT18-32", MaterialCode: &code,
		UnitName: "只", PlannedQty: jtype.MustDecimal("2.5"), PlanDate: jtype.NewDate(2026, 12, 25),
		Status: domain.PlanStatusNormal, Usage: "检修",
	}
	caller := Caller{Permissions: domain.PermPurchaseRead | domain.PermPurchaseWrite}
	compact := compactPlan(plan, caller)
	if _, ok := compact["id"]; ok {
		t.Fatal("compact plan must not expose database id")
	}
	if _, ok := planDetail(plan, caller)["id"]; ok {
		t.Fatal("plan detail must not expose database id")
	}
	sel := planSelectorFromRead(plan)
	if _, ok := sel["id"]; ok {
		t.Fatal("plan selector must not expose database id")
	}
	if sel["name"] != "保险丝" || sel["model_spec"] != "RT18-32" || sel["material_code"] != "M-1" {
		t.Fatalf("plan selector fields wrong: %#v", sel)
	}

	rec := schema.PurchaseRecordRead{
		LineID: 9, PurchaseRequestID: 11, Version: 3, MaterialName: "保险丝", ModelSpec: "RT18-32",
		UnitName: "只", PurchaseQty: jtype.MustDecimal("1"), Status: "已申购",
	}
	compactRec := compactRecord(rec, caller)
	if _, ok := compactRec["line_id"]; ok {
		t.Fatal("compact record must not expose line_id")
	}
	detailRec := recordDetailMap(rec, caller)
	if _, ok := detailRec["purchase_request_id"]; ok {
		t.Fatal("record detail must not expose purchase_request_id")
	}
	rsel := recordSelectorFromRead(rec)
	if rsel["material_name"] != "保险丝" || rsel["model_spec"] != "RT18-32" {
		t.Fatalf("record selector fields wrong: %#v", rsel)
	}
	if _, ok := rsel["line_id"]; ok {
		t.Fatal("record selector must not expose line_id")
	}
}

func TestPlanStageAndActions(t *testing.T) {
	code := "M-1"
	ready := schema.PurchaseMaterialRead{ID: 1, Version: 1, Name: "保险丝", Status: domain.PlanStatusNormal, MaterialCode: &code}
	if stage := planStageOf(ready); stage.Stage != planStageReady || len(stage.Blockers) != 0 {
		t.Fatalf("ready stage = %+v", stage)
	}
	uncoded := schema.PurchaseMaterialRead{ID: 2, Version: 1, Name: "保险丝", Status: domain.PlanStatusNormal}
	if stage := planStageOf(uncoded); stage.Stage != planStageUncoded || len(stage.Blockers) == 0 {
		t.Fatalf("uncoded stage = %+v", stage)
	}
	writer := Caller{Permissions: domain.PermPurchaseRead | domain.PermPurchaseWrite}
	actions := planActions(ready, writer)
	if !containsText(actions, "purchase_transfer_plans") || !containsText(actions, "purchase_get_plan") {
		t.Fatalf("ready actions = %v", actions)
	}
	readonlyActions := planActions(ready, Caller{Permissions: domain.PermPurchaseRead})
	if containsText(readonlyActions, "purchase_transfer_plans") {
		t.Fatalf("readonly actions should not include write tool: %v", readonlyActions)
	}
}

func TestCursorRoundTripAndValidation(t *testing.T) {
	cursor := encodeCursor(3)
	page, size, err := paging(0, cursor)
	if err != nil || page != 3 || size != defaultLimit {
		t.Fatalf("paging = %d %d %v", page, size, err)
	}
	if _, _, err := paging(10, "not-a-cursor"); err == nil {
		t.Fatal("invalid cursor should fail")
	}
	if page, size, err := paging(100, ""); err != nil || page != 1 || size != maxLimit {
		t.Fatalf("limit clamp = %d %d %v", page, size, err)
	}
}

func TestMaterialLookupScoring(t *testing.T) {
	name := "交流接触器"
	model := "LC1D32"
	code := "M-001"
	row := schema.MaterialCodeLibraryRead{MaterialCode: code, Name: &name, ModelSpec: &model, UnitName: "个"}
	if score, _, exact := scoreMaterial(code, row); score != 100 || !exact {
		t.Fatalf("exact code score = %d %v", score, exact)
	}
	if score, _, _ := scoreMaterial("交流接触器 LC1D32", row); score != 40 {
		t.Fatalf("multi-term score = %d", score)
	}
	if score, _, exact := scoreMaterial("不存在", row); score != 0 || exact {
		t.Fatalf("no match score = %d %v", score, exact)
	}
}

func TestAgentProfileUsability(t *testing.T) {
	usable := &model.AgentProfile{Name: "申购助手", SystemPrompt: "提示词", Enabled: true}
	if !ProfileUsable(usable) {
		t.Fatal("enabled agent with prompt should be usable")
	}
	if ProfileUsable(&model.AgentProfile{Name: "空提示词", SystemPrompt: "  ", Enabled: true}) {
		t.Fatal("agent without prompt must not be usable")
	}
	if ProfileUsable(&model.AgentProfile{Name: "停用", SystemPrompt: "提示词", Enabled: false}) {
		t.Fatal("disabled agent must not be usable")
	}
	if ProfileUsable(nil) {
		t.Fatal("nil profile must not be usable")
	}
	if err := validateProfileFields("申购助手", "", "   "); err == nil {
		t.Fatal("blank prompt should be rejected")
	}
	if err := validateProfileFields(" ", "", "提示词"); err == nil {
		t.Fatal("blank name should be rejected")
	}
	if AgentLegacyID == "" {
		t.Fatal("legacy conversation id is required for old data compatibility")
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
	trace, _ := json.Marshal([]MessageTraceEntry{{Name: "purchase_search_plans", Title: "按阶段查询申购计划", Status: "done"}})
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

func TestToolErrorPayloadIncludesNext(t *testing.T) {
	err := toolErrorWithNext("PLAN_AMBIGUOUS", "匹配到多条", map[string]any{"candidates": []int{1, 2}},
		nextAction("purchase_get_plan", "补充业务条件", nil))
	payload := ToolErrorPayload(err)
	if payload["code"] != "PLAN_AMBIGUOUS" || payload["details"] == nil || payload["suggested_next"] == nil {
		t.Fatalf("payload = %#v", payload)
	}
}
