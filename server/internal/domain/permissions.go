// 权限位（位图）：`app_user.permissions` 是 BIGINT，每一位对应一个权限点，按位与判断。
// 管理端与小程序端共用同一套权限位：功能是否展示、接口是否放行都由位图决定，不再有角色表与功能开关。
package domain

// Permission 权限位图（每一位见 PermissionCatalog）。
type Permission int64

// 权限位：位顺序即 PermissionCatalog 的展示顺序；`system:admin` 只代表系统管理能力，
// 「超级管理员」不再是独立角色，而是系统管理位与各功能读写位的并集。
//
// 位 6 已退役（原 `codes:read`，物料编码库并入申购权限）；保留空位，避免存量位图整体错位。
// 二级库 Pro（warehouse）与二级库 Lite（lite）是两套独立权限：二级库 Lite 是独立的
// Excel 导入台账（lite_inventory），与二级库 Pro 的物资 / 出入库互不依赖。
const (
	PermSystemAdmin    Permission = 1 << 0  // 系统管理：用户 / 项目 / 高级设置 / 附件池 / 分享链接
	PermWarehouseRead  Permission = 1 << 1  // 二级库 Pro 与出入库记录查看
	PermWarehouseWrite Permission = 1 << 2  // 二级库 Pro 出入库 / 导入 / 库存调整
	PermPurchaseRead   Permission = 1 << 3  // 申购计划 / 请购 / 申购记录 / 物料编码库查看
	PermPurchaseWrite  Permission = 1 << 4  // 申购计划 / 请购 / 申购记录 / 物料编码库编辑
	PermHuaxingRead    Permission = 1 << 5  // 华星总库存查看
	PermLedgerRead     Permission = 1 << 7  // 台账查看
	PermLedgerWrite    Permission = 1 << 8  // 台账编辑
	PermHazardRead     Permission = 1 << 9  // 隐患查看
	PermHazardWrite    Permission = 1 << 10 // 隐患上报与整改
	PermWorkRead       Permission = 1 << 11 // 工作管理查看
	PermWorkWrite      Permission = 1 << 12 // 工作管理编辑
	PermLiteRead       Permission = 1 << 13 // 二级库 Lite 查看
	PermLiteWrite      Permission = 1 << 14 // 二级库 Lite 导入
	PermHuaxingWrite   Permission = 1 << 15 // 华星总库存导入
	// 检修作业：范围（自己 / 全局）× 动作（创建 / 编辑 / 只读）拆成 5 位；
	// 「报修登记」与「编辑自己的报修」是两个独立权限位。
	PermRepairRead     Permission = 1 << 16 // 检修作业：查看自己提交的报修
	PermRepairWrite    Permission = 1 << 17 // 检修作业：编辑 / 撤销 / 验收自己提交的报修
	PermRepairReadAll  Permission = 1 << 18 // 检修作业：查看全部报修与统计
	PermRepairWriteAll Permission = 1 << 19 // 检修作业：接单、处理、验收与编辑全部报修
	PermRepairCreate   Permission = 1 << 20 // 检修作业：报修登记（创建自己的报修单）
	PermAIUse          Permission = 1 << 21 // AI 能力：智能体对话与能力查看
)

// AllPermissions 全部权限位（系统管理 + 各功能读写；不包含退役的位 6）。
const AllPermissions = PermSystemAdmin | PermWarehouseRead | PermWarehouseWrite |
	PermPurchaseRead | PermPurchaseWrite | PermHuaxingRead | PermHuaxingWrite |
	PermLedgerRead | PermLedgerWrite | PermHazardRead | PermHazardWrite |
	PermWorkRead | PermWorkWrite | PermLiteRead | PermLiteWrite |
	PermRepairRead | PermRepairWrite | PermRepairReadAll | PermRepairWriteAll | PermRepairCreate |
	PermAIUse

// DefaultRegistrationPermissions 默认用户权限（可在高级设置里改）：
// 二级库 Lite 只读 + 申购只读（含物料编码库）+ 华星总库存只读。
// 检修作业权限不默认授予：报修 / 接单按人分配，避免新注册用户直接看到车间工单。
const DefaultRegistrationPermissions = PermLiteRead | PermPurchaseRead | PermHuaxingRead

// PermissionDef 权限目录项（用户管理界面的可勾选项，bit 为位图里的数值）。
type PermissionDef struct {
	Key    string     `json:"key"`
	Module string     `json:"module"`
	Action string     `json:"action"`
	Label  string     `json:"label"`
	Bit    Permission `json:"bit"`
	// Implies 是勾选本位时自动附带的其他权限键（可传递展开）。
	// 普通模块的「写包含读」、检修作业的「全局包含自己」都由它声明。
	Implies []string `json:"implies"`
}

