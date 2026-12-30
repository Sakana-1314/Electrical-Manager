package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/ledger"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

var ledgerClearable = map[string]bool{
	"subitem_no": true, "remark": true, "maker": true, "reviewer": true, "parent": true,
}

func ledgerVersionConflictError(currentVersion int64, ref string) *ToolError {
	return toolErrorWithNext("VERSION_CONFLICT", "台账已被其他用户修改，请先查看最新内容后重试",
		map[string]any{"current_version": currentVersion, "ref": ref},
		nextAction("ledger_get_item", "重新查看最新内容与 version 后再决定是否重试", map[string]any{"ref": ref}))
}

func ledgerLoadItemForWrite(s *db.Session, ref string, version int64) (schema.LedgerItemRead, *ToolError) {
	id, te := decodeLedgerItemRef(ref)
	if te != nil {
		return schema.LedgerItemRead{}, te
	}
	item, err := ledger.GetItemRead(s, id)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "NOT_FOUND" {
			return schema.LedgerItemRead{}, ledgerItemNotFoundError(ref)
		}
		if te, ok := normalizeToolError(err).(*ToolError); ok {
			return schema.LedgerItemRead{}, te
		}
		return schema.LedgerItemRead{}, &ToolError{Code: "TOOL_EXECUTION_FAILED", Message: "读取台账失败，请稍后重试"}
	}
	if item.Version != version {
		return schema.LedgerItemRead{}, ledgerVersionConflictError(item.Version, ref)
	}
	return item, nil
}

func ledgerItemSuccess(s *db.Session, itemID int64, caller Caller, summary string, extra ...map[string]any) (map[string]any, error) {
	item, err := ledger.GetItemRead(s, itemID)
	if err != nil {
		return nil, err
	}
	suggested := []map[string]any{}
	if canUseTool(caller, "ledger_get_item") {
		suggested = append(suggested, nextAction("ledger_get_item", "查看最新详情与 version", map[string]any{"ref": encodeLedgerItemRef(item.ID)}))
	}
	if canUseTool(caller, "ledger_update_item") {
		suggested = append(suggested, nextAction("ledger_update_item", "继续修改其他字段", map[string]any{
			"ref": encodeLedgerItemRef(item.ID), "version": item.Version,
		}))
	}
	out := map[string]any{
		"item":           ledgerItemDetail(item, caller),
		"summary":        summary,
		"suggested_next": suggested,
	}
	for _, e := range extra {
		for k, v := range e {
			out[k] = v
		}
	}
	return out, nil
}

func ledgerCreateItem(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerCreateItemArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	tagIDs := []int64{}
	if len(args.TagPaths) > 0 {
		ids, _, err := resolveLedgerTagPaths(s, args.TagPaths)
		if err != nil {
			return nil, err
		}
		tagIDs = ids
	}
	maker := args.Maker
	if maker == nil {
		name := strings.TrimSpace(caller.DisplayName)
		if name == "" {
			name = strings.TrimSpace(caller.Username)
		}
		if name != "" {
			maker = &name
		}
	}
	data := schema.NewLedgerItemCreate()
	data.Name = args.Name
	data.ModelSpec = args.ModelSpec
	data.SubitemNo = args.SubitemNo
	data.Quantity = args.Quantity
	data.UnitName = args.UnitName
	data.Usage = args.Usage
	data.Remark = args.Remark
	data.Maker = maker
	data.Reviewer = args.Reviewer
	if args.ParentRef != nil && strings.TrimSpace(*args.ParentRef) != "" {
		parentID, te := decodeLedgerItemRef(strings.TrimSpace(*args.ParentRef))
		if te != nil {
			return nil, te
		}
		data.ParentID = &parentID
	}
	data.TagIDs = tagIDs
	data.ImageIDs = []string{}
	item, err := ledger.CreateItem(s, data)
	if err != nil {
		return nil, err
	}
	return ledgerItemSuccess(s, item.ID, caller, "已新增台账「"+item.Name+"」")
}

