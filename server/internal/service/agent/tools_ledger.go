package agent

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/ledger"
)

const (
	refKindLedgerItem  = "ledger_item"
	refKindLedgerImage = "ledger_image"

	moduleLedgerKey = "ledger"
	moduleLedger    = "台账管理"

	ledgerTagLimit   = 20
	ledgerImageLimit = 9
)

// ---------------- 引用 ----------------

func encodeLedgerItemRef(id int64) string {
	return encodeRefAt(refKindLedgerItem, id, 0, time.Now())
}

func decodeLedgerItemRef(token string) (int64, *ToolError) {
	return decodeRefAt(token, refKindLedgerItem, 0, time.Now(), "ledger_search_items", nil)
}

type ledgerImageRefPayload struct {
	Kind      string `json:"k"`
	ItemID    int64  `json:"i"`
	FileID    string `json:"f"`
	ExpiresAt int64  `json:"e"`
}

func encodeLedgerImageRef(itemID int64, fileID string) string {
	raw, _ := json.Marshal(ledgerImageRefPayload{
		Kind: refKindLedgerImage, ItemID: itemID, FileID: fileID, ExpiresAt: time.Now().Add(refTTL).Unix(),
	})
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, refSigningKey())
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func decodeLedgerImageRef(token string, itemID int64) (string, *ToolError) {
	invalid := func() (string, *ToolError) {
		return "", toolErrorWithNext("REF_INVALID", "图片引用无效（可能被修改或不属于当前台账），请重新查看台账详情",
			nil, nextAction("ledger_get_item", "重新查看台账详情并获取最新图片引用", nil))
	}
	token = strings.TrimSpace(token)
	payloadPart, sigPart, ok := strings.Cut(token, ".")
	if !ok || payloadPart == "" || sigPart == "" || strings.Contains(sigPart, ".") {
		return invalid()
	}
	got, err := base64.RawURLEncoding.DecodeString(sigPart)
	if err != nil {
		return invalid()
	}
	mac := hmac.New(sha256.New, refSigningKey())
	mac.Write([]byte(payloadPart))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return invalid()
	}
	raw, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return invalid()
	}
	var payload ledgerImageRefPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return invalid()
	}
	if payload.Kind != refKindLedgerImage || payload.ItemID != itemID || payload.FileID == "" || payload.ExpiresAt <= 0 {
		return invalid()
	}
	if time.Now().Unix() >= payload.ExpiresAt {
		return "", toolErrorWithNext("REF_EXPIRED", "图片引用已过期，请重新查看台账详情获取最新引用",
			nil, nextAction("ledger_get_item", "重新查看台账详情", nil))
	}
	return payload.FileID, nil
}

// ---------------- 标签路径 ----------------

type ledgerTagEntry struct {
	ID         int64
	ParentID   *int64
	Name       string
	Path       string
	Level      int64
	ChildCount int64
	ItemCount  int64
	Remark     *string
}

func loadLedgerTags(s *db.Session) ([]ledgerTagEntry, error) {
	rows, err := ledger.ListTags(s, nil, nil)
	if err != nil {
		return nil, err
	}
	paths, err := ledger.TagPathOptions(s)
	if err != nil {
		return nil, err
	}
	pathByID := make(map[int64]string, len(paths))
	for _, p := range paths {
		pathByID[p.ID] = p.Path
	}
	out := make([]ledgerTagEntry, len(rows))
	for i, r := range rows {
		out[i] = ledgerTagEntry{
			ID: r.ID, ParentID: r.ParentID, Name: r.Name, Path: pathByID[r.ID],
			Level: r.Level, ChildCount: r.ChildCount, ItemCount: r.ItemCount, Remark: r.Remark,
		}
	}
	return out, nil
}

func normalizeLedgerTagPath(raw string) string {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), "／", "/")
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, "/")
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			clean = append(clean, part)
		}
	}
	return strings.Join(clean, " / ")
}

