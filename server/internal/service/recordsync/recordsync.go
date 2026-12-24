// Package recordsync 对应原 services/purchase_record_sync_service.py：申购记录同步（外部物资平台数据回写）。
//
// 只暴露「待同步目标列表」与「按追溯号 / 整单回写」几个窄操作，不允许任意 SQL。语义：文本字段仅当空才填、
// 日期仅当 NULL 才填、状态由平台数据推导并可双向更新，且只在实际变更时自增 version（updated_at 同步更新）；
// 例外：purchase_responsible（实际需求人）由平台“申购人”非空覆盖已有值。
package recordsync

import (
	"sort"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/purchaserequest"
)

// syncableStatuses 是外部平台同步可写回的状态集合。状态由平台报表推导，脚本侧是权威来源，
// 因此允许双向变更：平台补充/撤销入库时间或修正采购数据后，已入库可以退回部分入库、已采购。
// 本地状态（已取消、已领用等）不在集合内，同步不会覆盖。
var syncableStatuses = map[string]bool{
	"已申购": true, "已采购": true, "部分入库": true, "已入库": true,
}

// canSyncStatus 判断是否允许把当前状态改成目标状态：两端都必须是平台同步状态。
func canSyncStatus(current, target string) bool {
	return syncableStatuses[current] && syncableStatuses[target]
}

var syncFields = map[string]bool{
	"salesperson": true, "purchase_responsible": true, "contract_no": true, "vessel_no": true, "consolidation_port": true,
	"consolidation_date": true, "sailing_date": true, "contract_sign_date": true, "unit_price": true, "status": true,
}

// syncFieldConditions 各同步字段「待补全」的条件（按 Python 字典顺序）。
var syncFieldConditions = []struct {
	key  string
	cond string
}{
	{"salesperson", "(l.salesperson IS NULL OR TRIM(l.salesperson) = '')"},
	{"contract_no", "(r.contract_no IS NULL OR TRIM(r.contract_no) = '')"},
	{"vessel_no", "(l.vessel_no IS NULL OR TRIM(l.vessel_no) = '')"},
	{"consolidation_date", "r.consolidation_date IS NULL"},
	{"consolidation_port", "(r.consolidation_port IS NULL OR TRIM(r.consolidation_port) = '')"},
	{"sailing_date", "r.sailing_date IS NULL"},
	{"contract_sign_date", "l.contract_sign_date IS NULL"},
	{"unit_price", "l.unit_price IS NULL"},
}

func pyStrip(v string) string { return strings.TrimFunc(v, common.PyIsSpace) }

func isBlank(v *string) bool { return v == nil || pyStrip(*v) == "" }