func ledgerUpdateItem(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerUpdateItemArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	fields := args.Fields
	clearSet := map[string]bool{}
	for _, f := range args.ClearFields {
		f = strings.TrimSpace(f)
		if !ledgerClearable[f] {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "clear_fields 只支持 subitem_no / remark / maker / reviewer / parent"}
		}
		if clearSet[f] {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "clear_fields 中存在重复字段：" + f}
		}
		clearSet[f] = true
	}
	hasFieldChanges := fields != nil && (fields.Name != nil || fields.ModelSpec != nil || fields.SubitemNo != nil ||
		fields.Quantity != nil || fields.UnitName != nil || fields.Usage != nil || fields.Remark != nil ||
		fields.Maker != nil || fields.Reviewer != nil)
	if fields != nil {
		for name, set := range map[string]bool{
			"subitem_no": fields.SubitemNo != nil, "remark": fields.Remark != nil,
			"maker": fields.Maker != nil, "reviewer": fields.Reviewer != nil,
		} {
			if set && clearSet[name] {
				return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "字段同时出现在 fields 与 clear_fields 中：" + name}
			}
		}
	}
	parentRef := ""
	if args.ParentRef != nil {
		parentRef = strings.TrimSpace(*args.ParentRef)
	}
	if parentRef != "" && clearSet["parent"] {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "parent_ref 与 clear_fields 中的 parent 不能同时使用"}
	}
	if !hasFieldChanges && len(clearSet) == 0 && parentRef == "" && len(args.AddTags) == 0 && len(args.RemoveTags) == 0 {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "至少提供一个要修改的字段、所属台账、清空字段或标签变更"}
	}
	ref := strings.TrimSpace(args.Ref)
	item, te := ledgerLoadItemForWrite(s, ref, args.Version)
	if te != nil {
		return nil, te
	}
	// 计算标签结果：以当前标签为基准做增删，不整表替换。
	finalTags := map[int64]bool{}
	for _, id := range item.TagIDs {
		finalTags[id] = true
	}
	currentTagIDs := map[int64]bool{}
	for _, id := range item.TagIDs {
		currentTagIDs[id] = true
	}
	if len(args.AddTags) > 0 || len(args.RemoveTags) > 0 {
		entries, err := loadLedgerTags(s)
		if err != nil {
			return nil, err
		}
		addIDs := map[int64]bool{}
		for _, p := range args.AddTags {
			e, te := resolveLedgerTag(entries, p)
			if te != nil {
				return nil, te
			}
			addIDs[e.ID] = true
		}
		removeIDs := map[int64]bool{}
		for _, p := range args.RemoveTags {
			e, te := resolveLedgerTag(entries, p)
			if te != nil {
				return nil, te
			}
			removeIDs[e.ID] = true
			if !currentTagIDs[e.ID] {
				return nil, toolErrorWithNext("VALIDATION_ERROR", "标签未挂在该台账上："+e.Path,
					map[string]any{"tags": ledgerTagPaths(item)},
					nextAction("ledger_get_item", "查看当前标签后再重试", map[string]any{"ref": ref}))
			}
		}
		for id := range addIDs {
			if removeIDs[id] {
				return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "同一标签不能同时新增和移除"}
			}
			finalTags[id] = true
		}
		for id := range removeIDs {
			delete(finalTags, id)
		}
		if len(finalTags) > ledgerTagLimit {
			return nil, &ToolError{Code: "VALIDATION_ERROR", Message: fmt.Sprintf("一条台账最多挂 %d 个标签", ledgerTagLimit)}
		}
	}
	tagIDsChanged := len(finalTags) != len(currentTagIDs)
	if !tagIDsChanged {
		for id := range finalTags {
			if !currentTagIDs[id] {
				tagIDsChanged = true
				break
			}
		}
	}
	if !hasFieldChanges && len(clearSet) == 0 && parentRef == "" && !tagIDsChanged {
		return nil, &ToolError{Code: "VALIDATION_ERROR", Message: "没有产生任何修改（标签已存在或未挂在该台账上）"}
	}
	data := schema.LedgerItemUpdate{Version: args.Version}
	changed := []string{}
	if fields != nil {
		if fields.Name != nil {
			data.Name = fields.Name
			changed = append(changed, "name")
		}
		if fields.ModelSpec != nil {
			data.ModelSpec = fields.ModelSpec
			changed = append(changed, "model_spec")
		}
		if fields.SubitemNo != nil {
			data.SubitemNo = web.Opt[string]{Set: true, V: *fields.SubitemNo}
			changed = append(changed, "subitem_no")
		}
		if fields.Quantity != nil {
			data.Quantity = fields.Quantity
			changed = append(changed, "quantity")
		}
		if fields.UnitName != nil {
			data.UnitName = fields.UnitName
			changed = append(changed, "unit_name")
		}
		if fields.Usage != nil {
			data.Usage = fields.Usage
			changed = append(changed, "usage")
		}
		if fields.Remark != nil {
			data.Remark = web.Opt[string]{Set: true, V: *fields.Remark}
			changed = append(changed, "remark")
		}
		if fields.Maker != nil {
			data.Maker = web.Opt[string]{Set: true, V: *fields.Maker}
			changed = append(changed, "maker")
		}
		if fields.Reviewer != nil {
			data.Reviewer = web.Opt[string]{Set: true, V: *fields.Reviewer}
			changed = append(changed, "reviewer")
		}
	}
	for f := range clearSet {
		switch f {
		case "subitem_no":
			data.SubitemNo = web.Opt[string]{Set: true, Null: true}
		case "remark":
			data.Remark = web.Opt[string]{Set: true, Null: true}
		case "maker":
			data.Maker = web.Opt[string]{Set: true, Null: true}
		case "reviewer":
			data.Reviewer = web.Opt[string]{Set: true, Null: true}
		case "parent":
			data.ParentID = web.Opt[int64]{Set: true, Null: true}
		}
		changed = append(changed, f)
	}
	if parentRef != "" {
		parentID, te := decodeLedgerItemRef(parentRef)
		if te != nil {
			return nil, te
		}
		data.ParentID = web.Opt[int64]{Set: true, V: parentID}
		changed = append(changed, "parent")
	}
	if tagIDsChanged {
		ids := make([]int64, 0, len(finalTags))
		for id := range finalTags {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		data.TagIDs = &ids
		changed = append(changed, "tags")
	}
	sort.Strings(changed)
	updated, err := ledger.UpdateItem(s, item.ID, data)
	if err != nil {
		return nil, err
	}
	return ledgerItemSuccess(s, updated.ID, caller, "已更新台账「"+updated.Name+"」的字段："+strings.Join(changed, "、"),
		map[string]any{"changed_fields": changed})
}

