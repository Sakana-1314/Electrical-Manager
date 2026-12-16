package agent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/codelib"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/plantemplate"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/project"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/purchaserequest"
)

func archivedForbiddenTool() *ToolError {
	return toolErrorWithNext("ARCHIVED_PURCHASE_PLAN_FORBIDDEN", "仅系统管理员可查询已归档申购计划", nil,
		nextAction("purchase_search_plans", "改查正常计划", map[string]any{"bucket": "active"}))
}

func searchPlanReads(s *db.Session, q material.PurchaseSearch) ([]schema.PurchaseMaterialRead, int64, error) {
	items, total, err := material.SearchPurchases(s, q)
	if err != nil {
		return nil, 0, err
	}
	reads, err := material.PurchaseReads(s, items)
	if err != nil {
		return nil, 0, err
	}
	return reads, total, nil
}

func compactPlans(reads []schema.PurchaseMaterialRead, caller Caller) []map[string]any {
	out := make([]map[string]any, len(reads))
	for i, r := range reads {
		out[i] = compactPlan(r, caller)
	}
	return out
}

func purchaseGetWorkbench(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	p, err := project.Get(s, caller.ProjectID)
	if err != nil {
		return nil, err
	}
	movedFalse, movedTrue := false, true
	codedFalse, codedTrue := false, true

	active, activeTotal, err := searchPlanReads(s, material.PurchaseSearch{
		Status: []string{domain.PlanStatusNormal}, Moved: &movedFalse, Page: 1, PageSize: 1,
	})
	if err != nil {
		return nil, err
	}
	_ = active
	uncoded, uncodedTotal, err := searchPlanReads(s, material.PurchaseSearch{
		Status: []string{domain.PlanStatusNormal}, Moved: &movedFalse, Coded: &codedFalse, Page: 1, PageSize: 3,
	})
	if err != nil {
		return nil, err
	}
	ready, readyTotal, err := searchPlanReads(s, material.PurchaseSearch{
		Status: []string{domain.PlanStatusNormal}, Moved: &movedFalse, Coded: &codedTrue, Page: 1, PageSize: 3,
	})
	if err != nil {
		return nil, err
	}
	deferred, deferredTotal, err := searchPlanReads(s, material.PurchaseSearch{
		Status: []string{domain.PlanStatusDeferred}, Moved: &movedFalse, Page: 1, PageSize: 1,
	})
	if err != nil {
		return nil, err
	}
	_ = deferred
	moved, movedTotal, err := searchPlanReads(s, material.PurchaseSearch{
		Status: []string{domain.PlanStatusNormal, domain.PlanStatusDeferred}, Moved: &movedTrue, Page: 1, PageSize: 1,
	})
	if err != nil {
		return nil, err
	}
	_ = moved
	_, recordsTotal, err := purchaserequest.SearchPurchaseRecords(s, purchaserequest.RecordSearch{Page: 1, PageSize: 1})
	if err != nil {
		return nil, err
	}
	recordStatuses, err := purchaserequest.PurchaseStatusOptions(s)
	if err != nil {
		return nil, err
	}
	if recordStatuses == nil {
		recordStatuses = []string{}
	}

	attention := []map[string]any{}
	suggested := []map[string]any{}
	if uncodedTotal > 0 {
		attention = append(attention, map[string]any{
			"kind":    "uncoded_plans",
			"count":   uncodedTotal,
			"message": fmt.Sprintf("有 %d 条正常计划缺少物料编码，补编码后才能转入申购记录", uncodedTotal),
			"items":   compactPlans(uncoded, caller),
			"suggested_next": []map[string]any{
				nextAction("purchase_search_plans", "查看全部待编码计划", map[string]any{"bucket": planStageUncoded}),
			},
		})
		suggested = append(suggested, nextAction("purchase_search_plans", "查看全部待编码计划", map[string]any{"bucket": planStageUncoded}))
	}
	if readyTotal > 0 {
		attention = append(attention, map[string]any{
			"kind":    "ready_plans",
			"count":   readyTotal,
			"message": fmt.Sprintf("有 %d 条正常计划已编码且未转记录，可转入申购记录", readyTotal),
			"items":   compactPlans(ready, caller),
			"suggested_next": []map[string]any{
				nextAction("purchase_search_plans", "查看全部可转记录计划", map[string]any{"bucket": planStageReady}),
			},
		})
		suggested = append(suggested, nextAction("purchase_search_plans", "查看全部可转记录计划", map[string]any{"bucket": planStageReady}))
	}
	if len(suggested) == 0 {
		suggested = append(suggested, nextAction("purchase_search_plans", "当前没有待处理计划，可查看全部正常计划", map[string]any{"bucket": "active"}))
	}

	displayName := caller.DisplayName
	if displayName == "" {
		displayName = caller.Username
	}
	summary := fmt.Sprintf("当前项目「%s」：正常待处理申购计划 %d 条（待编码 %d、可转记录 %d），暂不申购 %d 条，已转记录 %d 条；申购记录 %d 条。",
		p.Name, activeTotal, uncodedTotal, readyTotal, deferredTotal, movedTotal, recordsTotal)
	return map[string]any{
		"context": map[string]any{
			"user": map[string]any{
				"id":           caller.UserID,
				"username":     caller.Username,
				"display_name": displayName,
			},
			"project": map[string]any{
				"id":     p.ID,
				"name":   p.Name,
				"source": caller.ProjectSource,
			},
			"today":       todayDate().String(),
			"can_write":   caller.HasPermission(domain.PermPurchaseWrite),
			"permissions": caller.Permissions.Keys(),
		},
		"summary": summary,
		"counts": map[string]any{
			"active":            activeTotal,
			"uncoded":           uncodedTotal,
			"ready_to_transfer": readyTotal,
			"deferred":          deferredTotal,
			"moved":             movedTotal,
			"records":           recordsTotal,
		},
		"attention": attention,
		"options": map[string]any{
			"plan_statuses":   []string{domain.PlanStatusNormal, domain.PlanStatusDeferred, domain.PlanStatusArchived},
			"urgencies":       []string{"正常", "紧急", "非常紧急"},
			"record_statuses": recordStatuses,
			"buckets":         []string{"active", planStageUncoded, planStageReady, planStageDefer, planStageMoved, planStageArchive, "all"},
		},
		"suggested_next": suggested,
	}, nil
}

