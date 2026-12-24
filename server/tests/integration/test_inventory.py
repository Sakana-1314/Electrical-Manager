from __future__ import annotations

import asyncio
from datetime import UTC, datetime, timedelta, timezone

import pytest
from httpx import AsyncClient

from tests.conftest import auth_headers, create_stock


def operation_payload(
    request_id: str,
    material_id: int,
    quantity: str,
    occurred_at: str,
    **line_extra: int,
) -> dict[str, object]:
    return {
        "client_request_id": request_id,
        "occurred_at": occurred_at,
        "source_type": "MANUAL",
        "business_reason": "测试库存业务",
        "lines": [{"stock_material_id": material_id, "quantity": quantity, **line_extra}],
    }


@pytest.mark.asyncio
async def test_inbound_reason_defaults_empty_but_outbound_still_requires_it(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers, "业务原因测试")
    payload = {
        "client_request_id": "inbound-without-reason",
        "occurred_at": "2026-07-18T10:00:00+08:00",
        "source_type": "MANUAL",
        "lines": [{"stock_material_id": material_id, "quantity": "1"}],
    }
    inbound = await client.post("/api/v1/warehouse/inventory/inbounds", headers=headers, json=payload)
    assert inbound.status_code == 201, inbound.text
    assert inbound.json()["business_reason"] == ""

    payload["client_request_id"] = "outbound-without-reason"
    outbound = await client.post("/api/v1/warehouse/inventory/outbounds", headers=headers, json=payload)
    assert outbound.status_code == 400
    assert outbound.json()["code"] == "BUSINESS_REASON_REQUIRED"
    assert outbound.json()["message"] == "出库必须填写用途"

    payload["business_reason"] = "测试出库"
    outbound = await client.post("/api/v1/warehouse/inventory/outbounds", headers=headers, json=payload)
    assert outbound.status_code == 400
    assert outbound.json()["code"] == "RECEIVER_REQUIRED"

    payload["receiver_name"] = "测试领用人"
    outbound = await client.post("/api/v1/warehouse/inventory/outbounds", headers=headers, json=payload)
    assert outbound.status_code == 201, outbound.text
    assert outbound.json()["receiver_unit"] is None
    assert outbound.json()["subitem_no"] is None

    changed = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{outbound.json()['id']}",
        headers=headers,
        json={
            "version": outbound.json()["version"],
            "operation_type": "OUTBOUND",
            "occurred_at": payload["occurred_at"],
            "source_type": "MANUAL",
            "business_reason": "检修领用",
            "receiver_unit": "电气检修班",
            "receiver_name": "测试领用人",
            "subitem_no": "01-02",
            "lines": payload["lines"],
        },
    )
    assert changed.status_code == 200, changed.text
    assert changed.json()["receiver_unit"] == "电气检修班"
    assert changed.json()["subitem_no"] == "01-02"


@pytest.mark.asyncio
async def test_idempotency_negative_stock_and_permissions(client: AsyncClient) -> None:
    warehouse = await auth_headers(client, "warehouse")
    readonly = await auth_headers(client, "readonly")
    forbidden = await client.post(
        "/api/v1/warehouse/materials",
        headers=readonly,
        json={
            "name": "无权限物资",
            "model_spec": "无",
            "unit_name": "个",
            "image_ids": [],
        },
    )
    assert forbidden.status_code == 403

    material_id = await create_stock(client, warehouse)
    payload = operation_payload("inbound-idempotent", material_id, "5", "2026-07-17T10:00:00+08:00")
    first = await client.post("/api/v1/warehouse/inventory/inbounds", headers=warehouse, json=payload)
    second = await client.post("/api/v1/warehouse/inventory/inbounds", headers=warehouse, json=payload)
    assert first.status_code == second.status_code == 201
    assert first.json()["id"] == second.json()["id"]

    outbound = await client.post(
        "/api/v1/warehouse/inventory/outbounds",
        headers=warehouse,
        json=operation_payload("outbound-too-much", material_id, "6", "2026-07-17T11:00:00+08:00")
        | {"receiver_name": "测试领用人"},
    )
    assert outbound.status_code == 201, outbound.text
    detail = await client.get(f"/api/v1/warehouse/materials/{material_id}", headers=warehouse)
    assert detail.json()["current_qty"] == "-1"


