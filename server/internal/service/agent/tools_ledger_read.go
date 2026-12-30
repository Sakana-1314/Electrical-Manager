package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/ledger"
)

func compactLedgerItems(reads []schema.LedgerItemRead, caller Caller) []map[string]any {
	out := make([]map[string]any, len(reads))
	for i, r := range reads {
		out[i] = compactLedgerItem(r, caller)
	}
	return out
}

func ledgerGetWorkbench(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	tags, err := loadLedgerTags(s)
	if err != nil {
		return nil, err
	}
	allScope, leafScope, parentScope := "all", "leaf", "parent"
	reads, total, err := ledger.ListItems(s, nil, nil, &allScope, 1, 5)
	if err != nil {
		return nil, err
	}
	_, leafTotal, err := ledger.ListItems(s, nil, nil, &leafScope, 1, 1)
	if err != nil {
		return nil, err
	}
	_, parentTotal, err := ledger.ListItems(s, nil, nil, &parentScope, 1, 1)
	if err != nil {
		return nil, err
	}
	topTags := []map[string]any{}
	for _, t := range tags {
		if t.ParentID == nil {
			topTags = append(topTags, ledgerTagView(t))
		}
	}
	if len(topTags) > 30 {
		topTags = topTags[:30]
	}
	recent := compactLedgerItems(reads, caller)
	displayName := caller.DisplayName
	if strings.TrimSpace(displayName) == "" {
		displayName = caller.Username
	}
	summary := fmt.Sprintf("台账共 %d 条（叶子 %d 条、所属台账 %d 条）、标签 %d 个；最近新增 %d 条。", total, leafTotal, parentTotal, len(tags), len(recent))
	suggested := []map[string]any{
		nextAction("ledger_search_items", "按关键字或标签查找台账", nil),
		nextAction("ledger_search_tags", "查看标签完整路径", nil),
	}
	if len(tags) == 0 && canUseTool(caller, "ledger_create_tag") {
		suggested = append(suggested, nextAction("ledger_create_tag", "台账还没有标签，可先创建分类", nil))
	}
	return map[string]any{
		"context": map[string]any{
			"user": map[string]any{
				"username":     caller.Username,
				"display_name": displayName,
			},
			"scope":     "全局台账（不区分项目与组织）",
			"can_write": caller.HasPermission(domain.PermLedgerWrite),
		},
		"summary": summary,
		"counts": map[string]any{
			"items": total, "leaf_items": leafTotal, "parent_items": parentTotal, "tags": len(tags),
		},
		"top_tags":       topTags,
		"recent_items":   recent,
		"suggested_next": suggested,
	}, nil
}

func ledgerSearchTags(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerSearchTagsArgs{Limit: 30}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 30
	}
	entries, err := loadLedgerTags(s)
	if err != nil {
		return nil, err
	}
	var parent *ledgerTagEntry
	if args.ParentPath != nil && strings.TrimSpace(*args.ParentPath) != "" {
		e, te := resolveLedgerTag(entries, *args.ParentPath)
		if te != nil {
			return nil, te
		}
		parent = &e
	}
	query := ""
	if args.Query != nil {
		query = strings.ToLower(strings.TrimSpace(*args.Query))
	}
	matched := []ledgerTagEntry{}
	for _, e := range entries {
		if parent != nil && e.Path != parent.Path && !strings.HasPrefix(e.Path, parent.Path+" / ") {
			continue
		}
		if args.Level != nil && e.Level != *args.Level {
			continue
		}
		if query != "" {
			remark := ""
			if e.Remark != nil {
				remark = *e.Remark
			}
			hay := strings.ToLower(e.Path + " " + e.Name + " " + remark)
			if !strings.Contains(hay, query) {
				continue
			}
		}
		matched = append(matched, e)
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].Path < matched[j].Path })
	total := len(matched)
	hasMore := int64(total) > limit
	if hasMore {
		matched = matched[:limit]
	}
	items := make([]map[string]any, len(matched))
	for i, e := range matched {
		items[i] = ledgerTagView(e)
	}
	suggested := []map[string]any{
		nextAction("ledger_search_items", "按标签查看台账", nil),
	}
	if total == 0 && canUseTool(caller, "ledger_create_tag") {
		name := ""
		if args.Query != nil {
			name = strings.TrimSpace(*args.Query)
		}
		argsNext := map[string]any{}
		if name != "" {
			argsNext["name"] = name
		}
		if args.ParentPath != nil && strings.TrimSpace(*args.ParentPath) != "" {
			argsNext["parent_path"] = strings.TrimSpace(*args.ParentPath)
		}
		suggested = append(suggested, nextAction("ledger_create_tag", "没有匹配的标签，可明确新建", argsNext))
	}
	summary := fmt.Sprintf("找到 %d 个标签，返回 %d 个。", total, len(items))
	return map[string]any{
		"items":          items,
		"total":          total,
		"has_more":       hasMore,
		"summary":        summary,
		"suggested_next": suggested,
	}, nil
}

