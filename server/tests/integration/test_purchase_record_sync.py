"""申购记录同步专用接口测试：/purchase-record-sync/*。

覆盖：目标列表与游标分页、按追溯号回写（空才填/状态可双向更新/version 自增）、
权限校验、NOT_FOUND。
"""

from decimal import Decimal

import pytest

from tests.conftest import SECOND_PROJECT_ID, auth_headers
from tests.integration.test_procurement import create_purchase_plan

pytestmark = pytest.mark.asyncio


async def _move_plan(
    client, headers, plan_id, trace_no, *, purchase_order_no="SYNC-PO", contract_sign_date=None
):
    response = await client.post(
        f"/api/v1/procurement/plans/{plan_id}/move-to-record",
        headers=headers,
        json={
            "purchase_order_no": purchase_order_no,
            "trace_no": trace_no,
            "contract_no": None,
            "vessel_no": None,
            "consolidation_date": None,
            "consolidation_port": None,
            "sailing_date": None,
            "contract_sign_date": contract_sign_date,
            "purchase_date": "2026-07-18",
            "salesperson": None,
            "status": "已申购",
            "record_remark": "同步测试",
        },
    )
    assert response.status_code == 200, response.text
    return response.json()


async def _apply_trace(client, headers, trace_no, payload):
    response = await client.post(
        f"/api/v1/procurement/record-sync/trace/{trace_no}", headers=headers, json=payload
    )
    assert response.status_code == 200, response.text
    return response.json()


async def _targets(client, headers, **params):
    response = await client.get(
        "/api/v1/procurement/record-sync/targets", headers=headers, params=params
    )
    assert response.status_code == 200, response.text
    return response.json()


async def _record(client, headers, line_id):
    response = await client.get(f"/api/v1/procurement/records/{line_id}", headers=headers)
    assert response.status_code == 200, response.text
    return response.json()


async def test_sync_targets_apply_and_version(client) -> None:
    headers = await auth_headers(client, "purchase")
    motor = await create_purchase_plan(client, headers, "同步电机A", code="SYNC-A")
    record = await _move_plan(client, headers, int(motor["id"]), "SYNC-001")

    targets = await _targets(client, headers)
    assert [item["trace_no"] for item in targets["items"]] == ["SYNC-001"]

    result = await _apply_trace(
        client,
        headers,
        "SYNC-001",
        {
            "salesperson": "赵经理",
            "contract_no": "HT-SYNC-1",
            "vessel_no": "VESSEL-SYNC-1",
            "status": "已采购",
        },
    )
    assert result == {"affected_headers": 1, "affected_lines": 1}

    rec = await _record(client, headers, record["line_id"])
    assert rec["contract_no"] == "HT-SYNC-1"
    assert rec["vessel_no"] == "VESSEL-SYNC-1"
    assert rec["salesperson"] == "赵经理"
    assert rec["status"] == "已采购"
    assert rec["version"] == 2


async def test_sync_only_fills_empty_and_allows_status_rollback(client) -> None:
    headers = await auth_headers(client, "purchase")
    motor = await create_purchase_plan(client, headers, "同步电机B", code="SYNC-B")
    record = await _move_plan(client, headers, int(motor["id"]), "SYNC-002")

    await _apply_trace(
        client,
        headers,
        "SYNC-002",
        {
            "salesperson": "赵经理",
            "contract_no": "HT-SYNC-2",
            "vessel_no": "VESSEL-2",
            "status": "已采购",
        },
    )

    # 已填字段不被覆盖；状态以平台数据为准，允许从已采购回退到已申购
    result = await _apply_trace(
        client, headers, "SYNC-002", {"salesperson": "新业务员", "status": "已申购"}
    )
    assert result == {"affected_headers": 0, "affected_lines": 1}
    rec = await _record(client, headers, record["line_id"])
    assert rec["salesperson"] == "赵经理"
    assert rec["status"] == "已申购"

    # 已入库仍在同步目标内：平台修正后可以继续回退，不会因“已完成”退出目标列表
    result = await _apply_trace(client, headers, "SYNC-002", {"status": "已入库"})
    assert result == {"affected_headers": 0, "affected_lines": 1}
    targets = await _targets(
        client, headers, fields="contract_no,vessel_no,salesperson,status"
    )
    assert any(item["trace_no"] == "SYNC-002" for item in targets["items"])
    targets_all = await _targets(client, headers)
    assert any(item["trace_no"] == "SYNC-002" for item in targets_all["items"])


