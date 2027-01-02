from __future__ import annotations

from urllib.parse import parse_qsl
from uuid import UUID

import httpx
import pytest
from httpx import AsyncClient

from tests.conftest import DEFAULT_ORGANIZATION_ID, auth_headers, project_session
from tests.go_upstream import UpstreamStub
from tests.testkit.accounts import create_mini_program_user
from tests.testkit.security import create_access_token


@pytest.mark.asyncio
async def test_my_api_token_is_created_once_and_authenticates(client: AsyncClient) -> None:
    """用户设置里读取自己的 MCP 令牌：没有时自动生成，之后保持同一令牌（不轮换）。"""
    # 小程序注册的来源用户没有密码和接口令牌，与线上普通用户一致。
    async with project_session() as session:
        user_id = await create_mini_program_user(
            session, "自助令牌用户", permissions=("warehouse:read",)
        )
    headers = {"Authorization": f"Bearer {create_access_token(user_id)}"}

    first = await client.get("/api/v1/auth/me/api-token", headers=headers)
    assert first.status_code == 200, first.text
    token = first.json()["api_token"]
    assert token
    UUID(token)

    second = await client.get("/api/v1/auth/me/api-token", headers=headers)
    assert second.status_code == 200, second.text
    assert second.json()["api_token"] == token

    me = await client.get("/api/v1/auth/me", headers={"X-API-Token": token})
    assert me.status_code == 200, me.text
    assert me.json()["id"] == user_id


@pytest.mark.asyncio
async def test_change_my_password_requires_only_login(client: AsyncClient) -> None:
    """用户设置改密码：有登录态即可，不校验旧密码；修改后旧密码失效、新密码可登录。"""
    admin = await auth_headers(client, "admin")
    created = await client.post(
        "/api/v1/users",
        headers=admin,
        json={
            "username": "self-password",
            "password": "123456",
            "display_name": "自助改密用户",
            "permissions": ["warehouse:read"],
        },
    )
    assert created.status_code == 201, created.text
    headers = await auth_headers(client, "self-password")

    changed = await client.patch(
        "/api/v1/auth/me/password",
        headers=headers,
        json={"new_password": "new-pass-123"},
    )
    assert changed.status_code == 204, changed.text

    old_login = await client.post(
        "/api/v1/auth/login", json={"username": "self-password", "password": "123456"}
    )
    assert old_login.status_code == 401
    new_login = await client.post(
        "/api/v1/auth/login", json={"username": "self-password", "password": "new-pass-123"}
    )
    assert new_login.status_code == 200, new_login.text


@pytest.mark.asyncio
async def test_login_requires_turnstile_when_enabled(client: AsyncClient) -> None:
    """开启 Turnstile 时，登录必须携带通过 siteverify 且 action / hostname 匹配的人机令牌。"""
    seen: list[dict[str, str]] = []

    async def handler(request: httpx.Request) -> httpx.Response:
        form = {key: value for key, value in parse_qsl(request.content.decode(), keep_blank_values=True)}
        seen.append(form)
        token = form.get("response", "")
        if token == "good-token":
            return httpx.Response(
                200,
                json={
                    "success": True,
                    "action": "login",
                    "hostname": "electrical.yangrucheng.top",
                },
            )
        if token == "wrong-action":
            return httpx.Response(
                200,
                json={
                    "success": True,
                    "action": "other",
                    "hostname": "electrical.yangrucheng.top",
                },
            )
        return httpx.Response(
            200, json={"success": False, "error-codes": ["invalid-input-response"]}
        )

    stub = UpstreamStub(handler)
    stub.start()
    try:
        configured = await client.post(
            "/__test__/auth/turnstile",
            json={
                "enabled": True,
                "secret": "test-secret",
                "hostnames": ["electrical.yangrucheng.top"],
                "base_url": stub.base_url,
            },
        )
        assert configured.status_code == 200, configured.text

        missing = await client.post(
            "/api/v1/auth/login", json={"username": "admin", "password": "123456"}
        )
        assert missing.status_code == 403, missing.text
        assert missing.json()["code"] == "TURNSTILE_FAILED"
        assert seen == []

        bad = await client.post(
            "/api/v1/auth/login",
            headers={"X-Turnstile-Token": "wrong-action"},
            json={"username": "admin", "password": "123456"},
        )
        assert bad.status_code == 403, bad.text
        assert bad.json()["code"] == "TURNSTILE_FAILED"

        ok = await client.post(
            "/api/v1/auth/login",
            headers={"X-Turnstile-Token": "good-token"},
            json={"username": "admin", "password": "123456"},
        )
        assert ok.status_code == 200, ok.text
        assert ok.json()["access_token"]
        assert seen[-1]["secret"] == "test-secret"
        assert seen[-1]["response"] == "good-token"
    finally:
        await client.post("/__test__/auth/turnstile", json={"enabled": False})
        stub.stop()


