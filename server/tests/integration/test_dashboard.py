"""工作台聚合口径测试。"""

from __future__ import annotations

import pytest
from httpx import AsyncClient

from tests.conftest import auth_headers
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
