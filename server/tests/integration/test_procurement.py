from __future__ import annotations

import asyncio
from datetime import date, datetime, timedelta
from decimal import Decimal
from io import BytesIO
from typing import Any
from urllib.parse import unquote

import pytest
from httpx import AsyncClient
from openpyxl import load_workbook
from PIL import Image
from sqlalchemy import select, text

from tests.conftest import (
    SECOND_PROJECT_ID,
    auth_headers,
    await_export_job,
    create_stock,
    project_session,
)
from tests.testkit.constants import SHANGHAI
from tests.testkit.models import (
    HuaXingInventory,
    PurchaseMaterial,
    PurchaseRequest,
    PurchaseRequestLine,
)


async def create_purchase_plan(
    client: AsyncClient,
    headers: dict[str, str],
    name: str,
    *,
    code: str | None = None,
    category: str = "备品备件",
    planned_qty: str = "5",
    model_spec: str = "M60-2P 5A",
    actual_demand_person: str = "车间员工张三",
    purchase_responsible: str = "李工",
    subitem_no: str | None = "01-01",
    plan_date: str = "2026-07-01",
    image_ids: list[str] | None = None,
    usage: str = "控制柜检修",
    urgency: str | None = None,
) -> dict[str, object]:
    body: dict[str, object] = {
        "plan_date": plan_date,
        "material_code": code,
        "category": category,
        "name": name,
        "model_spec": model_spec,
        "unit_name": "个",
        "actual_demand_person": actual_demand_person,
        "purchase_responsible": purchase_responsible,
        "planned_qty": planned_qty,
        "usage": usage,
        "subitem_no": subitem_no,
        "remark": "新计划",
        "image_ids": image_ids or [],
    }
    if urgency is not None:
        body["urgency"] = urgency
    response = await client.post(
        "/api/v1/procurement/plans",
        headers=headers,
        json=body,
    )
    assert response.status_code == 201, response.text
    result = response.json()
    assert result["planned_qty"] == planned_qty
    assert result["purchase_responsible"] == purchase_responsible
    assert result["category"] == category
    assert result["plan_date"] == plan_date
    assert result["status"] == "正常"
    assert "code_state" not in result
    return result


@pytest.mark.asyncio
async def test_purchase_plan_status_filter_and_batch_archive(client: AsyncClient) -> None:
    purchase_headers = await auth_headers(client, "purchase")
    admin_headers = await auth_headers(client, "admin")
    normal = await create_purchase_plan(client, purchase_headers, "正常申购计划")
    deferred = await create_purchase_plan(client, purchase_headers, "暂不申购计划")
    archived = await create_purchase_plan(client, purchase_headers, "待归档申购计划")

    deferred_response = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=purchase_headers,
        json={
            "materials": [{"id": deferred["id"], "version": deferred["version"]}],
            "status": "暂不申购",
        },
    )
    assert deferred_response.status_code == 200, deferred_response.text
    assert deferred_response.json()[0]["status"] == "暂不申购"

    archive_response = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=admin_headers,
        json={
            "materials": [{"id": archived["id"], "version": archived["version"]}],
            "status": "已归档",
        },
    )
    assert archive_response.status_code == 200, archive_response.text
    assert archive_response.json()[0]["status"] == "已归档"
    archived_row = archive_response.json()[0]

    normal_list = await client.get(
        "/api/v1/procurement/plans",
        headers=purchase_headers,
        params={"status": "正常"},
    )
    deferred_list = await client.get(
        "/api/v1/procurement/plans",
        headers=purchase_headers,
        params={"status": "暂不申购"},
    )
    multi_status_list = await client.get(
        "/api/v1/procurement/plans",
        headers=purchase_headers,
        params=[("status", "正常"), ("status", "暂不申购")],
    )
    archived_list = await client.get(
        "/api/v1/procurement/plans",
        headers=purchase_headers,
        params={"status": "已归档"},
    )
    purchase_list = await client.get("/api/v1/procurement/plans", headers=purchase_headers)
    admin_archived_list = await client.get(
        "/api/v1/procurement/plans",
        headers=admin_headers,
        params={"status": "已归档"},
    )
    admin_all_list = await client.get("/api/v1/procurement/plans", headers=admin_headers)

    assert {item["id"] for item in normal_list.json()["items"]} == {normal["id"]}
    assert {item["id"] for item in deferred_list.json()["items"]} == {deferred["id"]}
    assert {item["id"] for item in multi_status_list.json()["items"]} == {
        normal["id"],
        deferred["id"],
    }
    assert archived_list.status_code == 403
    assert archived_list.json()["code"] == "ARCHIVED_PURCHASE_PLAN_FORBIDDEN"
    assert {item["id"] for item in purchase_list.json()["items"]} == {normal["id"]}
    assert {item["id"] for item in admin_archived_list.json()["items"]} == {archived["id"]}
    assert {item["id"] for item in admin_all_list.json()["items"]} == {
        normal["id"],
        deferred["id"],
        archived["id"],
    }
    forbidden_detail = await client.get(
        f"/api/v1/procurement/plans/{archived['id']}", headers=purchase_headers
    )
    assert forbidden_detail.status_code == 403
    admin_detail = await client.get(
        f"/api/v1/procurement/plans/{archived['id']}", headers=admin_headers
    )
    assert admin_detail.status_code == 200

    # 归档计划的写入保护：非管理员不能归档、修改、删除或转入已归档计划
    non_admin_archive = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=purchase_headers,
        json={
            "materials": [{"id": normal["id"], "version": normal["version"]}],
            "status": "已归档",
        },
    )
    assert non_admin_archive.status_code == 403, non_admin_archive.text
    assert non_admin_archive.json()["code"] == "ARCHIVED_PURCHASE_PLAN_WRITE_FORBIDDEN"

    for response in (
        await client.patch(
            "/api/v1/procurement/plans/batch",
            headers=purchase_headers,
            json={
                "materials": [{"id": archived["id"], "version": archived_row["version"]}],
                "status": "正常",
            },
        ),
        await client.delete(
            f"/api/v1/procurement/plans/{archived['id']}",
            headers={**purchase_headers, "If-Match": str(archived_row["version"])},
        ),
        await client.post(
            f"/api/v1/procurement/plans/{archived['id']}/move-to-record",
            headers=purchase_headers,
            json={"purchase_date": "2026-07-18"},
        ),
    ):
        assert response.status_code == 403, response.text
        assert response.json()["code"] == "ARCHIVED_PURCHASE_PLAN_WRITE_FORBIDDEN"

    invalid = await client.get(
        "/api/v1/procurement/plans",
        headers=purchase_headers,
        params={"status": "已取消"},
    )
    assert invalid.status_code == 422


@pytest.mark.asyncio
async def test_empty_purchase_people_use_backslash_placeholder(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    response = await client.post(
        "/api/v1/procurement/plans",
        headers=headers,
        json={
            "plan_date": "2026-07-21",
            "name": "空负责人测试",
            "model_spec": "TEST-EMPTY",
            "unit_name": "个",
            "planned_qty": "1",
            "usage": "空值占位符测试",
            "image_ids": [],
        },
    )

    assert response.status_code == 201, response.text
    result = response.json()
    assert result["actual_demand_person"] == "\\"
    assert result["purchase_responsible"] == "\\"

    empty_people = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"empty_actual_demand_person": True},
    )
    assert empty_people.status_code == 200, empty_people.text
    assert [item["id"] for item in empty_people.json()["items"]] == [result["id"]]

    filter_options = await client.get(
        "/api/v1/procurement/plans/filter-options",
        headers=headers,
    )
    assert filter_options.status_code == 200, filter_options.text
    assert "\\" not in filter_options.json()["actual_demand_persons"]


@pytest.mark.asyncio
async def test_purchase_plan_subitem_filters_support_all_exact_and_empty(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "一号子项计划", subitem_no="01-01")
    second = await create_purchase_plan(client, headers, "二号子项计划", subitem_no="02-02")
    empty = await create_purchase_plan(client, headers, "空子项计划", subitem_no=None)

    options = await client.get(
        "/api/v1/procurement/plans/filter-options",
        headers=headers,
    )
    assert options.status_code == 200, options.text
    assert options.json()["subitem_nos"] == ["01-01", "02-02"]

    exact = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"subitem_no": "02-02"},
    )
    assert [item["id"] for item in exact.json()["items"]] == [second["id"]]

    empty_result = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"empty_subitem_no": True},
    )
    assert [item["id"] for item in empty_result.json()["items"]] == [empty["id"]]

    all_result = await client.get(
        "/api/v1/procurement/plans", headers=headers
    )
    assert {item["id"] for item in all_result.json()["items"]} == {
        first["id"],
        second["id"],
        empty["id"],
    }


@pytest.mark.asyncio
async def test_purchase_record_subitem_filters_support_exact_and_empty(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first_plan = await create_purchase_plan(
        client, headers, "记录一号子项", code="DQ-SUB-R1", subitem_no="01-01"
    )
    second_plan = await create_purchase_plan(
        client, headers, "记录二号子项", code="DQ-SUB-R2", subitem_no="02-02"
    )
    empty_plan = await create_purchase_plan(
        client, headers, "记录空子项", code="DQ-SUB-R3", subitem_no=None
    )
    first = await move_to_record(client, headers, int(first_plan["id"]))
    second = await move_to_record(client, headers, int(second_plan["id"]))
    empty = await move_to_record(client, headers, int(empty_plan["id"]))

    options = await client.get("/api/v1/procurement/records/filter-options", headers=headers)
    assert options.status_code == 200, options.text
    assert options.json()["subitem_nos"] == ["01-01", "02-02"]

    exact = await client.get(
        "/api/v1/procurement/records", headers=headers, params={"subitem_no": "02-02"}
    )
    assert [item["line_id"] for item in exact.json()["items"]] == [second["line_id"]]

    empty_result = await client.get(
        "/api/v1/procurement/records", headers=headers, params={"empty_subitem_no": True}
    )
    assert [item["line_id"] for item in empty_result.json()["items"]] == [empty["line_id"]]

    all_records = await client.get("/api/v1/procurement/records", headers=headers)
    assert {item["line_id"] for item in all_records.json()["items"]} == {
        first["line_id"],
        second["line_id"],
        empty["line_id"],
    }


@pytest.mark.asyncio
async def test_purchase_record_usage_filter_supports_keyword_and_export(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    furnace_plan = await create_purchase_plan(
        client,
        headers,
        "回转窑备件",
        code="DQ-USE-R1",
        usage="1#回转窑控制柜检修备件补充",
    )
    instrument_plan = await create_purchase_plan(
        client,
        headers,
        "仪表柜保险",
        code="DQ-USE-R2",
        usage="仪表柜保险批量更换",
    )
    furnace = await move_to_record(client, headers, int(furnace_plan["id"]))
    instrument = await move_to_record(client, headers, int(instrument_plan["id"]))

    matched = await client.get(
        "/api/v1/procurement/records", headers=headers, params={"usage": "回转窑"}
    )
    assert matched.status_code == 200, matched.text
    assert [item["line_id"] for item in matched.json()["items"]] == [furnace["line_id"]]

    # 同一参数内支持 | / ｜ 分隔多关键字（OR），与其它模糊筛选一致
    either = await client.get(
        "/api/v1/procurement/records", headers=headers, params={"usage": "回转窑|仪表柜"}
    )
    assert either.status_code == 200, either.text
    assert {item["line_id"] for item in either.json()["items"]} == {
        furnace["line_id"],
        instrument["line_id"],
    }

    missing = await client.get(
        "/api/v1/procurement/records", headers=headers, params={"usage": "不存在的用途"}
    )
    assert missing.status_code == 200, missing.text
    assert missing.json()["items"] == []

    export = await client.post(
        "/api/v1/procurement/records/export-results",
        headers=headers,
        json={"columns": ["material_name", "usage"], "usage": "回转窑"},
    )
    assert export.status_code == 202, export.text
    job = await await_export_job(client, headers, export.json()["id"])
    assert job["status"] == "SUCCEEDED"
    assert job["file_uuid"]
    file = await client.get(f"/api/v1/procurement/export-jobs/files/{job['file_uuid']}")
    assert file.status_code == 200, file.text
    sheet = load_workbook(BytesIO(file.content)).active
    assert sheet.max_row == 2
    assert sheet["A2"].value == furnace["material_name"]
    assert sheet["B2"].value == furnace["usage"]


@pytest.mark.asyncio
async def test_purchase_lists_support_field_like_and_person_filters(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(
        client,
        headers,
        "智能断路器",
        code="DQ-FILTER-001",
        model_spec="DZ47-2P 5A",
        actual_demand_person="张三",
        purchase_responsible="李工",
    )
    second = await create_purchase_plan(
        client,
        headers,
        "交流接触器",
        code="DQ-FILTER-002",
        model_spec="CJX2-18 220V",
        actual_demand_person="李四",
        purchase_responsible="王工",
    )

    plan_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"search_field": "name", "search_value": "断路"},
    )
    assert plan_search.status_code == 200, plan_search.text
    assert [item["id"] for item in plan_search.json()["items"]] == [first["id"]]

    person_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"purchase_responsible": "王"},
    )
    assert person_search.status_code == 200, person_search.text
    assert [item["id"] for item in person_search.json()["items"]] == [second["id"]]

    combined_plan_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={
            "name": "断路",
            "model_spec": "2P",
            "purchase_responsible": "李",
        },
    )
    assert combined_plan_search.status_code == 200, combined_plan_search.text
    assert [item["id"] for item in combined_plan_search.json()["items"]] == [first["id"]]

    mismatched_plan_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"name": "断路", "purchase_responsible": "王"},
    )
    assert mismatched_plan_search.status_code == 200, mismatched_plan_search.text
    assert mismatched_plan_search.json()["items"] == []

    plan_options = await client.get(
        "/api/v1/procurement/plans/filter-options",
        headers=headers,
    )
    assert plan_options.status_code == 200, plan_options.text
    assert set(plan_options.json()["actual_demand_persons"]) == {"张三", "李四"}
    assert set(plan_options.json()["purchase_responsibles"]) == {"李工", "王工"}

    first_record = await move_to_record(
        client, headers, int(first["id"]), trace_no="TRACE-LIKE-001"
    )
    second_record = await move_to_record(
        client,
        headers,
        int(second["id"]),
        trace_no="TRACE-OTHER-002",
        salesperson="钱经理",
    )
    async with project_session() as session:
        line = await session.get(PurchaseRequestLine, int(first_record["line_id"]))
        assert line is not None
        line.status = ""
        await session.commit()

    record_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={
            "search_field": "trace_no",
            "search_value": "LIKE-00",
            "actual_demand_person": "张",
            "page_size": 10,
        },
    )
    assert record_search.status_code == 200, record_search.text
    assert record_search.json()["page_size"] == 10
    assert [item["line_id"] for item in record_search.json()["items"]] == [first_record["line_id"]]

    combined_record_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={
            "name": "接触",
            "model_spec": "220V",
            "purchase_responsible": "王",
            "salesperson": "钱",
        },
    )
    assert combined_record_search.status_code == 200, combined_record_search.text
    assert [item["line_id"] for item in combined_record_search.json()["items"]] == [
        second_record["line_id"]
    ]

    salesperson_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"salesperson": "钱"},
    )
    assert salesperson_search.status_code == 200, salesperson_search.text
    assert [item["line_id"] for item in salesperson_search.json()["items"]] == [
        second_record["line_id"]
    ]

    number_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={
            "purchase_order_no": "SG-2026",
            "trace_no": "OTHER-002",
        },
    )
    assert number_search.status_code == 200, number_search.text
    assert [item["line_id"] for item in number_search.json()["items"]] == [
        second_record["line_id"]
    ]

    mismatched_number_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={
            "purchase_order_no": "SG-2026",
            "trace_no": "LIKE-001",
            "name": "接触器",
        },
    )
    assert mismatched_number_search.status_code == 200, mismatched_number_search.text
    assert mismatched_number_search.json()["items"] == []

    record_options = await client.get("/api/v1/procurement/records/filter-options", headers=headers)
    assert record_options.status_code == 200, record_options.text
    assert set(record_options.json()["actual_demand_persons"]) == {"张三", "李四"}
    assert set(record_options.json()["salespersons"]) == {"赵经理", "钱经理"}
    assert record_options.json()["statuses"] == ["已申购"]

    selected_status = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"status": "已申购"},
    )
    assert selected_status.status_code == 200, selected_status.text
    assert [item["line_id"] for item in selected_status.json()["items"]] == [
        second_record["line_id"]
    ]

    empty_status = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"empty_status": True},
    )
    assert empty_status.status_code == 200, empty_status.text
    assert [item["line_id"] for item in empty_status.json()["items"]] == [first_record["line_id"]]