type searchPlansArgs struct {
	Query    *string `json:"query" v:"max=255"`
	Bucket   string  `json:"bucket" v:"oneof=active|uncoded|ready_to_transfer|deferred|moved|archived|all"`
	Category *string `json:"category" v:"max=64"`
	Limit    int64   `json:"limit" v:"ge=1,max=50"`
	Cursor   string  `json:"cursor" v:"max=128"`
}

var planBucketLabels = map[string]string{
	"active":         "正常待处理",
	planStageUncoded: "待编码",
	planStageReady:   "可转记录",
	planStageDefer:   "暂不申购",
	planStageMoved:   "已转记录",
	planStageArchive: "已归档",
	"all":            "全部",
}

func planBucketFilter(caller Caller, bucket string) (statuses []string, moved, coded *bool, err error) {
	f := false
	t := true
	switch bucket {
	case "active":
		return []string{domain.PlanStatusNormal}, &f, nil, nil
	case planStageUncoded:
		return []string{domain.PlanStatusNormal}, &f, &f, nil
	case planStageReady:
		return []string{domain.PlanStatusNormal}, &f, &t, nil
	case planStageDefer:
		return []string{domain.PlanStatusDeferred}, &f, nil, nil
	case planStageMoved:
		return []string{domain.PlanStatusNormal, domain.PlanStatusDeferred}, &t, nil, nil
	case planStageArchive:
		if !caller.IsSystemAdmin() {
			return nil, nil, nil, archivedForbiddenTool()
		}
		return []string{domain.PlanStatusArchived}, nil, nil, nil
	case "all":
		statuses = []string{domain.PlanStatusNormal, domain.PlanStatusDeferred}
		if caller.IsSystemAdmin() {
			statuses = append(statuses, domain.PlanStatusArchived)
		}
		return statuses, nil, nil, nil
	default:
		return nil, nil, nil, &ToolError{Code: "VALIDATION_ERROR", Message: "bucket 取值无效"}
	}
}