async def test_sync_purchase_responsible_overwrites_actual_person(client) -> None:
    headers = await auth_headers(client, "purchase")
    motor = await create_purchase_plan(
        client,
        headers,
        "同步申购人电机",
        code="SYNC-RESP",
        actual_demand_person="原提报员工",
        purchase_responsible="原实际需求人",
    )
    record = await _move_plan(client, headers, int(motor["id"]), "SYNC-RESP-1")
    assert record["actual_demand_person"] == "原提报员工"
    assert record["purchase_responsible"] == "原实际需求人"

    targets = await _targets(client, headers, fields="purchase_responsible,status")
    assert any(item["trace_no"] == "SYNC-RESP-1" for item in targets["items"])

    result = await _apply_trace(
        client,
        headers,
        "SYNC-RESP-1",
        {"purchase_responsible": " 平台申购人 ", "status": "已申购"},
    )
    assert result == {"affected_headers": 0, "affected_lines": 1}
    rec = await _record(client, headers, record["line_id"])
    assert rec["purchase_responsible"] == "平台申购人"
    assert rec["actual_demand_person"] == "原提报员工"

    # 同一值重复同步不产生变更；空值不会把已有实际需求人清空
    same = await _apply_trace(
        client, headers, "SYNC-RESP-1", {"purchase_responsible": "平台申购人"}
    )
    assert same == {"affected_headers": 0, "affected_lines": 0}
    blank = await _apply_trace(
        client, headers, "SYNC-RESP-1", {"purchase_responsible": "   "}
    )
    assert blank == {"affected_headers": 0, "affected_lines": 0}
    rec = await _record(client, headers, record["line_id"])
    assert rec["purchase_responsible"] == "平台申购人"


async def test_sync_without_project_matches_order_and_trace_across_projects(client) -> None:
    headers = await auth_headers(client, "purchase")
    other_headers = {**headers, "X-Test-Project-Id": str(SECOND_PROJECT_ID)}

    first = await create_purchase_plan(client, headers, "跨项目同步一", code="SYNC-GLOBAL-1")
    record_a = await _move_plan(
        client, headers, int(first["id"]), "TR-GLOBAL-1", purchase_order_no="PO-GLOBAL"
    )
    second = await create_purchase_plan(client, other_headers, "跨项目同步二", code="SYNC-GLOBAL-2")
    record_b = await _move_plan(
        client,
        other_headers,
        int(second["id"]),
        "TR-GLOBAL-2",
        purchase_order_no="PO-GLOBAL",
    )

    targets = await client.get(
        "/api/v1/procurement/record-sync/order-targets",
        headers=headers,
        params={"project_id": "all", "min_purchase_order_no": "PO-GLOBAL"},
    )
    assert targets.status_code == 200, targets.text
    by_po = {
        item["purchase_order_no"]: item["trace_nos"] for item in targets.json()["items"]
    }
    assert set(by_po["PO-GLOBAL"]) == {"TR-GLOBAL-1", "TR-GLOBAL-2"}

    applied = await client.post(
        "/api/v1/procurement/record-sync/orders/PO-GLOBAL/apply",
        headers=headers,
        params={"project_id": "all"},
        json={
            "items": [
                {"trace_no": "TR-GLOBAL-1", "salesperson": "跨项目业务员A"},
                {"trace_no": "TR-GLOBAL-2", "salesperson": "跨项目业务员B"},
            ]
        },
    )
    assert applied.status_code == 200, applied.text
    assert applied.json()["applied"] == 2
    assert applied.json()["not_found"] == 0

    rec_a = await _record(client, headers, record_a["line_id"])
    rec_b = await _record(client, other_headers, record_b["line_id"])
    assert rec_a["salesperson"] == "跨项目业务员A"
    assert rec_b["salesperson"] == "跨项目业务员B"

    trace_applied = await client.post(
        "/api/v1/procurement/record-sync/trace/TR-GLOBAL-2",
        headers=headers,
        params={"project_id": "all"},
        json={"contract_sign_date": "2026-08-01"},
    )
    assert trace_applied.status_code == 200, trace_applied.text
    rec_b = await _record(client, other_headers, record_b["line_id"])
    assert rec_b["contract_sign_date"] == "2026-08-01"


