import pytest
from httpx import AsyncClient

from tests.conftest import auth_headers


async def create_user(client: AsyncClient, admin: dict[str, str], username: str) -> dict:
    response = await client.post(
        "/api/v1/users",
        headers=admin,
        json={
            "username": username,
            "password": "123456",
            "display_name": username,
            "permissions": ["warehouse:read"],
        },
    )
    assert response.status_code == 201, response.text
    return response.json()


@pytest.mark.asyncio
async def test_admin_binds_lists_transfers_and_unbinds_third_party_account(
    client: AsyncClient,
) -> None:
    admin = await auth_headers(client, "admin")
    first = await create_user(client, admin, "tp-first")
    second = await create_user(client, admin, "tp-second")

    created = await client.post(
        "/api/v1/system/third-party-accounts",
        headers=admin,
        json={
            "user_id": first["id"],
            "provider": "wechat_miniprogram",
            "app_id": "wx-test-primary",
            "openid": "openid-bound-1",
            "display_name": "微信账号一",
        },
    )
    assert created.status_code == 201, created.text
    account = created.json()
    assert account["user_id"] == first["id"]
    assert account["openid"] == "openid-bound-1"

    # 用户列表回显账号数量
    users = await client.get("/api/v1/users", params={"keyword": "tp-first"}, headers=admin)
    assert users.status_code == 200
    assert users.json()["items"][0]["third_party_account_count"] == 1

    # 重复绑定 → 409，并返回已有账号所属用户
    duplicate = await client.post(
        "/api/v1/system/third-party-accounts",
        headers=admin,
        json={
            "user_id": second["id"],
            "provider": "wechat_miniprogram",
            "app_id": "wx-test-primary",
            "openid": "openid-bound-1",
        },
    )
    assert duplicate.status_code == 409, duplicate.text
    assert duplicate.json()["code"] == "THIRD_PARTY_ACCOUNT_ALREADY_BOUND"

    # 列表按用户筛选
    listed = await client.get(
        "/api/v1/system/third-party-accounts",
        params={"user_id": first["id"], "provider": "wechat_miniprogram"},
        headers=admin,
    )
    assert listed.status_code == 200
    assert listed.json()["total"] == 1

    # 转移给第二个用户
    transferred = await client.patch(
        f"/api/v1/system/third-party-accounts/{account['id']}",
        headers=admin,
        json={"user_id": second["id"], "version": account["version"]},
    )
    assert transferred.status_code == 200, transferred.text
    assert transferred.json()["user_id"] == second["id"]

    stale = await client.patch(
        f"/api/v1/system/third-party-accounts/{account['id']}",
        headers=admin,
        json={"display_name": "过期修改", "version": account["version"]},
    )
    assert stale.status_code == 409, stale.text
    assert stale.json()["code"] == "VERSION_CONFLICT"

    # 解绑
    deleted = await client.delete(
        f"/api/v1/system/third-party-accounts/{account['id']}", headers=admin
    )
    assert deleted.status_code == 204, deleted.text
    listed = await client.get(
        "/api/v1/system/third-party-accounts", params={"user_id": second["id"]}, headers=admin
    )
    assert listed.json()["total"] == 0