@pytest.mark.asyncio
async def test_login_locks_client_ip_after_repeated_failures(client: AsyncClient) -> None:
    """按客户端 IP 锁定：不同用户名共享计数；第 21 次起 429 + Retry-After，即使密码正确也继续 429。"""
    admin = await auth_headers(client, "admin")
    username = "login-lockout-user"
    created = await client.post(
        "/api/v1/users",
        headers=admin,
        json={
            "username": username,
            "password": "123456",
            "display_name": "登录锁定用例用户",
            "permissions": ["warehouse:read"],
        },
    )
    assert created.status_code == 201, created.text

    # 交替使用存在/不存在的用户名，证明计数按 IP 而不是按 username。
    for attempt in range(1, 21):
        target = username if attempt % 2 else "ip-lock-nonexistent-user"
        response = await client.post(
            "/api/v1/auth/login", json={"username": target, "password": "wrong-password"}
        )
        assert response.status_code == 401, f"第 {attempt} 次失败: {response.text}"
        assert response.json()["code"] == "INVALID_CREDENTIALS"

    locked = await client.post(
        "/api/v1/auth/login", json={"username": username, "password": "wrong-password"}
    )
    assert locked.status_code == 429, locked.text
    assert locked.json()["code"] == "TOO_MANY_LOGIN_ATTEMPTS"
    assert locked.json()["message"] == "登录失败次数过多，请稍后再试"
    retry_after = int(locked.headers["Retry-After"])
    assert 0 < retry_after <= 15 * 60

    # 锁定期内密码正确也不放行，且不泄漏「密码是否正确」。
    correct = await client.post(
        "/api/v1/auth/login", json={"username": username, "password": "123456"}
    )
    assert correct.status_code == 429, correct.text
    assert correct.json()["code"] == "TOO_MANY_LOGIN_ATTEMPTS"


@pytest.mark.asyncio
async def test_login_returns_timestamps_and_refreshes_last_used_at(client: AsyncClient) -> None:
    """登录响应回显创建时间，并把最近登录时间落库；/me 读到同一份数据。"""
    login = await client.post(
        "/api/v1/auth/login", json={"username": "admin", "password": "123456"}
    )
    assert login.status_code == 200, login.text
    user = login.json()["user"]
    assert user["created_at"]
    assert user["last_used_at"] is not None
    assert user["organization_id"] == DEFAULT_ORGANIZATION_ID
    assert user["organization_name"] == "检修维护部"
    assert "department_name" not in user

    me = await client.get(
        "/api/v1/auth/me",
        headers={"Authorization": f"Bearer {login.json()['access_token']}"},
    )
    assert me.status_code == 200, me.text
    assert me.json()["created_at"] == user["created_at"]
    assert me.json()["last_used_at"] == user["last_used_at"]


@pytest.mark.asyncio
async def test_refresh_issues_a_new_token_pair(client: AsyncClient) -> None:
    login = await client.post(
        "/api/v1/auth/login", json={"username": "admin", "password": "123456"}
    )
    assert login.status_code == 200, login.text
    tokens = login.json()
    assert tokens["refresh_token"]

    refreshed = await client.post(
        "/api/v1/auth/refresh", json={"refresh_token": tokens["refresh_token"]}
    )
    assert refreshed.status_code == 200, refreshed.text
    assert refreshed.json()["access_token"] != tokens["access_token"]
    assert refreshed.json()["refresh_token"] != tokens["refresh_token"]

    me = await client.get(
        "/api/v1/auth/me",
        headers={"Authorization": f"Bearer {refreshed.json()['access_token']}"},
    )
    assert me.status_code == 200
    assert me.json()["username"] == "admin"