async def test_sync_targets_min_purchase_order_no(client) -> None:
    headers = await auth_headers(client, "purchase")
    for name, code, po, trace in [
        ("同步电机P1", "SYNC-P1", "P05SG0299", "SYNC-P1"),
        ("同步电机P2", "SYNC-P2", "P05SG0300", "SYNC-P2"),
    ]:
        motor = await create_purchase_plan(client, headers, name, code=code)
        await _move_plan(client, headers, int(motor["id"]), trace, purchase_order_no=po)

    both = await _targets(client, headers)
    assert {item["trace_no"] for item in both["items"]} == {"SYNC-P1", "SYNC-P2"}

    filtered = await _targets(client, headers, min_purchase_order_no="P05SG0300")
    assert [item["trace_no"] for item in filtered["items"]] == ["SYNC-P2"]


async def test_sync_targets_max_purchase_order_no(client) -> None:
    """上界不含端点：max 只返回严格小于该值的申购单号（旧系统脚本按阈值分流用）。"""
    headers = await auth_headers(client, "purchase")
    for name, code, po in [
        ("同步电机Q1", "SYNC-Q1", "P05SG0299"),
        ("同步电机Q2", "SYNC-Q2", "P05SG0300"),
        ("同步电机Q3", "SYNC-Q3", "P05SG0301"),
    ]:
        motor = await create_purchase_plan(client, headers, name, code=code)
        await _move_plan(client, headers, int(motor["id"]), code, purchase_order_no=po)

    below = await _targets(client, headers, max_purchase_order_no="P05SG0300")
    assert [item["trace_no"] for item in below["items"]] == ["SYNC-Q1"]

    # 半开区间 [min, max)：只留下恰好在阈值上的那一单
    window = await _targets(
        client,
        headers,
        min_purchase_order_no="P05SG0300",
        max_purchase_order_no="P05SG0301",
    )
    assert [item["trace_no"] for item in window["items"]] == ["SYNC-Q2"]


async def test_sync_targets_rejects_over_long_order_no_bounds(client) -> None:
    headers = await auth_headers(client, "purchase")
    for params in (
        {"min_purchase_order_no": "P" * 129},
        {"max_purchase_order_no": "P" * 129},
    ):
        response = await client.get(
            "/api/v1/procurement/record-sync/targets", headers=headers, params=params
        )
        assert response.status_code == 422
        assert response.json()["code"] == "VALIDATION_ERROR"


async def test_sync_targets_invalid_fields(client) -> None:
    headers = await auth_headers(client, "purchase")
    response = await client.get(
        "/api/v1/procurement/record-sync/targets", headers=headers, params={"fields": "nope"}
    )
    assert response.status_code == 422
    assert response.json()["code"] == "VALIDATION_ERROR"


