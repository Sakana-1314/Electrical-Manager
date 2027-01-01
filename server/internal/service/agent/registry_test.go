package agent

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
)

func containsText(items []string, target string) bool { return slices.Contains(items, target) }

func TestToolRegistryIsConsistent(t *testing.T) {
	tools := ListTools()
	if len(tools) != 21 {
		t.Fatalf("expected 21 tools, got %d", len(tools))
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
		for _, section := range []string{"用途：", "何时使用：", "关键规则：", "返回："} {
			if !strings.Contains(tool.Description, section) {
				t.Errorf("tool %s description missing section %q", tool.Name, section)
			}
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
		"ledger_get_workbench", "ledger_search_tags", "ledger_search_items", "ledger_get_item",
		"ledger_create_item", "ledger_update_item", "ledger_create_tag",
		"ledger_add_item_image", "ledger_remove_item_image", "ledger_reorder_item_images",
	}
	for _, name := range expected {
		if !seen[name] {
			t.Errorf("missing tool %s", name)
		}
	}
	if ToolByName("purchase_search_plans") == nil || ToolByName("missing") != nil {
		t.Fatal("ToolByName lookup failed")
	}
	for _, itemSchema := range []map[string]any{compactPlanSchema(), compactRecordSchema(), compactLedgerItemSchema(), detailLedgerItemSchema()} {
		props, _ := itemSchema["properties"].(map[string]any)
		if _, ok := props["ref"]; !ok {
			t.Fatal("compact view schema should expose signed ref")
		}
		for _, forbidden := range []string{"id", "line_id", "plan_ids", "purchase_request_id", "tag_ids", "image_ids", "file_id"} {
			if _, ok := props[forbidden]; ok {
				t.Fatalf("compact view schema must not expose %s", forbidden)
			}
		}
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
	ledgerRead := ToolByName("ledger_search_items")
	ledgerWrite := ToolByName("ledger_update_item")
	if !ToolAllowed(Caller{Permissions: domain.PermLedgerRead}, ledgerRead) ||
		ToolAllowed(Caller{Permissions: domain.PermLedgerRead}, ledgerWrite) {
		t.Fatal("ledger read caller should only see read tools")
	}
	if ToolAllowed(Caller{Permissions: domain.PermPurchaseRead}, ledgerRead) {
		t.Fatal("purchase-only caller should not see ledger tools")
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
	if err := decodeToolArgs(json.RawMessage(`{"ref":"record-ref","version":2,"status":"已到货"}`), &upd); err != nil {
		t.Fatalf("update record args rejected: %v", err)
	}
	if upd.Status == nil || *upd.Status != "已到货" || upd.Ref != "record-ref" {
		t.Fatalf("status/ref not decoded: %+v", upd)
	}
	var updPlan updatePurchasePlanArgs
	if err := decodeToolArgs(json.RawMessage(`{"ref":"plan-ref","version":1,"status":"不存在的状态"}`), &updPlan); err == nil {
		t.Fatal("invalid plan status should fail validation")
	}
	var priceArgs updatePurchaseRecordArgs
	if err := decodeToolArgs(json.RawMessage(`{"ref":"record-ref","version":1,"unit_price":"12.50"}`), &priceArgs); err != nil {
		t.Fatalf("decimal unit_price rejected: %v", err)
	}
	var searchArgs searchPlansArgs
	if err := decodeToolArgs(json.RawMessage(`{"bucket":"bogus"}`), &searchArgs); err == nil {
		t.Fatal("invalid bucket should fail validation")
	}
	var clearArgs updatePurchasePlanArgs
	if err := decodeToolArgs(json.RawMessage(`{"ref":"plan-ref","version":1,"material_code":""}`), &clearArgs); err != nil {
		t.Fatalf("blank material_code should decode for clearing: %v", err)
	}
	if clearArgs.MaterialCode == nil || len(clearArgs.changedFields()) != 1 || clearArgs.changedFields()[0] != "material_code" {
		t.Fatalf("blank material_code should count as a change: %+v", clearArgs)
	}
}

func tamperRef(token string, index int) string {
	b := []byte(token)
	if b[index] == 'A' {
		b[index] = 'B'
	} else {
		b[index] = 'A'
	}
	return string(b)
}

func TestSignedRefsAreTimeLimitedAndTamperProof(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	token := encodeRefAt(refKindPlan, 42, 7, now)
	if !strings.Contains(token, ".") {
		t.Fatalf("ref should be payload.signature, got %q", token)
	}
	if id, te := decodeRefAt(token, refKindPlan, 7, now.Add(refTTL-time.Second), "purchase_search_plans", nil); te != nil || id != 42 {
		t.Fatalf("valid ref decode = %d %#v", id, te)
	}
	if _, te := decodeRefAt(token, refKindPlan, 7, now.Add(refTTL), "purchase_search_plans", nil); te == nil || te.Code != "REF_EXPIRED" {
		t.Fatalf("expired ref error = %#v", te)
	}
	for _, bad := range []string{tamperRef(token, 0), tamperRef(token, len(token)-1), "garbage", "a.b.c"} {
		if _, te := decodeRefAt(bad, refKindPlan, 7, now, "purchase_search_plans", nil); te == nil || te.Code != "REF_INVALID" {
			t.Fatalf("tampered ref %q error = %#v", bad, te)
		}
	}
	if _, te := decodeRefAt(token, refKindRecord, 7, now, "purchase_search_records", nil); te == nil || te.Code != "REF_INVALID" {
		t.Fatalf("wrong kind error = %#v", te)
	}
	if _, te := decodeRefAt(token, refKindPlan, 8, now, "purchase_search_plans", nil); te == nil || te.Code != "REF_INVALID" {
		t.Fatalf("wrong project error = %#v", te)
	}
	if _, te := decodeRefAt("", refKindPlan, 7, now, "purchase_search_plans", nil); te == nil || te.Code != "REF_INVALID" {
		t.Fatalf("empty ref error = %#v", te)
	}
}

func TestToolArgsUseSignedRefs(t *testing.T) {
	var upd updatePurchasePlanArgs
	if err := decodeToolArgs(json.RawMessage(`{"ref":"plan-ref","version":1,"remark":"补充备注"}`), &upd); err != nil {
		t.Fatalf("valid plan ref rejected: %v", err)
	}
	if upd.Ref != "plan-ref" || upd.Version != 1 || len(upd.changedFields()) != 1 {
		t.Fatalf("plan ref decoded wrong: %+v", upd)
	}
	if err := decodeToolArgs(json.RawMessage(`{"ref":"","version":1,"remark":"x"}`), &updatePurchasePlanArgs{}); err == nil {
		t.Fatal("empty plan ref should fail validation")
	}
	if err := decodeToolArgs(json.RawMessage(`{"version":1,"remark":"x"}`), &updatePurchasePlanArgs{}); err == nil {
		t.Fatal("missing plan ref should fail validation")
	}
	transfer := transferPlansArgs{Status: "已申购"}
	if err := decodeToolArgs(json.RawMessage(`{"refs":["ref-1","ref-2"],"dry_run":true}`), &transfer); err != nil {
		t.Fatalf("transfer refs rejected: %v", err)
	}
	if len(transfer.Refs) != 2 || transfer.Status != "已申购" {
		t.Fatalf("transfer defaults/refs wrong: %+v", transfer)
	}
	if err := decodeToolArgs(json.RawMessage(`{"refs":[]}`), &transferPlansArgs{}); err == nil {
		t.Fatal("empty refs should fail validation")
	}
	var getRec getRecordArgs
	if err := decodeToolArgs(json.RawMessage(`{"ref":"record-ref"}`), &getRec); err != nil {
		t.Fatalf("record ref rejected: %v", err)
	}
	if getRec.Ref == nil || *getRec.Ref != "record-ref" {
		t.Fatalf("record ref not decoded: %+v", getRec)
	}
	if err := decodeToolArgs(json.RawMessage(`{"ref":""}`), &getRecordArgs{}); err == nil {
		t.Fatal("empty record ref should fail validation")
	}
}

func TestToolViewsAndOutputsExcludeDatabaseIDs(t *testing.T) {
	code := "M-1"
	plan := schema.PurchaseMaterialRead{
		ID: 7, Version: 2, Name: "保险丝", ModelSpec: "RT18-32", MaterialCode: &code,
		UnitName: "只", PlannedQty: jtype.MustDecimal("2.5"), PlanDate: jtype.NewDate(2026, 12, 25),
		Status: domain.PlanStatusNormal, Usage: "检修",
	}
	caller := Caller{Permissions: domain.PermPurchaseRead | domain.PermPurchaseWrite, ProjectID: 3}
	compact := compactPlan(plan, caller)
	if _, ok := compact["id"]; ok {
		t.Fatal("compact plan must not expose database id")
	}
	ref, _ := compact["ref"].(string)
	if ref == "" {
		t.Fatal("compact plan should expose signed ref")
	}
	if id, te := decodePlanRef(ref, caller); te != nil || id != plan.ID {
		t.Fatalf("plan ref decode = %d %#v", id, te)
	}
	if _, ok := planDetail(plan, caller)["id"]; ok {
		t.Fatal("plan detail must not expose database id")
	}

	rec := schema.PurchaseRecordRead{
		LineID: 9, PurchaseRequestID: 11, Version: 3, MaterialName: "保险丝", ModelSpec: "RT18-32",
		UnitName: "只", PurchaseQty: jtype.MustDecimal("1"), Status: "已申购",
	}
	compactRec := compactRecord(rec, caller)
	if _, ok := compactRec["line_id"]; ok {
		t.Fatal("compact record must not expose line_id")
	}
	recRef, _ := compactRec["ref"].(string)
	if recRef == "" {
		t.Fatal("compact record should expose signed ref")
	}
	if id, te := decodeRecordRef(recRef, caller); te != nil || id != rec.LineID {
		t.Fatalf("record ref decode = %d %#v", id, te)
	}
	detailRec := recordDetailMap(rec, caller)
	if _, ok := detailRec["purchase_request_id"]; ok {
		t.Fatal("record detail must not expose purchase_request_id")
	}
	if _, ok := detailRec["line_id"]; ok {
		t.Fatal("record detail must not expose line_id")
	}
}

func TestToolImageViewsExposeMarkdownURLs(t *testing.T) {
	code := "M-1"
	plan := schema.PurchaseMaterialRead{
		ID: 7, Version: 2, Name: "保险丝", ModelSpec: "RT18-32", MaterialCode: &code,
		UnitName: "只", PlannedQty: jtype.MustDecimal("2.5"), PlanDate: jtype.NewDate(2026, 12, 25),
		Status: domain.PlanStatusNormal, Usage: "检修",
		Images: []schema.FileObjectRead{{
			ID: "file-plan-1", OriginalName: "plan.png", MimeType: "image/png",
			SizeBytes: 123, Width: 640, Height: 480,
		}},
	}
	caller := Caller{Permissions: domain.PermPurchaseRead | domain.PermPurchaseWrite, ProjectID: 3}
	if compactPlan(plan, caller)["image_count"] != 1 {
		t.Fatal("compact plan should expose image_count")
	}
	planImages, ok := planDetail(plan, caller)["images"].([]map[string]any)
	if !ok || len(planImages) != 1 {
		t.Fatalf("plan detail images = %#v", planDetail(plan, caller)["images"])
	}
	if planImages[0]["url"] != "/api/v1/files/images/file-plan-1" ||
		planImages[0]["original_name"] != "plan.png" ||
		planImages[0]["width"] != int64(640) {
		t.Fatalf("unexpected plan image view: %#v", planImages[0])
	}
	if _, leaked := planImages[0]["id"]; leaked {
		t.Fatal("plan image view must not expose file id")
	}

	rec := schema.PurchaseRecordRead{
		LineID: 9, Version: 1, MaterialName: "保险丝", Status: "已申购",
		Images: []schema.FileObjectRead{{ID: "file-record-1", OriginalName: "record.png", MimeType: "image/png"}},
	}
	if compactRecord(rec, caller)["image_count"] != 1 {
		t.Fatal("compact record should expose image_count")
	}
	recordImages, ok := recordDetailMap(rec, caller)["images"].([]map[string]any)
	if !ok || len(recordImages) != 1 || recordImages[0]["url"] != "/api/v1/files/images/file-record-1" {
		t.Fatalf("record detail images = %#v", recordDetailMap(rec, caller)["images"])
	}
	if _, leaked := recordImages[0]["id"]; leaked {
		t.Fatal("record image view must not expose file id")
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
	usable := &AgentProfile{Name: "申购助手", SystemPrompt: "提示词", Enabled: true}
	if !ProfileUsable(usable) {
		t.Fatal("enabled agent with prompt should be usable")
	}
	if ProfileUsable(&AgentProfile{Name: "空提示词", SystemPrompt: "  ", Enabled: true}) {
		t.Fatal("agent without prompt must not be usable")
	}
	if ProfileUsable(&AgentProfile{Name: "停用", SystemPrompt: "提示词", Enabled: false}) {
		t.Fatal("disabled agent must not be usable")
	}
	if ProfileUsable(nil) {
		t.Fatal("nil profile must not be usable")
	}
	if AgentLegacyID == "" {
		t.Fatal("legacy conversation id is required for old data compatibility")
	}
}

func TestToolBindingByProfile(t *testing.T) {
	profiles := builtinProfiles()
	byID := map[int64]*AgentProfile{}
	for _, p := range profiles {
		byID[p.ID] = p
	}
	purchase := byID[ProfilePurchaseAssistantID]
	ledger := byID[ProfileLedgerAssistantID]
	chat := byID[ProfileChatCompanionID]
	for _, tool := range ListTools() {
		inPurchase := ToolBoundToProfile(purchase, tool)
		inLedger := ToolBoundToProfile(ledger, tool)
		if tool.ModuleKey == modulePurchaseKey && !inPurchase {
			t.Errorf("purchase tool %s should bind to purchase assistant", tool.Name)
		}
		if tool.ModuleKey != modulePurchaseKey && inPurchase {
			t.Errorf("non-purchase tool %s must not bind to purchase assistant", tool.Name)
		}
		if tool.ModuleKey == moduleLedgerKey && tool.ReadOnly && !inLedger {
			t.Errorf("read-only ledger tool %s should bind to ledger assistant", tool.Name)
		}
		if inLedger && (!tool.ReadOnly || tool.ModuleKey != moduleLedgerKey) {
			t.Errorf("ledger assistant must only expose read-only ledger tools, got %s", tool.Name)
		}
		if ToolBoundToProfile(chat, tool) {
			t.Errorf("chat companion must not bind any tool, got %s", tool.Name)
		}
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

func TestBuildSystemPromptWithoutTools(t *testing.T) {
	profile := &AgentProfile{Name: "聊天小伙伴", SystemPrompt: "你是聊天小伙伴", ToolsEnabled: false}
	prompt := buildSystemPrompt(profile, Caller{Username: "user", DisplayName: "用户"}, "", nil, "2026-01-01 00:00")
	if !strings.Contains(prompt, "未启用业务工具") {
		t.Fatalf("no-tool prompt should explain tools are disabled: %s", prompt)
	}
	if strings.Contains(prompt, "可用工具：") {
		t.Fatalf("no-tool prompt must not list tools: %s", prompt)
	}
}
