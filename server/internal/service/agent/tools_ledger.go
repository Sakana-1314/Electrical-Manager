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
		"available_actions": ledgerItemActions(r, caller),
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
	Query    *string  `json:"query" v:"max=255"`
	TagPaths []string `json:"tag_paths" v:"max=20"`
	Limit    int64    `json:"limit" v:"ge=1,max=50"`
	Cursor   string   `json:"cursor" v:"max=128"`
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
	ClearFields []string            `json:"clear_fields" v:"max=8"`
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
		"image_ref":     propString("图片签名引用（删除 / 排序时原样传回，不要修改）"),
		"original_name": propString("原始文件名"),
		"mime_type":     propString("图片类型（服务端统一转为 image/png）"),
		"size_bytes":    propInt("图片字节数"),
		"width":         propInt("宽度"),
		"height":        propInt("高度"),
	}, "image_ref", "original_name", "mime_type")
}

func compactLedgerItemSchema() map[string]any {
	return jsonSchemaObject(map[string]any{
		"ref":               propString("台账记录的限时签名引用（原样传回，不要修改）"),
		"version":           propInt("乐观锁版本号（修改 / 图片操作时使用）"),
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
	props["created_at"] = propString("创建时间")
	return outputObject(props, "ref", "version", "name", "model_spec", "quantity", "unit_name", "tags", "image_count", "images", "available_actions")
}

func ledgerUpdateFieldsSchema() map[string]any {
	out := jsonSchemaObject(map[string]any{
		"name":       propString("名称（非空）"),
		"model_spec": propString("型号（非空）"),
		"subitem_no": propString("子项号（非空；清空请用 clear_fields）"),
		"quantity":   map[string]any{"type": "integer", "description": "数量（≥0）", "minimum": 0},
		"unit_name":  propString("单位（非空）"),
		"usage":      propString("用途（非空）"),
		"remark":     propString("备注（非空；清空请用 clear_fields）"),
		"maker":      propString("制作人（非空；清空请用 clear_fields）"),
		"reviewer":   propString("审核人（非空；清空请用 clear_fields）"),
	})
	out["description"] = "只放要修改的字段；未放入的字段保持原值"
	return out
}

func ledgerTools() []*Tool {
	return []*Tool{
		{
			Name: "ledger_get_workbench", Title: "台账工作台概览",
			Description: "台账工具的推荐入口：返回当前用户与是否可写、台账/标签总数、顶层标签概况、最近台账精简列表和下一步建议。" +
				"台账为全局数据，不依赖申购项目上下文；回答“台账里有什么”“最近新增了什么”前先调用本工具。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(map[string]any{}),
			OutputSchema: outputObject(map[string]any{
				"context":        map[string]any{"type": "object", "description": "当前用户、可写权限与全局数据说明"},
				"summary":        propString("台账概况摘要"),
				"counts":         map[string]any{"type": "object", "description": "台账与标签总数"},
				"top_tags":       propArray("顶层标签概况", ledgerTagSchema()),
				"recent_items":   propArray("最近台账精简列表", compactLedgerItemSchema()),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "context", "summary", "counts", "top_tags", "recent_items", "suggested_next"),
			handler: ledgerGetWorkbench,
		},
		{
			Name: "ledger_search_tags", Title: "查询台账标签",
			Description: "按关键字、上级路径或层级查找台账标签，返回标签的完整路径（如“配电柜 / 低压柜 / 抽屉柜”）、直接关联台账数和子标签数。" +
				"标签只用路径作为业务标识，不返回内部 id；新增或修改台账前可用本工具确认标签路径。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(map[string]any{
				"query":       propString("按标签名称、完整路径或备注模糊查找"),
				"parent_path": propString("上级标签路径，只返回该节点及其子孙"),
				"level":       map[string]any{"type": "integer", "description": "只查指定层级（1-3）", "minimum": 1, "maximum": 3},
				"limit":       map[string]any{"type": "integer", "description": "最多返回条数，缺省 30，上限 100", "minimum": 1, "maximum": 100},
			}),
			OutputSchema: outputObject(map[string]any{
				"items":          propArray("标签列表", ledgerTagSchema()),
				"total":          propInt("匹配总数"),
				"has_more":       propBool("是否还有未返回的标签"),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "items", "total", "has_more", "summary"),
			handler: ledgerSearchTags,
		},
		{
			Name: "ledger_search_items", Title: "查询台账记录",
			Description: "按关键字（名称、型号、子项号、用途、备注、制作人、审核人）和标签路径（多个标签取任一，自动包含子标签）查询台账记录。" +
				"返回不含内部 id 的精简列表，条目带 ref、version、图片数量与标签完整路径；后续查看或修改请原样传回 ref。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: jsonSchemaObject(paginationProps(map[string]any{
				"query":     propString("台账名称、型号、子项号、用途、备注、制作人或审核人模糊查找（可用 | 分隔多个词）"),
				"tag_paths": propStringArray("标签完整路径列表；多个标签命中任一，自动包含子标签"),
			})),
			OutputSchema: outputObject(map[string]any{
				"summary":        propString("结果摘要"),
				"items":          propArray("台账精简列表", compactLedgerItemSchema()),
				"total":          propInt("总条数"),
				"limit":          propInt("本次返回上限"),
				"has_more":       propBool("是否还有下一页"),
				"next_cursor":    propString("下一页游标"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "summary", "items", "total", "has_more"),
			handler: ledgerSearchItems,
		},
		{
			Name: "ledger_get_item", Title: "查看台账详情",
			Description: "查看一条台账的完整内容、标签完整路径、制作人/审核人、图片元数据（用 image_ref 操作图片，不暴露文件 id）与最新 version。" +
				"传 ref（查询结果中的签名引用，原样传回）精确查看，或传 query 模糊查找；多条匹配返回 ITEM_AMBIGUOUS 与候选。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:read",
			ReadOnly: true, Idempotent: true,
			InputSchema: anyOfRequired(map[string]any{
				"ref":   propString("台账记录的限时签名引用（与 query 二选一）"),
				"query": propString("按名称、型号、子项号、制作人、审核人等模糊查找（与 ref 二选一）"),
			}, "ref", "query"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerGetItem,
		},
		{
			Name: "ledger_create_item", Title: "新增台账记录",
			Description: "仅当用户明确要求新增台账时调用。必填 name、model_spec、unit_name、usage；数量默认 0。" +
				"制作人、审核人可留空；制作人省略时默认当前用户姓名。标签用已有路径传入，不会自动创建标签；图片需创建后用 ledger_add_item_image 追加。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"name":       propString("名称（必须）"),
				"model_spec": propString("型号（必须）"),
				"subitem_no": propString("子项号，可留空"),
				"quantity":   map[string]any{"type": "integer", "description": "数量，缺省 0", "minimum": 0},
				"unit_name":  propString("单位（必须）"),
				"usage":      propString("用途（必须）"),
				"remark":     propString("备注，可留空"),
				"maker":      propString("制作人姓名；省略时默认当前用户姓名，传空字符串可留空"),
				"reviewer":   propString("审核人姓名，可留空"),
				"tag_paths":  propStringArray("标签完整路径列表（最多 20 个，必须已存在）"),
			}, "name", "model_spec", "unit_name", "usage"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerCreateItem,
		},
		{
			Name: "ledger_update_item", Title: "局部修改台账记录",
			Description: "只修改用户指定的内容，未传入的字段保持原值，不会清空其他字段、标签或图片。传 ref 与最新 version：" +
				"fields 只放要改的标量字段；清空可空文本必须用 clear_fields；标签用 add_tags / remove_tags 按路径增删，不要整表替换。" +
				"图片请用专门的图片工具操作。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":     propString("台账记录的限时签名引用"),
				"version": propInt("最新乐观锁版本号"),
				"fields":  ledgerUpdateFieldsSchema(),
				"clear_fields": map[string]any{
					"type": "array", "description": "要清空的可空文本字段，仅支持 subitem_no / remark / maker / reviewer",
					"items": map[string]any{"type": "string", "enum": []any{"subitem_no", "remark", "maker", "reviewer"}},
				},
				"add_tags":    propStringArray("要新增的标签完整路径列表（不替换已有标签）"),
				"remove_tags": propStringArray("要移除的标签完整路径列表（不替换其他标签）"),
			}, "ref", "version"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"changed_fields": propStringArray("本次实际修改的字段"),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "changed_fields", "summary"),
			handler: ledgerUpdateItem,
		},
		{
			Name: "ledger_create_tag", Title: "新增台账标签",
			Description: "仅当用户明确要求新增分类时使用。创建标签节点（最多 3 层），可指定上级路径和备注；标签不保存图片。" +
				"同一上级下不能重名；只传唯一匹配的名称不够确定时请先 ledger_search_tags 查清路径。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"name":        propString("标签名称（必须）"),
				"parent_path": propString("上级标签完整路径；省略表示一级标签"),
				"remark":      propString("备注，可留空"),
			}, "name"),
			OutputSchema: outputObject(map[string]any{
				"tag":            ledgerTagSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "tag", "summary"),
			handler: ledgerCreateTag,
		},
		{
			Name: "ledger_add_item_image", Title: "为台账添加图片",
			Description: "向一条台账追加一张图片（最多 9 张）。需要 ref 与最新 version；data_base64 或 source_url 二选一。" +
				"图片会按现有规则校验类型/大小并重编码为 PNG，按摘要去重；失败或版本冲突时不会留下台账变更。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":         propString("台账记录的限时签名引用"),
				"version":     propInt("最新乐观锁版本号"),
				"filename":    propString("原始文件名，可省略"),
				"mime_type":   propString("图片类型（image/jpeg、image/png、image/webp）；省略时按内容识别"),
				"data_base64": propString("图片内容的 Base64 编码（支持 data URL 前缀）；与 source_url 二选一"),
				"source_url":  propString("可下载的 http/https 图片地址；与 data_base64 二选一，服务端会做安全校验"),
			}, "ref", "version"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"image_ref":      propString("新追加图片的签名引用"),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "image_ref", "summary"),
			handler: ledgerAddItemImage,
		},
		{
			Name: "ledger_remove_item_image", Title: "移除台账图片",
			Description: "按 image_ref 移除台账与一张图片的关联（不删除全局图片对象）。需要 ref 与最新 version；" +
				"只影响指定图片，不改动台账其他字段、标签或其他图片。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":       propString("台账记录的限时签名引用"),
				"version":   propInt("最新乐观锁版本号"),
				"image_ref": propString("要移除图片的 image_ref（来自台账详情，原样传回）"),
			}, "ref", "version", "image_ref"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerRemoveItemImage,
		},
		{
			Name: "ledger_reorder_item_images", Title: "调整台账图片顺序",
			Description: "按完整顺序重排一条台账的图片。需要 ref、最新 version 和当前全部图片的 image_refs（不重不漏）；" +
				"集合不一致会拒绝并返回当前图片引用，不会增删图片，也不会改动其他字段。",
			Module: moduleLedger, ModuleKey: moduleLedgerKey, PermissionKey: "ledger:write",
			InputSchema: jsonSchemaObject(map[string]any{
				"ref":        propString("台账记录的限时签名引用"),
				"version":    propInt("最新乐观锁版本号"),
				"image_refs": propStringArray("按目标顺序排列的全部当前图片 image_ref（不重复、不遗漏）"),
			}, "ref", "version", "image_refs"),
			OutputSchema: outputObject(map[string]any{
				"item":           detailLedgerItemSchema(),
				"summary":        propString("结果摘要"),
				"suggested_next": propArray("推荐的下一步工具调用", map[string]any{"type": "object"}),
			}, "item", "summary"),
			handler: ledgerReorderItemImages,
		},
	}
}