async def test_sync_targets_cursor_pagination(client) -> None:
    headers = await auth_headers(client, "purchase")
    for index in range(1, 4):
        motor = await create_purchase_plan(
            client, headers, f"同步电机E{index}", code=f"SYNC-E{index}"
        )
        await _move_plan(client, headers, int(motor["id"]), f"SYNC-E{index}")

    first = await _targets(client, headers, limit=2)
    assert len(first["items"]) == 2
    assert first["has_more"] is True
    next_cursor = first["next_cursor"]
    assert next_cursor > 0

    second = await _targets(client, headers, limit=2, cursor=next_cursor)
    assert len(second["items"]) == 1
    assert second["has_more"] is False
    trace_nos = {item["trace_no"] for item in first["items"]} | {
        item["trace_no"] for item in second["items"]
    }
    assert trace_nos == {"SYNC-E1", "SYNC-E2", "SYNC-E3"}


async def test_sync_requires_purchase_writer(client) -> None:
    readonly = await auth_headers(client, "readonly")
    response = await client.get("/api/v1/procurement/record-sync/targets", headers=readonly)
    assert response.status_code == 403
    assert response.json()["code"] == "PERMISSION_DENIED"

    response = await client.post(
        "/api/v1/procurement/record-sync/trace/ANY", headers=readonly, json={}
    )
    assert response.status_code == 403


async def test_sync_trace_not_found(client) -> None:
    headers = await auth_headers(client, "purchase")
    response = await client.post(
        "/api/v1/procurement/record-sync/trace/NO-SUCH", headers=headers, json={}
    )
    assert response.status_code == 400
    assert response.json()["code"] == "NOT_FOUND"


# ---------------------------------------------------------------------------
# 按申购单号整单目标 / 整单批量回写（华兴帆软脚本）
# ---------------------------------------------------------------------------


async def _order_targets(client, headers, **params):
    response = await client.get(
        "/api/v1/procurement/record-sync/order-targets", headers=headers, params=params
    )
    assert response.status_code == 200, response.text
    return response.json()


async def _apply_order(client, headers, purchase_order_no, items):
    response = await client.post(
        f"/api/v1/procurement/record-sync/orders/{purchase_order_no}/apply",
        headers=headers,
        json={"items": items},
    )
    assert response.status_code == 200, response.text
    return response.json()


async def test_sync_order_targets_groups_traces_by_order(client) -> None:
    headers = await auth_headers(client, "purchase")
    motor_a = await create_purchase_plan(client, headers, "整单电机A", code="ORD-A")
    await _move_plan(client, headers, int(motor_a["id"]), "TR-ORD-1", purchase_order_no="PO-ONE")
    motor_b = await create_purchase_plan(client, headers, "整单电机B", code="ORD-B")
    await _move_plan(client, headers, int(motor_b["id"]), "TR-ORD-2", purchase_order_no="PO-TWO")
    motor_c = await create_purchase_plan(client, headers, "整单电机C", code="ORD-C")
    await _move_plan(client, headers, int(motor_c["id"]), "TR-ORD-3", purchase_order_no="PO-TWO")

    result = await _order_targets(client, headers)
    by_po = {item["purchase_order_no"]: item["trace_nos"] for item in result["items"]}
    assert by_po == {
        "PO-ONE": ["TR-ORD-1"],
        "PO-TWO": ["TR-ORD-2", "TR-ORD-3"],
    }


async def test_sync_order_targets_cursor_pagination(client) -> None:
    headers = await auth_headers(client, "purchase")
    for index in range(1, 4):
        motor = await create_purchase_plan(
            client, headers, f"整单电机P{index}", code=f"ORD-P{index}"
        )
        await _move_plan(
            client, headers, int(motor["id"]), f"TR-ORD-P{index}",
            purchase_order_no=f"PO-P{index}",
        )

    first = await _order_targets(client, headers, limit=2)
    assert len(first["items"]) == 2
    assert first["has_more"] is True
    second = await _order_targets(client, headers, limit=2, cursor=first["next_cursor"])
    assert second["has_more"] is False
    assert len(second["items"]) == 1
    order_nos = {item["purchase_order_no"] for item in first["items"]} | {
        item["purchase_order_no"] for item in second["items"]
    }
    assert order_nos == {"PO-P1", "PO-P2", "PO-P3"}