func purchaseSearchPlans(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := searchPlansArgs{Bucket: "active"}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	statuses, moved, coded, err := planBucketFilter(caller, args.Bucket)
	if err != nil {
		return nil, err
	}
	page, size, err := paging(args.Limit, args.Cursor)
	if err != nil {
		return nil, err
	}
	reads, total, err := searchPlanReads(s, material.PurchaseSearch{
		Keyword: args.Query, Category: args.Category, Status: statuses, Moved: moved, Coded: coded,
		Page: page, PageSize: size,
	})
	if err != nil {
		return nil, err
	}
	items := compactPlans(reads, caller)
	hasMore := page*size < total
	label := planBucketLabels[args.Bucket]
	out := map[string]any{
		"summary":  fmt.Sprintf("%s申购计划共 %d 条，本页返回 %d 条", label, total, len(items)),
		"bucket":   args.Bucket,
		"items":    items,
		"total":    total,
		"limit":    size,
		"has_more": hasMore,
	}
	next := []map[string]any{}
	if hasMore {
		cursor := encodeCursor(page + 1)
		out["next_cursor"] = cursor
		nextArgs := map[string]any{"bucket": args.Bucket, "cursor": cursor, "limit": size}
		if args.Query != nil && strings.TrimSpace(*args.Query) != "" {
			nextArgs["query"] = *args.Query
		}
		if args.Category != nil && strings.TrimSpace(*args.Category) != "" {
			nextArgs["category"] = *args.Category
		}
		next = append(next, nextAction("purchase_search_plans", "继续查看下一页", nextArgs))
	}
	if len(reads) > 0 {
		first := reads[0]
		switch args.Bucket {
		case planStageUncoded:
			next = append(next, nextAction("purchase_lookup_material_code",
				"为待编码计划查找物料编码（以本页第一条为例）", map[string]any{"query": first.Name}))
		case planStageReady:
			next = append(next, nextAction("purchase_transfer_plans",
				"预检转入本页第一条可转记录计划（确认后再正式执行）",
				map[string]any{"plan_ids": []int64{first.ID}, "dry_run": true}))
		}
	}
	if total == 0 {
		next = append(next, nextAction("purchase_get_workbench", "查看当前项目待办概览与可用操作", nil))
	}
	out["suggested_next"] = next
	return out, nil
}

type getPlanArgs struct {
	ID    *int64  `json:"id" v:"gt=0"`
	Query *string `json:"query" v:"min=1,max=255"`
}

func purchaseGetPlan(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := getPlanArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	if (args.ID == nil) == (args.Query == nil) {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "id 与 query 必须且只能提供一个"}
	}
	var read schema.PurchaseMaterialRead
	if args.ID != nil {
		item, err := material.FindPurchase(s, *args.ID)
		if err != nil {
			return nil, err
		}
		if item == nil {
			return nil, toolErrorWithNext("PLAN_NOT_FOUND", fmt.Sprintf("申购计划 #%d 不存在", *args.ID),
				map[string]any{"id": *args.ID},
				nextAction("purchase_search_plans", "按物资名称或型号重新查找该计划",
					map[string]any{"bucket": "all"}))
		}
		if item.StatusValue() == domain.PlanStatusArchived && !caller.IsSystemAdmin() {
			return nil, archivedForbiddenTool()
		}
		read, err = material.PurchaseRead(s, item, nil)
		if err != nil {
			return nil, err
		}
	} else {
		query := strings.TrimSpace(*args.Query)
		statuses := []string{domain.PlanStatusNormal, domain.PlanStatusDeferred}
		if caller.IsSystemAdmin() {
			statuses = append(statuses, domain.PlanStatusArchived)
		}
		reads, total, err := searchPlanReads(s, material.PurchaseSearch{
			Keyword: &query, Status: statuses, Page: 1, PageSize: 6,
		})
		if err != nil {
			return nil, err
		}
		if total == 0 {
			return nil, toolErrorWithNext("PLAN_NOT_FOUND", "没有找到匹配的申购计划", map[string]any{"query": query},
				nextAction("purchase_search_plans", "扩大范围查询", map[string]any{"bucket": "all", "query": query}))
		}
		if total > 1 {
			return nil, toolErrorWithNext("PLAN_AMBIGUOUS",
				fmt.Sprintf("“%s”匹配到 %d 条申购计划，请从候选中选择 id 后再调用", query, total),
				map[string]any{"query": query, "total": total, "candidates": compactPlans(reads, caller)},
				nextAction("purchase_get_plan", "使用候选中的 id 精确查看", nil))
		}
		read = reads[0]
	}

	stage := planStageOf(read)
	related := []map[string]any{}
	if read.MovedToRecord {
		materialID := read.ID
		lines, _, err := purchaserequest.SearchPurchaseRecords(s, purchaserequest.RecordSearch{
			PurchaseMaterialID: &materialID, Page: 1, PageSize: 10,
		})
		if err != nil {
			return nil, err
		}
		recordReads := purchaserequest.PurchaseRecordReads(lines)
		related = make([]map[string]any, len(recordReads))
		for i, r := range recordReads {
			related[i] = compactRecord(r, caller)
		}
	}

	next := []map[string]any{}
	switch stage.Stage {
	case planStageUncoded:
		next = append(next, nextAction("purchase_lookup_material_code", "查找匹配的物料编码后再补编码",
			map[string]any{"query": read.Name}))
	case planStageReady:
		next = append(next, nextAction("purchase_transfer_plans", "该计划可转入申购记录，建议先预检",
			map[string]any{"plan_ids": []int64{read.ID}, "dry_run": true}))
	}
	if len(related) > 0 {
		next = append(next, nextAction("purchase_get_record", "查看关联申购记录详情",
			map[string]any{"line_id": related[0]["line_id"]}))
	}
	summary := fmt.Sprintf("申购计划 #%d「%s」当前处于「%s」", read.ID, read.Name, stage.Label)
	if len(stage.Blockers) > 0 {
		summary += "；阻塞原因：" + strings.Join(stage.Blockers, "；")
	}
	return map[string]any{
		"item":            planDetail(read, caller),
		"related_records": related,
		"summary":         summary,
		"suggested_next":  next,
	}, nil
}

