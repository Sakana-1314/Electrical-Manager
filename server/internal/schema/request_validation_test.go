package schema

// 对应原 Python 的 tests/test_schemas.py：请求体校验（图片去重、空串归一为 null、默认状态、
// 同一单据物资不重复、发生时间必须带时区、未知状态拒绝）。

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

const imageID = "01900000-0000-7000-8000-000000000001"

func purchaseMaterialPayload() map[string]any {
	return map[string]any{
		"material_code": "", "category": "", "name": "接触器", "model_spec": "CJX2-1810", "unit_name": "个",
		"planned_qty": "2", "usage": "设备检修", "image_ids": []any{imageID},
	}
}

func purchaseRecordPayload() map[string]any {
	return map[string]any{
		"plan_date": "2026-07-22", "material_code": "", "material_name": "接触器", "model_spec": "CJX2-1810",
		"unit_name": "个", "actual_demand_person": "张三", "purchase_responsible": "李四", "purchase_qty": "2",
		"usage": "设备检修", "image_ids": []any{imageID}, "status": "已申购", "version": 1,
	}
}

func operationUpdatePayload() map[string]any {
	return map[string]any{
		"version": 1, "operation_type": "INBOUND", "occurred_at": "2026-07-22T09:00:00+08:00", "source_type": "MANUAL",
		"lines": []any{map[string]any{"stock_material_id": 1, "quantity": "2"}},
	}
}

func with(base map[string]any, key string, value any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	out[key] = value
	return out
}

func decode(t *testing.T, payload map[string]any, dst any) []web.FieldError {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return web.DecodeJSONBody(raw, dst, []any{"body"})
}

func requireError(t *testing.T, errs []web.FieldError, message string) {
	t.Helper()
	for _, e := range errs {
		if strings.Contains(e.Msg, message) {
			return
		}
	}
	t.Fatalf("expected error containing %q, got %+v", message, errs)
}

func TestRequestModelsAcceptValidValues(t *testing.T) {
	stock := NewStockMaterialCreate()
	if errs := decode(t, map[string]any{"name": "接触器", "model_spec": "CJX2-1810", "unit_name": "个", "image_ids": []any{imageID}}, &stock); errs != nil {
		t.Fatalf("stock: %+v", errs)
	}
	material := NewPurchaseMaterialCreate()
	if errs := decode(t, purchaseMaterialPayload(), &material); errs != nil {
		t.Fatalf("purchase material: %+v", errs)
	}
	record := NewPurchaseRecordUpdate()
	if errs := decode(t, purchaseRecordPayload(), &record); errs != nil {
		t.Fatalf("purchase record: %+v", errs)
	}
	var operation OperationUpdate
	if errs := decode(t, operationUpdatePayload(), &operation); errs != nil {
		t.Fatalf("operation: %+v", errs)
	}

	if len(stock.ImageIDs) != 1 || len(material.ImageIDs) != 1 || record.ImageIDs == nil || len(*record.ImageIDs) != 1 {
		t.Fatal("image_ids not decoded")
	}
	if material.MaterialCode != nil || material.Category != nil || record.MaterialCode != nil {
		t.Fatal("空串应归一为 null")
	}
	if material.Status != "正常" {
		t.Fatalf("default status = %q", material.Status)
	}
	if operation.Lines[0].StockMaterialID != 1 || operation.OccurredAtTime.IsZero() {
		t.Fatalf("operation = %+v", operation)
	}
}

func TestRequestModelsRejectDuplicateImages(t *testing.T) {
	dup := []any{imageID, imageID}
	stock := NewStockMaterialCreate()
	requireError(t, decode(t, map[string]any{"name": "接触器", "model_spec": "CJX2-1810", "unit_name": "个", "image_ids": dup}, &stock), "image_ids contains duplicates")
	material := NewPurchaseMaterialCreate()
	requireError(t, decode(t, with(purchaseMaterialPayload(), "image_ids", dup), &material), "image_ids contains duplicates")
	record := NewPurchaseRecordUpdate()
	requireError(t, decode(t, with(purchaseRecordPayload(), "image_ids", dup), &record), "image_ids contains duplicates")
}

func TestOperationUpdateRejectsDuplicateMaterials(t *testing.T) {
	var operation OperationUpdate
	lines := []any{map[string]any{"stock_material_id": 1, "quantity": "2"}, map[string]any{"stock_material_id": 1, "quantity": "3"}}
	requireError(t, decode(t, with(operationUpdatePayload(), "lines", lines), &operation), "one operation may only contain a material once")
}