func tagPathCandidates(entries []ledgerTagEntry, like string, limit int) []string {
	out := []string{}
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Path), strings.ToLower(strings.TrimSpace(like))) {
			out = append(out, e.Path)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

func tagLookupError(entries []ledgerTagEntry, raw string) *ToolError {
	candidates := tagPathCandidates(entries, raw, 6)
	details := map[string]any{"query": raw}
	if len(candidates) > 0 {
		details["candidates"] = candidates
	}
	return toolErrorWithNext("TAG_NOT_FOUND", "找不到标签「"+strings.TrimSpace(raw)+"」，请先查询标签路径或明确新建标签",
		details,
		nextAction("ledger_search_tags", "查找可用标签路径", map[string]any{"query": raw}),
		nextAction("ledger_create_tag", "如确认需要新分类，创建标签", map[string]any{"name": strings.TrimSpace(raw)}))
}

func resolveLedgerTag(entries []ledgerTagEntry, raw string) (ledgerTagEntry, *ToolError) {
	query := strings.TrimSpace(raw)
	if query == "" {
		return ledgerTagEntry{}, toolErrorWithNext("VALIDATION_ERROR", "标签路径不能为空", nil)
	}
	norm := normalizeLedgerTagPath(query)
	for _, e := range entries {
		if e.Path == query || (norm != "" && e.Path == norm) {
			return e, nil
		}
	}
	// 允许用唯一匹配的名称定位；出现多条返回候选路径，避免误挂到同名标签。
	matches := []ledgerTagEntry{}
	for _, e := range entries {
		if e.Name == query {
			matches = append(matches, e)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		paths := make([]string, len(matches))
		for i, m := range matches {
			paths[i] = m.Path
		}
		return ledgerTagEntry{}, toolErrorWithNext("TAG_AMBIGUOUS", "标签名称匹配到多个路径，请传入完整路径",
			map[string]any{"query": query, "candidates": paths},
			nextAction("ledger_search_tags", "查看完整路径后重试", map[string]any{"query": query}))
	}
	return ledgerTagEntry{}, tagLookupError(entries, query)
}

func resolveLedgerTagPaths(s *db.Session, paths []string) ([]int64, []ledgerTagEntry, error) {
	entries, err := loadLedgerTags(s)
	if err != nil {
		return nil, nil, err
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for _, raw := range paths {
		entry, te := resolveLedgerTag(entries, raw)
		if te != nil {
			return nil, nil, te
		}
		if !seen[entry.ID] {
			seen[entry.ID] = true
			ids = append(ids, entry.ID)
		}
	}
	return ids, entries, nil
}

func ledgerTagPaths(r schema.LedgerItemRead) []string {
	out := make([]string, len(r.Tags))
	for i, t := range r.Tags {
		out[i] = t.Path
	}
	return out
}

// ---------------- 视图 ----------------

func ledgerItemActions(r schema.LedgerItemRead, caller Caller) []string {
	actions := []string{}
	if canUseTool(caller, "ledger_get_item") {
		actions = append(actions, "ledger_get_item")
	}
	if canUseTool(caller, "ledger_update_item") {
		actions = append(actions, "ledger_update_item")
	}
	if canUseTool(caller, "ledger_add_item_image") {
		actions = append(actions, "ledger_add_item_image", "ledger_remove_item_image", "ledger_reorder_item_images")
	}
	return actions
}

func ledgerParentView(parent *schema.LedgerItemParentRead) map[string]any {
	return map[string]any{
		"ref":        encodeLedgerItemRef(parent.ID),
		"name":       parent.Name,
		"model_spec": parent.ModelSpec,
	}
}

func ledgerChildViews(children []schema.LedgerItemChildRead) []map[string]any {
	out := make([]map[string]any, len(children))
	for i, child := range children {
		out[i] = map[string]any{
			"ref":         encodeLedgerItemRef(child.ID),
			"name":        child.Name,
			"model_spec":  child.ModelSpec,
			"quantity":    child.Quantity,
			"unit_name":   child.UnitName,
			"child_count": child.ChildCount,
		}
	}
	return out
}

func compactLedgerItem(r schema.LedgerItemRead, caller Caller) map[string]any {
	out := map[string]any{
		"ref":               encodeLedgerItemRef(r.ID),
		"version":           r.Version,
		"name":              r.Name,
		"model_spec":        r.ModelSpec,
		"quantity":          r.Quantity,
		"unit_name":         r.UnitName,
		"tags":              ledgerTagPaths(r),
		"image_count":       len(r.Images),
		"child_count":       r.ChildCount,
		"available_actions": ledgerItemActions(r, caller),
	}
	if r.Parent != nil {
		out["parent"] = ledgerParentView(r.Parent)
	}
	putString(out, "usage", r.Usage)
	putStringPtr(out, "subitem_no", r.SubitemNo)
	putStringPtr(out, "maker", r.Maker)
	putStringPtr(out, "reviewer", r.Reviewer)
	putString(out, "updated_at", r.UpdatedAt.String())
	return out
}

func ledgerImageViews(r schema.LedgerItemRead) []map[string]any {
	out := make([]map[string]any, len(r.Images))
	for i, img := range r.Images {
		out[i] = map[string]any{
			"image_ref":     encodeLedgerImageRef(r.ID, img.ID),
			"original_name": img.OriginalName,
			"mime_type":     img.MimeType,
			"size_bytes":    img.SizeBytes,
			"width":         img.Width,
			"height":        img.Height,
		}
	}
	return out
}

func ledgerItemDetail(r schema.LedgerItemRead, caller Caller) map[string]any {
	out := compactLedgerItem(r, caller)
	putStringPtr(out, "remark", r.Remark)
	out["images"] = ledgerImageViews(r)
	out["children"] = ledgerChildViews(r.Children)
	out["created_at"] = r.CreatedAt.String()
	out["updated_at"] = r.UpdatedAt.String()
	return out
}

func ledgerTagView(e ledgerTagEntry) map[string]any {
	out := map[string]any{
		"path": e.Path, "name": e.Name, "level": e.Level,
		"item_count": e.ItemCount, "child_count": e.ChildCount,
	}
	putStringPtr(out, "remark", e.Remark)
	return out
}

func ledgerSummary(r schema.LedgerItemRead) string {
	s := "台账「" + r.Name + "」（型号 " + r.ModelSpec + "），数量 " + itoa(r.Quantity) + " " + r.UnitName
	if len(r.Tags) > 0 {
		s += "；标签：" + strings.Join(ledgerTagPaths(r), "、")
	}
	if len(r.Images) > 0 {
		s += "；图片 " + itoa(int64(len(r.Images))) + " 张"
	}
	return s
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func ledgerItemNotFoundError(ref string) *ToolError {
	return toolErrorWithNext("ITEM_NOT_FOUND", "台账记录不存在（可能已被删除），请重新查询",
		nil, nextAction("ledger_search_items", "重新查找台账记录", nil))
}

// ---------------- 参数结构 ----------------

type ledgerSearchTagsArgs struct {
	Query      *string `json:"query" v:"max=128"`
	ParentPath *string `json:"parent_path" v:"max=512"`
	Level      *int64  `json:"level" v:"ge=1,le=3"`
	Limit      int64   `json:"limit" v:"ge=1,max=100"`
}

type ledgerSearchItemsArgs struct {
	Query     *string  `json:"query" v:"max=255"`
	TagPaths  []string `json:"tag_paths" v:"max=20"`
	NodeScope *string  `json:"node_scope" v:"oneof=leaf|parent|all"`
	Limit     int64    `json:"limit" v:"ge=1,max=50"`
	Cursor    string   `json:"cursor" v:"max=128"`
}

type ledgerGetItemArgs struct {
	Ref   *string `json:"ref" v:"max=512"`
	Query *string `json:"query" v:"max=255"`
}

type ledgerCreateItemArgs struct {
	Name      string   `json:"name" v:"required,min=1,max=128"`
	ModelSpec string   `json:"model_spec" v:"required,min=1,max=255"`
	SubitemNo *string  `json:"subitem_no" v:"max=64"`
	Quantity  int64    `json:"quantity" v:"ge=0,le=2147483647"`
	UnitName  string   `json:"unit_name" v:"required,min=1,max=32"`
	Usage     string   `json:"usage" v:"required,min=1,max=500"`
	Remark    *string  `json:"remark" v:"max=1000"`
	Maker     *string  `json:"maker" v:"max=64"`
	Reviewer  *string  `json:"reviewer" v:"max=64"`
	ParentRef *string  `json:"parent_ref" v:"max=512"`
	TagPaths  []string `json:"tag_paths" v:"max=20"`
}

type ledgerUpdateFields struct {
	Name      *string `json:"name" v:"min=1,max=128"`
	ModelSpec *string `json:"model_spec" v:"min=1,max=255"`
	SubitemNo *string `json:"subitem_no" v:"min=1,max=64"`
	Quantity  *int64  `json:"quantity" v:"ge=0,le=2147483647"`
	UnitName  *string `json:"unit_name" v:"min=1,max=32"`
	Usage     *string `json:"usage" v:"min=1,max=500"`
	Remark    *string `json:"remark" v:"min=1,max=1000"`
	Maker     *string `json:"maker" v:"min=1,max=64"`
	Reviewer  *string `json:"reviewer" v:"min=1,max=64"`
}

type ledgerUpdateItemArgs struct {
	Ref         string              `json:"ref" v:"required,min=1,max=512"`
	Version     int64               `json:"version" v:"required,ge=1"`
	Fields      *ledgerUpdateFields `json:"fields"`
	ParentRef   *string             `json:"parent_ref" v:"max=512"`
	ClearFields []string            `json:"clear_fields" v:"max=9"`
	AddTags     []string            `json:"add_tags" v:"max=20"`
	RemoveTags  []string            `json:"remove_tags" v:"max=20"`
}

type ledgerCreateTagArgs struct {
	Name       string  `json:"name" v:"required,min=1,max=128"`
	ParentPath *string `json:"parent_path" v:"max=512"`
	Remark     *string `json:"remark" v:"max=500"`
}

type ledgerAddImageArgs struct {
	Ref        string  `json:"ref" v:"required,min=1,max=512"`
	Version    int64   `json:"version" v:"required,ge=1"`
	Filename   *string `json:"filename" v:"max=255"`
	MimeType   *string `json:"mime_type" v:"max=64"`
	DataBase64 *string `json:"data_base64"`
	SourceURL  *string `json:"source_url" v:"max=2048"`
}

type ledgerRemoveImageArgs struct {
	Ref      string `json:"ref" v:"required,min=1,max=512"`
	Version  int64  `json:"version" v:"required,ge=1"`
	ImageRef string `json:"image_ref" v:"required,min=1,max=1024"`
}

type ledgerReorderImagesArgs struct {
	Ref       string   `json:"ref" v:"required,min=1,max=512"`
	Version   int64    `json:"version" v:"required,ge=1"`
	ImageRefs []string `json:"image_refs" v:"required,max=9"`
}

// ---------------- JSON Schema ----------------

func ledgerTagSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"path":        propString("完整标签路径，如：配电柜 / 低压柜 / 抽屉柜"),
		"name":        propString("标签名称"),
		"level":       propInt("层级（1-3）"),
		"item_count":  propInt("直接关联的台账数量"),
		"child_count": propInt("子标签数量"),
		"remark":      propString("备注"),
	}, "path", "name", "level")
}

func ledgerImageSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"image_ref":     propString(imageRefDesc),
		"original_name": propString("原始文件名"),
		"mime_type":     propString("图片类型（服务端统一转为 image/png）"),
		"size_bytes":    propInt("图片字节数"),
		"width":         propInt("宽度"),
		"height":        propInt("高度"),
	}, "image_ref", "original_name", "mime_type")
}

func ledgerParentSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"ref":        propString("上级台账的限时签名引用。"),
		"name":       propString("上级台账名称。"),
		"model_spec": propString("上级台账型号。"),
	}, "ref", "name", "model_spec")
}

func ledgerChildSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"ref":         propString("下级台账的限时签名引用。"),
		"name":        propString("下级台账名称。"),
		"model_spec":  propString("下级台账型号。"),
		"quantity":    propInt("数量。"),
		"unit_name":   propString("单位。"),
		"child_count": propInt("该下级台账自己的直接下级数量。"),
	}, "ref", "name", "model_spec", "quantity", "unit_name", "child_count")
}

func compactLedgerItemSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"ref":               propString(refDesc),
		"version":           propInt(versionDesc),
		"parent":            ledgerParentSchema(),
		"child_count":       propInt("直接下级台账数量；0 表示叶子台账。"),
		"name":              propString("名称"),
		"model_spec":        propString("型号"),
		"subitem_no":        propString("子项号"),
		"quantity":          propInt("数量"),
		"unit_name":         propString("单位"),
		"usage":             propString("用途"),
		"maker":             propString("制作人"),
		"reviewer":          propString("审核人"),
		"tags":              propStringArray("标签完整路径列表"),
		"image_count":       propInt("图片数量"),
		"updated_at":        propString("更新时间"),
		"available_actions": propStringArray("当前账号可对此记录调用的工具名"),
	}, "ref", "version", "name", "model_spec", "quantity", "unit_name", "tags", "image_count", "available_actions")
}

