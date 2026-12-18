package domain

import (
	"reflect"
	"testing"
)

func TestPermissionBitsNormalizesWriteAndRejectsUnknown(t *testing.T) {
	bits, unknown := PermissionBits([]string{"warehouse:write", "bogus:read", "warehouse:write"})
	if len(unknown) != 1 || unknown[0] != "bogus:read" {
		t.Fatalf("unknown = %v", unknown)
	}
	if !bits.Has(PermWarehouseWrite) || !bits.Has(PermWarehouseRead) {
		t.Fatalf("write must imply read: %b", bits)
	}
	if bits.Has(PermSystemAdmin) {
		t.Fatalf("system admin unexpectedly set: %b", bits)
	}
	lite, unknownLite := PermissionBits([]string{"lite:write"})
	if len(unknownLite) != 0 {
		t.Fatalf("unknown = %v", unknownLite)
	}
	if !lite.Has(PermLiteWrite) || !lite.Has(PermLiteRead) {
		t.Fatalf("lite write must imply lite read: %b", lite)
	}
}

func TestPermissionKeysFollowCatalogOrder(t *testing.T) {
	bits := (PermWorkWrite | PermSystemAdmin | PermWarehouseRead).Normalize()
	got := bits.Keys()
	want := []string{"system:admin", "warehouse:read", "work:read", "work:write"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Keys() = %v, want %v", got, want)
	}
}

func TestPermissionCatalogBitsAreUniqueAndCoverAllPermissions(t *testing.T) {
	seen := map[Permission]string{}
	var all Permission
	for _, def := range PermissionCatalog {
		if def.Bit == 0 {
			t.Fatalf("%s 的权限位不能为 0", def.Key)
		}
		if prev, ok := seen[def.Bit]; ok {
			t.Fatalf("%s 与 %s 使用了同一个权限位 %d", def.Key, prev, def.Bit)
		}
		seen[def.Bit] = def.Key
		all |= def.Bit
	}
	if all != AllPermissions {
		t.Fatalf("AllPermissions = %d，目录并集 = %d", AllPermissions, all)
	}
	// 位值已经写进生产库（app_user.permissions），改位序会导致存量用户权限错位。
	// 位 6 已退役（原 codes:read），保留空位；二级库 Lite 使用位 13/14，华星导入使用位 15，
	// 检修作业使用位 16-20（只看自己 / 编辑自己 / 查看全部 / 维护全部 / 报修登记），
	// AI 能力使用位 21，全开值为 4194239。
	if AllPermissions != 4194239 {
		t.Fatalf("权限位总数变化会破坏已有库的位图语义：AllPermissions = %d", AllPermissions)
	}
}

func TestRepairScopedPermissionsImplyReadScope(t *testing.T) {
	// 全局（read_all / write_all）必然包含「自己」；写必然包含读。
	readAllOnly := PermRepairReadAll.Normalize()
	if !readAllOnly.Has(PermRepairRead) || readAllOnly.Has(PermRepairWrite) {
		t.Fatalf("read_all 应带 read，且不带 write：%b", readAllOnly)
	}
	writeOnly := PermRepairWrite.Normalize()
	if !writeOnly.Has(PermRepairRead) || writeOnly.Has(PermRepairReadAll) {
		t.Fatalf("write 应带 read，且不带 read_all：%b", writeOnly)
	}
	createOnly := PermRepairCreate.Normalize()
	if !createOnly.Has(PermRepairRead) || createOnly.Has(PermRepairWrite) || createOnly.Has(PermRepairWriteAll) {
		t.Fatalf("create 应只带 read：%b", createOnly)
	}
	all := PermRepairWriteAll.Normalize()
	for _, want := range []Permission{PermRepairRead, PermRepairWrite, PermRepairReadAll, PermRepairWriteAll} {
		if !all.Has(want) {
			t.Fatalf("write_all 应传递带上 %d，实际 %b", want, all)
		}
	}
	// 维护全部不再自动包含「报修登记」：创建与编辑 / 处理是相互独立的权限。
	if all.Has(PermRepairCreate) {
		t.Fatalf("write_all 不应自动带上 create：%b", all)
	}
}

func TestRetiredCodesBitIsDropped(t *testing.T) {
	if got := Permission(1 << 6).Normalize(); got != 0 {
		t.Fatalf("退役的位 6 应被丢弃，实际 %d", got)
	}
}

func TestDefaultRegistrationPermissions(t *testing.T) {
	want := PermLiteRead | PermPurchaseRead | PermHuaxingRead
	if DefaultRegistrationPermissions != want {
		t.Fatalf("默认权限 = %d，want %d", DefaultRegistrationPermissions, want)
	}
}