// PermissionCatalog 全部权限位（顺序即用户管理界面的展示顺序）。
var PermissionCatalog = []PermissionDef{
	{"system:admin", "system", "admin", "系统管理（用户 / 项目 / 高级设置 / 附件 / 分享链接）", PermSystemAdmin, nil},
	{"warehouse:read", "warehouse", "read", "二级库 Pro 与出入库查看", PermWarehouseRead, nil},
	{"warehouse:write", "warehouse", "write", "二级库 Pro 出入库与库存调整", PermWarehouseWrite, []string{"warehouse:read"}},
	{"lite:read", "lite", "read", "二级库 Lite 查看", PermLiteRead, nil},
	{"lite:write", "lite", "write", "二级库 Lite 导入", PermLiteWrite, []string{"lite:read"}},
	{"purchase:read", "purchase", "read", "申购计划 / 申购记录 / 物料编码库查看", PermPurchaseRead, nil},
	{"purchase:write", "purchase", "write", "申购计划 / 申购记录 / 物料编码库编辑", PermPurchaseWrite, []string{"purchase:read"}},
	{"huaxing:read", "huaxing", "read", "华星总库存查看", PermHuaxingRead, nil},
	{"huaxing:write", "huaxing", "write", "华星总库存导入", PermHuaxingWrite, []string{"huaxing:read"}},
	{"ledger:read", "ledger", "read", "台账查看", PermLedgerRead, nil},
	{"ledger:write", "ledger", "write", "台账编辑", PermLedgerWrite, []string{"ledger:read"}},
	{"hazard:read", "hazard", "read", "隐患查看", PermHazardRead, nil},
	{"hazard:write", "hazard", "write", "隐患上报与整改", PermHazardWrite, []string{"hazard:read"}},
	{"work:read", "work", "read", "工作管理查看", PermWorkRead, nil},
	{"work:write", "work", "write", "工作管理编辑", PermWorkWrite, []string{"work:read"}},
	{"repair:read", "repair", "read", "检修作业：查看自己提交的报修", PermRepairRead, nil},
	{"repair:create", "repair", "create", "检修作业：报修登记（创建自己的报修单）", PermRepairCreate, []string{"repair:read"}},
	{"repair:write", "repair", "write", "检修作业：编辑 / 撤销 / 验收自己的报修", PermRepairWrite, []string{"repair:read"}},
	{"repair:read_all", "repair", "read_all", "检修作业：查看全部报修与统计", PermRepairReadAll, []string{"repair:read"}},
	{"repair:write_all", "repair", "write_all", "检修作业：接单、处理、验收与编辑全部报修", PermRepairWriteAll, []string{"repair:read_all", "repair:write"}},
	{"ai:use", "ai", "use", "AI 能力（智能体对话）", PermAIUse, nil},
}

// PermissionForKey 权限键 → 权限位。
func PermissionForKey(key string) (Permission, bool) {
	for _, def := range PermissionCatalog {
		if def.Key == key {
			return def.Bit, true
		}
	}
	return 0, false
}

// Has 位图是否包含某个权限位。
func (p Permission) Has(perm Permission) bool { return p&perm == perm }

// Normalize 归一化位图：丢掉未知位；按目录的 Implies 做传递闭包（写包含读、全局包含自己）。
func (p Permission) Normalize() Permission {
	p &= AllPermissions
	for changed := true; changed; {
		changed = false
		for _, def := range PermissionCatalog {
			if !p.Has(def.Bit) {
				continue
			}
			for _, key := range def.Implies {
				implied, ok := PermissionForKey(key)
				if ok && !p.Has(implied) {
					p |= implied
					changed = true
				}
			}
		}
	}
	return p
}

// Keys 位图展开成权限键（按目录顺序）。
func (p Permission) Keys() []string {
	keys := make([]string, 0, len(PermissionCatalog))
	for _, def := range PermissionCatalog {
		if p.Has(def.Bit) {
			keys = append(keys, def.Key)
		}
	}
	return keys
}

// PermissionBits 权限键数组 → 位图；返回无法识别的键（由调用方报 422）。
func PermissionBits(keys []string) (Permission, []string) {
	var bits Permission
	var unknown []string
	seen := map[string]bool{}
	for _, key := range keys {
		if seen[key] {
			continue
		}
		seen[key] = true
		bit, ok := PermissionForKey(key)
		if !ok {
			unknown = append(unknown, key)
			continue
		}
		bits |= bit
	}
	return bits.Normalize(), unknown
}