async def move_to_record(
    client: AsyncClient,
    headers: dict[str, str],
    plan_id: int,
    trace_no: str | None = "ZS-2026-001",
    salesperson: str = "赵经理",
    purchase_order_no: str | None = "SG-2026-001",
) -> dict[str, object]:
    response = await client.post(
        f"/api/v1/procurement/plans/{plan_id}/move-to-record",
        headers=headers,
        json={
            "purchase_order_no": purchase_order_no,
            "trace_no": trace_no,
            "contract_no": "HT-2026-001",
            "vessel_no": "VESSEL-01",
            "consolidation_date": "2026-07-19",
            "consolidation_port": "上海港",
            "sailing_date": "2026-07-20",
            "contract_sign_date": "2026-07-15",
            "purchase_date": "2026-07-18",
            "salesperson": salesperson,
            "status": "已申购",
            "record_remark": "供应商信息待补充",
        },
    )
    assert response.status_code == 200, response.text
    return response.json()


@pytest.mark.asyncio
async def test_purchase_records_default_to_purchase_and_trace_number_order(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    order_numbers = (
        ("ORDER-B", "TRACE-A"),
        ("ORDER-A", "TRACE-C"),
        ("ORDER-A", None),
        ("ORDER-A", "TRACE-A"),
        (None, "TRACE-Z"),
    )
    for index, (purchase_order_no, trace_no) in enumerate(order_numbers, start=1):
        plan = await create_purchase_plan(
            client,
            headers,
            f"追溯号排序物料-{index}",
            code=f"TRACE-SORT-{index}",
        )
        await move_to_record(
            client,
            headers,
            int(plan["id"]),
            trace_no=trace_no,
            purchase_order_no=purchase_order_no,
        )

    response = await client.get("/api/v1/procurement/records", headers=headers)

    assert response.status_code == 200, response.text
    assert [
        (item["purchase_order_no"], item["trace_no"])
        for item in response.json()["items"]
    ] == [
        ("ORDER-B", "TRACE-A"),
        ("ORDER-A", "TRACE-C"),
        ("ORDER-A", "TRACE-A"),
        ("ORDER-A", None),
        (None, "TRACE-Z"),
    ]

    first_page = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"page": 1, "page_size": 2},
    )
    assert first_page.status_code == 200, first_page.text
    assert [
        (item["purchase_order_no"], item["trace_no"])
        for item in first_page.json()["items"]
    ] == [
        ("ORDER-B", "TRACE-A"),
        ("ORDER-A", "TRACE-C"),
    ]


@pytest.mark.asyncio
async def test_purchase_plan_list_keeps_display_order_and_ignores_sort_params(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    zebra = await create_purchase_plan(
        client, headers, "Zebra", code="SORT-Z-01", actual_demand_person="甲"
    )
    alpha = await create_purchase_plan(
        client, headers, "Alpha", code="SORT-A-02", actual_demand_person="乙"
    )
    bravo = await create_purchase_plan(
        client, headers, "Bravo", code="SORT-B-03", actual_demand_person="丙"
    )

    # 已移除按列排序：默认按 id 倒序，旧的 sort_by / sort_order 参数不再改变展示顺序。
    for params in (
        {},
        {"sort_by": "name", "sort_order": "asc"},
        {"sort_by": "name", "sort_order": "desc"},
        {"sort_by": "not_a_column"},
    ):
        response = await client.get(
            "/api/v1/procurement/plans",
            headers=headers,
            params=params,
        )
        assert response.status_code == 200, response.text
        assert [item["id"] for item in response.json()["items"]] == [
            bravo["id"],
            alpha["id"],
            zebra["id"],
        ]


@pytest.mark.asyncio
async def test_purchase_record_list_keeps_display_order_and_ignores_sort_params(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "排序物料甲", code="REC-SORT-01")
    second = await create_purchase_plan(client, headers, "排序物料乙", code="REC-SORT-02")
    third = await create_purchase_plan(client, headers, "排序物料丙", code="REC-SORT-03")
    await move_to_record(
        client,
        headers,
        int(first["id"]),
        purchase_order_no="SG-SORT-001",
        trace_no="ZS-SORT-001",
        salesperson="王业务",
    )
    await move_to_record(
        client,
        headers,
        int(second["id"]),
        purchase_order_no="SG-SORT-003",
        trace_no="ZS-SORT-003",
        salesperson="张业务",
    )
    await move_to_record(
        client,
        headers,
        int(third["id"]),
        purchase_order_no="SG-SORT-002",
        trace_no="ZS-SORT-002",
        salesperson="李业务",
    )

    for params in (
        {},
        {"sort_by": "purchase_order_no", "sort_order": "desc"},
        {"sort_by": "purchase_order_no", "sort_order": "asc"},
        {"sort_by": "not_a_column"},
    ):
        response = await client.get(
            "/api/v1/procurement/records",
            headers=headers,
            params=params,
        )
        assert response.status_code == 200, response.text
        assert [item["purchase_order_no"] for item in response.json()["items"]] == [
            "SG-SORT-003",
            "SG-SORT-002",
            "SG-SORT-001",
        ]


@pytest.mark.asyncio
async def test_purchase_plans_can_reorder_in_default_order(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "Plan-A", code="ORDER-PLAN-1")
    second = await create_purchase_plan(client, headers, "Plan-B", code="ORDER-PLAN-2")
    third = await create_purchase_plan(client, headers, "Plan-C", code="ORDER-PLAN-3")

    # 初始默认顺序：id 倒序。只改当前页的一部分行也能在原有槽位内重排，其余行位置不动。
    response = await client.patch(
        "/api/v1/procurement/plans/order",
        headers=headers,
        json={"ids": [first["id"], third["id"]]},
    )
    assert response.status_code == 204, response.text
    listing = await client.get("/api/v1/procurement/plans", headers=headers)
    assert [item["id"] for item in listing.json()["items"]] == [
        first["id"],
        second["id"],
        third["id"],
    ]

    # 调整后新建的计划 sort_order=0，仍排在最前（与之前「新计划在前」一致）。
    newest = await create_purchase_plan(client, headers, "Plan-D", code="ORDER-PLAN-4")
    listing = await client.get("/api/v1/procurement/plans", headers=headers)
    assert [item["id"] for item in listing.json()["items"]] == [
        newest["id"],
        first["id"],
        second["id"],
        third["id"],
    ]

    # ids 不存在时整体失败且不修改现有序（事务回滚）；重复 id 是参数校验错误。
    missing = await client.patch(
        "/api/v1/procurement/plans/order",
        headers=headers,
        json={"ids": [third["id"], 999999]},
    )
    assert missing.status_code == 400 and missing.json()["code"] == "NOT_FOUND"
    duplicate = await client.patch(
        "/api/v1/procurement/plans/order",
        headers=headers,
        json={"ids": [third["id"], third["id"]]},
    )
    assert duplicate.status_code == 422 and duplicate.json()["code"] == "VALIDATION_ERROR"
    listing = await client.get("/api/v1/procurement/plans", headers=headers)
    assert [item["id"] for item in listing.json()["items"]] == [
        newest["id"],
        first["id"],
        second["id"],
        third["id"],
    ]

    # 项目上下文中不能调整其它项目的计划顺序。
    second_headers = {**headers, "X-Test-Project-Id": str(SECOND_PROJECT_ID)}
    other_project = await create_purchase_plan(
        client, second_headers, "二期顺序计划", code="ORDER-PLAN-OTHER"
    )
    forbidden = await client.patch(
        "/api/v1/procurement/plans/order",
        headers=headers,
        json={"ids": [first["id"], other_project["id"]]},
    )
    assert forbidden.status_code == 400 and forbidden.json()["code"] == "NOT_FOUND"


@pytest.mark.asyncio
async def test_purchase_records_can_reorder_in_default_order(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    first_plan = await create_purchase_plan(client, headers, "记录顺序甲", code="ORDER-REC-1")
    second_plan = await create_purchase_plan(client, headers, "记录顺序乙", code="ORDER-REC-2")
    third_plan = await create_purchase_plan(client, headers, "记录顺序丙", code="ORDER-REC-3")
    await move_to_record(
        client,
        headers,
        int(first_plan["id"]),
        purchase_order_no="ORDER-B",
        trace_no="TRACE-A",
    )
    await move_to_record(
        client,
        headers,
        int(second_plan["id"]),
        purchase_order_no="ORDER-A",
        trace_no="TRACE-C",
    )
    await move_to_record(
        client,
        headers,
        int(third_plan["id"]),
        purchase_order_no="ORDER-A",
        trace_no="TRACE-A",
    )
    initial = await client.get("/api/v1/procurement/records", headers=headers)
    line_ids = [item["line_id"] for item in initial.json()["items"]]
    assert len(line_ids) == 3

    reordered = [line_ids[2], line_ids[0], line_ids[1]]
    response = await client.patch(
        "/api/v1/procurement/records/order",
        headers=headers,
        json={"ids": reordered},
    )
    assert response.status_code == 204, response.text
    listing = await client.get("/api/v1/procurement/records", headers=headers)
    assert [item["line_id"] for item in listing.json()["items"]] == reordered

    missing = await client.patch(
        "/api/v1/procurement/records/order",
        headers=headers,
        json={"ids": [reordered[0], 999999]},
    )
    assert missing.status_code == 400 and missing.json()["code"] == "NOT_FOUND"
    duplicate = await client.patch(
        "/api/v1/procurement/records/order",
        headers=headers,
        json={"ids": [reordered[0], reordered[0]]},
    )
    assert duplicate.status_code == 422 and duplicate.json()["code"] == "VALIDATION_ERROR"
    listing = await client.get("/api/v1/procurement/records", headers=headers)
    assert [item["line_id"] for item in listing.json()["items"]] == reordered

    # 项目上下文校验与计划一致：不能跨项目调整其它项目的记录顺序。
    second_headers = {**headers, "X-Test-Project-Id": str(SECOND_PROJECT_ID)}
    other_plan = await create_purchase_plan(
        client, second_headers, "二期记录顺序", code="ORDER-REC-OTHER"
    )
    other_record = await move_to_record(
        client,
        second_headers,
        int(other_plan["id"]),
        purchase_order_no="ORDER-OTHER",
        trace_no="TRACE-OTHER",
    )
    forbidden = await client.patch(
        "/api/v1/procurement/records/order",
        headers=headers,
        json={"ids": [reordered[0], other_record["line_id"]]},
    )
    assert forbidden.status_code == 400 and forbidden.json()["code"] == "NOT_FOUND"


@pytest.mark.asyncio
async def test_purchase_search_supports_or_delimiters_and_keeps_filters_anded(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(
        client,
        headers,
        "智能断路器",
        code="DQ-OR-001",
        actual_demand_person="张三",
        purchase_responsible="李工",
    )
    second = await create_purchase_plan(
        client,
        headers,
        "交流接触器",
        code="DQ-OR-002",
        actual_demand_person="李四",
        purchase_responsible="王工",
    )
    literal = await create_purchase_plan(
        client,
        headers,
        "100%负载开关",
        code="DQ-OR-003",
        actual_demand_person="赵六",
        purchase_responsible="周工",
    )

    plan_field_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"search_field": "name", "search_value": "断路||接触器|"},
    )
    assert plan_field_search.status_code == 200, plan_field_search.text
    assert {item["id"] for item in plan_field_search.json()["items"]} == {
        first["id"],
        second["id"],
    }

    plan_fullwidth_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"name": "断路｜接触器"},
    )
    assert plan_fullwidth_search.status_code == 200, plan_fullwidth_search.text
    assert {item["id"] for item in plan_fullwidth_search.json()["items"]} == {
        first["id"],
        second["id"],
    }

    plan_global_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"keyword": "DQ-OR-001|王工"},
    )
    assert plan_global_search.status_code == 200, plan_global_search.text
    assert {item["id"] for item in plan_global_search.json()["items"]} == {
        first["id"],
        second["id"],
    }

    plan_anded_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"name": "断路|接触器", "purchase_responsible": "李"},
    )
    assert plan_anded_search.status_code == 200, plan_anded_search.text
    assert [item["id"] for item in plan_anded_search.json()["items"]] == [first["id"]]

    literal_search = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"name": "%"},
    )
    assert literal_search.status_code == 200, literal_search.text
    assert [item["id"] for item in literal_search.json()["items"]] == [literal["id"]]

    first_record = await move_to_record(
        client, headers, int(first["id"]), trace_no="TRACE-OR-001", salesperson="赵经理"
    )
    second_record = await move_to_record(
        client, headers, int(second["id"]), trace_no="TRACE-OR-002", salesperson="钱经理"
    )

    record_field_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"search_field": "trace_no", "search_value": "OR-001｜OR-002"},
    )
    assert record_field_search.status_code == 200, record_field_search.text
    assert {item["line_id"] for item in record_field_search.json()["items"]} == {
        first_record["line_id"],
        second_record["line_id"],
    }

    record_trace_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"trace_no": "OR-001||OR-002|"},
    )
    assert record_trace_search.status_code == 200, record_trace_search.text
    assert {item["line_id"] for item in record_trace_search.json()["items"]} == {
        first_record["line_id"],
        second_record["line_id"],
    }

    record_global_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"keyword": "DQ-OR-001||钱经理|"},
    )
    assert record_global_search.status_code == 200, record_global_search.text
    assert {item["line_id"] for item in record_global_search.json()["items"]} == {
        first_record["line_id"],
        second_record["line_id"],
    }

    record_anded_search = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"name": "断路|接触器", "salesperson": "钱"},
    )
    assert record_anded_search.status_code == 200, record_anded_search.text
    assert [item["line_id"] for item in record_anded_search.json()["items"]] == [
        second_record["line_id"]
    ]


