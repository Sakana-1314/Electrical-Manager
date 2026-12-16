"""热点读缓存：写操作提交后版本号递增，下一次读取立即看到新值。"""

from __future__ import annotations

from httpx import AsyncClient

from tests.conftest import auth_headers


async def test_hazard_filter_options_invalidated_after_create(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    unit = await client.post(
        "/api/v1/hazards/units",
        headers=admin,
        json={"name": "电气车间", "person": "李建军"},
    )
    hazard_type = await client.post(
        "/api/v1/hazards/types",
        headers=admin,
        json={"major": "电气设备", "minor": "绝缘破损"},
    )
    assert unit.status_code == 201, unit.text
    assert hazard_type.status_code == 201, hazard_type.text

    # 先读一次把筛选项写进缓存。
    warm = await client.get("/api/v1/hazards/filter-options", headers=admin)
    assert warm.status_code == 200, warm.text
    assert "缓存测试员" not in warm.json()["rectify_persons"]

    created = await client.post(
        "/api/v1/hazards",
        headers=admin,
        json={
            "description": "缓存失效验证",
            "hazard_unit_id": unit.json()["id"],
            "hazard_type_id": hazard_type.json()["id"],
            "rectify_person": "缓存测试员",
        },
    )
    assert created.status_code == 201, created.text

    after = await client.get("/api/v1/hazards/filter-options", headers=admin)
    assert after.status_code == 200, after.text
    assert "缓存测试员" in after.json()["rectify_persons"]


async def test_project_list_invalidated_after_create(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    warm = await client.get("/api/v1/projects", headers=admin)
    assert warm.status_code == 200, warm.text
    assert all(item["name"] != "缓存测试项目" for item in warm.json())

    created = await client.post(
        "/api/v1/projects",
        headers=admin,
        json={"name": "缓存测试项目", "enabled": True},
    )
    assert created.status_code == 201, created.text

    after = await client.get("/api/v1/projects", headers=admin)
    assert after.status_code == 200, after.text
    assert any(item["name"] == "缓存测试项目" for item in after.json())