type lookupMaterialArgs struct {
	Query string `json:"query" v:"required,min=1,max=255"`
	Limit int64  `json:"limit" v:"ge=1,max=20"`
}

type materialCandidate struct {
	row    schema.MaterialCodeLibraryRead
	score  int
	reason string
	exact  bool
}

func splitSearchTerms(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，' || r == ';' || r == '；' || r == '/' || r == '\\'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func lowerText(p *string) string {
	if p == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(*p))
}

func scoreMaterial(query string, r schema.MaterialCodeLibraryRead) (int, string, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return 0, "", false
	}
	code := strings.ToLower(strings.TrimSpace(r.MaterialCode))
	name := lowerText(r.Name)
	model := lowerText(r.ModelSpec)
	switch {
	case code == q:
		return 100, "物料编码完全匹配", true
	case name == q:
		return 95, "物料名称完全匹配", true
	case model == q:
		return 90, "型号完全匹配", true
	case strings.HasPrefix(code, q):
		return 80, "物料编码前缀匹配", false
	case strings.HasPrefix(name, q):
		return 70, "物料名称前缀匹配", false
	case strings.HasPrefix(model, q):
		return 65, "型号前缀匹配", false
	case strings.Contains(code, q):
		return 60, "物料编码包含关键词", false
	case strings.Contains(name, q):
		return 55, "物料名称包含关键词", false
	case strings.Contains(model, q):
		return 50, "型号包含关键词", false
	}
	terms := splitSearchTerms(q)
	if len(terms) > 1 {
		matched := 0
		for _, term := range terms {
			lt := strings.ToLower(term)
			if strings.Contains(code, lt) || strings.Contains(name, lt) || strings.Contains(model, lt) {
				matched++
			}
		}
		if matched == len(terms) {
			return 40, "名称 / 型号 / 编码包含全部关键词", false
		}
		if matched > 0 {
			return 20, "部分关键词匹配", false
		}
	}
	return 0, "", false
}