@pytest.mark.asyncio
async def test_same_date_plans_use_distinct_ids_and_record_keeps_plan_date(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "同日计划一", code="DQ-PLAN-1")
    second = await create_purchase_plan(client, headers, "同日计划二", code="DQ-PLAN-2")
    other_day = await create_purchase_plan(
        client,
        headers,
        "次日计划",
        code="DQ-PLAN-3",
        plan_date="2026-07-02",
    )

    assert len({first["id"], second["id"], other_day["id"]}) == 3

    record = await move_to_record(client, headers, int(first["id"]))
    assert record["plan_date"] == "2026-07-01"
    assert record["category"] == "备品备件"
    assert record["contract_no"] == "HT-2026-001"
    assert record["vessel_no"] == "VESSEL-01"
    assert record["consolidation_date"] == "2026-07-19"
    assert record["consolidation_port"] == "上海港"
    assert record["sailing_date"] == "2026-07-20"
    assert record["contract_sign_date"] == "2026-07-15"


@pytest.mark.asyncio
async def test_record_keeps_purchase_plan_attachments(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    source = BytesIO()
    Image.new("RGB", (24, 16), "blue").save(source, format="PNG")
    uploaded = await client.post(
        "/api/v1/files/images",
        headers=headers,
        files={"file": ("motor.png", source.getvalue(), "image/png")},
    )
    assert uploaded.status_code == 201, uploaded.text
    file_id = uploaded.json()["id"]
    plan = await create_purchase_plan(
        client,
        headers,
        "带附件申购计划",
        code="DQ-IMAGE-001",
        image_ids=[file_id],
    )

    record = await move_to_record(client, headers, int(plan["id"]))

    assert [image["id"] for image in record["images"]] == [file_id]
    detail = await client.get(f"/api/v1/procurement/records/{record['line_id']}", headers=headers)
    assert detail.status_code == 200, detail.text
    assert [image["id"] for image in detail.json()["images"]] == [file_id]

    async with project_session() as session:
        assert await session.get(PurchaseMaterial, int(plan["id"])) is None
    detail = await client.get(f"/api/v1/procurement/records/{record['line_id']}", headers=headers)
    assert detail.status_code == 200, detail.text
    assert [image["id"] for image in detail.json()["images"]] == [file_id]


async def upload_png(client: AsyncClient, headers: dict[str, str], name: str, color: str) -> str:
    source = BytesIO()
    Image.new("RGB", (24, 16), color).save(source, format="PNG")
    uploaded = await client.post(
        "/api/v1/files/images",
        headers=headers,
        files={"file": (name, source.getvalue(), "image/png")},
    )
    assert uploaded.status_code == 201, uploaded.text
    return str(uploaded.json()["id"])


async def attachment_reference_count(
    client: AsyncClient, headers: dict[str, str], file_id: str
) -> int:
    listed = await client.get(
        "/api/v1/files/images/attachments",
        headers=headers,
        params={"keyword": "", "status": "active", "page_size": 200},
    )
    assert listed.status_code == 200, listed.text
    for item in listed.json()["items"]:
        if item["id"] == file_id:
            return int(item["reference_count"])
    raise AssertionError(f"附件列表里找不到刚上传的图片 {file_id}")


@pytest.mark.asyncio
async def test_patch_without_image_ids_keeps_plan_attachments(client: AsyncClient) -> None:
    """回归：PATCH 不带 `image_ids`（脚本 / MCP 只改某个字段）不得清空计划图片。

    历史故障：更新模型的 `image_ids` 默认空列表，省略该字段等于「把图片清空」，
    62 条计划的附件就是这样被静默摘掉、随后被当成未引用附件清理掉的。
    """
    purchase_headers = await auth_headers(client, "purchase")
    admin_headers = await auth_headers(client, "admin")
    file_id = await upload_png(client, purchase_headers, "keep.png", "green")
    plan = await create_purchase_plan(
        client, purchase_headers, "带附件待改计划", code="DQ-KEEP-001", image_ids=[file_id]
    )
    assert [image["id"] for image in plan["images"]] == [file_id]

    patched = await client.patch(
        f"/api/v1/procurement/plans/{plan['id']}",
        headers=purchase_headers,
        json={
            "version": plan["version"],
            "material_code": plan["material_code"],
            "name": plan["name"],
            "model_spec": plan["model_spec"],
            "unit_name": plan["unit_name"],
            "actual_demand_person": plan["actual_demand_person"],
            "purchase_responsible": "王工",
            "planned_qty": plan["planned_qty"],
            "usage": plan["usage"],
            "subitem_no": plan["subitem_no"],
            "remark": "只改负责人，不动图片",
        },
    )
    assert patched.status_code == 200, patched.text
    assert patched.json()["purchase_responsible"] == "王工"
    assert [image["id"] for image in patched.json()["images"]] == [file_id]
    # 附件仍被引用：不会被「删除未引用附件」当成垃圾清掉
    assert await attachment_reference_count(client, admin_headers, file_id) == 1

    # 显式传空列表才是「清空图片」
    cleared = await client.patch(
        f"/api/v1/procurement/plans/{plan['id']}",
        headers=purchase_headers,
        json={
            "version": patched.json()["version"],
            "material_code": plan["material_code"],
            "name": plan["name"],
            "model_spec": plan["model_spec"],
            "unit_name": plan["unit_name"],
            "actual_demand_person": plan["actual_demand_person"],
            "purchase_responsible": "王工",
            "planned_qty": plan["planned_qty"],
            "usage": plan["usage"],
            "subitem_no": plan["subitem_no"],
            "remark": "清空图片",
            "image_ids": [],
        },
    )
    assert cleared.status_code == 200, cleared.text
    assert cleared.json()["images"] == []
    assert await attachment_reference_count(client, admin_headers, file_id) == 0


@pytest.mark.asyncio
async def test_patch_without_image_ids_keeps_record_attachments(client: AsyncClient) -> None:
    """回归：申购记录的 PATCH 同样只在显式传 `image_ids` 时才替换图片。"""
    purchase_headers = await auth_headers(client, "purchase")
    file_id = await upload_png(client, purchase_headers, "record.png", "red")
    plan = await create_purchase_plan(
        client, purchase_headers, "带附件记录物资", code="DQ-REC-KEEP-001", image_ids=[file_id]
    )
    record = await move_to_record(client, purchase_headers, int(plan["id"]))
    assert [image["id"] for image in record["images"]] == [file_id]

    detail = await client.get(
        f"/api/v1/procurement/records/{record['line_id']}", headers=purchase_headers
    )
    assert detail.status_code == 200, detail.text
    body = detail.json()

    patched = await client.patch(
        f"/api/v1/procurement/records/{record['line_id']}",
        headers=purchase_headers,
        json={
            "version": body["version"],
            "plan_date": body["plan_date"],
            "material_code": body["material_code"],
            "category": body["category"],
            "demand_department": body["demand_department"],
            "material_name": body["material_name"],
            "model_spec": body["model_spec"],
            "unit_name": body["unit_name"],
            "actual_demand_person": body["actual_demand_person"],
            "purchase_responsible": body["purchase_responsible"],
            "plan_remark": body["plan_remark"],
            "purchase_qty": body["purchase_qty"],
            "status": body["status"],
            "usage": body["usage"],
            "subitem_no": body.get("subitem_no"),
            "purchase_order_no": body.get("purchase_order_no"),
            "trace_no": body.get("trace_no"),
            "contract_no": body.get("contract_no"),
            "vessel_no": body.get("vessel_no"),
            "consolidation_date": body.get("consolidation_date"),
            "consolidation_port": body.get("consolidation_port"),
            "sailing_date": body.get("sailing_date"),
            "contract_sign_date": body.get("contract_sign_date"),
            "unit_price": body.get("unit_price"),
            "purchase_date": body.get("purchase_date"),
            "salesperson": body.get("salesperson"),
            "record_remark": "只改备注，不动图片",
        },
    )
    assert patched.status_code == 200, patched.text
    assert [image["id"] for image in patched.json()["images"]] == [file_id]

    after = await client.get(
        f"/api/v1/procurement/records/{record['line_id']}", headers=purchase_headers
    )
    assert after.status_code == 200, after.text
    assert [image["id"] for image in after.json()["images"]] == [file_id]


@pytest.mark.asyncio
async def test_uncoded_plan_must_be_coded_before_moving_to_record(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(client, headers, "未编码物资")

    uncoded = await client.get("/api/v1/procurement/plans?coded=false", headers=headers)
    assert uncoded.status_code == 200
    assert [item["id"] for item in uncoded.json()["items"]] == [plan["id"]]

    rejected = await client.post(
        f"/api/v1/procurement/plans/{plan['id']}/move-to-record",
        headers=headers,
        json={
            "purchase_order_no": "SG-UNCODED",
            "trace_no": "ZS-UNCODED",
            "purchase_date": "2026-07-18",
        },
    )
    assert rejected.status_code == 409
    assert rejected.json()["code"] == "MATERIAL_CODE_REQUIRED"

    coded = await client.patch(
        f"/api/v1/procurement/plans/{plan['id']}",
        headers=headers,
        json={
            "version": plan["version"],
            "material_code": "DQ-000500",
            "name": plan["name"],
            "model_spec": plan["model_spec"],
            "unit_name": plan["unit_name"],
            "actual_demand_person": plan["actual_demand_person"],
            "purchase_responsible": plan["purchase_responsible"],
            "planned_qty": plan["planned_qty"],
            "usage": plan["usage"],
            "subitem_no": plan["subitem_no"],
            "remark": plan["remark"],
            "image_ids": [],
        },
    )
    assert coded.status_code == 200, coded.text
    record = await move_to_record(client, headers, int(plan["id"]))
    assert record["material_code"] == "DQ-000500"
    assert record["purchase_qty"] == "5"
    assert record["status"] == "已申购"


@pytest.mark.asyncio
async def test_plan_allows_optional_subitem(client: AsyncClient) -> None:
    purchase = await auth_headers(client, "purchase")

    plan = await create_purchase_plan(
        client,
        purchase,
        "无子项物资",
        code="DQ-LINK-001",
        subitem_no=None,
    )

    assert plan["subitem_no"] is None
    record = await move_to_record(client, purchase, int(plan["id"]), "无子项申购")
    assert record["subitem_no"] is None


@pytest.mark.asyncio
async def test_moved_plan_is_deleted_immediately(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    deletable = await create_purchase_plan(client, headers, "待删除计划")
    deleted = await client.delete(
        f"/api/v1/procurement/plans/{deletable['id']}",
        headers={**headers, "If-Match": str(deletable["version"])},
    )
    assert deleted.status_code == 204, deleted.text
    missing = await client.get(f"/api/v1/procurement/plans/{deletable['id']}", headers=headers)
    assert missing.status_code == 400

    moved = await create_purchase_plan(client, headers, "已转入计划", code="DQ-MOVED")
    await move_to_record(client, headers, int(moved["id"]))
    assert (
        await client.get(f"/api/v1/procurement/plans/{moved['id']}", headers=headers)
    ).status_code == 400
    async with project_session() as session:
        assert await session.get(PurchaseMaterial, int(moved["id"])) is None


@pytest.mark.asyncio
async def test_concurrent_plan_conversion_creates_single_record_and_retry_is_idempotent(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(client, headers, "并发转入计划", code="DQ-CONCURRENT")

    async def convert():
        return await client.post(
            f"/api/v1/procurement/plans/{plan['id']}/move-to-record",
            headers=headers,
            json={"purchase_date": "2026-07-18", "status": "已申购"},
        )

    responses = await asyncio.gather(convert(), convert())
    assert any(r.status_code == 200 for r in responses), [r.text for r in responses]
    for response in responses:
        assert response.status_code in (200, 409), response.text
        if response.status_code == 409:
            assert response.json()["code"] == "RESOURCE_BUSY"

    successes = [r.json() for r in responses if r.status_code == 200]
    line_ids = {item["line_id"] for item in successes}
    assert len(line_ids) == 1

    retry = await convert()
    assert retry.status_code == 200, retry.text
    assert retry.json()["line_id"] == successes[0]["line_id"]

    async with project_session() as session:
        rows = (
            await session.execute(
                select(PurchaseRequestLine).where(
                    PurchaseRequestLine.source_plan_id == int(plan["id"])
                )
            )
        ).scalars().all()
        assert len(rows) == 1
        assert await session.get(PurchaseMaterial, int(plan["id"])) is None


@pytest.mark.asyncio
async def test_purchase_record_can_restore_to_purchase_plan(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(
        client,
        headers,
        "被打回的申购物资",
        code="DQ-RESTORE-1",
        category="工具",
    )
    record = await move_to_record(client, headers, int(plan["id"]))

    restored = await client.post(
        f"/api/v1/procurement/records/{record['line_id']}/restore-to-plan",
        headers={**headers, "If-Match": str(record["version"])},
    )
    assert restored.status_code == 200, restored.text
    restored_plan = restored.json()
    assert restored_plan["id"] != plan["id"]
    assert restored_plan["category"] == "工具"
    assert restored_plan["status"] == "正常"
    assert "contract_no" not in restored_plan
    assert "purchase_date" not in restored_plan

    missing_record = await client.get(
        f"/api/v1/procurement/records/{record['line_id']}", headers=headers
    )
    assert missing_record.status_code == 400

    async with project_session() as session:
        request = await session.get(PurchaseRequest, int(record["purchase_request_id"]))
        assert request is None


@pytest.mark.asyncio
async def test_restore_rebuilds_plan_from_snapshot(client: AsyncClient) -> None:
    """转记录后原计划已删除，恢复为申购计划时从快照重建新计划。"""
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(
        client, headers, "已转入后恢复", code="DQ-RESTORE-CLEANED", category="工具"
    )
    record = await move_to_record(client, headers, int(plan["id"]))
    async with project_session() as session:
        line = await session.get(PurchaseRequestLine, int(record["line_id"]))
        assert line is not None
        assert line.source_plan_id == plan["id"]

    restored = await client.post(
        f"/api/v1/procurement/records/{record['line_id']}/restore-to-plan",
        headers={**headers, "If-Match": str(record["version"])},
    )
    assert restored.status_code == 200, restored.text
    restored_plan = restored.json()
    assert restored_plan["id"] != plan["id"]
    assert restored_plan["category"] == "工具"
    assert restored_plan["status"] == "正常"
    async with project_session() as session:
        # 恢复后重建出独立存在的计划
        rebuilt = await session.get(PurchaseMaterial, int(restored_plan["id"]))
        assert rebuilt is not None
        assert rebuilt.id == int(restored_plan["id"])


@pytest.mark.asyncio
async def test_multiple_plans_can_move_to_one_purchase_record_batch(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "批量计划一", code="DQ-BATCH-1")
    second = await create_purchase_plan(
        client,
        headers,
        "批量计划二",
        code="DQ-BATCH-2",
        purchase_responsible="另一负责人",
    )
    response = await client.post(
        "/api/v1/procurement/plans/batch-move-to-record",
        headers=headers,
        json={
            "material_ids": [first["id"], second["id"]],
            "purchase_order_no": "SG-BATCH-001",
            "trace_no": "ZS-BATCH-001",
            "purchase_date": "2026-07-18",
            "salesperson": "批量业务员",
            "status": "采购处理中",
            "record_remark": "批量转入",
        },
    )
    assert response.status_code == 200, response.text
    records = response.json()
    assert len(records) == 2
    assert {record["material_name"] for record in records} == {"批量计划一", "批量计划二"}
    assert len({record["purchase_request_id"] for record in records}) == 1
    assert {record["trace_no"] for record in records} == {"ZS-BATCH-001"}
    assert {record["purchase_order_no"] for record in records} == {"SG-BATCH-001"}
    assert {record["status"] for record in records} == {"采购处理中"}

    restored = await client.post(
        f"/api/v1/procurement/records/{records[0]['line_id']}/restore-to-plan",
        headers={**headers, "If-Match": str(records[0]["version"])},
    )
    assert restored.status_code == 200, restored.text

    remaining = await client.get(
        f"/api/v1/procurement/records/{records[1]['line_id']}", headers=headers
    )
    assert remaining.status_code == 200, remaining.text
    assert remaining.json()["purchase_request_id"] == records[1]["purchase_request_id"]
    assert remaining.json()["version"] == records[1]["version"] + 1


@pytest.mark.asyncio
async def test_delete_purchase_record_keeps_sibling_and_removes_empty_request(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "待删除记录一", code="DQ-DELETE-1")
    second = await create_purchase_plan(client, headers, "待删除记录二", code="DQ-DELETE-2")
    moved = await client.post(
        "/api/v1/procurement/plans/batch-move-to-record",
        headers=headers,
        json={
            "material_ids": [first["id"], second["id"]],
            "purchase_order_no": "SG-DELETE-001",
            "purchase_date": "2026-07-18",
            "status": "已申购",
        },
    )
    assert moved.status_code == 200, moved.text
    records = moved.json()

    deleted = await client.delete(
        f"/api/v1/procurement/records/{records[0]['line_id']}",
        headers={**headers, "If-Match": str(records[0]["version"])},
    )
    assert deleted.status_code == 204, deleted.text
    assert (
        await client.get(f"/api/v1/procurement/records/{records[0]['line_id']}", headers=headers)
    ).status_code == 400

    remaining = await client.get(
        f"/api/v1/procurement/records/{records[1]['line_id']}", headers=headers
    )
    assert remaining.status_code == 200, remaining.text
    assert remaining.json()["version"] == records[1]["version"] + 1
    async with project_session() as session:
        assert await session.get(PurchaseRequest, int(records[1]["purchase_request_id"])) is not None

    # 删除最后一行时连同申购单头一起删除，不会恢复为申购计划
    deleted_last = await client.delete(
        f"/api/v1/procurement/records/{records[1]['line_id']}",
        headers={**headers, "If-Match": str(remaining.json()["version"])},
    )
    assert deleted_last.status_code == 204, deleted_last.text
    async with project_session() as session:
        assert await session.get(PurchaseRequest, int(records[1]["purchase_request_id"])) is None
        assert await session.get(PurchaseRequestLine, int(records[1]["line_id"])) is None
        assert await session.get(PurchaseMaterial, int(second["id"])) is None


@pytest.mark.asyncio
async def test_delete_purchase_record_clears_image_link_only(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    admin_headers = await auth_headers(client, "admin")
    file_id = await upload_png(client, headers, "delete.png", "purple")
    plan = await create_purchase_plan(
        client, headers, "带图片待删除记录", code="DQ-DELETE-IMG", image_ids=[file_id]
    )
    record = await move_to_record(client, headers, int(plan["id"]))
    assert [image["id"] for image in record["images"]] == [file_id]

    deleted = await client.delete(
        f"/api/v1/procurement/records/{record['line_id']}",
        headers={**headers, "If-Match": str(record["version"])},
    )
    assert deleted.status_code == 204, deleted.text
    # 只解除业务关联，附件池中的文件本体仍在，引用计数归零
    assert await attachment_reference_count(client, admin_headers, file_id) == 0


@pytest.mark.asyncio
async def test_delete_purchase_record_rejects_stale_version_and_readonly(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    readonly = await auth_headers(client, "readonly")
    plan = await create_purchase_plan(client, headers, "删除权限记录", code="DQ-DELETE-AUTH")
    record = await move_to_record(client, headers, int(plan["id"]))

    stale = await client.delete(
        f"/api/v1/procurement/records/{record['line_id']}",
        headers={**headers, "If-Match": str(int(record["version"]) + 1)},
    )
    assert stale.status_code == 409, stale.text
    assert stale.json()["code"] == "VERSION_CONFLICT"

    forbidden = await client.delete(
        f"/api/v1/procurement/records/{record['line_id']}", headers=readonly
    )
    assert forbidden.status_code == 403, forbidden.text

    missing = await client.delete(
        "/api/v1/procurement/records/99999999", headers=headers
    )
    assert missing.status_code == 400, missing.text
    assert missing.json()["code"] == "NOT_FOUND"


@pytest.mark.asyncio
async def test_contract_sign_date_is_line_level_and_batch_editable(client: AsyncClient) -> None:
    """合同签订日期是物资级字段：逐条可不同，整单共享字段不受影响。"""
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "签订日期计划一", code="DQ-SIGN-1")
    second = await create_purchase_plan(client, headers, "签订日期计划二", code="DQ-SIGN-2")

    moved = await client.post(
        "/api/v1/procurement/plans/batch-move-to-record",
        headers=headers,
        json={
            "material_ids": [first["id"], second["id"]],
            "purchase_order_no": "SG-SIGN-001",
            "purchase_date": "2026-07-18",
            "status": "已申购",
            "contract_sign_date": "2026-07-15",
        },
    )
    assert moved.status_code == 200, moved.text
    records = moved.json()
    assert len(records) == 2
    assert {record["contract_sign_date"] for record in records} == {"2026-07-15"}

    # 未填写时保持为空：同一申购单按相同方式转入，但不传该字段
    blank_plan = await create_purchase_plan(client, headers, "签订日期计划三", code="DQ-SIGN-3")
    blank_move = await client.post(
        f"/api/v1/procurement/plans/{blank_plan['id']}/move-to-record",
        headers=headers,
        json={"purchase_date": "2026-07-18", "status": "已申购"},
    )
    assert blank_move.status_code == 200, blank_move.text
    assert blank_move.json()["contract_sign_date"] is None

    # 逐条修改：只影响被点击的这条物资
    changed = await client.patch(
        f"/api/v1/procurement/records/{records[0]['line_id']}",
        headers=headers,
        json={
            "version": records[0]["version"],
            "plan_date": records[0]["plan_date"],
            "material_name": records[0]["material_name"],
            "model_spec": records[0]["model_spec"],
            "unit_name": records[0]["unit_name"],
            "actual_demand_person": records[0]["actual_demand_person"],
            "purchase_responsible": records[0]["purchase_responsible"],
            "purchase_qty": records[0]["purchase_qty"],
            "usage": records[0]["usage"],
            "status": records[0]["status"],
            "contract_sign_date": "2026-07-16",
        },
    )
    assert changed.status_code == 200, changed.text
    assert changed.json()["contract_sign_date"] == "2026-07-16"

    sibling = await client.get(
        f"/api/v1/procurement/records/{records[1]['line_id']}", headers=headers
    )
    assert sibling.status_code == 200, sibling.text
    assert sibling.json()["contract_sign_date"] == "2026-07-15"

    # 批量修改：勾选后同一申购单下的多条物资一起改
    batch = await client.patch(
        "/api/v1/procurement/records/batch",
        headers=headers,
        json={
            "records": [
                {"line_id": records[0]["line_id"], "version": changed.json()["version"]},
                {"line_id": records[1]["line_id"], "version": sibling.json()["version"]},
            ],
            "contract_sign_date": "2026-07-17",
        },
    )
    assert batch.status_code == 200, batch.text
    assert {item["contract_sign_date"] for item in batch.json()} == {"2026-07-17"}

    # 清空：传 null 即清除该物资的签订日期
    cleared = await client.patch(
        f"/api/v1/procurement/records/{records[0]['line_id']}",
        headers=headers,
        json={
            "version": batch.json()[0]["version"],
            "plan_date": batch.json()[0]["plan_date"],
            "material_name": batch.json()[0]["material_name"],
            "model_spec": batch.json()[0]["model_spec"],
            "unit_name": batch.json()[0]["unit_name"],
            "actual_demand_person": batch.json()[0]["actual_demand_person"],
            "purchase_responsible": batch.json()[0]["purchase_responsible"],
            "purchase_qty": batch.json()[0]["purchase_qty"],
            "usage": batch.json()[0]["usage"],
            "status": batch.json()[0]["status"],
            "contract_sign_date": None,
        },
    )
    assert cleared.status_code == 200, cleared.text
    assert cleared.json()["contract_sign_date"] is None


def _record_edit_payload(record: dict[str, object], **extra: object) -> dict[str, object]:
    """申购记录 PATCH 的全量载荷（除单价外保持记录原值，只改传入字段）。"""
    return {
        "version": record["version"],
        "plan_date": record["plan_date"],
        "material_name": record["material_name"],
        "model_spec": record["model_spec"],
        "unit_name": record["unit_name"],
        "actual_demand_person": record["actual_demand_person"],
        "purchase_responsible": record["purchase_responsible"],
        "purchase_qty": record["purchase_qty"],
        "usage": record["usage"],
        "status": record["status"],
        **extra,
    }


@pytest.mark.asyncio
async def test_unit_price_is_line_level_and_editable(client: AsyncClient) -> None:
    """单价是物资级字段：逐条可不同、可批量改、可清空，负数与超过两位小数一律拒绝。"""
    headers = await auth_headers(client, "purchase")
    first_plan = await create_purchase_plan(client, headers, "单价计划一", code="DQ-PRICE-1")
    second_plan = await create_purchase_plan(client, headers, "单价计划二", code="DQ-PRICE-2")
    first = await move_to_record(client, headers, int(first_plan["id"]), trace_no="ZS-PRICE-1")
    second = await move_to_record(client, headers, int(second_plan["id"]), trace_no="ZS-PRICE-2")
    # 转入时不带单价：新字段默认为空，等待人工填写或平台同步补空
    assert first["unit_price"] is None
    assert second["unit_price"] is None

    changed = await client.patch(
        f"/api/v1/procurement/records/{first['line_id']}",
        headers=headers,
        json=_record_edit_payload(first, unit_price="128.50"),
    )
    assert changed.status_code == 200, changed.text
    assert Decimal(changed.json()["unit_price"]) == Decimal("128.50")

    # 只影响本行：同一批次里另一条物资的单价仍为空
    sibling = await client.get(
        f"/api/v1/procurement/records/{second['line_id']}", headers=headers
    )
    assert sibling.status_code == 200, sibling.text
    assert sibling.json()["unit_price"] is None

    # 按单价检索（search_field 白名单新增 unit_price）
    searched = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"search_field": "unit_price", "search_value": "128"},
    )
    assert searched.status_code == 200, searched.text
    assert [item["line_id"] for item in searched.json()["items"]] == [first["line_id"]]

    # 批量修改：多条记录一次改成同一单价
    batch = await client.patch(
        "/api/v1/procurement/records/batch",
        headers=headers,
        json={
            "records": [
                {"line_id": first["line_id"], "version": changed.json()["version"]},
                {"line_id": second["line_id"], "version": sibling.json()["version"]},
            ],
            "unit_price": "99.90",
        },
    )
    assert batch.status_code == 200, batch.text
    assert {Decimal(item["unit_price"]) for item in batch.json()} == {Decimal("99.90")}

    # 负数 / 超过两位小数都会被契约拒绝（DECIMAL(18, 2)），避免写入无法展示的价格
    for bad in ("-1", "1.234"):
        rejected = await client.patch(
            f"/api/v1/procurement/records/{first['line_id']}",
            headers=headers,
            json=_record_edit_payload(batch.json()[0], unit_price=bad),
        )
        assert rejected.status_code == 422, rejected.text

    cleared = await client.patch(
        f"/api/v1/procurement/records/{first['line_id']}",
        headers=headers,
        json=_record_edit_payload(batch.json()[0], unit_price=None),
    )
    assert cleared.status_code == 200, cleared.text
    assert cleared.json()["unit_price"] is None


@pytest.mark.asyncio
async def test_unit_price_can_be_exported(client: AsyncClient) -> None:
    """导出结果的「单价」列取后端 DECIMAL 值（Excel 里是数值而不是文本）。"""
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(client, headers, "单价导出物资", code="DQ-PRICE-EXP")
    record = await move_to_record(client, headers, int(plan["id"]), trace_no="ZS-PRICE-EXP")
    patched = await client.patch(
        f"/api/v1/procurement/records/{record['line_id']}",
        headers=headers,
        json=_record_edit_payload(record, unit_price="1886.00"),
    )
    assert patched.status_code == 200, patched.text

    export = await client.post(
        "/api/v1/procurement/records/export-results",
        headers=headers,
        json={"columns": ["material_name", "unit_price"], "name": "单价导出物资"},
    )
    assert export.status_code == 202, export.text
    job = await await_export_job(client, headers, export.json()["id"])
    assert job["status"] == "SUCCEEDED", job
    file = await client.get(f"/api/v1/procurement/export-jobs/files/{job['file_uuid']}")
    assert file.status_code == 200, file.text
    sheet = load_workbook(BytesIO(file.content)).active
    assert [sheet.cell(1, column).value for column in (1, 2)] == ["物资名称", "单价"]
    assert sheet["A2"].value == "单价导出物资"
    assert sheet["B2"].value == 1886.0


@pytest.mark.asyncio
async def test_batch_update_purchase_plans(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "批量修改计划一", subitem_no="01-01")
    second = await create_purchase_plan(
        client,
        headers,
        "批量修改计划二",
        subitem_no="02-02",
        actual_demand_person="原需求人",
    )

    response = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=headers,
        json={
            "materials": [
                {"id": first["id"], "version": first["version"]},
                {"id": second["id"], "version": second["version"]},
            ],
            "plan_date": "2026-07-15",
            "category": "工具",
            "urgency": "非常紧急",
            "demand_department": "HXNI 设备管理部",
            "actual_demand_person": "统一需求人",
            "purchase_responsible": "统一申购负责人",
            "subitem_no": None,
            "usage": "统一批量修改用途",
        },
    )

    assert response.status_code == 200, response.text
    payload = response.json()
    assert [item["id"] for item in payload] == [first["id"], second["id"]]
    assert {item["plan_date"] for item in payload} == {"2026-07-15"}
    assert {item["category"] for item in payload} == {"工具"}
    assert {item["urgency"] for item in payload} == {"非常紧急"}
    assert {item["demand_department"] for item in payload} == {"HXNI 设备管理部"}
    assert {item["actual_demand_person"] for item in payload} == {"统一需求人"}
    assert {item["purchase_responsible"] for item in payload} == {"统一申购负责人"}
    assert {item["subitem_no"] for item in payload} == {None}
    assert {item["usage"] for item in payload} == {"统一批量修改用途"}
    assert {item["version"] for item in payload} == {2}

    listed = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"actual_demand_person": "统一需求人"},
    )
    assert listed.status_code == 200, listed.text
    assert {item["id"] for item in listed.json()["items"]} == {first["id"], second["id"]}


@pytest.mark.asyncio
async def test_batch_update_purchase_plans_quantity_and_clear_material_code(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(
        client, headers, "批量数量编码一", code="DQ-BATCH-CODE-1", planned_qty="5"
    )
    second = await create_purchase_plan(
        client, headers, "批量数量编码二", code="DQ-BATCH-CODE-2", planned_qty="8"
    )
    response = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=headers,
        json={
            "materials": [
                {"id": first["id"], "version": first["version"]},
                {"id": second["id"], "version": second["version"]},
            ],
            "material_code": None,
            "planned_qty": "12.5",
        },
    )
    assert response.status_code == 200, response.text
    payload = response.json()
    assert [item["id"] for item in payload] == [first["id"], second["id"]]
    assert [item["planned_qty"] for item in payload] == ["12.5", "12.5"]
    assert [item["material_code"] for item in payload] == [None, None]
    assert [item["version"] for item in payload] == [2, 2]

    # 空字符串同样允许，表示清空物料编码
    third = await create_purchase_plan(
        client, headers, "批量清空编码", code="DQ-BATCH-CODE-3", planned_qty="3"
    )
    cleared = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=headers,
        json={
            "materials": [{"id": third["id"], "version": third["version"]}],
            "material_code": "",
        },
    )
    assert cleared.status_code == 200, cleared.text
    assert cleared.json()[0]["material_code"] is None

    # 非空物料编码不允许批量修改，且整批不更新
    fourth = await create_purchase_plan(
        client, headers, "批量编码拒绝", code="DQ-BATCH-CODE-4", planned_qty="4"
    )
    rejected = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=headers,
        json={
            "materials": [{"id": fourth["id"], "version": fourth["version"]}],
            "material_code": "DQ-BATCH-NEW",
            "planned_qty": "9",
        },
    )
    assert rejected.status_code == 422, rejected.text
    assert rejected.json()["code"] == "VALIDATION_ERROR"
    detail = await client.get(
        f"/api/v1/procurement/plans/{fourth['id']}", headers=headers
    )
    assert detail.status_code == 200, detail.text
    assert detail.json()["material_code"] == "DQ-BATCH-CODE-4"
    assert detail.json()["planned_qty"] == "4"
    assert detail.json()["version"] == fourth["version"]

    # 数量必须大于 0 且最多 1 位小数
    for bad_qty in ("0", "1.25"):
        bad = await client.patch(
            "/api/v1/procurement/plans/batch",
            headers=headers,
            json={
                "materials": [{"id": fourth["id"], "version": fourth["version"]}],
                "planned_qty": bad_qty,
            },
        )
        assert bad.status_code == 422, bad.text


