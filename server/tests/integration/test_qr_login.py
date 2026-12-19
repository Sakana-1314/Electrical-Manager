from __future__ import annotations

import asyncio
import json
import re

import pytest
from httpx import AsyncClient

from tests.conftest import api_client, project_session
from tests.go_upstream import StartWechat
from tests.go_upstream import go_wechat as _go_wechat_fixture
from tests.testkit.accounts import create_mini_program_user
from tests.testkit.security import create_mini_program_access_token

go_wechat = _go_wechat_fixture  # 微信接口桩（pytest fixture）


async def mini_headers(display_name: str) -> dict[str, str]:
    async with project_session() as session:
        user_id = await create_mini_program_user(session, display_name)
    return {"Authorization": f"Bearer {create_mini_program_access_token(user_id)}"}


async def next_sse_event(lines) -> tuple[str, dict]:
    """从 SSE 行流里读出下一个完整事件（跳过注释 / 心跳行）。"""
    event = ""
    data: list[str] = []
    while True:
        line = await asyncio.wait_for(anext(lines), timeout=3)
        if line.startswith(":"):
            continue
        if line == "":
            if event:
                return event, json.loads("\n".join(data))
            continue
        if line.startswith("event:"):
            event = line.split(":", 1)[1].strip()
        elif line.startswith("data:"):
            data.append(line.split(":", 1)[1].strip())


@pytest.mark.asyncio
async def test_qr_login_flow_uses_memory_session_and_mini_program_code(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    code_requests: list[dict[str, object]] = []
    scheme_requests: list[dict[str, object]] = []

    def fake_login_code(body: dict[str, object]) -> bytes:
        code_requests.append(body)
        assert body["page"] == "pages/web-login/web-login"
        assert body["check_path"] is False
        assert re.fullmatch(r"[0-9a-f]{32}", str(body["scene"]))
        return b"qr-login-png"

    def fake_login_scheme(body: dict[str, object]) -> str:
        scheme_requests.append(body)
        jump = body["jump_wxa"]
        assert isinstance(jump, dict)
        assert jump["path"] == "/pages/web-login/web-login"
        assert re.fullmatch(r"scene=[0-9a-f]{32}", str(jump["query"]))
        assert jump["env_version"] == "release"
        assert body["is_expire"] is True
        assert body["expire_type"] == 1
        assert body["expire_interval"] == 1
        return "weixin://dl/business/?t=qr-login"

    await go_wechat(material_code=fake_login_code, login_scheme=fake_login_scheme)

    created = await client.post("/api/v1/auth/qr-sessions")
    assert created.status_code == 201, created.text
    session = created.json()
    assert re.fullmatch(
        r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}",
        session["session_id"],
    )
    assert session["expires_at"].endswith("+00:00")
    session_id = session["session_id"]

    code = await client.get(f"/api/v1/auth/qr-sessions/{session_id}/code")
    assert code.status_code == 200, code.text
    assert code.headers["content-type"] == "image/png"
    assert code.headers["cache-control"] == "no-store"
    assert code.content == b"qr-login-png"
    # 同一会话第二次取码使用内存缓存，不再调微信接口。
    again = await client.get(f"/api/v1/auth/qr-sessions/{session_id}/code")
    assert again.content == b"qr-login-png"
    assert len(code_requests) == 1

    scheme = await client.get(f"/api/v1/auth/qr-sessions/{session_id}/scheme")
    assert scheme.status_code == 200, scheme.text
    assert scheme.json() == {"url_scheme": "weixin://dl/business/?t=qr-login"}
    # 小程序 URL Scheme 同样按会话缓存，且 scene 与二维码一致。
    scheme_again = await client.get(f"/api/v1/auth/qr-sessions/{session_id}/scheme")
    assert scheme_again.json() == scheme.json()
    assert len(scheme_requests) == 1
    assert scheme_requests[0]["jump_wxa"]["query"] == f"scene={session_id.replace('-', '')}"

    headers = await mini_headers("扫码登录用户")
    events_url = f"/api/v1/auth/qr-sessions/{session_id}/events"
    # 未确认时 SSE 建立连接并发送 connected 注释，此时拿不到任何令牌。
    async with client.stream("GET", events_url) as response:
        assert response.status_code == 200
        assert response.headers["content-type"].startswith("text/event-stream")
        assert response.headers["cache-control"] == "no-cache, no-transform"
        assert response.headers["x-accel-buffering"] == "no"
        lines = response.aiter_lines()
        assert await asyncio.wait_for(anext(lines), timeout=3) == ": connected"

        async with api_client() as confirm_client:
            confirmed = await confirm_client.post(
                f"/api/v1/auth/qr-sessions/{session_id.replace('-', '')}/confirm",
                headers={**headers, "Idempotency-Key": "qr-confirm-test-1"},
            )
        assert confirmed.status_code == 200, confirmed.text
        assert confirmed.json() == {"status": "confirmed"}

        event, body = await next_sse_event(lines)
    assert event == "confirmed"
    assert body["status"] == "confirmed"
    assert body["token_type"] == "Bearer"
    assert body["refresh_token"]
    assert body["user"]["display_name"] == "扫码登录用户"
    assert body["user"]["permissions"]

    # 扫码登录拿到的是管理端访问令牌，可直接访问管理端接口。
    me = await client.get(
        "/api/v1/auth/me", headers={"Authorization": f"Bearer {body['access_token']}"}
    )
    assert me.status_code == 200, me.text
    assert me.json()["id"] == body["user"]["id"]
    assert me.json()["display_name"] == "扫码登录用户"
    assert "source" not in me.json()

    # 登录结果只能取一次；再次建立 SSE 连接得到 expired 事件。
    async with client.stream("GET", events_url) as response:
        lines = response.aiter_lines()
        assert await asyncio.wait_for(anext(lines), timeout=3) == ": connected"
        event, expired = await next_sse_event(lines)
    assert event == "expired"
    assert expired["status"] == "expired"
    assert expired["access_token"] is None


