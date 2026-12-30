"""测试用到的枚举。库内保存枚举「名」，对应 init.sql 里同名的 PostgreSQL ENUM 类型。"""

from enum import StrEnum


# 权限位（与 server/internal/domain/permissions.go 的 PermissionCatalog 一致）：
# 用户权限直接存 app_user.permissions（BIGINT 位图），测试按位组合。
PERMISSION_BITS: dict[str, int] = {
    "system:admin": 1 << 0,
    "warehouse:read": 1 << 1,
    "warehouse:write": 1 << 2,
    "purchase:read": 1 << 3,
    "purchase:write": 1 << 4,
    "huaxing:read": 1 << 5,
    # 位 6 退役（原 codes:read，物料编码库并入申购权限），保留空位不重排。
    "ledger:read": 1 << 7,
    "ledger:write": 1 << 8,
    "hazard:read": 1 << 9,
    "hazard:write": 1 << 10,
    "work:read": 1 << 11,
    "work:write": 1 << 12,
    "lite:read": 1 << 13,
    "lite:write": 1 << 14,
    "huaxing:write": 1 << 15,
    "repair:read": 1 << 16,
    "repair:write": 1 << 17,
    "repair:read_all": 1 << 18,
    "repair:write_all": 1 << 19,
    "repair:create": 1 << 20,
    "ai:use": 1 << 21,
}

# 权限包含关系（与后端 PermissionCatalog 的 implies 一致）：写包含读、全局包含自己。
_PERMISSION_IMPLIES: dict[str, tuple[str, ...]] = {
    "warehouse:write": ("warehouse:read",),
    "lite:write": ("lite:read",),
    "purchase:write": ("purchase:read",),
    "huaxing:write": ("huaxing:read",),
    "ledger:write": ("ledger:read",),
    "hazard:write": ("hazard:read",),
    "work:write": ("work:read",),
    "repair:create": ("repair:read",),
    "repair:write": ("repair:read",),
    "repair:read_all": ("repair:read",),
    "repair:write_all": ("repair:read_all", "repair:write"),
}


def permission_bits(*keys: str) -> int:
    """权限键 → 位图（按 _PERMISSION_IMPLIES 传递闭包）。"""
    bits = 0
    for key in keys:
        bits |= PERMISSION_BITS[key]
    changed = True
    while changed:
        changed = False
        for key in list(PERMISSION_BITS):
            if not bits & PERMISSION_BITS[key]:
                continue
            for implied in _PERMISSION_IMPLIES.get(key, ()):
                if not bits & PERMISSION_BITS[implied]:
                    bits |= PERMISSION_BITS[implied]
                    changed = True
    return bits


ALL_PERMISSIONS = 0
for _bit in PERMISSION_BITS.values():
    ALL_PERMISSIONS |= _bit


# 小程序新用户默认权限：精简二级库 / 申购 / 华星只读
DEFAULT_PERMISSION_KEYS: tuple[str, ...] = (
    "lite:read",
    "purchase:read",
    "huaxing:read",
)
DEFAULT_REGISTRATION_PERMISSIONS = permission_bits(*DEFAULT_PERMISSION_KEYS)

# 种子账号权限位（与 init.sql 种子一致）
SEED_USER_PERMISSIONS: dict[str, int] = {
    "admin": ALL_PERMISSIONS,
    # 仓库管理员同时持标准 / 精简两套二级库权限（测试两种数据源都要用到）
    "warehouse": permission_bits("warehouse:read", "warehouse:write", "lite:read", "lite:write"),
    "purchase": permission_bits("purchase:read", "purchase:write"),
    "hazard": permission_bits("hazard:read", "hazard:write"),
    "ledger": permission_bits("ledger:read", "ledger:write"),
    "work": permission_bits("work:read", "work:write"),
    "readonly": permission_bits(
        "warehouse:read",
        "lite:read",
        "purchase:read",
        "huaxing:read",
        "ledger:read",
        "hazard:read",
        "work:read",
    ),
}


class PurchasePlanStatus(StrEnum):
    NORMAL = "正常"
    DEFERRED = "暂不申购"
    ARCHIVED = "已归档"


class MiniProgramCodeEnv(StrEnum):
    TRIAL = "trial"
    RELEASE = "release"


class ShareType(StrEnum):
    PURCHASE_PLAN = "purchase_plan"
    PURCHASE_RECORD = "purchase_record"
    LEDGER_ITEM = "ledger_item"


class WebhookPlatform(StrEnum):
    FEISHU = "FEISHU"
    DINGTALK = "DINGTALK"


class WebhookEventType(StrEnum):
    STOCK_OUTBOUND_CREATED = "stock.outbound.created"
    STOCK_INBOUND_CREATED = "stock.inbound.created"
    MINI_PROGRAM_USER_BOUND = "mini_program.user.bound"
    USER_CREATED = "user.created"
    USER_MERGED = "user.merged"
    PURCHASE_PLAN_CREATED = "purchase.plan.created"
    PURCHASE_PLAN_UPDATED = "purchase.plan.updated"
    PURCHASE_RECORD_CREATED = "purchase.record.created"
    HAZARD_CREATED = "hazard.created"
    HAZARD_UPDATED = "hazard.updated"
    LEDGER_ITEM_CREATED = "ledger.item.created"
    LEDGER_ITEM_UPDATED = "ledger.item.updated"
    WORK_TASK_CREATED = "work.task.created"
    WORK_TASK_UPDATED = "work.task.updated"


class DomainEventStatus(StrEnum):
    PENDING = "PENDING"
    PROCESSING = "PROCESSING"
    DONE = "DONE"
    FAILED = "FAILED"


class WebhookDeliveryStatus(StrEnum):
    PENDING = "PENDING"
    SENDING = "SENDING"
    SUCCEEDED = "SUCCEEDED"
    FAILED = "FAILED"


class ExcelImportJobStatus(StrEnum):
    PENDING = "PENDING"
    RUNNING = "RUNNING"
    SUCCEEDED = "SUCCEEDED"
    FAILED = "FAILED"


class ExcelExportJobStatus(StrEnum):
    PENDING = "PENDING"
    RUNNING = "RUNNING"
    SUCCEEDED = "SUCCEEDED"
    FAILED = "FAILED"