func purchaseLookupMaterialCode(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := lookupMaterialArgs{Limit: 5}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	query := strings.TrimSpace(args.Query)
	rows, total, err := codelib.Search(s, codelib.SearchParams{Keyword: &query, Page: 1, PageSize: 50})
	if err != nil {
		return nil, err
	}
	merged := map[string]schema.MaterialCodeLibraryRead{}
	for _, r := range rows {
		merged[r.MaterialCode] = r
	}
	// 名称 + 型号这类多词输入无法整体命中任何一列：用 | 分隔交给 service 按词 OR 匹配，再按匹配置信度排序。
	if len(rows) == 0 {
		terms := splitSearchTerms(query)
		if len(terms) > 1 {
			if len(terms) > 6 {
				terms = terms[:6]
			}
			orQuery := strings.Join(terms, "|")
			part, partTotal, err := codelib.Search(s, codelib.SearchParams{Keyword: &orQuery, Page: 1, PageSize: 50})
			if err != nil {
				return nil, err
			}
			rows, total = part, partTotal
			for _, r := range rows {
				merged[r.MaterialCode] = r
			}
		}
	}
	candidates := make([]materialCandidate, 0, len(merged))
	for _, r := range merged {
		score, reason, exact := scoreMaterial(query, r)
		if score == 0 {
			// 退化为按词搜索时，词命中的结果仍然保留为低置信候选项。
			score, reason = 10, "包含查询关键词"
		}
		candidates = append(candidates, materialCandidate{row: r, score: score, reason: reason, exact: exact})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].row.MaterialCode < candidates[j].row.MaterialCode
	})
	if int64(len(candidates)) > args.Limit {
		candidates = candidates[:args.Limit]
	}
	items := make([]map[string]any, 0, len(candidates))
	exactCount := 0
	for _, c := range candidates {
		if c.exact {
			exactCount++
		}
		item := map[string]any{
			"material_code": c.row.MaterialCode,
			"unit_name":     c.row.UnitName,
			"exact_match":   c.exact,
			"match_reason":  c.reason,
		}
		putStringPtr(item, "name", c.row.Name)
		putStringPtr(item, "model_spec", c.row.ModelSpec)
		items = append(items, item)
	}
	summary := fmt.Sprintf("找到 %d 个物料编码候选", len(items))
	if exactCount > 0 {
		summary += fmt.Sprintf("，其中 %d 个为完全匹配", exactCount)
	} else if len(items) == 0 {
		summary = "没有找到匹配的物料编码"
	}
	next := []map[string]any{}
	if exactCount > 0 {
		next = append(next, nextAction("purchase_update_plan",
			"确认后将 material_code 写入对应申购计划（需要计划 id 与最新 version）", nil))
	} else if len(items) == 0 {
		next = append(next, nextAction("purchase_search_plans", "查看待编码计划，确认准确的物资名称与型号",
			map[string]any{"bucket": planStageUncoded}))
	}
	return map[string]any{
		"query":          query,
		"summary":        summary,
		"items":          items,
		"total":          total,
		"suggested_next": next,
	}, nil
}

type searchRecordsArgs struct {
	Query  *string `json:"query" v:"max=255"`
	Status *string `json:"status" v:"max=128"`
	Limit  int64   `json:"limit" v:"ge=1,max=50"`
	Cursor string  `json:"cursor" v:"max=128"`
}

func purchaseSearchRecords(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := searchRecordsArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	page, size, err := paging(args.Limit, args.Cursor)
	if err != nil {
		return nil, err
	}
	lines, total, err := purchaserequest.SearchPurchaseRecords(s, purchaserequest.RecordSearch{
		Keyword: args.Query, Status: args.Status, Page: page, PageSize: size,
	})
	if err != nil {
		return nil, err
	}
	reads := purchaserequest.PurchaseRecordReads(lines)
	items := make([]map[string]any, len(reads))
	for i, r := range reads {
		items[i] = compactRecord(r, caller)
	}
	hasMore := page*size < total
	summary := fmt.Sprintf("申购记录共 %d 条，本页返回 %d 条", total, len(items))
	if args.Status != nil && strings.TrimSpace(*args.Status) != "" {
		summary = fmt.Sprintf("状态为「%s」的%s", strings.TrimSpace(*args.Status), summary)
	}
	out := map[string]any{
		"summary":  summary,
		"items":    items,
		"total":    total,
		"limit":    size,
		"has_more": hasMore,
	}
	next := []map[string]any{}
	if hasMore {
		cursor := encodeCursor(page + 1)
		out["next_cursor"] = cursor
		nextArgs := map[string]any{"cursor": cursor, "limit": size}
		if args.Query != nil && strings.TrimSpace(*args.Query) != "" {
			nextArgs["query"] = *args.Query
		}
		if args.Status != nil && strings.TrimSpace(*args.Status) != "" {
			nextArgs["status"] = *args.Status
		}
		next = append(next, nextAction("purchase_search_records", "继续查看下一页", nextArgs))
	}
	if len(reads) == 1 {
		next = append(next, nextAction("purchase_get_record", "查看该记录完整详情与可执行动作",
			map[string]any{"line_id": reads[0].LineID}))
	}
	if len(reads) == 0 {
		next = append(next, nextAction("purchase_get_workbench", "查看当前项目待办概览", nil))
	}
	out["suggested_next"] = next
	return out, nil
}

type getRecordArgs struct {
	LineID *int64  `json:"line_id" v:"gt=0"`
	Query  *string `json:"query" v:"min=1,max=255"`
}