async def test_sync_order_targets_cursor_pagination_keeps_multi_line_orders(client) -> None:
    headers = await auth_headers(client, "purchase")
    # 第一单两行、中间夹着其他申购单：按订单聚合后的 MAX(l.id) 翻页，
    # 不能把第一单的较早一行拆到第二页导致同一申购单重复出现或丢失追溯号。
    for name, code, trace, po in [
        ("整单多行M1", "ORD-M1A", "TR-MULTI-1A", "PO-MULTI-1"),
        ("整单多行M2", "ORD-M2", "TR-MULTI-2", "PO-MULTI-2"),
        ("整单多行M3", "ORD-M3", "TR-MULTI-3", "PO-MULTI-3"),
        ("整单多行M1B", "ORD-M1B", "TR-MULTI-1B", "PO-MULTI-1"),
    ]:
        motor = await create_purchase_plan(client, headers, name, code=code)
        await _move_plan(client, headers, int(motor["id"]), trace, purchase_order_no=po)

    first = await _order_targets(client, headers, limit=2)
    assert [item["purchase_order_no"] for item in first["items"]] == [
        "PO-MULTI-1",
        "PO-MULTI-3",
    ]
    assert first["items"][0]["trace_nos"] == ["TR-MULTI-1A", "TR-MULTI-1B"]
    assert first["has_more"] is True

    second = await _order_targets(client, headers, limit=2, cursor=first["next_cursor"])
    assert second["has_more"] is False
    assert [item["purchase_order_no"] for item in second["items"]] == ["PO-MULTI-2"]
    assert second["items"][0]["trace_nos"] == ["TR-MULTI-2"]


async def test_sync_order_targets_min_purchase_order_no(client) -> None:
    headers = await auth_headers(client, "purchase")
    for name, code, po in [
        ("整单电机L1", "ORD-L1", "P05SG0299"),
        ("整单电机L2", "ORD-L2", "P05SG0300"),
    ]:
        motor = await create_purchase_plan(client, headers, name, code=code)
        await _move_plan(client, headers, int(motor["id"]), f"TR-{code}", purchase_order_no=po)

    filtered = await _order_targets(client, headers, min_purchase_order_no="P05SG0300")
    assert [item["purchase_order_no"] for item in filtered["items"]] == ["P05SG0300"]


async def test_sync_order_targets_max_purchase_order_no(client) -> None:
    """旧系统脚本按阈值分流：max 只返回严格小于该值的整单，端点归属上界之外。"""
    headers = await auth_headers(client, "purchase")
    for name, code, po in [
        ("整单电机M1", "ORD-M1", "P05SG0299"),
        ("整单电机M2", "ORD-M2", "P05SG0300"),
        ("整单电机M3", "ORD-M3", "P05SG0301"),
    ]:
        motor = await create_purchase_plan(client, headers, name, code=code)
        await _move_plan(client, headers, int(motor["id"]), f"TR-{code}", purchase_order_no=po)

    below = await _order_targets(client, headers, max_purchase_order_no="P05SG0300")
    assert [item["purchase_order_no"] for item in below["items"]] == ["P05SG0299"]

    window = await _order_targets(
        client,
        headers,
        min_purchase_order_no="P05SG0300",
        max_purchase_order_no="P05SG0301",
    )
    assert [item["purchase_order_no"] for item in window["items"]] == ["P05SG0300"]

    response = await client.get(
        "/api/v1/procurement/record-sync/order-targets",
        headers=headers,
        params={"max_purchase_order_no": "P" * 129},
    )
    assert response.status_code == 422
    assert response.json()["code"] == "VALIDATION_ERROR"


