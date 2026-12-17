from __future__ import annotations

import pytest
from httpx import AsyncClient

from tests.conftest import auth_headers, project_session


@pytest.mark.asyncio
async def test_advanced_settings_permissions_and_round_trip(client: AsyncClient) -> None:
    unauthorized = await client.get("/api/v1/system/settings/advanced")
    assert unauthorized.status_code == 401

    readonly = await auth_headers(client, "readonly")
    forbidden = await client.get(
        "/api/v1/system/settings/advanced", headers=readonly
    )
    assert forbidden.status_code == 403

    admin = await auth_headers(client, "admin")
    initial = await client.get(
        "/api/v1/system/settings/advanced", headers=admin
    )
    assert initial.status_code == 200, initial.text
    assert initial.json() == {
        "mini_program_registration_enabled": True,
        "default_permissions": ["lite:read", "purchase:read", "huaxing:read"],
        "updated_at": None,
        "version": 0,
    }

    saved = await client.put(
        "/api/v1/system/settings/advanced",
        headers=admin,
        json={
            "mini_program_registration_enabled": False,
            "version": 0,
        },
    )
    assert saved.status_code == 200, saved.text
    assert saved.json()["mini_program_registration_enabled"] is False
    # 未显式提交 default_permissions 时保持现状
    assert saved.json()["default_permissions"] == ["lite:read", "purchase:read", "huaxing:read"]
    assert saved.json()["version"] == 1
    assert saved.json()["updated_at"] is not None

    stale = await client.put(
        "/api/v1/system/settings/advanced",
        headers=admin,
        json={
            "mini_program_registration_enabled": True,
            "version": 0,
        },
    )
    assert stale.status_code == 409, stale.text
    assert stale.json()["code"] == "VERSION_CONFLICT"

    invalid = await client.put(
        "/api/v1/system/settings/advanced",
        headers=admin,
        json={"mini_program_registration_enabled": True},
    )
    assert invalid.status_code == 422
    # version 是必填的乐观锁字段
    assert invalid.json()["code"] == "VALIDATION_ERROR"


@pytest.mark.asyncio
async def test_default_permissions_apply_to_new_users_and_validate_keys(
    client: AsyncClient,
) -> None:
    """默认用户权限可在高级设置里配置，新建用户未显式传权限时使用它。"""
    admin = await auth_headers(client, "admin")
    current = await client.get(
        "/api/v1/system/settings/advanced", headers=admin
    )
    saved = await client.put(
        "/api/v1/system/settings/advanced",
        headers=admin,
        json={
            "mini_program_registration_enabled": True,
            "default_permissions": ["warehouse:read", "purchase:read"],
            "version": current.json()["version"],
        },
    )
    assert saved.status_code == 200, saved.text
    assert saved.json()["default_permissions"] == ["warehouse:read", "purchase:read"]

    created = await client.post(
        "/api/v1/users",
        headers=admin,
        json={
            "username": "default-perm-user",
            "password": "123456",
            "display_name": "默认权限用户",
        },
    )
    assert created.status_code == 201, created.text
    assert created.json()["permissions"] == ["warehouse:read", "purchase:read"]

    invalid = await client.put(
        "/api/v1/system/settings/advanced",
        headers=admin,
        json={
            "mini_program_registration_enabled": True,
            "default_permissions": ["bogus:read"],
            "version": saved.json()["version"],
        },
    )
    assert invalid.status_code == 422
    assert invalid.json()["code"] == "INVALID_PERMISSIONS"


@pytest.mark.asyncio
async def test_default_permissions_accept_lite_keys(client: AsyncClient) -> None:
    """精简二级库是独立权限位：默认权限矩阵可以只勾精简库。"""
    admin = await auth_headers(client, "admin")
    saved = await client.put(
        "/api/v1/system/settings/advanced",
        headers=admin,
        json={
            "mini_program_registration_enabled": True,
            "default_permissions": ["lite:read", "lite:write"],
            "version": 0,
        },
    )
    assert saved.status_code == 200, saved.text
    # 写权限自动包含同模块读权限
    assert saved.json()["default_permissions"] == ["lite:read", "lite:write"]