func purchaseGetRecord(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := getRecordArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	if (args.LineID == nil) == (args.Query == nil) {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "line_id 与 query 必须且只能提供一个"}
	}
	var line *purchaserequest.Line
	if args.LineID != nil {
		found, err := purchaserequest.FindPurchaseRecord(s, *args.LineID, false)
		if err != nil {
			return nil, err
		}
		if found == nil {
			return nil, toolErrorWithNext("RECORD_NOT_FOUND", fmt.Sprintf("申购记录 #%d 不存在", *args.LineID),
				map[string]any{"line_id": *args.LineID},
				nextAction("purchase_search_records", "按采购单号 / 追溯号 / 物资名称查询申购记录", nil))
		}
		line = found
	} else {
		query := strings.TrimSpace(*args.Query)
		lines, total, err := purchaserequest.SearchPurchaseRecords(s, purchaserequest.RecordSearch{
			Keyword: &query, Page: 1, PageSize: 6,
		})
		if err != nil {
			return nil, err
		}
		if total == 0 {
			return nil, toolErrorWithNext("RECORD_NOT_FOUND", "没有找到匹配的申购记录", map[string]any{"query": query},
				nextAction("purchase_search_records", "调整查询词或查看当前项目记录", map[string]any{"query": query}))
		}
		if total > 1 {
			reads := purchaserequest.PurchaseRecordReads(lines)
			candidates := make([]map[string]any, len(reads))
			for i, r := range reads {
				candidates[i] = compactRecord(r, caller)
			}
			return nil, toolErrorWithNext("RECORD_AMBIGUOUS",
				fmt.Sprintf("“%s”匹配到 %d 条申购记录，请从候选中选择 line_id 后再调用", query, total),
				map[string]any{"query": query, "total": total, "candidates": candidates},
				nextAction("purchase_get_record", "使用候选中的 line_id 精确查看", nil))
		}
		line = lines[0]
	}

	read := purchaserequest.PurchaseRecordRead(line)
	next := []map[string]any{}
	if read.PurchaseMaterialID != nil {
		next = append(next, nextAction("purchase_get_plan", "查看该记录来源的申购计划",
			map[string]any{"id": *read.PurchaseMaterialID}))
	}
	if canUseTool(caller, "purchase_update_record") {
		next = append(next, nextAction("purchase_update_record", "如需修改，使用 line_id 与最新 version 调用", nil))
	}
	summary := fmt.Sprintf("申购记录 #%d「%s」当前状态为「%s」", read.LineID, read.MaterialName, read.Status)
	return map[string]any{
		"item":           recordDetailMap(read, caller),
		"summary":        summary,
		"suggested_next": next,
	}, nil
}

type searchTemplatesArgs struct {
	Query    *string `json:"query" v:"max=255"`
	Category *string `json:"category" v:"max=64"`
	Limit    int64   `json:"limit" v:"ge=1,max=50"`
	Cursor   string  `json:"cursor" v:"max=128"`
}

func purchaseSearchTemplates(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := searchTemplatesArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	page, size, err := paging(args.Limit, args.Cursor)
	if err != nil {
		return nil, err
	}
	items, total, err := plantemplate.SearchTemplates(s, plantemplate.Search{
		Keyword: args.Query, Category: args.Category, Page: page, PageSize: size, SortOrder: "asc",
	})
	if err != nil {
		return nil, err
	}
	outItems := make([]map[string]any, len(items))
	for i, it := range items {
		r := plantemplate.TemplateRead(it)
		item := map[string]any{
			"id":          r.ID,
			"version":     r.Version,
			"name":        r.Name,
			"model_spec":  r.ModelSpec,
			"unit_name":   r.UnitName,
			"planned_qty": r.PlannedQty,
		}
		putStringPtr(item, "material_code", r.MaterialCode)
		putStringPtr(item, "category", r.Category)
		putString(item, "urgency", r.Urgency)
		putString(item, "demand_department", r.DemandDepartment)
		putString(item, "usage", r.Usage)
		outItems[i] = item
	}
	hasMore := page*size < total
	out := map[string]any{
		"summary":  fmt.Sprintf("周期性计划模板共 %d 条，本页返回 %d 条", total, len(outItems)),
		"items":    outItems,
		"total":    total,
		"limit":    size,
		"has_more": hasMore,
	}
	next := []map[string]any{}
	if hasMore {
		cursor := encodeCursor(page + 1)
		out["next_cursor"] = cursor
		nextArgs := map[string]any{"cursor": cursor, "limit": size}
		if args.Query != nil && strings.TrimSpace(*args.Query) != "" {
			nextArgs["query"] = *args.Query
		}
		if args.Category != nil && strings.TrimSpace(*args.Category) != "" {
			nextArgs["category"] = *args.Category
		}
		next = append(next, nextAction("purchase_search_templates", "继续查看下一页", nextArgs))
	}
	out["suggested_next"] = next
	return out, nil
}