@pytest.mark.asyncio
async def test_edit_historical_operation_replays_snapshots(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers)
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("history-in", material_id, "10", "2026-07-17T10:00:00+08:00"),
    )
    outbound = await client.post(
        "/api/v1/warehouse/inventory/outbounds",
        headers=headers,
        json=operation_payload("history-out", material_id, "3", "2026-07-18T10:00:00+08:00")
        | {"receiver_name": "测试领用人"},
    )
    assert inbound.status_code == outbound.status_code == 201

    changed = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{inbound.json()['id']}",
        headers=headers,
        json={
            "version": inbound.json()["version"],
            "operation_type": "INBOUND",
            "occurred_at": "2026-07-17T10:00:00+08:00",
            "source_type": "MANUAL",
            "business_reason": "历史入库改为 5",
            "lines": [{"stock_material_id": material_id, "quantity": "5"}],
        },
    )
    assert changed.status_code == 200, changed.text
    assert changed.json()["lines"][0]["id"] == inbound.json()["lines"][0]["id"]

    stale = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{inbound.json()['id']}",
        headers=headers,
        json={
            "version": inbound.json()["version"],
            "operation_type": "INBOUND",
            "occurred_at": "2026-07-17T10:00:00+08:00",
            "source_type": "MANUAL",
            "business_reason": "过期版本修改",
            "lines": [{"stock_material_id": material_id, "quantity": "1"}],
        },
    )
    assert stale.status_code == 409, stale.text
    assert stale.json()["code"] == "VERSION_CONFLICT"

    later = await client.get(
        f"/api/v1/warehouse/inventory/operations/{outbound.json()['id']}", headers=headers
    )
    assert later.json()["lines"][0]["before_qty"] == "5"
    assert later.json()["lines"][0]["after_qty"] == "2"

    changed_again = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{changed.json()['id']}",
        headers=headers,
        json={
            "version": changed.json()["version"],
            "operation_type": "INBOUND",
            "occurred_at": "2026-07-17T10:00:00+08:00",
            "source_type": "MANUAL",
            "business_reason": "会造成负库存",
            "lines": [{"stock_material_id": material_id, "quantity": "2"}],
        },
    )
    assert changed_again.status_code == 200, changed_again.text
    later = await client.get(
        f"/api/v1/warehouse/inventory/operations/{outbound.json()['id']}", headers=headers
    )
    assert later.json()["lines"][0]["before_qty"] == "2"
    assert later.json()["lines"][0]["after_qty"] == "-1"
    detail = await client.get(f"/api/v1/warehouse/materials/{material_id}", headers=headers)
    assert detail.json()["current_qty"] == "-1"

    changed_outbound = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{outbound.json()['id']}",
        headers=headers,
        json={
            "version": outbound.json()["version"],
            "operation_type": "OUTBOUND",
            "occurred_at": "2026-07-18T10:00:00+08:00",
            "source_type": "MANUAL",
            "business_reason": "扩大负库存",
            "receiver_name": "测试领用人",
            "lines": [{"stock_material_id": material_id, "quantity": "5"}],
        },
    )
    assert changed_outbound.status_code == 200, changed_outbound.text
    assert changed_outbound.json()["lines"][0]["id"] == outbound.json()["lines"][0]["id"]
    assert changed_outbound.json()["lines"][0]["before_qty"] == "2"
    assert changed_outbound.json()["lines"][0]["after_qty"] == "-3"
    detail = await client.get(f"/api/v1/warehouse/materials/{material_id}", headers=headers)
    assert detail.json()["current_qty"] == "-3"


@pytest.mark.asyncio
async def test_concurrent_outbound_allows_negative_without_lost_updates(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers)
    await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("concurrent-in", material_id, "5", "2026-07-17T10:00:00+08:00"),
    )

    async def outbound(request_id: str):
        return await client.post(
            "/api/v1/warehouse/inventory/outbounds",
            headers=headers,
            json=operation_payload(request_id, material_id, "4", "2026-07-17T11:00:00+08:00")
            | {"receiver_name": "测试领用人"},
        )

    # 并发出库：SELECT ... FOR UPDATE 串行化后不会丢失扣减。
    responses = await asyncio.gather(outbound("concurrent-a"), outbound("concurrent-b"))
    assert [response.status_code for response in responses] == [201, 201]
    detail = await client.get(f"/api/v1/warehouse/materials/{material_id}", headers=headers)
    assert detail.json()["current_qty"] == "-3"