async def test_sync_order_apply_keeps_vessel_per_trace(client) -> None:
    """同一申购单的不同追溯号可以对应不同船名：船号按明细行分别保存。"""
    headers = await auth_headers(client, "purchase")
    motor_a = await create_purchase_plan(client, headers, "整单船名A", code="VESSEL-A")
    record_a = await _move_plan(
        client, headers, int(motor_a["id"]), "TR-VESSEL-A", purchase_order_no="PO-VESSEL"
    )
    motor_b = await create_purchase_plan(client, headers, "整单船名B", code="VESSEL-B")
    record_b = await _move_plan(
        client, headers, int(motor_b["id"]), "TR-VESSEL-B", purchase_order_no="PO-VESSEL"
    )

    result = await _apply_order(
        client,
        headers,
        "PO-VESSEL",
        [
            {"trace_no": "TR-VESSEL-A", "vessel_no": "P148船 德盛惠达"},
            {"trace_no": "TR-VESSEL-B", "vessel_no": "IP209"},
        ],
    )
    assert result["applied"] == 2

    rec_a = await _record(client, headers, record_a["line_id"])
    rec_b = await _record(client, headers, record_b["line_id"])
    assert rec_a["vessel_no"] == "P148船 德盛惠达"
    assert rec_b["vessel_no"] == "IP209"


async def test_sync_order_apply_writes_whole_order_in_one_call(client) -> None:
    headers = await auth_headers(client, "purchase")
    motor_a = await create_purchase_plan(client, headers, "整单回写电机A", code="WRITE-A")
    record_a = await _move_plan(
        client, headers, int(motor_a["id"]), "TR-WRITE-A", purchase_order_no="PO-WRITE"
    )
    motor_b = await create_purchase_plan(client, headers, "整单回写电机B", code="WRITE-B")
    record_b = await _move_plan(
        client, headers, int(motor_b["id"]), "TR-WRITE-B", purchase_order_no="PO-WRITE"
    )

    result = await _apply_order(
        client,
        headers,
        "PO-WRITE",
        [
            {
                "trace_no": "TR-WRITE-A",
                "salesperson": "王经理",
                "contract_no": "HT-WRITE",
                "vessel_no": "V-WRITE",
                "status": "已采购",
            },
            {"trace_no": "TR-WRITE-B", "salesperson": "李经理", "status": "已采购"},
        ],
    )
    assert result == {
        "applied": 2,
        "not_found": 0,
        "affected_headers": 1,
        "affected_lines": 2,
    }

    rec_a = await _record(client, headers, record_a["line_id"])
    assert rec_a["contract_no"] == "HT-WRITE"
    assert rec_a["vessel_no"] == "V-WRITE"
    assert rec_a["salesperson"] == "王经理"
    assert rec_a["status"] == "已采购"
    assert rec_a["version"] == 2

    rec_b = await _record(client, headers, record_b["line_id"])
    assert rec_b["salesperson"] == "李经理"
    assert rec_b["status"] == "已采购"

    # 规则：已填字段不覆盖，状态以平台数据为准、允许回退
    again = await _apply_order(
        client,
        headers,
        "PO-WRITE",
        [
            {
                "trace_no": "TR-WRITE-A",
                "salesperson": "赵经理",
                "contract_no": "HT-OTHER",
                "status": "已申购",
            }
        ],
    )
    assert again == {
        "applied": 1,
        "not_found": 0,
        "affected_headers": 0,
        "affected_lines": 1,
    }
    rec_a = await _record(client, headers, record_a["line_id"])
    assert rec_a["contract_no"] == "HT-WRITE"
    assert rec_a["salesperson"] == "王经理"
    assert rec_a["status"] == "已申购"