// resolveActiveFields 把逗号分隔的 fields 参数解析成白名单子集；空 / nil 表示全部字段（返回 nil）。
func resolveActiveFields(fields *string) (map[string]bool, error) {
	if fields == nil || *fields == "" {
		return nil, nil
	}
	parsed := map[string]bool{}
	for _, part := range strings.Split(*fields, ",") {
		if p := pyStrip(part); p != "" {
			parsed[p] = true
		}
	}
	unknown := []string{}
	for k := range parsed {
		if !syncFields[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, apperr.New("VALIDATION_ERROR", "未知同步字段: "+strings.Join(unknown, ", ")).WithStatus(422)
	}
	return parsed, nil
}

// resolveOrderNoCutoff 校验并归一化申购单号区间端点；空值表示该侧不限。
func resolveOrderNoCutoff(value *string, label string) (*string, error) {
	if value == nil || *value == "" {
		return nil, nil
	}
	cutoff := pyStrip(*value)
	if len([]rune(cutoff)) > 128 {
		return nil, apperr.New("VALIDATION_ERROR", label+"过长").WithStatus(422)
	}
	return &cutoff, nil
}

// targetConditions 构造「存在待补全同步字段或未完成状态」的 OR 条件（无字段时返回空串）。
func targetConditions(active map[string]bool) string {
	parts := []string{}
	for _, c := range syncFieldConditions {
		if active == nil || active[c.key] {
			parts = append(parts, c.cond)
		}
	}
	if active == nil || active["status"] {
		parts = append(parts, "l.status IN ('已申购', '已采购', '部分入库', '已入库')")
	}
	if len(parts) == 0 {
		return ""
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

const syncFrom = " FROM purchase_request_line l JOIN purchase_request r ON r.id = l.purchase_request_id"

// TargetQuery 是同步目标列表的参数。
type TargetQuery struct {
	Limit              int64
	Cursor             int64
	Fields             *string
	MinPurchaseOrderNo *string
	MaxPurchaseOrderNo *string
}

func baseWhere(s *db.Session, q TargetQuery, orderGroup bool) (*common.Where, error) {
	active, err := resolveActiveFields(q.Fields)
	if err != nil {
		return nil, err
	}
	minCut, err := resolveOrderNoCutoff(q.MinPurchaseOrderNo, "申购单号起始值")
	if err != nil {
		return nil, err
	}
	maxCut, err := resolveOrderNoCutoff(q.MaxPurchaseOrderNo, "申购单号上限值")
	if err != nil {
		return nil, err
	}
	w := &common.Where{}
	w.Add("l.trace_no IS NOT NULL")
	w.Add("TRIM(l.trace_no) != ?", "")
	orderExpr := "TRIM(r.purchase_order_no)"
	if orderGroup {
		orderExpr = "COALESCE(TRIM(r.purchase_order_no), '')"
		w.Add(orderExpr+" != ?", "")
	}
	w.Add(targetConditions(active))
	if minCut != nil {
		w.Add(orderExpr+" >= ?", *minCut)
	}
	if maxCut != nil {
		w.Add(orderExpr+" < ?", *maxCut)
	}
	if err := w.Scope(s, "l."); err != nil {
		return nil, err
	}
	if err := w.Scope(s, "r."); err != nil {
		return nil, err
	}
	return w, nil
}

// groupCursorHaving 生成分组翻页游标条件：按分组聚合后的 MAX(l.id) 翻页。
// 游标不能当行级条件过滤明细行，否则同一申购单 / 追溯号可能被拆到多页重复返回。
func groupCursorHaving(q TargetQuery) (string, []any) {
	if q.Cursor == 0 {
		return "", nil
	}
	return " HAVING MAX(l.id) < ?", []any{q.Cursor}
}

// ListSyncTargets 对应 list_sync_targets：按追溯号分组的待同步目标。
func ListSyncTargets(s *db.Session, q TargetQuery) (schema.PurchaseRecordSyncTargetsRead, error) {
	w, err := baseWhere(s, q, false)
	if err != nil {
		return schema.PurchaseRecordSyncTargetsRead{}, err
	}
	type row struct {
		TraceNo     string `db:"trace_no"`
		TargetCount int64  `db:"target_count"`
		CursorID    int64  `db:"cursor_id"`
	}
	var rows []row
	having, hargs := groupCursorHaving(q)
	args := append([]any{}, w.Args...)
	args = append(args, hargs...)
	args = append(args, q.Limit+1)
	if err := s.Select(&rows, "SELECT l.trace_no AS trace_no, COUNT(*) AS target_count, MAX(l.id) AS cursor_id"+syncFrom+w.SQL()+
		" GROUP BY l.trace_no"+having+" ORDER BY MAX(l.id) DESC, l.trace_no LIMIT ?", args...); err != nil {
		return schema.PurchaseRecordSyncTargetsRead{}, err
	}
	hasMore := int64(len(rows)) > q.Limit
	if hasMore {
		rows = rows[:q.Limit]
	}
	items := make([]schema.PurchaseRecordSyncTargetRead, len(rows))
	for i, r := range rows {
		items[i] = schema.PurchaseRecordSyncTargetRead{TraceNo: r.TraceNo, TargetCount: r.TargetCount, CursorID: r.CursorID}
	}
	var next int64
	if len(items) > 0 {
		next = items[len(items)-1].CursorID
	}
	return schema.PurchaseRecordSyncTargetsRead{Items: items, HasMore: hasMore, NextCursor: next}, nil
}

// ListSyncOrderTargets 对应 list_sync_order_targets：按申购单号分组，每组附带该单下全部待同步追溯号（去重保序）。
func ListSyncOrderTargets(s *db.Session, q TargetQuery) (schema.PurchaseRecordSyncOrderTargetsRead, error) {
	w, err := baseWhere(s, q, true)
	if err != nil {
		return schema.PurchaseRecordSyncOrderTargetsRead{}, err
	}
	type group struct {
		OrderNo  *string `db:"purchase_order_no"`
		CursorID int64   `db:"cursor_id"`
	}
	var groups []group
	having, hargs := groupCursorHaving(q)
	args := append([]any{}, w.Args...)
	args = append(args, hargs...)
	args = append(args, q.Limit+1)
	if err := s.Select(&groups, "SELECT r.purchase_order_no AS purchase_order_no, MAX(l.id) AS cursor_id"+syncFrom+w.SQL()+
		" GROUP BY r.purchase_order_no"+having+" ORDER BY MAX(l.id) DESC, r.purchase_order_no LIMIT ?", args...); err != nil {
		return schema.PurchaseRecordSyncOrderTargetsRead{}, err
	}
	hasMore := int64(len(groups)) > q.Limit
	if hasMore {
		groups = groups[:q.Limit]
	}
	out := schema.PurchaseRecordSyncOrderTargetsRead{Items: []schema.PurchaseRecordSyncOrderTargetRead{}}
	if len(groups) == 0 {
		out.HasMore = hasMore
		return out, nil
	}
	orderNos := make([]any, 0, len(groups))
	traces := map[string][]string{}
	for _, g := range groups {
		key := derefStr(g.OrderNo)
		orderNos = append(orderNos, key)
		traces[key] = []string{}
	}
	type detail struct {
		OrderNo *string `db:"purchase_order_no"`
		TraceNo *string `db:"trace_no"`
	}
	var details []detail
	dargs := append(append([]any{}, w.Args...), orderNos...)
	if err := s.Select(&details, "SELECT r.purchase_order_no AS purchase_order_no, l.trace_no AS trace_no"+syncFrom+w.SQL()+
		" AND r.purchase_order_no IN ("+common.Placeholders(len(orderNos))+") ORDER BY r.purchase_order_no, l.id", dargs...); err != nil {
		return out, err
	}
	for _, d := range details {
		key := derefStr(d.OrderNo)
		trace := pyStrip(derefStr(d.TraceNo))
		if trace == "" || contains(traces[key], trace) {
			continue
		}
		traces[key] = append(traces[key], trace)
	}
	for _, g := range groups {
		key := derefStr(g.OrderNo)
		out.Items = append(out.Items, schema.PurchaseRecordSyncOrderTargetRead{PurchaseOrderNo: key, TraceNos: traces[key], CursorID: g.CursorID})
	}
	out.HasMore = hasMore
	if len(out.Items) > 0 {
		out.NextCursor = out.Items[len(out.Items)-1].CursorID
	}
	return out, nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func contains(items []string, s string) bool {
	for _, it := range items {
		if it == s {
			return true
		}
	}
	return false
}

// applyMutation 按同步规则把 data 落到 request / line，返回 (affected_headers, affected_lines)。
// 行级变更也会推进所属单头 version（但不增加 affected_headers 计数），使旧编辑表单必然版本冲突。
func applyMutation(s *db.Session, data schema.PurchaseRecordSyncTraceUpdate, requests map[int64]*model.PurchaseRequest, lines []*model.PurchaseRequestLine) (int64, int64, error) {
	var headers, linesChanged int64
	touched := map[int64]bool{}
	headerChanged := map[int64]bool{}
	lineChangedRequests := map[int64]bool{}
	for _, line := range lines {
		req := requests[line.PurchaseRequestID]
		if req == nil {
			continue
		}
		if !touched[req.ID] {
			touched[req.ID] = true
			changed := false
			for _, f := range []struct {
				value  *string
				target **string
			}{
				{data.ContractNo, &req.ContractNo},
				{data.ConsolidationPort, &req.ConsolidationPort},
			} {
				if f.value == nil || isBlank(f.value) || !isBlank(*f.target) {
					continue
				}
				v := pyStrip(*f.value)
				*f.target = &v
				changed = true
			}
			if data.ConsolidationDate != nil && req.ConsolidationDate == nil {
				v := *data.ConsolidationDate
				req.ConsolidationDate = &v
				changed = true
			}
			if data.SailingDate != nil && req.SailingDate == nil {
				v := *data.SailingDate
				req.SailingDate = &v
				changed = true
			}
			if changed {
				req.Version++
				headers++
				headerChanged[req.ID] = true
				if err := purchaserequest.SaveRequest(s, req); err != nil {
					return 0, 0, err
				}
			}
		}
		changed := false
		if data.Salesperson != nil && !isBlank(data.Salesperson) && isBlank(line.Salesperson) {
			v := pyStrip(*data.Salesperson)
			line.Salesperson = &v
			changed = true
		}
		// 平台“申购人”对应页面上的“实际需求人”：实际需求人由计划转入时已有值，因此非空时覆盖，
		// 与其它只补空的文本字段不同；不修改提报员工（actual_demand_person_snapshot）。
		if data.PurchaseResponsible != nil && !isBlank(data.PurchaseResponsible) {
			v := pyStrip(*data.PurchaseResponsible)
			if line.PurchaseResponsibleSnapshot != v {
				line.PurchaseResponsibleSnapshot = v
				changed = true
			}
		}
		// 船名在平台报表里是按追溯号给的（同一申购单可能有多条船），因此写到物资级明细行；
		// 只补空值，人工填写过的船号不会被平台覆盖。
		if data.VesselNo != nil && !isBlank(data.VesselNo) && isBlank(line.VesselNo) {
			v := pyStrip(*data.VesselNo)
			line.VesselNo = &v
			changed = true
		}
		// 合同签订日期是物资级字段（行级），同样只补空值，不覆盖人工填写。
		if data.ContractSignDate != nil && line.ContractSignDate == nil {
			v := *data.ContractSignDate
			line.ContractSignDate = &v
			changed = true
		}
		// 采购单价同为物资级字段（行级）：只补空值，人工填写过的价格不会被平台覆盖。
		if data.UnitPrice != nil && line.UnitPrice == nil {
			v := *data.UnitPrice
			line.UnitPrice = &v
			changed = true
		}
		if data.Status != nil && !isBlank(data.Status) {
			target := pyStrip(*data.Status)
			if line.Status != target && canSyncStatus(line.Status, target) {
				line.Status = target
				changed = true
			}
		}
		if changed {
			line.Version++
			linesChanged++
			lineChangedRequests[line.PurchaseRequestID] = true
			if err := purchaserequest.SaveLine(s, line); err != nil {
				return 0, 0, err
			}
		}
	}
	for reqID := range lineChangedRequests {
		if headerChanged[reqID] {
			continue
		}
		req := requests[reqID]
		if req == nil {
			continue
		}
		req.Version++
		if err := purchaserequest.SaveRequest(s, req); err != nil {
			return 0, 0, err
		}
	}
	return headers, linesChanged, nil
}

// scopeSuffix 返回项目过滤后缀（系统上下文返回空串，跨项目按申购单号 / 追溯号回写）。
func scopeSuffix(s *db.Session, alias string) (string, []any, error) {
	cond, args, err := s.ScopeFilter(alias)
	if err != nil {
		return "", nil, err
	}
	if cond == "1=1" {
		return "", nil, nil
	}
	return " AND " + cond, args, nil
}

func lockRequests(s *db.Session, ids []int64) (map[int64]*model.PurchaseRequest, error) {
	out := map[int64]*model.PurchaseRequest{}
	if len(ids) == 0 {
		return out, nil
	}
	cond, sargs, err := scopeSuffix(s, "")
	if err != nil {
		return nil, err
	}
	var rows []model.PurchaseRequest
	if err := s.SelectIn(&rows, "SELECT "+model.ColsPurchaseRequest+" FROM purchase_request WHERE id IN (?)"+cond+" ORDER BY id FOR UPDATE", append([]any{ids}, sargs...)...); err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].ID] = &rows[i]
	}
	return out, nil
}

func linePtrs(rows []model.PurchaseRequestLine) []*model.PurchaseRequestLine {
	out := make([]*model.PurchaseRequestLine, len(rows))
	for i := range rows {
		out[i] = &rows[i]
	}
	return out
}

func requestIDs(lines []*model.PurchaseRequestLine) []int64 {
	seen := map[int64]bool{}
	ids := []int64{}
	for _, l := range lines {
		if !seen[l.PurchaseRequestID] {
			seen[l.PurchaseRequestID] = true
			ids = append(ids, l.PurchaseRequestID)
		}
	}
	return ids
}

// ApplyTraceSync 对应 apply_trace_sync：按追溯号回写；未带项目时跨全部项目按追溯号回写。
func ApplyTraceSync(s *db.Session, traceNo string, data schema.PurchaseRecordSyncTraceUpdate) (schema.PurchaseRecordSyncResultRead, error) {
	trace := pyStrip(traceNo)
	if trace == "" {
		return schema.PurchaseRecordSyncResultRead{}, apperr.New("VALIDATION_ERROR", "追溯号不能为空").WithStatus(422)
	}
	cond, sargs, err := scopeSuffix(s, "")
	if err != nil {
		return schema.PurchaseRecordSyncResultRead{}, err
	}
	var rows []model.PurchaseRequestLine
	if err := s.Select(&rows, "SELECT "+model.ColsPurchaseRequestLine+" FROM purchase_request_line WHERE trace_no = ?"+cond+" ORDER BY id FOR UPDATE", append([]any{trace}, sargs...)...); err != nil {
		return schema.PurchaseRecordSyncResultRead{}, err
	}
	if len(rows) == 0 {
		return schema.PurchaseRecordSyncResultRead{}, apperr.NotFound("该追溯号的申购记录")
	}
	lines := linePtrs(rows)
	requests, err := lockRequests(s, requestIDs(lines))
	if err != nil {
		return schema.PurchaseRecordSyncResultRead{}, err
	}
	headers, changed, err := applyMutation(s, data, requests, lines)
	if err != nil {
		return schema.PurchaseRecordSyncResultRead{}, err
	}
	if headers > 0 || changed > 0 {
		common.BumpPurchaseOptions(s)
	}
	return schema.PurchaseRecordSyncResultRead{AffectedHeaders: headers, AffectedLines: changed}, nil
}

// ApplyOrderSync 对应 apply_order_sync：整单批量回写；某追溯号在该申购单下不存在时只计入 not_found。
// 未带项目时跨全部项目按申购单号 + 追溯号匹配（脚本不再要求选择项目）。
func ApplyOrderSync(s *db.Session, purchaseOrderNo string, data schema.PurchaseRecordSyncOrderApply) (schema.PurchaseRecordSyncOrderApplyRead, error) {
	var out schema.PurchaseRecordSyncOrderApplyRead
	po := pyStrip(purchaseOrderNo)
	if po == "" {
		return out, apperr.New("VALIDATION_ERROR", "申购单号不能为空").WithStatus(422)
	}
	// 统一加锁顺序：先锁记录行，再锁单头（与 ApplyTraceSync / 删除 / 退回 / 批量编辑一致）。
	reqCond, reqScopeArgs, err := scopeSuffix(s, "")
	if err != nil {
		return out, err
	}
	lineCond, lineScopeArgs, err := scopeSuffix(s, "")
	if err != nil {
		return out, err
	}
	lineArgs := append([]any{po}, reqScopeArgs...)
	lineArgs = append(lineArgs, lineScopeArgs...)
	var lineRows []model.PurchaseRequestLine
	if err := s.Select(&lineRows,
		"SELECT "+model.ColsPurchaseRequestLine+" FROM purchase_request_line WHERE purchase_request_id IN "+
			"(SELECT id FROM purchase_request WHERE COALESCE(TRIM(purchase_order_no), '') = ?"+reqCond+")"+lineCond+
			" ORDER BY id FOR UPDATE", lineArgs...); err != nil {
		return out, err
	}
	if len(lineRows) == 0 {
		return out, apperr.NotFound("该申购单的申购记录")
	}
	lines := linePtrs(lineRows)
	requests, err := lockRequests(s, requestIDs(lines))
	if err != nil {
		return out, err
	}
	for _, item := range data.Items {
		trace := pyStrip(item.TraceNo)
		matched := []*model.PurchaseRequestLine{}
		for _, l := range lines {
			if pyStrip(derefStr(l.TraceNo)) == trace {
				matched = append(matched, l)
			}
		}
		if len(matched) == 0 {
			out.NotFound++
			continue
		}
		out.Applied++
		h, c, err := applyMutation(s, item.Update(), requests, matched)
		if err != nil {
			return out, err
		}
		out.AffectedHeaders += h
		out.AffectedLines += c
	}
	if out.AffectedHeaders > 0 || out.AffectedLines > 0 {
		common.BumpPurchaseOptions(s)
	}
	return out, nil
}