@pytest.mark.asyncio
async def test_stock_material_search_supports_or_terms(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    first_id = await create_stock(client, headers, "交流接触器")
    second = await client.post(
        "/api/v1/warehouse/materials",
        headers=headers,
        json={
            "name": "温度传感器",
            "alias": "温感",
            "model_spec": "PT100",
            "unit_name": "个",
            "remark": "测试 OR 查询",
            "image_ids": [],
        },
    )
    assert second.status_code == 201, second.text

    materials = await client.get(
        "/api/v1/warehouse/materials", headers=headers, params={"keyword": "交流|温感"}
    )
    assert materials.status_code == 200, materials.text
    assert {item["id"] for item in materials.json()["items"]} == {
        first_id,
        second.json()["id"],
    }

    balances = await client.get(
        "/api/v1/warehouse/inventory/balances", headers=headers, params={"keyword": "交流｜温感"}
    )
    assert balances.status_code == 200, balances.text
    assert {item["stock_material_id"] for item in balances.json()["items"]} == {
        first_id,
        second.json()["id"],
    }
    assert next(
        item
        for item in balances.json()["items"]
        if item["stock_material_id"] == second.json()["id"]
    )["alias"] == "温感"


@pytest.mark.asyncio
async def test_stock_material_delete_requires_no_operation_records(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    deletable_id = await create_stock(client, headers, "可删除物资")
    deletable = await client.get(f"/api/v1/warehouse/materials/{deletable_id}", headers=headers)
    assert deletable.status_code == 200, deletable.text
    assert deletable.json()["has_operation_records"] is False

    deleted = await client.delete(
        f"/api/v1/warehouse/materials/{deletable_id}",
        headers={**headers, "If-Match": str(deletable.json()["version"])},
    )
    assert deleted.status_code == 204, deleted.text
    missing = await client.get(f"/api/v1/warehouse/materials/{deletable_id}", headers=headers)
    assert missing.status_code == 400
    assert missing.json()["code"] == "NOT_FOUND"

    protected_id = await create_stock(client, headers, "有操作记录物资")
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload(
            "delete-protected-material",
            protected_id,
            "1",
            "2026-07-24T10:00:00+08:00",
        ),
    )
    assert inbound.status_code == 201, inbound.text
    protected = await client.get(f"/api/v1/warehouse/materials/{protected_id}", headers=headers)
    assert protected.status_code == 200, protected.text
    assert protected.json()["has_operation_records"] is True

    rejected = await client.delete(
        f"/api/v1/warehouse/materials/{protected_id}",
        headers={**headers, "If-Match": str(protected.json()["version"])},
    )
    assert rejected.status_code == 409, rejected.text
    assert rejected.json()["code"] == "STOCK_MATERIAL_IN_USE"


def reverse_payload(request_id: str, material_id: int, quantity: str) -> dict[str, object]:
    return {
        "client_request_id": request_id,
        "reason": "测试冲销",
        "lines": [{"stock_material_id": material_id, "quantity": quantity}],
    }


@pytest.mark.asyncio
async def test_partial_reverse_multiple_times_and_overage_rejected(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers, "冲销测试物资")
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("rev-in-10", material_id, "10", "2026-07-25T10:00:00+08:00"),
    )
    assert inbound.status_code == 201, inbound.text
    original = inbound.json()

    # 1) 部分冲销 3
    rev1 = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-1", material_id, "3"),
    )
    assert rev1.status_code == 200, rev1.text
    rev1_body = rev1.json()
    assert rev1_body["operation_type"] == "OUTBOUND"
    assert rev1_body["source_type"] == "REVERSAL"
    assert rev1_body["reversal_of_id"] == original["id"]
    assert rev1_body["is_reversed"] is True
    assert rev1_body["lines"][0]["quantity"] == "3"
    assert rev1_body["lines"][0]["remaining_qty"] == "3"

    # 原流水剩余量回退为 7，且原流水本身不是冲销流水
    detail = await client.get(f"/api/v1/warehouse/inventory/operations/{original['id']}", headers=headers)
    assert detail.status_code == 200, detail.text
    assert detail.json()["lines"][0]["remaining_qty"] == "7"
    assert detail.json()["is_reversed"] is False

    # 余额 = 10 - 3 = 7
    balance = await client.get(f"/api/v1/warehouse/inventory/balances/{material_id}", headers=headers)
    assert balance.status_code == 200, balance.text
    assert balance.json()["current_qty"] == "7"

    # 2) 再次冲销 4，可多次冲销
    rev2 = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-2", material_id, "4"),
    )
    assert rev2.status_code == 200, rev2.text
    assert rev2.json()["reversal_of_id"] == original["id"]
    assert rev2.json()["id"] != rev1_body["id"]
    detail = await client.get(f"/api/v1/warehouse/inventory/operations/{original['id']}", headers=headers)
    assert detail.json()["lines"][0]["remaining_qty"] == "3"
    balance = await client.get(f"/api/v1/warehouse/inventory/balances/{material_id}", headers=headers)
    assert balance.json()["current_qty"] == "3"

    # 3) 超量拒绝：剩余 3，冲 5
    over = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-over", material_id, "5"),
    )
    assert over.status_code == 409, over.text
    assert over.json()["code"] == "INSUFFICIENT_QUANTITY"

    # 4) 冲销行不在原流水内
    other = await create_stock(client, headers, "无关物资")
    invalid = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-invalid", other, "1"),
    )
    assert invalid.status_code == 400, invalid.text
    assert invalid.json()["code"] == "INVALID_REVERSAL_LINE"