func ledgerSearchItems(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerSearchItemsArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	page, size, err := paging(args.Limit, args.Cursor)
	if err != nil {
		return nil, err
	}
	var keyword *string
	if args.Query != nil && strings.TrimSpace(*args.Query) != "" {
		q := strings.TrimSpace(*args.Query)
		keyword = &q
	}
	var tagIDs *string
	if len(args.TagPaths) > 0 {
		ids, _, err := resolveLedgerTagPaths(s, args.TagPaths)
		if err != nil {
			return nil, err
		}
		value := ledger.FormatTagIDs(ids)
		tagIDs = &value
	}
	nodeScope := "leaf"
	if args.NodeScope != nil && strings.TrimSpace(*args.NodeScope) != "" {
		nodeScope = strings.TrimSpace(*args.NodeScope)
	}
	reads, total, err := ledger.ListItems(s, keyword, tagIDs, &nodeScope, page, size)
	if err != nil {
		return nil, err
	}
	items := compactLedgerItems(reads, caller)
	hasMore := page*size < total
	scopeLabel := map[string]string{"leaf": "仅叶子台账", "parent": "仅所属台账", "all": "全部台账"}[nodeScope]
	out := map[string]any{
		"summary":    fmt.Sprintf("%s：找到 %d 条，当前第 %d 页，返回 %d 条。", scopeLabel, total, page, len(items)),
		"items":      items,
		"total":      total,
		"limit":      size,
		"node_scope": nodeScope,
		"has_more":   hasMore,
	}
	suggested := []map[string]any{}
	if hasMore {
		nextCursor := encodeCursor(page + 1)
		out["next_cursor"] = nextCursor
		nextArgs := map[string]any{"cursor": nextCursor, "node_scope": nodeScope}
		if args.Query != nil {
			nextArgs["query"] = *args.Query
		}
		if len(args.TagPaths) > 0 {
			nextArgs["tag_paths"] = args.TagPaths
		}
		suggested = append(suggested, nextAction("ledger_search_items", "继续查看下一页", nextArgs))
	}
	if len(reads) == 1 {
		suggested = append(suggested, nextAction("ledger_get_item", "查看该台账详情", map[string]any{"ref": encodeLedgerItemRef(reads[0].ID)}))
	}
	if total == 0 {
		suggested = append(suggested, nextAction("ledger_search_tags", "检查标签路径或换关键字", nil))
	}
	out["suggested_next"] = suggested
	return out, nil
}

func ledgerGetItem(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerGetItemArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	ref := ""
	if args.Ref != nil {
		ref = strings.TrimSpace(*args.Ref)
	}
	query := ""
	if args.Query != nil {
		query = strings.TrimSpace(*args.Query)
	}
	if (ref == "") == (query == "") {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "ref 与 query 必须且只能提供一个"}
	}
	var read schema.LedgerItemRead
	if ref != "" {
		id, te := decodeLedgerItemRef(ref)
		if te != nil {
			return nil, te
		}
		item, err := ledger.GetItemRead(s, id)
		if err != nil {
			var ae *apperr.Error
			if errors.As(err, &ae) && ae.Code == "NOT_FOUND" {
				return nil, ledgerItemNotFoundError(ref)
			}
			return nil, err
		}
		read = item
	} else {
		allScope := "all"
		reads, total, err := ledger.ListItems(s, &query, nil, &allScope, 1, ambiguityCandidateLimit)
		if err != nil {
			return nil, err
		}
		if total == 0 || len(reads) == 0 {
			return nil, toolErrorWithNext("ITEM_NOT_FOUND", "没有找到匹配的台账，请换关键字或先查询列表",
				nil, nextAction("ledger_search_items", "重新查找台账", map[string]any{"query": query}))
		}
		if total > 1 {
			candidates := compactLedgerItems(reads, caller)
			return nil, toolErrorWithNext("ITEM_AMBIGUOUS", fmt.Sprintf("找到 %d 条匹配台账，请选择候选后传 ref 查看详情", total),
				map[string]any{"query": query, "total": total, "candidates": candidates},
				nextAction("ledger_get_item", "选定候选后传其 ref", map[string]any{"ref": candidates[0]["ref"]}))
		}
		read = reads[0]
	}
	detail := ledgerItemDetail(read, caller)
	suggested := []map[string]any{}
	if canUseTool(caller, "ledger_update_item") {
		suggested = append(suggested, nextAction("ledger_update_item", "只修改需要变更的字段", map[string]any{
			"ref": detail["ref"], "version": read.Version,
		}))
	}
	return map[string]any{
		"item":           detail,
		"summary":        ledgerSummary(read),
		"suggested_next": suggested,
	}, nil
}