async def test_sync_contract_sign_date_is_line_level_and_only_fills_empty(client) -> None:
    """合同签订日期（平台「合同签订时间」）为物资级字段：只补空值、按追溯号逐行写。"""
    headers = await auth_headers(client, "purchase")
    motor_a = await create_purchase_plan(client, headers, "签订日期同步A", code="SIGN-A")
    record_a = await _move_plan(client, headers, int(motor_a["id"]), "TR-SIGN-A")
    motor_b = await create_purchase_plan(client, headers, "签订日期同步B", code="SIGN-B")
    record_b = await _move_plan(
        client, headers, int(motor_b["id"]), "TR-SIGN-B", contract_sign_date="2026-07-01"
    )

    # 该字段可单独作为待补全字段筛选：已填写签订日期的行不再是目标
    targets = await _targets(client, headers, fields="contract_sign_date")
    assert [item["trace_no"] for item in targets["items"]] == ["TR-SIGN-A"]

    # 整单回写（新脚本路径）：A 补空、B 的人工值不被覆盖
    result = await _apply_order(
        client,
        headers,
        "SYNC-PO",
        [
            {"trace_no": "TR-SIGN-A", "contract_sign_date": "2026-08-20"},
            {"trace_no": "TR-SIGN-B", "contract_sign_date": "2026-08-21"},
        ],
    )
    assert result == {
        "applied": 2,
        "not_found": 0,
        "affected_headers": 0,
        "affected_lines": 1,
    }

    rec_a = await _record(client, headers, record_a["line_id"])
    assert rec_a["contract_sign_date"] == "2026-08-20"
    rec_b = await _record(client, headers, record_b["line_id"])
    assert rec_b["contract_sign_date"] == "2026-07-01"

    # 幂等：再次回写同一字段不产生变更
    repeat = await _apply_trace(client, headers, "TR-SIGN-A", {"contract_sign_date": "2026-09-09"})
    assert repeat == {"affected_headers": 0, "affected_lines": 0}
    rec_a = await _record(client, headers, record_a["line_id"])
    assert rec_a["contract_sign_date"] == "2026-08-20"

    # 补全后该字段不再产生待同步目标
    targets = await _targets(client, headers, fields="contract_sign_date")
    assert targets["items"] == []


async def test_sync_unit_price_is_line_level_and_only_fills_empty(client) -> None:
    """采购单价（平台「采购单价」列）为物资级字段：只补空值、按追溯号逐行写。"""
    headers = await auth_headers(client, "purchase")
    plan_a = await create_purchase_plan(client, headers, "单价同步A", code="PRICE-A")
    record_a = await _move_plan(client, headers, int(plan_a["id"]), "TR-PRICE-A")
    plan_b = await create_purchase_plan(client, headers, "单价同步B", code="PRICE-B")
    record_b = await _move_plan(client, headers, int(plan_b["id"]), "TR-PRICE-B")
    # 人工先填一条：同步不得覆盖人工价格（PATCH 是全量覆盖，未随载荷提交的字段会被清空，
    # 所以这里把单据号/追溯号一并回传，保持后续整单回写仍能命中这条记录）。
    manual = await client.patch(
        f"/api/v1/procurement/records/{record_b['line_id']}",
        headers=headers,
        json={
            "version": record_b["version"],
            "plan_date": record_b["plan_date"],
            "material_name": record_b["material_name"],
            "model_spec": record_b["model_spec"],
            "unit_name": record_b["unit_name"],
            "actual_demand_person": record_b["actual_demand_person"],
            "purchase_responsible": record_b["purchase_responsible"],
            "purchase_qty": record_b["purchase_qty"],
            "usage": record_b["usage"],
            "status": record_b["status"],
            "purchase_order_no": "SYNC-PO",
            "trace_no": "TR-PRICE-B",
            "unit_price": "1200.00",
        },
    )
    assert manual.status_code == 200, manual.text

    # 该字段可单独作为待补全字段筛选：已填写单价的行不再是目标
    targets = await _targets(client, headers, fields="unit_price")
    assert [item["trace_no"] for item in targets["items"]] == ["TR-PRICE-A"]

    # 整单回写（新脚本路径）：A 补空、B 的人工价格不被覆盖
    result = await _apply_order(
        client,
        headers,
        "SYNC-PO",
        [
            {"trace_no": "TR-PRICE-A", "unit_price": "46.55"},
            {"trace_no": "TR-PRICE-B", "unit_price": "47.00"},
        ],
    )
    assert result == {
        "applied": 2,
        "not_found": 0,
        "affected_headers": 0,
        "affected_lines": 1,
    }

    rec_a = await _record(client, headers, record_a["line_id"])
    assert Decimal(rec_a["unit_price"]) == Decimal("46.55")
    rec_b = await _record(client, headers, record_b["line_id"])
    assert Decimal(rec_b["unit_price"]) == Decimal("1200.00")

    # 幂等：再次回写同一字段不产生变更
    repeat = await _apply_trace(client, headers, "TR-PRICE-A", {"unit_price": "99.99"})
    assert repeat == {"affected_headers": 0, "affected_lines": 0}
    rec_a = await _record(client, headers, record_a["line_id"])
    assert Decimal(rec_a["unit_price"]) == Decimal("46.55")

    # 补全后该字段不再产生待同步目标
    targets = await _targets(client, headers, fields="unit_price")
    assert targets["items"] == []


