// Package archtest 守住后端的模块边界：API 层不写 SQL、service 只访问本模块拥有的表。
//
// 这里不追求一步到位：现存的历史越界在 allowedForeign 里逐条登记（带原因），
// 新代码一旦新增跨模块 SQL 会直接失败。清理一条就从清单里删一条。
package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// tableOwner 是 init.sql 里每张表的归属模块。
var tableOwner = map[string]string{
	// platform：身份、项目、配置、审计、集成
	"project":             "platform",
	"app_user":            "platform",
	"third_party_account": "platform",
	"system_setting":      "platform",
	"business_event_log":  "platform",
	"domain_event":        "platform",
	"push_channel":        "platform",
	"webhook_delivery":    "platform",
	"memo":                "platform",
	"agent_conversation":  "agent",
	"agent_message":       "agent",
	"organization":        "platform",
	"share_link":          "platform",
	"file_object":         "files",
	// files：附件关联表由各业务模块拥有（这里只列 file_object）
	// warehouse：二级库 / Lite / 华星
	"stock_material":             "warehouse",
	"stock_balance":              "warehouse",
	"stock_operation":            "warehouse",
	"stock_operation_line":       "warehouse",
	"stock_material_image":       "warehouse",
	"stock_replenishment_policy": "warehouse",
	"lite_inventory":             "warehouse",
	"huaxing_inventory":          "warehouse",
	// procurement：申购计划 / 记录 / 模板 / 编码库 / 价格
	"purchase_material":            "procurement",
	"purchase_material_image":      "procurement",
	"purchase_plan_template":       "procurement",
	"purchase_plan_template_image": "procurement",
	"purchase_request":             "procurement",
	"purchase_request_line":        "procurement",
	"purchase_request_line_image":  "procurement",
	"material_code_library":        "procurement",
	"material_price":               "procurement",
	// 业务域
	"hazard":                  "hazard",
	"hazard_unit":             "hazard",
	"hazard_type":             "hazard",
	"hazard_before_image":     "hazard",
	"hazard_after_image":      "hazard",
	"ledger":                  "ledger",
	"ledger_tag":              "ledger",
	"ledger_image":            "ledger",
	"ledger_tag_image":        "ledger",
	"work_task":               "work",
	"work_task_image":         "work",
	"repair_order":            "repair",
	"repair_report_image":     "repair",
	"repair_completion_image": "repair",
	// 表格任务属于集成适配层
	"excel_import_job": "adapters",
	"excel_export_job": "adapters",
}

// packageModule 把 service 子包映射到模块（包名与模块名不总是一致）。
var packageModule = map[string]string{
	"project": "platform", "dictionary": "platform", "appsettings": "platform",
	"memo": "platform", "qrlogin": "platform", "userscriptauth": "platform",
	"webopen": "platform", "common": "platform", "webhook": "platform", "share": "platform",
	"thirdparty": "platform", "pushchannel": "platform", "organization": "platform",
	"agent": "agent",
	"file":  "files", "attachment": "files",
	"material": "warehouse", "inventory": "warehouse", "replenishment": "warehouse",
	"lite": "warehouse", "huaxing": "warehouse",
	"purchaserequest": "procurement", "plantemplate": "procurement", "plancleanup": "procurement",
	"recordsync": "procurement", "codelib": "procurement", "price": "procurement",
	"hazard": "hazard", "ledger": "ledger", "work": "work", "repair": "repair",
	// 适配层 / 表格基础设施：允许跨模块读（它们是读模型或平台能力），但要在文档里登记
	"miniprogram": "adapters", "dashboard": "adapters", "importjob": "adapters",
	"exportjob": "adapters", "excelexport": "adapters", "importfile": "adapters",
}

// sharedTables 是不属于单一业务模块的共享表：附件池、审计、身份与项目（只读）。
var sharedTables = map[string]bool{
	"file_object":        true,
	"business_event_log": true,
	"project":            true,
	"app_user":           true,
}

// allowedForeign 是已知的历史越界（按 service 子包 + 表名登记）：新增一条就要在
// PR 描述里说明，并在后续清理时删除对应条目。
var allowedForeign = map[string][]string{
	// material 仍是历史遗留的双聚合包（stock.go + purchase.go）；申购与二级库的数据字段已解耦，
	// 等物理拆包后删除这条债务。
	"material": {
		"purchase_material", "purchase_material_image", "purchase_request_line", "purchase_request",
	},
	// 分享快照需要读计划快照，等采购门面落地后收敛。
	"share": {"purchase_material"},
	// 适配层：小程序读模型、工作台只读聚合。
	"miniprogram": {
		"stock_material", "stock_balance", "stock_operation", "stock_operation_line",
		"purchase_material", "purchase_request_line", "app_user", "stock_replenishment_policy",
	},
	"dashboard": {
		"stock_material", "stock_balance", "stock_replenishment_policy", "stock_operation",
		"lite_inventory", "purchase_material", "purchase_request_line",
	},
	// webhook 发事件时需要项目名。
	"webhook": {"project"},
}

var (
	tableRefRe = regexp.MustCompile(`(?is)\b(?:FROM|JOIN|INTO|UPDATE|DELETE\s+FROM)\s+"?([a-z_]+)"?`)
	sqlRe      = regexp.MustCompile(`(?is)\bSELECT\b[\s\S]{0,120}?\bFROM\b|\bINSERT\s+INTO\b|\bUPDATE\s+[a-z_]+\s+SET\b|\bDELETE\s+FROM\b`)
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "docs", "openapi.yaml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("找不到仓库根目录")
		}
		dir = parent
	}
}

func goFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		out = append(out, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// TestAPILayerHasNoSQL：路由层只做参数 / 响应组装，SQL 一律下沉到 service。
func TestAPILayerHasNoSQL(t *testing.T) {
	root := repoRoot(t)
	apiDir := filepath.Join(root, "server", "internal", "api")
	var offenders []string
	for _, path := range goFiles(t, apiDir) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if sqlRe.Match(data) {
			rel, _ := filepath.Rel(root, path)
			offenders = append(offenders, rel)
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("API 层出现 SQL，请下沉到 service：%v", offenders)
	}
}

// TestTableOwnership：service 包只能访问本模块拥有的表；共享表与 allowedForeign 例外。
func TestTableOwnership(t *testing.T) {
	root := repoRoot(t)
	serviceDir := filepath.Join(root, "server", "internal", "service")
	entries, err := os.ReadDir(serviceDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pkg := entry.Name()
		module, known := packageModule[pkg]
		if !known {
			t.Fatalf("service/%s 未登记所属模块（packageModule）", pkg)
		}
		allowed := map[string]bool{}
		for _, table := range allowedForeign[pkg] {
			allowed[table] = true
		}
		for _, path := range goFiles(t, filepath.Join(serviceDir, pkg)) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, match := range tableRefRe.FindAllStringSubmatch(string(data), -1) {
				table := strings.ToLower(match[1])
				owner, isTable := tableOwner[table]
				if !isTable || sharedTables[table] || owner == module || allowed[table] {
					continue
				}
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s 访问了 %s 模块的表 %s；请走门面接口，或在 allowedForeign 登记历史越界", rel, owner, table)
			}
		}
	}
}