@pytest.mark.asyncio
async def test_batch_update_purchase_records_is_atomic(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "批量修改记录一", code="DQ-REC-BATCH-1")
    second = await create_purchase_plan(client, headers, "批量修改记录二", code="DQ-REC-BATCH-2")
    moved = await client.post(
        "/api/v1/procurement/plans/batch-move-to-record",
        headers=headers,
        json={
            "material_ids": [first["id"], second["id"]],
            "purchase_order_no": "SG-REC-BEFORE",
            "trace_no": "ZS-REC-BEFORE",
            "purchase_date": "2026-07-18",
            "status": "已申购",
        },
    )
    assert moved.status_code == 200, moved.text
    records = moved.json()

    changed = await client.patch(
        "/api/v1/procurement/records/batch",
        headers=headers,
        json={
            "records": [
                {"line_id": record["line_id"], "version": record["version"]}
                for record in records
            ],
            "plan_date": "2026-07-19",
            "purchase_order_no": "SG-REC-AFTER",
            "trace_no": "ZS-REC-AFTER",
            "contract_no": "HT-REC-BATCH",
            "purchase_date": "2026-07-20",
            "actual_demand_person": "统一实际需求人",
            "purchase_responsible": "统一申购负责人",
            "salesperson": "统一业务员",
            "status": "批量处理中",
            "record_remark": "批量修改记录备注",
        },
    )
    assert changed.status_code == 200, changed.text
    payload = changed.json()
    assert [item["line_id"] for item in payload] == [item["line_id"] for item in records]
    assert {item["plan_date"] for item in payload} == {"2026-07-19"}
    assert {item["purchase_order_no"] for item in payload} == {"SG-REC-AFTER"}
    assert {item["trace_no"] for item in payload} == {"ZS-REC-AFTER"}
    assert {item["contract_no"] for item in payload} == {"HT-REC-BATCH"}
    assert {item["purchase_date"] for item in payload} == {"2026-07-20"}
    assert {item["actual_demand_person"] for item in payload} == {"统一实际需求人"}
    assert {item["purchase_responsible"] for item in payload} == {"统一申购负责人"}
    assert {item["salesperson"] for item in payload} == {"统一业务员"}
    assert {item["status"] for item in payload} == {"批量处理中"}
    assert {item["record_remark"] for item in payload} == {"批量修改记录备注"}
    assert {item["version"] for item in payload} == {records[0]["version"] + 1}

    conflict = await client.patch(
        "/api/v1/procurement/records/batch",
        headers=headers,
        json={
            "records": [
                {"line_id": payload[0]["line_id"], "version": payload[0]["version"]},
                {"line_id": payload[1]["line_id"], "version": records[1]["version"]},
            ],
            "status": "不应部分生效",
        },
    )
    assert conflict.status_code == 409, conflict.text

    unchanged = await client.get(
        f"/api/v1/procurement/records/{payload[0]['line_id']}", headers=headers
    )
    assert unchanged.status_code == 200, unchanged.text
    assert unchanged.json()["status"] == "批量处理中"


