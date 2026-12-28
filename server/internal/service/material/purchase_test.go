package material

//
// 需要一个已按 init.sql 建好表的 PostgreSQL 库：默认连 tools/run_contract_tests.sh 用过的 em_go_test，
// 可用 GO_TEST_DATABASE_URL 覆盖；连不上时跳过。

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
)

const testProjectID = 1
const secondTestProjectID = 2

func openTestDB(t *testing.T) {
	t.Helper()
	dsn := os.Getenv("GO_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres@127.0.0.1:5432/em_go_test?sslmode=disable&timezone=UTC"
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	if err := conn.Ping(); err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	var n int
	if err := conn.Get(&n, db.Translate("SELECT COUNT(*) FROM project WHERE id = ?"), testProjectID); err != nil {
		t.Skipf("schema unavailable: %v", err)
	}
	if n == 0 {
		if _, err := conn.Exec(db.Translate("INSERT INTO project (id, name, enabled, is_default, created_at, updated_at, version) VALUES (?, ?, ?, ?, NOW() AT TIME ZONE 'UTC', NOW() AT TIME ZONE 'UTC', 1)"),
			testProjectID, "测试项目", true, true); err != nil {
			t.Fatalf("seed project: %v", err)
		}
	}
}

func cleanupPlans(t *testing.T, planDate jtype.Date) {
	t.Helper()
	if _, err := db.DB.Exec(db.Translate("DELETE FROM purchase_material WHERE plan_date = ? AND project_id = ?"), planDate, testProjectID); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
}

func newPlan(planDate jtype.Date, name, model, qty, person string) schema.PurchaseMaterialCreate {
	data := schema.NewPurchaseMaterialCreate()
	category := "备品备件"
	data.PlanDate = &planDate
	data.Category = &category
	data.Name = name
	data.ModelSpec = model
	data.UnitName = "个"
	data.PlannedQty = jtype.MustDecimal(qty)
	data.Usage = "测试"
	data.ActualDemandPerson = &person
	return data
}

func TestCreatePurchaseSameDateMultiplePlans(t *testing.T) {
	openTestDB(t)
	ctx := context.Background()
	planDate := jtype.NewDate(2026, 8, 1)
	cleanupPlans(t, planDate)
	t.Cleanup(func() { cleanupPlans(t, planDate) })

	s := db.ProjectSession(ctx, testProjectID)
	first, err := CreatePurchase(s, newPlan(planDate, "同日测试物资1", "RETRY-1", "1", "张三"), false)
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	second, err := CreatePurchase(s, newPlan(planDate, "同日测试物资2", "RETRY-2", "2", "李四"), false)
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if err := s.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	s.Close()

	if first.ID == second.ID {
		t.Fatalf("same id %d", first.ID)
	}
	var stored int
	if err := db.DB.Get(&stored, db.Translate("SELECT COUNT(*) FROM purchase_material WHERE plan_date = ? AND project_id = ?"), planDate, testProjectID); err != nil {
		t.Fatalf("query: %v", err)
	}
	if stored != 2 {
		t.Fatalf("stored rows = %d, want 2", stored)
	}
}

func TestUpdatePurchaseCanChangeProject(t *testing.T) {
	openTestDB(t)
	ctx := context.Background()
	planDate := jtype.NewDate(2026, 8, 3)
	var n int
	if err := db.DB.Get(&n, db.Translate("SELECT COUNT(*) FROM project WHERE id = ?"), secondTestProjectID); err != nil {
		t.Fatalf("query second project: %v", err)
	}
	if n == 0 {
		if _, err := db.DB.Exec(db.Translate("INSERT INTO project (id, name, enabled, is_default, created_at, updated_at, version) VALUES (?, ?, ?, ?, NOW() AT TIME ZONE 'UTC', NOW() AT TIME ZONE 'UTC', 1)"),
			secondTestProjectID, "测试项目二", true, false); err != nil {
			t.Fatalf("seed second project: %v", err)
		}
	}
	cleanup := func() {
		if _, err := db.DB.Exec(db.Translate("DELETE FROM purchase_material WHERE plan_date = ? AND project_id IN (?, ?)"), planDate, testProjectID, secondTestProjectID); err != nil {
			t.Fatalf("cleanup: %v", err)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	create := db.ProjectSession(ctx, testProjectID)
	created, err := CreatePurchase(create, newPlan(planDate, "跨项目移动计划", "MOVE-1", "2", "张三"), false)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := create.Commit(); err != nil {
		t.Fatalf("commit create: %v", err)
	}
	create.Close()

	update := schema.NewPurchaseMaterialUpdate()
	update.Version = created.Version
	update.PlanDate = &created.PlanDate
	update.MaterialCode = created.MaterialCode
	update.Category = created.Category
	update.Urgency = created.Urgency
	update.DemandDepartment = created.DemandDepartment
	update.Name = created.Name
	update.ModelSpec = created.ModelSpec
	update.UnitName = created.UnitName
	update.ActualDemandPerson = &created.ActualDemandPerson
	update.PurchaseResponsible = &created.PurchaseResponsible
	update.PlannedQty = created.PlannedQty
	update.Usage = created.Usage
	update.SubitemNo = created.SubitemNo
	update.Remark = created.Remark
	target := int64(secondTestProjectID)
	update.ProjectID = &target

	move := db.ProjectSession(ctx, testProjectID)
	item, err := GetPurchase(move, created.ID)
	if err != nil {
		move.Close()
		t.Fatalf("load for update: %v", err)
	}
	moved, err := UpdatePurchase(move, item, update, false)
	if err != nil {
		move.Close()
		t.Fatalf("update project: %v", err)
	}
	if moved.ProjectID != secondTestProjectID {
		move.Close()
		t.Fatalf("returned project_id = %d, want %d", moved.ProjectID, secondTestProjectID)
	}
	if err := move.Commit(); err != nil {
		move.Close()
		t.Fatalf("commit move: %v", err)
	}
	move.Close()

	var storedProject int64
	if err := db.DB.Get(&storedProject, db.Translate("SELECT project_id FROM purchase_material WHERE id = ?"), created.ID); err != nil {
		t.Fatalf("query moved row: %v", err)
	}
	if storedProject != secondTestProjectID {
		t.Fatalf("stored project_id = %d, want %d", storedProject, secondTestProjectID)
	}

	oldScope := db.ProjectSession(ctx, testProjectID)
	if _, err := GetPurchase(oldScope, created.ID); err == nil {
		oldScope.Close()
		t.Fatal("原项目仍能查到已移动的计划")
	}
	oldScope.Close()

	newScope := db.ProjectSession(ctx, secondTestProjectID)
	found, err := GetPurchase(newScope, created.ID)
	if err != nil {
		newScope.Close()
		t.Fatalf("load from target project: %v", err)
	}
	if found.ProjectID != secondTestProjectID {
		newScope.Close()
		t.Fatalf("loaded project_id = %d, want %d", found.ProjectID, secondTestProjectID)
	}
	invalid := int64(999999)
	badUpdate := update
	badUpdate.Version = found.Version
	badUpdate.ProjectID = &invalid
	if _, err := UpdatePurchase(newScope, found, badUpdate, false); err == nil {
		newScope.Close()
		t.Fatal("目标项目不存在时应报错")
	} else {
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code != "PROJECT_NOT_FOUND" {
			newScope.Close()
			t.Fatalf("不存在目标项目错误 = %v, want PROJECT_NOT_FOUND", err)
		}
	}
	newScope.Close()
}

func TestCopiedPurchaseName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"交流接触器", "交流接触器_副本"},
		{"", "_副本"},
		{strings.Repeat("长", 126), strings.Repeat("长", 125) + "_副本"},
		{strings.Repeat("长", 128), strings.Repeat("长", 125) + "_副本"},
	}
	for _, c := range cases {
		if got := copiedPurchaseName(c.in); got != c.want {
			t.Errorf("copiedPurchaseName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMonthsBeforeClampsDay(t *testing.T) {
	cases := []struct{ in, want jtype.Date }{
		{jtype.NewDate(2026, 5, 31), jtype.NewDate(2026, 2, 28)},
		{jtype.NewDate(2026, 2, 15), jtype.NewDate(2025, 11, 15)},
		{jtype.NewDate(2024, 5, 31), jtype.NewDate(2024, 2, 29)},
	}
	for _, c := range cases {
		if got := monthsBefore(c.in, 3); !got.Equal(c.want.Time) {
			t.Errorf("monthsBefore(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestPyDecStrKeepsScale(t *testing.T) {
	for in, want := range map[string]string{"5.0": "5.0", "7": "7", "0": "0", "12.50": "12.50"} {
		if got := pyDecStr(jtype.MustDecimal(in)); got != want {
			t.Errorf("pyDecStr(%s) = %s, want %s", in, got, want)
		}
	}
}