async def test_sync_order_apply_counts_unknown_trace(client) -> None:
    headers = await auth_headers(client, "purchase")
    motor = await create_purchase_plan(client, headers, "整单回写电机C", code="WRITE-C")
    record = await _move_plan(
        client, headers, int(motor["id"]), "TR-WRITE-C", purchase_order_no="PO-WRITE-C"
    )
    result = await _apply_order(
        client,
        headers,
        "PO-WRITE-C",
        [
            {"trace_no": "TR-WRITE-C", "salesperson": "孙经理"},
            {"trace_no": "NO-SUCH-TRACE", "salesperson": "路人甲"},
        ],
    )
    assert result == {
        "applied": 1,
        "not_found": 1,
        "affected_headers": 0,
        "affected_lines": 1,
    }
    rec = await _record(client, headers, record["line_id"])
    assert rec["salesperson"] == "孙经理"


async def test_sync_order_targets_and_apply_require_purchase_writer(client) -> None:
    readonly = await auth_headers(client, "readonly")
    response = await client.get(
        "/api/v1/procurement/record-sync/order-targets", headers=readonly
    )
    assert response.status_code == 403
    assert response.json()["code"] == "PERMISSION_DENIED"

    response = await client.post(
        "/api/v1/procurement/record-sync/orders/ANY-PO/apply",
        headers=readonly,
        json={"items": [{"trace_no": "X"}]},
    )
    assert response.status_code == 403


async def test_sync_order_apply_order_not_found(client) -> None:
    headers = await auth_headers(client, "purchase")
    response = await client.post(
        "/api/v1/procurement/record-sync/orders/NO-SUCH-PO/apply",
        headers=headers,
        json={"items": [{"trace_no": "TR-X"}]},
    )
    assert response.status_code == 400
    assert response.json()["code"] == "NOT_FOUND"


async def test_line_only_sync_bumps_record_version_and_blocks_stale_edit(client) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(client, headers, "行级同步版本", code="SYNC-VERSION")
    record = await _move_plan(
        client, headers, int(plan["id"]), "TR-SYNC-VERSION", purchase_order_no="PO-SYNC-VERSION"
    )
    assert record["version"] == 1

    result = await _apply_trace(
        client, headers, "TR-SYNC-VERSION", {"salesperson": "王经理", "status": "已采购"}
    )
    assert result == {"affected_headers": 0, "affected_lines": 1}

    rec = await _record(client, headers, record["line_id"])
    assert rec["version"] == 2
    assert rec["salesperson"] == "王经理"

    stale = await client.patch(
        f"/api/v1/procurement/records/{record['line_id']}",
        headers=headers,
        json={
            "version": int(record["version"]),
            "plan_date": rec["plan_date"],
            "material_code": rec["material_code"],
            "material_name": rec["material_name"],
            "model_spec": rec["model_spec"],
            "unit_name": rec["unit_name"],
            "actual_demand_person": rec["actual_demand_person"],
            "purchase_responsible": rec["purchase_responsible"],
            "purchase_qty": rec["purchase_qty"],
            "usage": rec["usage"],
            "status": rec["status"],
        },
    )
    assert stale.status_code == 409, stale.text
    assert stale.json()["code"] == "VERSION_CONFLICT"