func TestOperationUpdateRequiresTimezone(t *testing.T) {
	var operation OperationUpdate
	requireError(t, decode(t, with(operationUpdatePayload(), "occurred_at", "2026-07-22T09:00:00"), &operation), "occurred_at must include a timezone")
}

func TestHuaXingInventoryExportRequestValidatesIDs(t *testing.T) {
	var req HuaXingInventoryExportRequest
	if errs := decode(t, map[string]any{"ids": []any{3, 1}}, &req); errs != nil {
		t.Fatalf("valid request: %+v", errs)
	}
	if len(req.IDs) != 2 || req.IDs[0] != 3 || req.IDs[1] != 1 {
		t.Fatalf("ids = %#v", req.IDs)
	}
	var duplicate HuaXingInventoryExportRequest
	requireError(t, decode(t, map[string]any{"ids": []any{1, 1}}, &duplicate), "ids must be unique")
	var empty HuaXingInventoryExportRequest
	if errs := decode(t, map[string]any{"ids": []any{}}, &empty); len(errs) == 0 {
		t.Fatal("empty ids should be rejected")
	}
}

func TestPurchaseMaterialRejectsUnknownStatus(t *testing.T) {
	material := NewPurchaseMaterialCreate()
	if errs := decode(t, with(purchaseMaterialPayload(), "status", "已取消"), &material); len(errs) == 0 {
		t.Fatal("unknown status should be rejected")
	}
}

func TestBatchUpdatePurchasePlansQuantityAndMaterialCode(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{"materials": []any{map[string]any{"id": 1, "version": 1}}}
	}
	var req BatchUpdatePurchasePlansRequest
	if errs := decode(t, with(with(base(), "planned_qty", "12.5"), "material_code", nil), &req); errs != nil {
		t.Fatalf("valid batch update: %+v", errs)
	}
	if !req.PlannedQty.Present() || req.PlannedQty.V.String() != "12.5" || !req.MaterialCode.Set || !req.MaterialCode.Null {
		t.Fatalf("decoded = %+v", req)
	}

	// 空字符串同样视为清空物料编码
	req = BatchUpdatePurchasePlansRequest{}
	if errs := decode(t, with(base(), "material_code", ""), &req); errs != nil {
		t.Fatalf("empty material_code should be accepted: %+v", errs)
	}
	if !req.MaterialCode.Set || req.MaterialCode.Null || req.MaterialCode.V != "" {
		t.Fatalf("material_code = %+v", req.MaterialCode)
	}

	req = BatchUpdatePurchasePlansRequest{}
	requireError(t, decode(t, with(base(), "material_code", "E011-00237"), &req), "material_code can only be cleared")

	req = BatchUpdatePurchasePlansRequest{}
	requireError(t, decode(t, with(base(), "planned_qty", 0), &req), "greater than 0")

	req = BatchUpdatePurchasePlansRequest{}
	requireError(t, decode(t, with(base(), "planned_qty", "1.25"), &req), "no more than 1 decimal place")

	req = BatchUpdatePurchasePlansRequest{}
	requireError(t, decode(t, with(base(), "planned_qty", nil), &req), "planned_qty cannot be null")
}

func TestWorkTaskProgressRangeAndIntegerOverflow(t *testing.T) {
	create := NewWorkTaskCreate()
	requireError(t, decode(t, map[string]any{"name": "巡检", "progress": 101}, &create), "less than or equal to 100")
	create = NewWorkTaskCreate()
	requireError(t, decode(t, map[string]any{"name": "巡检", "progress": "12345678901234567890"}, &create), "unable to parse string as an integer")

	update := WorkTaskUpdate{}
	requireError(t, decode(t, map[string]any{"progress": 101, "version": 1}, &update), "less than or equal to 100")
	update = WorkTaskUpdate{}
	requireError(t, decode(t, map[string]any{"progress": "12345678901234567890", "version": 1}, &update), "unable to parse string as an integer")
}

func TestLedgerItemQuantityRejectsInt32Overflow(t *testing.T) {
	payload := map[string]any{
		"name": "抽屉柜", "model_spec": "MNS-400", "unit_name": "台", "usage": "配电室", "quantity": 3000000000,
	}
	create := NewLedgerItemCreate()
	requireError(t, decode(t, payload, &create), "less than or equal to 2147483647")

	update := LedgerItemUpdate{}
	requireError(t, decode(t, map[string]any{"quantity": 3000000000, "version": 1}, &update), "less than or equal to 2147483647")
}