func detailLedgerItemSchema() map[string]any {
	props := compactLedgerItemSchema()["properties"].(map[string]any)
	props["remark"] = propString("备注")
	props["images"] = propArray("图片元数据（不返回文件 id，使用 image_ref）", ledgerImageSchema())
	props["children"] = propArray("直接下级台账列表（仅详情返回）", ledgerChildSchema())
	props["created_at"] = propString("创建时间")
	return outputObject(props, "ref", "version", "name", "model_spec", "quantity", "unit_name", "tags", "image_count", "images", "children", "available_actions")
}

func ledgerUpdateFieldsSchema() map[string]any {
	out := jsonSchemaObject(map[string]any{
		"name":       propString("名称；非空，1–128 字；不传则不变。"),
		"model_spec": propString("型号；非空，1–255 字；不传则不变。"),
		"subitem_no": propString("子项号；非空，最多 64 字；不传则不变，清空请用 clear_fields。"),
		"quantity":   map[string]any{"type": "integer", "description": "数量；须大于等于 0，不传则不变。", "minimum": 0},
		"unit_name":  propString("单位；非空，1–32 字；不传则不变。"),
		"usage":      propString("用途；非空，1–500 字；不传则不变。"),
		"remark":     propString("备注；非空，最多 1000 字；不传则不变，清空请用 clear_fields。"),
		"maker":      propString("制作人；非空，最多 64 字；不传则不变，清空请用 clear_fields。"),
		"reviewer":   propString("审核人；非空，最多 64 字；不传则不变，清空请用 clear_fields。"),
	})
	out["description"] = "只放要修改的标量字段；未放入的字段保持原值。可空文本要清空时不要放这里，改用 clear_fields。"
	return out
}