@pytest.mark.asyncio
async def test_reverse_inbound_after_full_consume_marks_reversed(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers, "冲销标记测试")
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("rev-mark-in", material_id, "10", "2026-07-26T10:00:00+08:00"),
    )
    assert inbound.status_code == 201, inbound.text
    original = inbound.json()
    rev = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-mark", material_id, "10"),
    )
    assert rev.status_code == 200, rev.text
    assert rev.json()["is_reversed"] is True
    detail = await client.get(f"/api/v1/warehouse/inventory/operations/{original['id']}", headers=headers)
    assert detail.json()["lines"][0]["remaining_qty"] == "0"
    # 原流水本身不是冲销流水，is_reversed 为 False；是否已冲完由 remaining_qty 决定
    assert detail.json()["is_reversed"] is False
    balance = await client.get(f"/api/v1/warehouse/inventory/balances/{material_id}", headers=headers)
    assert balance.json()["current_qty"] == "0"


async def test_reversal_record_cannot_be_reversed_again(client: AsyncClient) -> None:
    """冲销记录本身不能再冲销：前端隐藏按钮，接口也必须拒绝（防绕过页面直接调接口）。"""
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers, "二次冲销防护测试")
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("rev-guard-in", material_id, "10", "2026-07-26T12:00:00+08:00"),
    )
    assert inbound.status_code == 201, inbound.text
    original = inbound.json()

    reversed_once = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-guard-1", material_id, "4"),
    )
    assert reversed_once.status_code == 200, reversed_once.text
    reversal_id = reversed_once.json()["id"]

    # 1) 对「冲销记录」再冲销 → 409 + REVERSAL_NOT_ALLOWED
    second = await client.post(
        f"/api/v1/warehouse/inventory/operations/{reversal_id}/reverse",
        headers=headers,
        json=reverse_payload("rev-guard-2", material_id, "4"),
    )
    assert second.status_code == 409, second.text
    assert second.json()["code"] == "REVERSAL_NOT_ALLOWED"

    # 2) 原流水仍可继续冲销剩余数量（未被上面的拒绝影响）
    rest = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-guard-3", material_id, "6"),
    )
    assert rest.status_code == 200, rest.text
    detail = await client.get(f"/api/v1/warehouse/inventory/operations/{original['id']}", headers=headers)
    assert detail.json()["lines"][0]["remaining_qty"] == "0"
    balance = await client.get(f"/api/v1/warehouse/inventory/balances/{material_id}", headers=headers)
    assert balance.json()["current_qty"] == "0"

    # 3) 幂等重放同一 client_request_id 仍返回既有冲销流水，不受新校验影响
    replay = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("rev-guard-1", material_id, "4"),
    )
    assert replay.status_code == 200, replay.text
    assert replay.json()["id"] == reversal_id


def update_operation_payload(
    version: int,
    material_id: int,
    quantity: str,
    occurred_at: str,
    business_reason: str = "修改入库",
) -> dict[str, object]:
    return {
        "version": version,
        "operation_type": "INBOUND",
        "occurred_at": occurred_at,
        "source_type": "MANUAL",
        "business_reason": business_reason,
        "lines": [{"stock_material_id": material_id, "quantity": quantity}],
    }