@pytest.mark.asyncio
async def test_grouped_purchase_request_supports_line_tracking_fields(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "行级追溯一", code="DQ-LINE-TRACK-1")
    second = await create_purchase_plan(client, headers, "行级追溯二", code="DQ-LINE-TRACK-2")
    moved = await client.post(
        "/api/v1/procurement/plans/batch-move-to-record",
        headers=headers,
        json={
            "material_ids": [first["id"], second["id"]],
            "purchase_order_no": "SG-LINE-TRACK",
            "trace_no": "HEADER-TRACE",
            "purchase_date": "2026-08-01",
            "salesperson": "主表业务员",
        },
    )
    assert moved.status_code == 200, moved.text
    records = moved.json()

    async with project_session() as session:
        first_line = await session.get(PurchaseRequestLine, int(records[0]["line_id"]))
        second_line = await session.get(PurchaseRequestLine, int(records[1]["line_id"]))
        assert first_line is not None
        assert second_line is not None
        first_line.trace_no = "LINE-TRACE-1"
        first_line.salesperson = "行业务员一"
        second_line.trace_no = "LINE-TRACE-2"
        second_line.salesperson = "行业务员二"
        await session.commit()

    listed = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"purchase_order_no": "SG-LINE-TRACK", "page_size": 10},
    )
    assert listed.status_code == 200, listed.text
    values = {
        item["material_code"]: (item["trace_no"], item["salesperson"])
        for item in listed.json()["items"]
    }
    assert values == {
        "DQ-LINE-TRACK-1": ("LINE-TRACE-1", "行业务员一"),
        "DQ-LINE-TRACK-2": ("LINE-TRACE-2", "行业务员二"),
    }

    filtered = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"trace_no": "LINE-TRACE-2", "salesperson": "行业务员二"},
    )
    assert filtered.status_code == 200, filtered.text
    assert [item["material_code"] for item in filtered.json()["items"]] == [
        "DQ-LINE-TRACK-2"
    ]