func ledgerTools() []*Tool {
	return []*Tool{
		{
			Name: "ledger_get_workbench", Title: "台账工作台概览",
			Description: toolDescription(
				"汇总全局台账概况：当前用户与可写权限、台账总数/叶子数/父节点数、顶层标签、最近新增台账与推荐动作。",
				"当用户询问“台账里有什么”“最近新增了什么”或想了解层级与标签分类时首先调用；按条件查找具体台账用 ledger_search_items，查标签路径用 ledger_search_tags。",
				"台账为全局数据，不受申购项目上下文影响；recent_items 包含全部层级节点且最多 5 条，top_tags 仅作顶层概览；完整标签树请用 ledger_search_tags。",
				"context、summary、counts（items/leaf_items/parent_items）、top_tags、recent_items 与 suggested_next；不返回数据库内部 id。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(map[string]any{}),
			OutputSchema: outputObject(map[string]any{
				"context":        map[string]any{"type": "object", "description": "当前用户、可写权限与全局数据说明"},
				"summary":        propString("台账概况摘要"),
				"counts":         map[string]any{"type": "object", "description": "台账与标签总数"},
				"top_tags":       propArray("顶层标签概况", ledgerTagSchema()),
				"recent_items":   propArray("最近台账精简列表", compactLedgerItemSchema()),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "context", "summary", "counts", "top_tags", "recent_items", "suggested_next"),
			handler: ledgerGetWorkbench,
		},
		{
			Name: "ledger_search_tags", Title: "查询台账标签",
			Description: toolDescription(
				"按关键字、上级路径或层级查询台账标签，返回完整路径、直接关联台账数、子标签数与备注。",
				"查询、新增或修改台账前确认标签路径时使用；需要列出某分类下的台账请改用 ledger_search_items 的 tag_paths。",
				"query 对名称、完整路径或备注做不区分大小写匹配；parent_path 只返回该节点及其子孙；level 为 1–3；limit 缺省 30、上限 100；标签以完整路径识别，不返回内部 id。",
				"items（path、name、level、item_count、child_count、remark）、total、has_more、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"query":       propString("按标签名称、完整路径或备注模糊查找；不传则不限。"),
				"parent_path": propString("上级标签完整路径；只返回该节点及其子孙，省略则不限。"),
				"level":       map[string]any{"type": "integer", "description": "只查指定层级（1–3）；省略则不限。", "minimum": 1, "maximum": 3},
				"limit":       map[string]any{"type": "integer", "description": "返回条数；缺省 30，上限 100。", "minimum": 1, "maximum": 100},
			}),
			OutputSchema: outputObject(map[string]any{
				"items":          propArray("标签列表", ledgerTagSchema()),
				"total":          propInt("匹配总数"),
				"has_more":       propBool("是否还有未返回的标签"),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "items", "total", "has_more", "summary"),
			handler: ledgerSearchTags,
		},
		{
			Name: "ledger_search_items", Title: "查询台账记录",
			Description: toolDescription(
				"按关键字、标签路径和节点层级查询台账记录，返回精简列表与游标分页。",
				"默认只查叶子台账（没有下级的记录），适合日常按元器件查找；需要查看配电柜等所属台账时传 node_scope=parent 或 all；查看单条详情用 ledger_get_item，统计概览用 ledger_get_workbench。",
				"node_scope 缺省 leaf：leaf=仅叶子节点，parent=仅父节点，all=全部节点；query 模糊匹配自身名称、型号、子项号、用途、备注、制作人、审核人以及直接所属台账的名称/型号，可用 | 分隔多个词（任一命中）；tag_paths 多个标签命中任一且自动包含标签子级；limit 缺省 10、上限 50；不返回内部 id。",
				"summary、items（含 ref、version、parent、child_count、制作人、审核人、完整标签路径与图片数量）、total、limit、has_more、next_cursor 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(paginationProps(map[string]any{
				"query":      propString("按自身名称、型号、子项号、用途、备注、制作人、审核人以及直接所属台账的名称/型号模糊匹配，可用 | 分隔多个词（任一命中）；不传则不限。"),
				"tag_paths":  propStringArray("标签完整路径列表；多个标签命中任一且包含子标签，不传则不限。"),
				"node_scope": propEnum("节点层级；缺省 leaf（仅叶子节点）。", "leaf", "parent", "all"),
			})),
			OutputSchema: outputObject(map[string]any{
				"summary":        propString("结果摘要"),
				"node_scope":     propEnum("本次使用的节点层级。", "leaf", "parent", "all"),
				"items":          propArray("台账精简列表", compactLedgerItemSchema()),
				"total":          propInt("总条数"),
				"limit":          propInt("本次返回上限"),
				"has_more":       propBool("是否还有下一页"),
				"next_cursor":    propString("下一页游标"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "summary", "node_scope", "items", "total", "has_more"),
			handler: ledgerSearchItems,
		},
		{
			Name: "ledger_get_item", Title: "查看台账详情",
			Description: toolDescription(
				"查看一条台账的完整内容、所属台账与直接下级台账、标签完整路径、制作人/审核人、图片元数据与最新 version。",
				"已知 ref 时精确查看，或使用名称、型号、子项号、制作人、审核人等 query 模糊查找；修改、层级调整、图片操作前先调用本工具获取最新 version 与 image_ref。",
				"ref 与 query 必须且只能提供一个；ref 必须原样传回，篡改或跨项目返回 REF_INVALID，过期返回 REF_EXPIRED；匹配多条返回 ITEM_AMBIGUOUS 与带 ref 的候选；图片仅返回元数据与 image_ref，不返回文件 id；parent/children 中的台账以 ref 标识。",
				"item（含 parent、child_count、children）、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: anyOfRequired(map[string]any{
				"ref":   propString(refDesc + "与 query 二选一。"),
				"query": propString("按名称、型号、子项号、制作人、审核人等模糊查找；与 ref 二选一。"),
			}, "ref", "query"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerGetItem,
		},
		{
			Name: "ledger_create_item", Title: "新增台账记录",
			Description: toolDescription(
				"新增一条全局台账记录，并返回创建后的详情。",
				"仅在用户明确要求新增台账时调用；缺少 name、model_spec、unit_name、usage 时先向用户追问；创建元器件台账并挂到配电柜等所属台账下时传 parent_ref；图片在创建后用 ledger_add_item_image 追加。",
				"name、model_spec、unit_name、usage 必填；quantity 缺省 0；maker 与 reviewer 可空，maker 省略时默认当前用户姓名；parent_ref 必须是已存在台账的 ref，省略表示顶层台账；tag_paths 必须是已存在的标签路径，不会自动创建标签；不接受图片字段。",
				"item（含 parent、child_count、children）、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"name":       propString("名称；必填，1–128 字。"),
				"model_spec": propString("型号；必填，1–255 字。"),
				"subitem_no": propString("子项号，可空，最多 64 字。"),
				"quantity":   map[string]any{"type": "integer", "description": "数量；缺省 0，须大于等于 0。", "minimum": 0},
				"unit_name":  propString("单位；必填，1–32 字，如“台”“套”。"),
				"usage":      propString("用途；必填，1–500 字。"),
				"remark":     propString("备注，可空，最多 1000 字。"),
				"maker":      propString("制作人姓名；省略时默认当前用户姓名，传空字符串可留空。"),
				"reviewer":   propString("审核人姓名，可空，最多 64 字。"),
				"parent_ref": propString("上级台账的限时签名引用；省略表示创建顶层台账，不能指向自身或自己的下级。"),
				"tag_paths":  propStringArray("标签完整路径列表，最多 20 个；每一项都必须已存在，不会自动创建。"),
			}, "name", "model_spec", "unit_name", "usage"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerCreateItem,
		},
		{
			Name: "ledger_update_item", Title: "局部修改台账记录",
			Description: toolDescription(
				"按 ref 与最新 version 局部修改一条台账，只提交用户指定的变更内容。",
				"仅在用户明确要求修改台账时使用；先通过 ledger_get_item 或查询获取最新 ref 与 version；清空可空文本用 clear_fields，挂到其他所属台账用 parent_ref，解除所属台账用 clear_fields 中的 parent；标签增删用 add_tags 与 remove_tags，图片操作改用对应的图片工具。",
				"fields 只放要修改的标量字段，未提供的字段保持原值；clear_fields 仅支持 subitem_no、remark、maker、reviewer、parent；parent_ref 与 clear_fields 的 parent 不能同时使用，且不能把台账挂到自身或自己的下级；同一标签不能同时新增和移除；不得传入 tag_ids 或 image_ids；无实际变更返回 VALIDATION_ERROR；ref 或 version 失效会返回对应的 REF 错误或 VERSION_CONFLICT。",
				"item（含 parent、child_count、children）、changed_fields、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":        propString(refDesc),
				"version":    propInt(versionDesc),
				"fields":     ledgerUpdateFieldsSchema(),
				"parent_ref": propString("上级台账的限时签名引用；与 clear_fields 中的 parent 二选一；不传则保持原上级。"),
				"clear_fields": map[string]any{
					"type": "array", "description": "要清空的可空字段；支持 subitem_no、remark、maker、reviewer（清空文本）与 parent（解除所属台账，变为顶层台账）。",
					"items": map[string]any{"type": "string", "enum": []any{"subitem_no", "remark", "maker", "reviewer", "parent"}},
				},
				"add_tags":    propStringArray("要新增的标签完整路径列表，最多 20 个；必须是已存在标签路径，不影响其他已有标签。"),
				"remove_tags": propStringArray("要移除的标签完整路径列表，最多 20 个；只移除列出的标签，不影响其他标签。"),
			}, "ref", "version"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"changed_fields": propStringArray("本次实际修改的字段"),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "item", "changed_fields", "summary"),
			handler: ledgerUpdateItem,
		},
		{
			Name: "ledger_create_tag", Title: "新增台账标签",
			Description: toolDescription(
				"新建一个台账标签节点，并返回其完整路径。",
				"仅当用户明确要求新增分类且 ledger_search_tags 未找到合适标签时使用；不要在新增或修改台账时自动创建标签。",
				"name 必填且同一上级下不能重名；parent_path 省略表示一级标签；全树最多 3 层；标签不保存图片；路径不明确时先用 ledger_search_tags 确认。",
				"tag（path、name、level、item_count、child_count、remark）、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"name":        propString("标签名称；必填，1–128 字，同一上级下不能重名。"),
				"parent_path": propString("上级标签完整路径；省略表示创建一级标签。"),
				"remark":      propString("备注，可空，最多 500 字。"),
			}, "name"),
			OutputSchema: outputObject(map[string]any{
				"tag":            ledgerTagSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "tag", "summary"),
			handler: ledgerCreateTag,
		},
		{
			Name: "ledger_add_item_image", Title: "为台账添加图片",
			Description: toolDescription(
				"向一条台账追加一张图片（每条台账最多 9 张）。",
				"用户明确要求给台账加图时使用；先通过 ledger_get_item 获取最新 ref 与 version；只追加单张图片，删除用 ledger_remove_item_image，排序用 ledger_reorder_item_images。",
				"data_base64 与 source_url 必须且只能提供一个；支持 JPEG、PNG、WebP 且不超过 10 MB，服务端统一重编码为 PNG 并按内容去重；source_url 仅允许 http/https，会拦截回环与内网地址；重复图片或超过数量上限会被拒绝；失败或版本冲突时不留下台账变更。",
				"item、image_ref（新图片的签名引用）、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":         propString(refDesc),
				"version":     propInt(versionDesc),
				"filename":    propString("原始文件名，可省略，最多 255 字。"),
				"mime_type":   propString("图片类型：image/jpeg、image/png 或 image/webp；省略时按内容识别。"),
				"data_base64": propString("图片内容的 Base64 编码，支持 data URL 前缀；与 source_url 二选一。"),
				"source_url":  propString("可下载的 http/https 图片地址；与 data_base64 二选一，服务端会拦截回环与内网地址。"),
			}, "ref", "version"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"image_ref":      propString("新追加图片的签名引用；后续删除或排序时原样传回。"),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "item", "image_ref", "summary"),
			handler: ledgerAddItemImage,
		},
		{
			Name: "ledger_remove_item_image", Title: "移除台账图片",
			Description: toolDescription(
				"按 image_ref 移除台账与一张图片的关联。",
				"用户要求删除台账中的某张图片时使用；先通过 ledger_get_item 获取最新 image_ref 与 version。",
				"只解除台账与图片的关联，不删除全局图片对象或其他台账的引用；只影响指定图片，其他字段、标签和图片保持不变；image_ref 必须属于当前台账，否则返回 REF_INVALID；版本冲突返回 VERSION_CONFLICT。",
				"item、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":       propString(refDesc),
				"version":   propInt(versionDesc),
				"image_ref": propString(imageRefDesc),
			}, "ref", "version", "image_ref"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerRemoveItemImage,
		},
		{
			Name: "ledger_reorder_item_images", Title: "调整台账图片顺序",
			Description: toolDescription(
				"按指定顺序重排一条台账的全部图片。",
				"用户要求调整台账图片展示顺序时使用；先通过 ledger_get_item 获取当前全部 image_refs 与 version。",
				"image_refs 必须包含当前全部图片，不重复、不遗漏，否则返回 IMAGE_SET_MISMATCH 及当前图片引用；不会增删图片，也不改动其他字段；顺序未变化返回 VALIDATION_ERROR。",
				"item、summary 与 suggested_next。",
			),
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":        propString(refDesc),
				"version":    propInt(versionDesc),
				"image_refs": propStringArray("按目标顺序排列的全部当前图片引用；必须不重复、不遗漏。"),
			}, "ref", "version", "image_refs"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray(suggestedNextDesc, map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerReorderItemImages,
		},
	}
}
