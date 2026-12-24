"""检修任务单并发单号、完成字段保留与报修时间联动测试。"""

from __future__ import annotations

import asyncio

import pytest
from httpx import AsyncClient

from tests.conftest import auth_headers


async def _create_repair(
    client: AsyncClient, headers: dict[str, str], reported_at: str | None = None
) -> dict:
    body: dict[str, object] = {
        "equipment_name": "1# 回转窑主电机",
        "fault_description": "电机异响",
    }
    if reported_at is not None:
        body["reported_at"] = reported_at
    response = await client.post("/api/v1/repairs", headers=headers, json=body)
    assert response.status_code == 201, response.text
    return response.json()


@pytest.mark.asyncio
async def test_concurrent_repair_create_with_same_reported_at_succeeds(
    client: AsyncClient,
) -> None:
    headers = await auth_headers(client, "admin")
    reported_at = "2026-07-18T11:00:00+08:00"
    responses = await asyncio.gather(
        client.post(
            "/api/v1/repairs",
            headers=headers,
            json={
                "equipment_name": "并发报修一",
                "fault_description": "设备异常一",
                "reported_at": reported_at,
            },
        ),
        client.post(
            "/api/v1/repairs",
            headers=headers,
            json={
                "equipment_name": "并发报修二",
                "fault_description": "设备异常二",
                "reported_at": reported_at,
            },
        ),
    )
    for response in responses:
        assert response.status_code == 201, response.text
    order_nos = {response.json()["order_no"] for response in responses}
    assert len(order_nos) == 2


@pytest.mark.asyncio
async def test_complete_keeps_omitted_confirmation_fields(client: AsyncClient) -> None:
    headers = await auth_headers(client, "admin")
    created = await _create_repair(client, headers, "2026-07-18T10:00:00+08:00")
    repaired_id = int(created["id"])

    patched = await client.patch(
        f"/api/v1/repairs/{repaired_id}",
        headers=headers,
        json={
            "version": created["version"],
            "personnel_evacuated": True,
            "materials_checked": True,
            "temporary_facilities_removed": True,
            "site_cleaned": True,
            "trial_run": True,
            "delivered": True,
            "workshop_support": "电气车间",
        },
    )
    assert patched.status_code == 200, patched.text

    accepted = await client.post(
        f"/api/v1/repairs/{repaired_id}/accept",
        headers=headers,
        json={"version": patched.json()["version"]},
    )
    assert accepted.status_code == 200, accepted.text

    completed = await client.post(
        f"/api/v1/repairs/{repaired_id}/complete",
        headers=headers,
        json={
            "version": accepted.json()["version"],
            "handling_method": "紧固接线并试运行",
        },
    )
    assert completed.status_code == 200, completed.text
    body = completed.json()
    assert body["personnel_evacuated"] is True
    assert body["materials_checked"] is True
    assert body["temporary_facilities_removed"] is True
    assert body["site_cleaned"] is True
    assert body["trial_run"] is True
    assert body["delivered"] is True
    assert body["workshop_support"] == "电气车间"


@pytest.mark.asyncio
async def test_update_reported_at_recomputes_order_no(client: AsyncClient) -> None:
    headers = await auth_headers(client, "admin")
    created = await _create_repair(client, headers, "2026-07-18T10:00:00+08:00")
    assert created["order_no"] == "20260718100000"

    updated = await client.patch(
        f"/api/v1/repairs/{created['id']}",
        headers=headers,
        json={
            "version": created["version"],
            "reported_at": "2026-09-05T12:30:45+08:00",
        },
    )
    assert updated.status_code == 200, updated.text
    assert updated.json()["order_no"] == "20260905123045"
    assert updated.json()["reported_at"].startswith("2026-09-05T04:30:45")