@pytest.mark.asyncio
async def test_purchase_record_supports_full_edit_and_free_text_status(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(
        client, headers, "负责人一", code="DQ-1", purchase_responsible="外部负责人甲"
    )
    second = await create_purchase_plan(
        client, headers, "负责人二", code="DQ-2", purchase_responsible="外部负责人乙"
    )
    first_record = await move_to_record(client, headers, int(first["id"]), "正式申购-A")
    await move_to_record(client, headers, int(second["id"]), "正式申购-B")

    remaining_plans = await client.get("/api/v1/procurement/plans", headers=headers)
    assert remaining_plans.json()["total"] == 0

    records = await client.get("/api/v1/procurement/records", headers=headers)
    assert records.status_code == 200
    assert records.json()["total"] == 2
    assert len(records.json()["items"]) == 2
    assert all("material_name" in item for item in records.json()["items"])

    changed = await client.patch(
        f"/api/v1/procurement/records/{first_record['line_id']}",
        headers=headers,
        json={
            "version": first_record["version"],
            "plan_date": "2026-07-20",
            "material_code": "DQ-1-REV",
            "material_name": "负责人一修订",
            "model_spec": "M60-2P 10A",
            "unit_name": "个",
            "actual_demand_person": "检修班王五",
            "purchase_responsible": "外部负责人丙",
            "purchase_qty": "8",
            "usage": "统计修订用途",
            "subitem_no": "02-02",
            "plan_remark": "计划备注修订",
            "image_ids": [],
            "purchase_order_no": "SG-A-修订",
            "trace_no": "ZS-A-修订",
            "purchase_date": "2026-07-19",
            "salesperson": "钱经理",
            "status": "供应商已确认，等待财务安排",
            "record_remark": "仅用于整理统计",
        },
    )
    assert changed.status_code == 200, changed.text
    assert changed.json()["trace_no"] == "ZS-A-修订"
    assert changed.json()["purchase_order_no"] == "SG-A-修订"
    assert changed.json()["purchase_date"] == "2026-07-19"
    assert changed.json()["salesperson"] == "钱经理"
    assert changed.json()["plan_date"] == "2026-07-20"
    assert changed.json()["material_code"] == "DQ-1-REV"
    assert changed.json()["material_name"] == "负责人一修订"
    assert changed.json()["model_spec"] == "M60-2P 10A"
    assert changed.json()["actual_demand_person"] == "检修班王五"
    assert changed.json()["purchase_responsible"] == "外部负责人丙"
    assert changed.json()["purchase_qty"] == "8"
    assert changed.json()["usage"] == "统计修订用途"
    assert changed.json()["subitem_no"] == "02-02"
    assert changed.json()["plan_remark"] == "计划备注修订"
    assert changed.json()["status"] == "供应商已确认，等待财务安排"
    assert changed.json()["record_remark"] == "仅用于整理统计"
    assert "received_qty" not in changed.json()
    assert "remaining_qty" not in changed.json()

    async with project_session() as session:
        # 转记录会立即删除计划，编辑记录只作用于记录快照
        assert await session.get(PurchaseMaterial, int(first["id"])) is None

    filtered = await client.get(
        "/api/v1/procurement/records",
        headers=headers,
        params={"status": "供应商已确认，等待财务安排"},
    )
    assert filtered.status_code == 200, filtered.text
    assert [item["line_id"] for item in filtered.json()["items"]] == [first_record["line_id"]]

    duplicate = await client.post(
        f"/api/v1/procurement/plans/{first['id']}/move-to-record",
        headers=headers,
        json={
            "purchase_order_no": "SG-REPEAT",
            "trace_no": "ZS-REPEAT",
            "purchase_date": "2026-07-18",
        },
    )
    assert duplicate.status_code == 200, duplicate.text
    assert duplicate.json()["line_id"] == first_record["line_id"]


@pytest.mark.asyncio
async def test_inventory_inbound_does_not_change_purchase_record(client: AsyncClient) -> None:
    purchase = await auth_headers(client, "purchase")
    warehouse = await auth_headers(client, "warehouse")
    stock_id = await create_stock(client, warehouse, "智能电机保护器")
    plan = await create_purchase_plan(
        client,
        purchase,
        "智能电机保护器",
        code="DQ-000501",
        planned_qty="5",
    )
    record = await move_to_record(client, purchase, int(plan["id"]))

    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=warehouse,
        json={
            "client_request_id": "independent-inbound",
            "occurred_at": "2026-07-17T10:00:00+08:00",
            "source_type": "MANUAL",
            "business_reason": "普通入库，与申购记录无关",
            "lines": [{"stock_material_id": stock_id, "quantity": "5"}],
        },
    )
    assert inbound.status_code == 201, inbound.text
    unchanged = await client.get(f"/api/v1/procurement/records/{record['line_id']}", headers=purchase)
    assert unchanged.status_code == 200, unchanged.text
    assert unchanged.json()["purchase_qty"] == "5"
    assert unchanged.json()["status"] == "已申购"
    assert "received_qty" not in unchanged.json()
    assert "remaining_qty" not in unchanged.json()


@pytest.mark.asyncio
async def test_purchase_plans_can_repeat_code(client: AsyncClient) -> None:
    purchase = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, purchase, "重复编码物资", code="DQ-REPEAT")
    second = await create_purchase_plan(client, purchase, "重复编码物资", code="DQ-REPEAT")
    assert first["id"] != second["id"]