@pytest.mark.asyncio
async def test_edit_partially_reversed_operation_recomputes_remaining(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers, "冲销后编辑测试")
    occurred = (datetime.now(UTC) - timedelta(days=2)).replace(microsecond=0).isoformat()
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("edit-rev-in", material_id, "10", occurred),
    )
    assert inbound.status_code == 201, inbound.text
    original = inbound.json()
    rev = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("edit-rev-1", material_id, "3"),
    )
    assert rev.status_code == 200, rev.text

    # 10 → 5：剩余可冲 = 5 - 3 = 2
    smaller = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{original['id']}",
        headers=headers,
        json=update_operation_payload(original["version"], material_id, "5", occurred),
    )
    assert smaller.status_code == 200, smaller.text
    assert smaller.json()["lines"][0]["remaining_qty"] == "2"

    # 5 → 12：剩余可冲 = 12 - 3 = 9
    larger = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{original['id']}",
        headers=headers,
        json=update_operation_payload(smaller.json()["version"], material_id, "12", occurred),
    )
    assert larger.status_code == 200, larger.text
    assert larger.json()["lines"][0]["remaining_qty"] == "9"

    # 不能改到小于已冲销量 3
    rejected = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{original['id']}",
        headers=headers,
        json=update_operation_payload(larger.json()["version"], material_id, "2", occurred),
    )
    assert rejected.status_code == 409, rejected.text
    assert rejected.json()["code"] == "QUANTITY_BELOW_REVERSED"

    detail = await client.get(f"/api/v1/warehouse/inventory/operations/{original['id']}", headers=headers)
    assert detail.json()["lines"][0]["remaining_qty"] == "9"
    balance = await client.get(f"/api/v1/warehouse/inventory/balances/{material_id}", headers=headers)
    assert balance.json()["current_qty"] == "9"


@pytest.mark.asyncio
async def test_reversal_operation_cannot_be_edited(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers, "冲销单编辑防护")
    occurred = (datetime.now(UTC) - timedelta(days=2)).replace(microsecond=0).isoformat()
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("edit-reversal-in", material_id, "10", occurred),
    )
    assert inbound.status_code == 201, inbound.text
    original = inbound.json()
    rev = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("edit-reversal-1", material_id, "3"),
    )
    assert rev.status_code == 200, rev.text
    reversal = rev.json()

    edited = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{reversal['id']}",
        headers=headers,
        json={
            "version": reversal["version"],
            "operation_type": "OUTBOUND",
            "occurred_at": reversal["occurred_at"],
            "source_type": "REVERSAL",
            "business_reason": "尝试编辑冲销单",
            "lines": [{"stock_material_id": material_id, "quantity": "8"}],
        },
    )
    assert edited.status_code == 409, edited.text
    assert edited.json()["code"] == "REVERSAL_NOT_ALLOWED"

    detail = await client.get(f"/api/v1/warehouse/inventory/operations/{original['id']}", headers=headers)
    assert detail.json()["lines"][0]["remaining_qty"] == "7"


@pytest.mark.asyncio
async def test_edit_original_time_cannot_cross_reversal(client: AsyncClient) -> None:
    headers = await auth_headers(client, "warehouse")
    material_id = await create_stock(client, headers, "冲销时间顺序防护")
    occurred = (datetime.now(UTC) - timedelta(days=2)).replace(microsecond=0).isoformat()
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=headers,
        json=operation_payload("edit-time-in", material_id, "10", occurred),
    )
    assert inbound.status_code == 201, inbound.text
    original = inbound.json()
    rev = await client.post(
        f"/api/v1/warehouse/inventory/operations/{original['id']}/reverse",
        headers=headers,
        json=reverse_payload("edit-time-rev", material_id, "3"),
    )
    assert rev.status_code == 200, rev.text

    future = (datetime.now(UTC) + timedelta(days=1)).replace(microsecond=0).isoformat()
    rejected = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{original['id']}",
        headers=headers,
        json=update_operation_payload(original["version"], material_id, "10", future),
    )
    assert rejected.status_code == 422, rejected.text
    assert rejected.json()["code"] == "VALIDATION_ERROR"

    earlier = (datetime.now(UTC) - timedelta(days=3)).replace(microsecond=0).isoformat()
    allowed = await client.patch(
        f"/api/v1/warehouse/inventory/operations/{original['id']}",
        headers=headers,
        json=update_operation_payload(original["version"], material_id, "10", earlier),
    )
    assert allowed.status_code == 200, allowed.text