@pytest.mark.asyncio
async def test_qr_login_conflict_and_unknown_session(client: AsyncClient) -> None:
    unknown_url = (
        "/api/v1/auth/qr-sessions/0198f3a7-2c00-7000-8000-000000000001/events"
    )
    async with client.stream("GET", unknown_url) as response:
        assert response.status_code == 200
        assert response.headers["content-type"].startswith("text/event-stream")
        lines = response.aiter_lines()
        assert await asyncio.wait_for(anext(lines), timeout=3) == ": connected"
        event, body = await next_sse_event(lines)
    assert event == "expired"
    assert body["status"] == "expired"

    expired_confirm = await client.post(
        "/api/v1/auth/qr-sessions/0198f3a72c0070008000000000000001/confirm",
        headers=await mini_headers("冲突用户一"),
    )
    assert expired_confirm.status_code == 400
    assert expired_confirm.json()["code"] == "QR_SESSION_EXPIRED"

    expired_scheme = await client.get(
        "/api/v1/auth/qr-sessions/0198f3a72c0070008000000000000001/scheme"
    )
    assert expired_scheme.status_code == 400
    assert expired_scheme.json()["code"] == "QR_SESSION_EXPIRED"

    created = await client.post("/api/v1/auth/qr-sessions")
    session_id = created.json()["session_id"]

    first = await mini_headers("冲突用户一")
    second = await mini_headers("冲突用户二")
    assert (
        await client.post(
            f"/api/v1/auth/qr-sessions/{session_id}/confirm",
            headers=first,
        )
    ).status_code == 200
    conflict = await client.post(
        f"/api/v1/auth/qr-sessions/{session_id}/confirm",
        headers=second,
    )
    assert conflict.status_code == 409
    assert conflict.json()["code"] == "QR_SESSION_CONFLICT"

    # 已确认的会话建立 SSE 连接时立即推送 confirmed 事件（无需等待）。
    async with client.stream(
        "GET", f"/api/v1/auth/qr-sessions/{session_id}/events"
    ) as response:
        assert response.status_code == 200
        lines = response.aiter_lines()
        assert await asyncio.wait_for(anext(lines), timeout=3) == ": connected"
        event, body = await next_sse_event(lines)
    assert event == "confirmed"
    assert body["status"] == "confirmed"
    assert body["user"]["display_name"] == "冲突用户一"