@pytest.mark.asyncio
async def test_access_token_cannot_be_used_as_refresh_token(client: AsyncClient) -> None:
    login = await client.post(
        "/api/v1/auth/login", json={"username": "admin", "password": "123456"}
    )
    response = await client.post(
        "/api/v1/auth/refresh", json={"refresh_token": login.json()["access_token"]}
    )
    assert response.status_code == 401
    assert response.json()["code"] == "INVALID_REFRESH_TOKEN"


@pytest.mark.asyncio
async def test_permanent_api_token_authenticates_from_supported_headers(
    client: AsyncClient,
) -> None:
    admin_login = await client.post(
        "/api/v1/auth/login", json={"username": "admin", "password": "123456"}
    )
    users = await client.get(
        "/api/v1/users",
        headers={"Authorization": f"Bearer {admin_login.json()['access_token']}"},
    )
    warehouse_id = next(
        item["id"] for item in users.json()["items"] if item["username"] == "warehouse"
    )
    # 种子用户不预置接口令牌，列表读取回显 None。
    assert "api_token" not in admin_login.json()["user"]
    assert all(item["api_token"] is None for item in users.json()["items"])
    regenerated = await client.post(
        f"/api/v1/users/{warehouse_id}/api-token/regenerate",
        headers={"Authorization": f"Bearer {admin_login.json()['access_token']}"},
        json={"version": next(
            item["version"] for item in users.json()["items"] if item["username"] == "warehouse"
        )},
    )
    assert regenerated.status_code == 200, regenerated.text
    api_token = regenerated.json()["api_token"]
    parsed = UUID(api_token)
    assert parsed.version == 4
    assert str(parsed) == api_token

    for headers in (
        {"X-API-Token": api_token},
        {"Authorization": f"Bearer {api_token}"},
    ):
        response = await client.get("/api/v1/auth/me", headers=headers)
        assert response.status_code == 200, response.text
        assert response.json()["username"] == "warehouse"

    # 重新生成后写入密文，列表读取即可解密持续回显，无需再次重新生成。
    after = await client.get(
        "/api/v1/users",
        headers={"Authorization": f"Bearer {admin_login.json()['access_token']}"},
    )
    warehouse_row = next(i for i in after.json()["items"] if i["id"] == warehouse_id)
    assert warehouse_row["api_token"] == api_token


@pytest.mark.asyncio
async def test_invalid_api_token_is_rejected(client: AsyncClient) -> None:
    response = await client.get(
        "/api/v1/auth/me",
        headers={"X-API-Token": "00000000-0000-4000-8000-000000000000"},
    )
    assert response.status_code == 401
    assert response.json()["code"] == "INVALID_TOKEN"


@pytest.mark.asyncio
async def test_handoff_code_exchanges_for_full_session(client: AsyncClient) -> None:
    """小程序 → 网页版：一次性登录交接码兑换与密码登录一致的 access + refresh 会话。"""
    login = await client.post(
        "/api/v1/auth/login", json={"username": "admin", "password": "123456"}
    )
    headers = {"Authorization": f"Bearer {login.json()['access_token']}"}
    created = await client.post("/api/v1/auth/handoff-codes", headers=headers)
    assert created.status_code == 201, created.text
    code = created.json()["code"]
    assert created.json()["expires_at"]

    exchanged = await client.post(f"/api/v1/auth/handoff-codes/{code}/exchange")
    assert exchanged.status_code == 200, exchanged.text
    session = exchanged.json()
    assert session["token_type"] == "Bearer"
    assert session["access_token"] and session["refresh_token"]
    assert session["user"]["username"] == "admin"

    me = await client.get(
        "/api/v1/auth/me",
        headers={"Authorization": f"Bearer {session['access_token']}"},
    )
    assert me.status_code == 200, me.text
    assert me.json()["id"] == login.json()["user"]["id"]

    # 一次性：交接码兑换后立即失效。
    reused = await client.post(f"/api/v1/auth/handoff-codes/{code}/exchange")
    assert reused.status_code == 400, reused.text
    assert reused.json()["code"] == "INVALID_HANDOFF_CODE"

    missing = await client.post(
        "/api/v1/auth/handoff-codes/0198f3a7-2c00-7000-8000-000000000001/exchange"
    )
    assert missing.status_code == 400, missing.text
    assert missing.json()["code"] == "INVALID_HANDOFF_CODE"