@pytest.mark.asyncio
async def test_purchase_tracking_numbers_are_optional_and_order_number_defaults(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    blank = await create_purchase_plan(client, headers, "空单号计划", code="DQ-BLANK")
    response = await client.post(
        f"/api/v1/procurement/plans/{blank['id']}/move-to-record",
        headers=headers,
        json={
            "purchase_order_no": "",
            "trace_no": "",
            "purchase_date": "2026-07-18",
        },
    )
    assert response.status_code == 200, response.text
    assert response.json()["purchase_order_no"] is None
    assert response.json()["trace_no"] is None
    assert response.json()["purchase_date"] == "2026-07-18"

    defaulted = await create_purchase_plan(client, headers, "默认申购单号", code="DQ-DEFAULT")
    response = await client.post(
        f"/api/v1/procurement/plans/{defaulted['id']}/move-to-record",
        headers=headers,
        json={"purchase_date": "2026-07-18"},
    )
    assert response.status_code == 200, response.text
    assert str(response.json()["purchase_order_no"]).startswith("申购 ")
    assert response.json()["trace_no"] is None


@pytest.mark.asyncio
async def test_purchase_excel_exports_use_json_template_specs(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    uncoded = await create_purchase_plan(client, headers, "待编码\u000b接触器")
    coded = await create_purchase_plan(
        client,
        headers,
        "已编码\u000c接触器",
        code="DQ-XLSX-1",
        actual_demand_person="不应导出的需求人",
        purchase_responsible="应导出的申购负责人",
    )

    code_export = await client.get(
        "/api/v1/procurement/plans/export-uncoded",
        headers=headers,
    )
    assert code_export.status_code == 200, code_export.text
    assert code_export.headers["content-type"].startswith(
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
    )
    code_sheet = load_workbook(BytesIO(code_export.content)).active
    assert code_sheet["D7"].value == "待编码接触器"
    assert code_sheet["E7"].value == uncoded["model_spec"]
    assert code_sheet["I7"].value == uncoded["unit_name"]
    assert code_sheet["J7"].value == "否"
    assert code_sheet["L7"].value == "非资产"
    assert code_sheet["M7"].value == "当前无准确编码对应，需要新增编码"
    assert code_sheet["N7"].value == "HXNI 检修维护部"
    assert code_sheet.freeze_panes is None
    assert f"物料编码申请表_{date.today():%Y%m%d}.xlsx" in unquote(
        code_export.headers["content-disposition"]
    )

    purchase_export = await client.post(
        "/api/v1/procurement/plans/export-purchase-application",
        headers=headers,
        json={"material_ids": [coded["id"]]},
    )
    assert purchase_export.status_code == 200, purchase_export.text
    assert f"WMS 申购表_{date.today():%Y%m%d}.xlsx" in unquote(
        purchase_export.headers["content-disposition"]
    )
    purchase_sheet = load_workbook(BytesIO(purchase_export.content)).active
    assert purchase_sheet.title == "WMS 申购表"
    assert purchase_sheet["A1"].value == "物料编码（必填）"
    assert purchase_sheet["A2"].value == coded["material_code"]
    assert purchase_sheet["B2"].value == "已编码接触器"
    assert str(purchase_sheet["C2"].value) == coded["planned_qty"]
    assert purchase_sheet["D2"].value == "应导出的申购负责人"
    assert purchase_sheet["E2"].value == "HXNI 检修维护部"
    assert purchase_sheet["F1"].value == "需求单号"
    assert purchase_sheet["F2"].value is None
    assert purchase_sheet["G1"].value == "用途"
    assert purchase_sheet["H2"].value.date() == date.today() + timedelta(days=90)
    assert purchase_sheet["I2"].value == "正常"
    assert purchase_sheet["J2"].value == "首次申购"
    assert purchase_sheet["M1"].value in (None, "")
    assert purchase_sheet["M2"].value in (None, "")
    assert purchase_sheet["N1"].value == "物料型号"
    assert purchase_sheet["N2"].value in (None, "")
    assert purchase_sheet["O1"].value == "计划型号"
    assert purchase_sheet["O2"].value == coded["model_spec"]


@pytest.mark.asyncio
async def test_purchase_application_export_marks_repeat_material_as_demand_increase(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    recorded = await create_purchase_plan(
        client, headers, "已申购过的物资", code="DQ-XLSX-REPEAT"
    )
    await move_to_record(client, headers, int(recorded["id"]))
    repeated = await create_purchase_plan(
        client, headers, "同编码新计划", code="DQ-XLSX-REPEAT"
    )
    fresh = await create_purchase_plan(
        client, headers, "首次申购计划", code="DQ-XLSX-FRESH"
    )

    response = await client.post(
        "/api/v1/procurement/plans/export-purchase-application",
        headers=headers,
        json={"material_ids": [repeated["id"], fresh["id"]]},
    )
    assert response.status_code == 200, response.text
    sheet = load_workbook(BytesIO(response.content)).active
    # 导出按系统展示顺序（同 sort_order 时 id 倒序）：后创建的首次申购计划在前。
    assert sheet["J2"].value == "首次申购"
    assert sheet["J3"].value == "物料需求增加"


@pytest.mark.asyncio
async def test_purchase_application_export_requires_code_subitem_and_usage(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    missing_code = await create_purchase_plan(client, headers, "缺编码计划")
    missing_subitem = await create_purchase_plan(
        client,
        headers,
        "缺子项号计划",
        code="DQ-XLSX-2",
        subitem_no=None,
    )
    missing_usage = await create_purchase_plan(
        client,
        headers,
        "缺用途计划",
        code="DQ-XLSX-3",
    )
    async with project_session() as session:
        material = await session.get(PurchaseMaterial, int(missing_usage["id"]))
        assert material is not None
        material.usage = " "
        await session.commit()

    response = await client.post(
        "/api/v1/procurement/plans/export-purchase-application",
        headers=headers,
        json={
            "material_ids": [
                missing_code["id"],
                missing_subitem["id"],
                missing_usage["id"],
            ]
        },
    )

    assert response.status_code == 409, response.text
    payload = response.json()
    assert payload["code"] == "PURCHASE_APPLICATION_EXPORT_FIELDS_REQUIRED"
    assert payload["message"] == "导出 WMS 申购表前请补全：编码、子项号、用途"
    assert payload["details"]["missing_fields"] == {
        "material_code": [missing_code["id"]],
        "subitem_no": [missing_subitem["id"]],
        "usage": [missing_usage["id"]],
    }


async def run_purchase_approval_export(
    client: AsyncClient,
    headers: dict[str, str],
    material_ids: list[int],
) -> tuple[dict[str, Any], Any]:
    """提交申购评审表导出并等到成功，返回（任务, 工作表）。

    导出已异步化（嵌入原图后单文件可能很大，同步返回会被网关 / 浏览器超时掐断）：
    接口只做必填校验并 202 秒回任务号，渲染在后台执行，终态后按 file_uuid 下载。
    """
    response = await client.post(
        "/api/v1/procurement/plans/export-purchase-approval",
        headers=headers,
        json={"material_ids": material_ids},
    )
    assert response.status_code == 202, response.text
    job = await await_export_job(client, headers, response.json()["id"])
    assert job["status"] == "SUCCEEDED", job
    assert job["export_type"] == "PURCHASE_APPROVAL"
    assert job["file_uuid"]
    download = await client.get(f"/api/v1/procurement/export-jobs/files/{job['file_uuid']}")
    assert download.status_code == 200, download.text
    return job, load_workbook(BytesIO(download.content)).active


@pytest.mark.asyncio
async def test_export_purchase_approval(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(
        client,
        headers,
        "审批表测试物资",
        code="DQ-APP-1",
        model_spec="CJX2-2510",
        planned_qty="8",
        purchase_responsible="王工",
        subitem_no="GX-99",
    )
    job, sheet = await run_purchase_approval_export(client, headers, [plan["id"]])
    assert sheet.title == "申购评审表"
    assert job["download_filename"] == f"申购评审表_{date.today():%Y%m%d}.xlsx"
    assert job["result"]["rows"] == 1
    assert job["result"]["image_count"] == 0
    assert [sheet.cell(1, column).value for column in range(1, 19)] == [
        "序号",
        "物料编码",
        "物料名称",
        "型号",
        "申请数量",
        "单位",
        "实际需求人",
        "使用部门",
        "用途",
        "库存量",
        "在途量",
        "全成本单价\n人民币",
        "总价\n人民币",
        "总价\n美元",
        "到现场日期",
        "紧急程度",
        "备注",
        "子项号",
    ]
    assert sheet.max_column == 18
    assert sheet["A2"].value == 1
    assert sheet["B2"].value == "DQ-APP-1"
    assert sheet["C2"].value == "审批表测试物资"
    assert sheet["D2"].value == "CJX2-2510"
    assert str(sheet["E2"].value) == "8"
    assert sheet["F2"].value == "个"
    assert sheet["G2"].value == "王工"
    assert sheet["H2"].value == "HXNI 检修维护部"
    assert sheet["I2"].value == "控制柜检修"
    # 华星总库存与申购记录都没有该编码：库存量 / 在途量记 0；没有价格时单价留空，总价仍预填公式。
    assert sheet["J2"].value == 0
    assert sheet["K2"].value == 0
    assert sheet["L2"].value in (None, "")
    assert sheet["M2"].value == "=E2*L2"
    assert sheet["N2"].value == "=M2/7"
    assert sheet["O2"].value.date() == date.today() + timedelta(days=80)
    assert sheet["P2"].value == "正常"
    assert sheet["Q2"].value == "新计划"
    assert sheet["R2"].value == "GX-99"
    assert sheet["S1"].value is None
    assert sheet["S2"].value is None


@pytest.mark.asyncio
async def test_purchase_approval_export_fills_stock_transit_price_and_formulas(
    client: AsyncClient,
) -> None:
    """评审表库存量取华星总库存、在途量取同编码申购记录（不看状态）、单价取价格库并预填公式。"""
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(
        client,
        headers,
        "评审表数量物资",
        code="DQ-APP-QTY",
        planned_qty="4",
        subitem_no="GX-QTY",
    )
    async with project_session() as session:
        session.add_all(
            [
                HuaXingInventory(
                    material_code="DQ-APP-QTY", name="交流接触器", quantity=Decimal("10.5"), unit_name="个"
                ),
                HuaXingInventory(
                    material_code="DQ-APP-QTY", name="交流接触器", quantity=Decimal("4.5"), unit_name="个"
                ),
                HuaXingInventory(
                    material_code="DQ-APP-OTHER", name="其他物资", quantity=Decimal("99"), unit_name="个"
                ),
            ]
        )
        request = PurchaseRequest(purchase_order_no="申购 2026/7/1", purchase_date=date(2026, 7, 1))
        session.add(request)
        await session.flush()

        def line(code: str, qty: str, status: str) -> PurchaseRequestLine:
            return PurchaseRequestLine(
                purchase_request_id=request.id,
                plan_date_snapshot=date(2026, 7, 1),
                material_code_snapshot=code,
                demand_department_snapshot="HXNI 检修维护部",
                material_name_snapshot="交流接触器",
                model_spec_snapshot="M1",
                unit_name_snapshot="个",
                actual_demand_person_snapshot="张三",
                purchase_responsible_snapshot="李工",
                purchase_qty=Decimal(qty),
                status=status,
                usage="检修",
            )

        session.add_all(
            [
                line("DQ-APP-QTY", "3", "已申购"),
                line("DQ-APP-QTY", "2", "已入库"),
                line("DQ-APP-OTHER", "100", "已申购"),
            ]
        )
        await session.execute(
            text("INSERT INTO material_price (material_code, unit_price) VALUES (:code, :price)"),
            {"code": "DQ-APP-QTY", "price": Decimal("88.5")},
        )
        await session.commit()

    _, sheet = await run_purchase_approval_export(client, headers, [plan["id"]])
    assert str(sheet["E2"].value) == "4"
    # 10.5 + 4.5；同编码申购记录 3 + 2（已入库也计入，不看状态）
    assert float(sheet["J2"].value) == 15
    assert float(sheet["K2"].value) == 5
    assert float(sheet["L2"].value) == 88.5
    assert sheet["M2"].value == "=E2*L2"
    assert sheet["N2"].value == "=M2/7"


@pytest.mark.asyncio
async def test_purchase_application_export_compares_material_and_plan_models(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    async with project_session() as session:
        await session.execute(
            text(
                "INSERT INTO material_code_library (material_code, name, model_spec, unit_name) "
                "VALUES (:code, :name, :model, :unit)"
            ),
            [
                {"code": "DQ-APP-SAME", "name": "同型号", "model": "CODE-M1", "unit": "个"},
                {"code": "DQ-APP-DIFF", "name": "异型号", "model": "CODE-M2", "unit": "个"},
            ],
        )
        await session.commit()
    same = await create_purchase_plan(
        client, headers, "型号一致物资", code="DQ-APP-SAME", model_spec="CODE-M1"
    )
    diff = await create_purchase_plan(
        client, headers, "型号不一致物资", code="DQ-APP-DIFF", model_spec="PLAN-M2"
    )
    response = await client.post(
        "/api/v1/procurement/plans/export-purchase-application",
        headers=headers,
        json={"material_ids": [same["id"], diff["id"]]},
    )
    assert response.status_code == 200, response.text
    sheet = load_workbook(BytesIO(response.content)).active
    # 按系统展示顺序（id 倒序）：后创建的异型号物资在前。
    assert sheet["N2"].value == "CODE-M2"
    assert sheet["O2"].value == "PLAN-M2"
    assert sheet["N3"].value == "CODE-M1"
    assert sheet["O3"].value == "一致"
    for cell in ("N2", "O2", "N3", "O3"):
        assert sheet[cell].fill.fill_type == "solid"
        assert sheet[cell].fill.fgColor.rgb in ("00D9EAD3", "FFD9EAD3", "D9EAD3")


@pytest.mark.asyncio
async def test_purchase_approval_export_requires_mandatory_fields(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    missing_subitem = await create_purchase_plan(
        client, headers, "缺子项号审批", code="DQ-APP-2", subitem_no=None
    )
    missing_model = await create_purchase_plan(
        client, headers, "缺型号审批", code="DQ-APP-3"
    )
    missing_name = await create_purchase_plan(client, headers, "缺名称审批", code="DQ-APP-4")
    async with project_session() as session:
        for material_id, field, value in (
            (missing_model["id"], "model_spec", " "),
            (missing_name["id"], "name", " "),
        ):
            material = await session.get(PurchaseMaterial, int(material_id))
            assert material is not None
            setattr(material, field, value)
        await session.commit()

    response = await client.post(
        "/api/v1/procurement/plans/export-purchase-approval",
        headers=headers,
        json={
            "material_ids": [
                missing_subitem["id"],
                missing_model["id"],
                missing_name["id"],
            ]
        },
    )

    assert response.status_code == 409, response.text
    payload = response.json()
    assert payload["code"] == "PURCHASE_APPROVAL_EXPORT_FIELDS_REQUIRED"
    assert payload["message"] == "导出申购评审表前请补全：子项号、物资名称、型号"
    assert payload["details"]["missing_fields"] == {
        "subitem_no": [missing_subitem["id"]],
        "name": [missing_name["id"]],
        "model_spec": [missing_model["id"]],
    }


@pytest.mark.asyncio
async def test_purchase_approval_export_omits_plan_images(client: AsyncClient) -> None:
    """申购评审表不含图片列，所选计划附带的原图不嵌入、image_count 为 0。"""
    headers = await auth_headers(client, "purchase")

    source = BytesIO()
    Image.new("RGB", (64, 40), "purple").save(source, format="PNG")
    uploaded = await client.post(
        "/api/v1/files/images",
        headers=headers,
        files={"file": ("approval.png", source.getvalue(), "image/png")},
    )
    assert uploaded.status_code == 201, uploaded.text
    file_id = uploaded.json()["id"]

    plan = await create_purchase_plan(
        client, headers, "审批表带图物资", code="DQ-APP-IMG", image_ids=[file_id]
    )

    job, sheet = await run_purchase_approval_export(client, headers, [plan["id"]])
    assert job["result"]["image_count"] == 0
    assert sheet.max_column == 18
    assert sheet["R1"].value == "子项号"
    assert sheet["S1"].value is None
    assert len(sheet._images) == 0


@pytest.mark.asyncio
async def test_purchase_result_exports_follow_filters_and_visible_columns(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    motor = await create_purchase_plan(client, headers, "导出电机", code="DQ-RESULT-1")
    await create_purchase_plan(client, headers, "不应导出的水泵", code="DQ-RESULT-2")

    plan_export = await client.post(
        "/api/v1/procurement/plans/export-results",
        headers=headers,
        json={
            "columns": ["name", "unit_name", "usage"],
            "name": "导出电机",
            "status": "正常",
        },
    )
    assert plan_export.status_code == 202, plan_export.text
    plan_job = await await_export_job(client, headers, plan_export.json()["id"])
    assert plan_job["status"] == "SUCCEEDED"
    assert plan_job["file_uuid"]
    plan_file = await client.get(
        f"/api/v1/procurement/export-jobs/files/{plan_job['file_uuid']}"
    )
    assert plan_file.status_code == 200, plan_file.text
    assert f"申购计划导出_{date.today():%Y%m%d}.xlsx" in unquote(
        plan_file.headers["content-disposition"]
    )
    plan_sheet = load_workbook(BytesIO(plan_file.content)).active
    assert [plan_sheet.cell(1, column).value for column in range(1, 4)] == [
        "名称",
        "计量单位",
        "用途",
    ]
    assert plan_sheet.max_column == 3
    assert plan_sheet.max_row == 2
    assert plan_sheet["A2"].value == motor["name"]
    assert plan_sheet["C2"].alignment.wrap_text is True

    record = await move_to_record(client, headers, int(motor["id"]))
    other_motor = await create_purchase_plan(
        client,
        headers,
        "导出电机",
        code="DQ-RESULT-3",
        actual_demand_person="其他需求人",
    )
    await move_to_record(client, headers, int(other_motor["id"]))
    record_export = await client.post(
        "/api/v1/procurement/records/export-results",
        headers=headers,
        json={
            "columns": [
                "material_name",
                "model_spec",
                "material_code",
                "purchase_qty",
                "usage",
                "status",
            ],
            "name": "导出电机",
            "actual_demand_person": record["actual_demand_person"],
            "status": "已申购",
        },
    )
    assert record_export.status_code == 202, record_export.text
    record_job = await await_export_job(client, headers, record_export.json()["id"])
    assert record_job["status"] == "SUCCEEDED"
    assert record_job["file_uuid"]
    record_file = await client.get(
        f"/api/v1/procurement/export-jobs/files/{record_job['file_uuid']}"
    )
    assert record_file.status_code == 200, record_file.text
    assert f"申购记录导出_{date.today():%Y%m%d}.xlsx" in unquote(
        record_file.headers["content-disposition"]
    )
    record_sheet = load_workbook(BytesIO(record_file.content)).active
    assert [record_sheet.cell(1, column).value for column in range(1, 7)] == [
        "物资名称",
        "物资型号",
        "物料编码",
        "申购数量",
        "用途",
        "状态",
    ]
    assert record_sheet.max_column == 6
    assert record_sheet.max_row == 2
    assert record_sheet["A2"].value == record["material_name"]
    assert record_sheet["B2"].value == record["model_spec"]
    assert record_sheet["C2"].value == record["material_code"]
    assert record_sheet["D2"].value == f"{record['purchase_qty']} {record['unit_name']}"
    assert record_sheet["E2"].value == record["usage"]
    assert record_sheet["F2"].value == "已申购"


@pytest.mark.asyncio
async def test_purchase_result_exports_respect_project_filter(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    second_headers = {**headers, "X-Test-Project-Id": str(SECOND_PROJECT_ID)}
    first = await create_purchase_plan(client, headers, "跨项目导出电机", code="DQ-PROJ-1")
    second = await create_purchase_plan(
        client, second_headers, "跨项目导出电机", code="DQ-PROJ-2"
    )

    plan_export = await client.post(
        "/api/v1/procurement/plans/export-results",
        headers=headers,
        params={"project_id": SECOND_PROJECT_ID},
        json={"columns": ["name", "material_code"], "name": "跨项目导出电机"},
    )
    assert plan_export.status_code == 202, plan_export.text
    plan_job = await await_export_job(client, headers, plan_export.json()["id"])
    assert plan_job["status"] == "SUCCEEDED"
    plan_file = await client.get(
        f"/api/v1/procurement/export-jobs/files/{plan_job['file_uuid']}"
    )
    plan_sheet = load_workbook(BytesIO(plan_file.content)).active
    assert plan_sheet.max_row == 2
    assert plan_sheet["B2"].value == "DQ-PROJ-2"

    all_export = await client.post(
        "/api/v1/procurement/plans/export-results",
        headers=headers,
        params={"project_id": "all"},
        json={"columns": ["material_code"], "name": "跨项目导出电机"},
    )
    assert all_export.status_code == 202, all_export.text
    all_job = await await_export_job(client, headers, all_export.json()["id"])
    assert all_job["status"] == "SUCCEEDED"
    all_file = await client.get(f"/api/v1/procurement/export-jobs/files/{all_job['file_uuid']}")
    all_sheet = load_workbook(BytesIO(all_file.content)).active
    assert all_sheet.max_row == 3
    assert {all_sheet["A2"].value, all_sheet["A3"].value} == {"DQ-PROJ-1", "DQ-PROJ-2"}

    await move_to_record(
        client, headers, int(first["id"]), trace_no="ZS-PROJ-1", purchase_order_no="SG-PROJ-1"
    )
    await move_to_record(
        client,
        second_headers,
        int(second["id"]),
        trace_no="ZS-PROJ-2",
        purchase_order_no="SG-PROJ-2",
    )
    record_export = await client.post(
        "/api/v1/procurement/records/export-results",
        headers=headers,
        params={"project_id": SECOND_PROJECT_ID},
        json={"columns": ["material_name", "material_code"], "name": "跨项目导出电机"},
    )
    assert record_export.status_code == 202, record_export.text
    record_job = await await_export_job(client, headers, record_export.json()["id"])
    assert record_job["status"] == "SUCCEEDED"
    record_file = await client.get(
        f"/api/v1/procurement/export-jobs/files/{record_job['file_uuid']}"
    )
    record_sheet = load_workbook(BytesIO(record_file.content)).active
    assert record_sheet.max_row == 2
    assert record_sheet["B2"].value == "DQ-PROJ-2"


@pytest.mark.asyncio
async def test_purchase_plan_exports_follow_system_display_order(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "顺序导出甲", code="ORDER-EXP-1")
    second = await create_purchase_plan(client, headers, "顺序导出乙", code="ORDER-EXP-2")
    third = await create_purchase_plan(client, headers, "顺序导出丙", code="ORDER-EXP-3")
    desired = [second["id"], third["id"], first["id"]]
    reorder = await client.patch(
        "/api/v1/procurement/plans/order",
        headers=headers,
        json={"ids": desired},
    )
    assert reorder.status_code == 204, reorder.text
    listing = await client.get(
        "/api/v1/procurement/plans",
        headers=headers,
        params={"name": "顺序导出"},
    )
    assert listing.status_code == 200, listing.text
    assert [item["id"] for item in listing.json()["items"]] == desired

    # 查询结果导出与系统列表展示顺序一致。
    plan_export = await client.post(
        "/api/v1/procurement/plans/export-results",
        headers=headers,
        json={"columns": ["name"], "name": "顺序导出"},
    )
    assert plan_export.status_code == 202, plan_export.text
    plan_job = await await_export_job(client, headers, plan_export.json()["id"])
    assert plan_job["status"] == "SUCCEEDED", plan_job
    plan_file = await client.get(
        f"/api/v1/procurement/export-jobs/files/{plan_job['file_uuid']}"
    )
    assert plan_file.status_code == 200, plan_file.text
    plan_sheet = load_workbook(BytesIO(plan_file.content)).active
    assert [plan_sheet[f"A{row}"].value for row in (2, 3, 4)] == [
        "顺序导出乙",
        "顺序导出丙",
        "顺序导出甲",
    ]

    # 勾选导出（WMS 申购表 / 申购评审表）同样按系统展示顺序，而不是传入的 id 顺序。
    selection = [first["id"], third["id"], second["id"]]
    wms = await client.post(
        "/api/v1/procurement/plans/export-purchase-application",
        headers=headers,
        json={"material_ids": selection},
    )
    assert wms.status_code == 200, wms.text
    wms_sheet = load_workbook(BytesIO(wms.content)).active
    assert [wms_sheet[f"B{row}"].value for row in (2, 3, 4)] == [
        "顺序导出乙",
        "顺序导出丙",
        "顺序导出甲",
    ]

    _, approval_sheet = await run_purchase_approval_export(client, headers, selection)
    assert [approval_sheet[f"C{row}"].value for row in (2, 3, 4)] == [
        "顺序导出乙",
        "顺序导出丙",
        "顺序导出甲",
    ]


@pytest.mark.asyncio
async def test_purchase_uncoded_export_follows_system_display_order(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "未编码顺序甲")
    second = await create_purchase_plan(client, headers, "未编码顺序乙")
    reorder = await client.patch(
        "/api/v1/procurement/plans/order",
        headers=headers,
        json={"ids": [first["id"], second["id"]]},
    )
    assert reorder.status_code == 204, reorder.text

    export = await client.get("/api/v1/procurement/plans/export-uncoded", headers=headers)
    assert export.status_code == 200, export.text
    sheet = load_workbook(BytesIO(export.content)).active
    assert [sheet[f"D{row}"].value for row in (7, 8)] == ["未编码顺序甲", "未编码顺序乙"]


@pytest.mark.asyncio
async def test_purchase_record_export_follows_system_display_order(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    for index, suffix in enumerate(("甲", "乙", "丙"), start=1):
        plan = await create_purchase_plan(
            client, headers, f"记录导出顺序{suffix}", code=f"ORDER-EXP-R{index}"
        )
        await move_to_record(
            client,
            headers,
            int(plan["id"]),
            purchase_order_no=f"ORDER-EXP-R{index}",
            trace_no=f"TRACE-EXP-R{index}",
        )
    initial = await client.get("/api/v1/procurement/records", headers=headers)
    assert initial.status_code == 200, initial.text
    items = initial.json()["items"]
    names_by_line = {item["line_id"]: item["material_name"] for item in items}
    reordered = [items[2]["line_id"], items[0]["line_id"], items[1]["line_id"]]
    response = await client.patch(
        "/api/v1/procurement/records/order",
        headers=headers,
        json={"ids": reordered},
    )
    assert response.status_code == 204, response.text
    listing = await client.get("/api/v1/procurement/records", headers=headers)
    assert [item["line_id"] for item in listing.json()["items"]] == reordered

    export = await client.post(
        "/api/v1/procurement/records/export-results",
        headers=headers,
        json={"columns": ["material_name"]},
    )
    assert export.status_code == 202, export.text
    job = await await_export_job(client, headers, export.json()["id"])
    assert job["status"] == "SUCCEEDED", job
    file = await client.get(f"/api/v1/procurement/export-jobs/files/{job['file_uuid']}")
    assert file.status_code == 200, file.text
    sheet = load_workbook(BytesIO(file.content)).active
    assert [sheet[f"A{row}"].value for row in (2, 3, 4)] == [
        names_by_line[line_id] for line_id in reordered
    ]


@pytest.mark.asyncio
async def test_purchase_by_id_exports_include_selected_plans_across_projects(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    second_headers = {**headers, "X-Test-Project-Id": str(SECOND_PROJECT_ID)}
    first = await create_purchase_plan(client, headers, "跨项目申请表甲", code="DQ-X-APP-1")
    second = await create_purchase_plan(
        client, second_headers, "跨项目申请表乙", code="DQ-X-APP-2"
    )

    application = await client.post(
        "/api/v1/procurement/plans/export-purchase-application",
        headers=headers,
        json={"material_ids": [first["id"], second["id"]]},
    )
    assert application.status_code == 200, application.text
    application_sheet = load_workbook(BytesIO(application.content)).active
    assert application_sheet.max_row == 3
    assert {
        application_sheet["A2"].value,
        application_sheet["A3"].value,
    } == {"DQ-X-APP-1", "DQ-X-APP-2"}

    job, approval_sheet = await run_purchase_approval_export(
        client, headers, [int(first["id"]), int(second["id"])]
    )
    assert job["result"]["rows"] == 2
    assert {approval_sheet["B2"].value, approval_sheet["B3"].value} == {
        "DQ-X-APP-1",
        "DQ-X-APP-2",
    }


@pytest.mark.asyncio
async def test_purchase_record_export_includes_subitem_no(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(
        client, headers, "导出子项电机", code="DQ-SUB-EXP", subitem_no="01-01"
    )
    record = await move_to_record(client, headers, int(plan["id"]))

    export = await client.post(
        "/api/v1/procurement/records/export-results",
        headers=headers,
        json={"columns": ["material_name", "subitem_no", "status"]},
    )
    assert export.status_code == 202, export.text
    job = await await_export_job(client, headers, export.json()["id"])
    assert job["status"] == "SUCCEEDED"
    assert job["file_uuid"]
    file = await client.get(f"/api/v1/procurement/export-jobs/files/{job['file_uuid']}")
    assert file.status_code == 200, file.text
    sheet = load_workbook(BytesIO(file.content)).active
    assert [sheet.cell(1, column).value for column in range(1, 4)] == [
        "物资名称",
        "子项号",
        "状态",
    ]
    assert sheet["A2"].value == record["material_name"]
    assert sheet["B2"].value == "01-01"
    assert sheet["C2"].value == "已申购"


@pytest.mark.asyncio
async def test_result_exports_embed_original_images(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")

    source = BytesIO()
    Image.new("RGB", (64, 40), "orange").save(source, format="PNG")
    uploaded = await client.post(
        "/api/v1/files/images",
        headers=headers,
        files={"file": ("export.png", source.getvalue(), "image/png")},
    )
    assert uploaded.status_code == 201, uploaded.text
    file_id = uploaded.json()["id"]

    motor = await create_purchase_plan(
        client, headers, "带图导出电机", code="DQ-EXPORT-IMG", image_ids=[file_id]
    )

    plan_export = await client.post(
        "/api/v1/procurement/plans/export-results",
        headers=headers,
        json={"columns": ["name", "images"], "name": "带图导出电机"},
    )
    assert plan_export.status_code == 202, plan_export.text
    plan_job = await await_export_job(client, headers, plan_export.json()["id"])
    assert plan_job["status"] == "SUCCEEDED"
    assert plan_job["result"]["image_count"] == 1
    assert plan_job["file_uuid"]
    plan_file = await client.get(
        f"/api/v1/procurement/export-jobs/files/{plan_job['file_uuid']}"
    )
    assert plan_file.status_code == 200, plan_file.text
    plan_sheet = load_workbook(BytesIO(plan_file.content)).active
    assert len(plan_sheet._images) == 1

    await move_to_record(client, headers, int(motor["id"]))

    record_export = await client.post(
        "/api/v1/procurement/records/export-results",
        headers=headers,
        json={"columns": ["material_name", "images"], "name": "带图导出电机"},
    )
    assert record_export.status_code == 202, record_export.text
    record_job = await await_export_job(client, headers, record_export.json()["id"])
    assert record_job["status"] == "SUCCEEDED"
    assert record_job["result"]["image_count"] == 1
    assert record_job["file_uuid"]
    record_file = await client.get(
        f"/api/v1/procurement/export-jobs/files/{record_job['file_uuid']}"
    )
    assert record_file.status_code == 200, record_file.text
    record_sheet = load_workbook(BytesIO(record_file.content)).active
    assert len(record_sheet._images) == 1


@pytest.mark.asyncio
async def test_missing_excel_template_returns_readable_400(
    client: AsyncClient, tmp_path
) -> None:
    headers = await auth_headers(client, "purchase")
    # 测试钩子把模板目录临时指向空目录，用完恢复。
    hooked = await client.post(
        "/api/v1/__test__/purchase/template-dir", json={"template_dir": str(tmp_path)}
    )
    assert hooked.status_code == 200, hooked.text
    previous_template_dir = hooked.json()["previous"]
    try:
        response = await client.get(
            "/api/v1/procurement/plans/export-uncoded", headers=headers
        )
    finally:
        await client.post(
            "/api/v1/__test__/purchase/template-dir",
            json={"template_dir": previous_template_dir},
        )

    assert response.status_code == 400
    assert response.json()["code"] == "EXPORT_TEMPLATE_MISSING"
    assert "material-code-application.json" in response.json()["message"]


@pytest.mark.asyncio
async def test_purchase_record_rejects_stale_header_version(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(
        client, headers, "记录版本冲突", code="DQ-STALE-HDR"
    )
    record = await move_to_record(client, headers, int(plan["id"]), "ZS-STALE-HDR")

    def payload(version: int) -> dict[str, object]:
        return {
            "version": version,
            "plan_date": record["plan_date"],
            "material_code": record["material_code"],
            "material_name": record["material_name"],
            "model_spec": record["model_spec"],
            "unit_name": record["unit_name"],
            "actual_demand_person": record["actual_demand_person"],
            "purchase_responsible": record["purchase_responsible"],
            "purchase_qty": record["purchase_qty"],
            "usage": record["usage"],
            "status": record["status"],
        }

    updated = await client.patch(
        f"/api/v1/procurement/records/{record['line_id']}",
        headers=headers,
        json=payload(int(record["version"])),
    )
    assert updated.status_code == 200, updated.text
    assert updated.json()["version"] == int(record["version"]) + 1

    stale = await client.patch(
        f"/api/v1/procurement/records/{record['line_id']}",
        headers=headers,
        json=payload(int(record["version"])),
    )
    assert stale.status_code == 409, stale.text
    assert stale.json()["code"] == "VERSION_CONFLICT"


@pytest.mark.asyncio
async def test_copy_purchase_plans_appends_suffix_and_keeps_other_fields(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    admin_headers = await auth_headers(client, "admin")
    file_id = await upload_png(client, headers, "copy-plan.png", "orange")
    source = await create_purchase_plan(
        client,
        headers,
        "带图复制计划",
        code="DQ-COPY-001",
        category="工具",
        planned_qty="8.5",
        model_spec="COPY-1",
        actual_demand_person="复制提报人",
        purchase_responsible="复制需求人",
        subitem_no="03-03",
        plan_date="2026-07-11",
        image_ids=[file_id],
        usage="复制测试用途",
        urgency="紧急",
    )
    second = await create_purchase_plan(client, headers, "第二条复制计划", code="DQ-COPY-002")
    deferred = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=headers,
        json={
            "materials": [{"id": second["id"], "version": second["version"]}],
            "status": "暂不申购",
        },
    )
    assert deferred.status_code == 200, deferred.text
    second = deferred.json()[0]

    copied = await client.post(
        "/api/v1/procurement/plans/copy",
        headers=headers,
        json={"material_ids": [source["id"], second["id"]]},
    )
    assert copied.status_code == 200, copied.text
    items = copied.json()
    assert [item["name"] for item in items] == ["带图复制计划_副本", "第二条复制计划_副本"]
    compare_fields = (
        "plan_date",
        "material_code",
        "category",
        "urgency",
        "demand_department",
        "model_spec",
        "unit_name",
        "actual_demand_person",
        "purchase_responsible",
        "planned_qty",
        "usage",
        "subitem_no",
        "remark",
        "status",
        "project_id",
    )
    for original, clone in zip((source, second), items):
        assert clone["id"] != original["id"]
        assert clone["version"] == 1
        for field in compare_fields:
            assert clone[field] == original[field], field
        assert [image["id"] for image in clone["images"]] == [
            image["id"] for image in original["images"]
        ]
    assert [image["id"] for image in items[0]["images"]] == [file_id]
    assert await attachment_reference_count(client, admin_headers, file_id) == 2

    # 任一条不存在时整批失败，不产生部分副本
    before = await client.get("/api/v1/procurement/plans", headers=headers, params={"page_size": 200})
    assert before.status_code == 200, before.text
    failed = await client.post(
        "/api/v1/procurement/plans/copy",
        headers=headers,
        json={"material_ids": [source["id"], 999999]},
    )
    assert failed.status_code == 400, failed.text
    assert failed.json()["code"] == "NOT_FOUND"
    after = await client.get("/api/v1/procurement/plans", headers=headers, params={"page_size": 200})
    assert {item["id"] for item in after.json()["items"]} == {
        item["id"] for item in before.json()["items"]
    }

    duplicate = await client.post(
        "/api/v1/procurement/plans/copy",
        headers=headers,
        json={"material_ids": [source["id"], source["id"]]},
    )
    assert duplicate.status_code == 422, duplicate.text
    assert duplicate.json()["code"] == "VALIDATION_ERROR"

    readonly_headers = await auth_headers(client, "readonly")
    forbidden = await client.post(
        "/api/v1/procurement/plans/copy",
        headers=readonly_headers,
        json={"material_ids": [source["id"]]},
    )
    assert forbidden.status_code == 403, forbidden.text


@pytest.mark.asyncio
async def test_default_purchase_order_numbers_are_unique_on_same_day(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    first = await create_purchase_plan(client, headers, "默认单号一", code="DQ-UNIQ-1")
    second = await create_purchase_plan(client, headers, "默认单号二", code="DQ-UNIQ-2")
    third = await create_purchase_plan(client, headers, "默认单号三", code="DQ-UNIQ-3")

    moved_first = await client.post(
        f"/api/v1/procurement/plans/{first['id']}/move-to-record",
        headers=headers,
        json={"purchase_date": "2026-07-18"},
    )
    moved_second = await client.post(
        f"/api/v1/procurement/plans/{second['id']}/move-to-record",
        headers=headers,
        json={"purchase_date": "2026-07-18"},
    )
    assert moved_first.status_code == 200, moved_first.text
    assert moved_second.status_code == 200, moved_second.text
    no_first = moved_first.json()["purchase_order_no"]
    no_second = moved_second.json()["purchase_order_no"]
    assert no_first != no_second
    assert no_second == f"{no_first}-2"

    # 前端预填的当天默认值（显式传回）也按自动号处理，不产生重号
    today = datetime.now(SHANGHAI)
    default_no = f"申购 {today.year}/{today.month}/{today.day}"
    moved_third = await client.post(
        f"/api/v1/procurement/plans/{third['id']}/move-to-record",
        headers=headers,
        json={"purchase_order_no": default_no, "purchase_date": "2026-07-18"},
    )
    assert moved_third.status_code == 200, moved_third.text
    assert moved_third.json()["purchase_order_no"] not in {no_first, no_second}


@pytest.mark.asyncio
async def test_restore_purchase_record_preserves_urgency(client: AsyncClient) -> None:
    headers = await auth_headers(client, "purchase")
    plan = await create_purchase_plan(
        client, headers, "紧急计划恢复", code="DQ-URGENCY", urgency="紧急"
    )
    assert plan["urgency"] == "紧急"
    record = await move_to_record(client, headers, int(plan["id"]), "ZS-URGENCY")
    restored = await client.post(
        f"/api/v1/procurement/records/{record['line_id']}/restore-to-plan",
        headers={**headers, "If-Match": str(record["version"])},
    )
    assert restored.status_code == 200, restored.text
    assert restored.json()["urgency"] == "紧急"
