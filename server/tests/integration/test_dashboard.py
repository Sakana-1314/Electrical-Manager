"""工作台聚合口径测试。"""

from __future__ import annotations

import pytest
from httpx import AsyncClient

from tests.conftest import auth_headers
from tests.integration.test_ledger import create_item, create_tag
from tests.integration.test_procurement import create_purchase_plan


@pytest.mark.asyncio
async def test_dashboard_in_progress_only_counts_purchase_flow_statuses(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "purchase")
    in_progress_plan = await create_purchase_plan(
        client, headers, "在途统计一", code="DASH-1"
    )
    cancelled_plan = await create_purchase_plan(client, headers, "在途统计二", code="DASH-2")

    first = await client.post(
        f"/api/v1/procurement/plans/{in_progress_plan['id']}/move-to-record",
        headers=headers,
        json={"purchase_date": "2026-07-18", "status": "已采购"},
    )
    second = await client.post(
        f"/api/v1/procurement/plans/{cancelled_plan['id']}/move-to-record",
        headers=headers,
        json={"purchase_date": "2026-07-18", "status": "已取消"},
    )
    assert first.status_code == 200, first.text
    assert second.status_code == 200, second.text

    summary = await client.get("/api/v1/dashboard/summary", headers=headers)
    assert summary.status_code == 200, summary.text
    assert summary.json()["purchase_in_progress_count"] == 1


@pytest.mark.asyncio
async def test_dashboard_counts_ledger_items_and_tags(client: AsyncClient) -> None:
    headers = await auth_headers(client, "ledger")
    parent = await create_item(client, headers, name="1# 配电柜")
    await create_item(client, headers, name="塑壳断路器", parent_id=parent["id"])
    root_tag = await create_tag(client, headers, name="配电柜")
    await create_tag(client, headers, name="低压柜", parent_id=root_tag["id"])

    summary = await client.get("/api/v1/dashboard/summary", headers=headers)
    assert summary.status_code == 200, summary.text
    body = summary.json()
    assert body["ledger_item_count"] == 2
    assert body["ledger_parent_count"] == 1
    assert body["ledger_leaf_count"] == 1
    assert body["ledger_tag_count"] == 2