func ledgerCreateTag(s *db.Session, caller Caller, raw json.RawMessage) (any, error) {
	args := ledgerCreateTagArgs{}
	if err := decodeToolArgs(raw, &args); err != nil {
		return nil, err
	}
	entries, err := loadLedgerTags(s)
	if err != nil {
		return nil, err
	}
	var parentID *int64
	if args.ParentPath != nil && strings.TrimSpace(*args.ParentPath) != "" {
		parent, te := resolveLedgerTag(entries, *args.ParentPath)
		if te != nil {
			return nil, te
		}
		id := parent.ID
		parentID = &id
	}
	data := schema.NewLedgerTagCreate()
	data.ParentID = parentID
	data.Name = args.Name
	data.Remark = args.Remark
	data.ImageIDs = []string{}
	tag, err := ledger.CreateTag(s, data)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "DUPLICATE_LEDGER_TAG" {
			return nil, toolErrorWithNext("DUPLICATE_LEDGER_TAG", ae.Message, nil,
				nextAction("ledger_search_tags", "查找同层级已有标签", map[string]any{"query": args.Name}))
		}
		return nil, err
	}
	entries, err = loadLedgerTags(s)
	if err != nil {
		return nil, err
	}
	var view map[string]any
	for _, e := range entries {
		if e.ID == tag.ID {
			view = ledgerTagView(e)
			break
		}
	}
	if view == nil {
		return nil, toolErrorf("TOOL_EXECUTION_FAILED", "标签已创建但读取路径失败，请重新查询标签")
	}
	tagPath, _ := view["path"].(string)
	suggested := []map[string]any{
		nextAction("ledger_search_tags", "查看标签树与路径", nil),
		nextAction("ledger_search_items", "按新标签查看台账", map[string]any{"tag_paths": []string{tagPath}}),
	}
	return map[string]any{
		"tag":            view,
		"summary":        "已创建标签「" + tag.Name + "」（路径：" + tagPath + "）",
		"suggested_next": suggested,
	}, nil
}
