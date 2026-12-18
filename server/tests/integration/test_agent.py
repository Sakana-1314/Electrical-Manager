from __future__ import annotations

import json
import threading
import time
import uuid
from collections import deque
from contextlib import asynccontextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, AsyncIterator
from urllib.parse import urlsplit

import pytest
from httpx import AsyncClient
from sqlalchemy import select, text
from websockets.asyncio.client import connect

from tests.conftest import auth_headers
from tests.testkit import settings
from tests.testkit.accounts import grant_permissions, set_permissions
from tests.testkit.database import system_session
from tests.testkit.models import User


class LLMStub:
    """最小 OpenAI 兼容流式模型桩：按队列返回预设 SSE 分片并记录请求。"""

    def __init__(self, delay: float = 0.0) -> None:
        self.responses: deque[list[dict]] = deque()
        self.requests: list[dict] = []
        self.delay = delay
        self._lock = threading.Lock()
        stub = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, format: str, *args: object) -> None:  # noqa: A002
                pass

            def do_POST(self) -> None:  # noqa: N802
                length = int(self.headers.get("Content-Length", "0"))
                body = json.loads(self.rfile.read(length) or b"{}")
                with stub._lock:
                    stub.requests.append(body)
                    chunks = stub.responses.popleft() if stub.responses else []
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Connection", "close")
                self.end_headers()
                try:
                    for chunk in chunks:
                        if stub.delay:
                            time.sleep(stub.delay)
                        self.wfile.write(
                            f"data: {json.dumps(chunk, ensure_ascii=False)}\n\n".encode()
                        )
                        self.wfile.flush()
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                except (BrokenPipeError, ConnectionResetError, OSError):
                    return

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def base_url(self) -> str:
        host, port = self.server.server_address
        return f"http://{host}:{port}"

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()


def content_chunks(text: str) -> list[dict]:
    return [
        {"choices": [{"delta": {"content": text}, "finish_reason": None}]},
        {"choices": [{"delta": {}, "finish_reason": "stop"}]},
    ]


def tool_call_chunks(name: str, arguments: dict, call_id: str = "call_1") -> list[dict]:
    args = json.dumps(arguments, ensure_ascii=False)
    return [
        {
            "choices": [
                {
                    "delta": {
                        "tool_calls": [
                            {
                                "index": 0,
                                "id": call_id,
                                "type": "function",
                                "function": {"name": name, "arguments": args},
                            }
                        ]
                    },
                    "finish_reason": "tool_calls",
                }
            ]
        }
    ]


async def _point_llm_at_stub(client: AsyncClient, base_url: str) -> None:
    response = await client.post(
        "/__test__/agent/llm",
        json={
            "enabled": bool(base_url),
            "base_url": base_url,
            "api_key": "test-key" if base_url else "",
            "model": "test-model" if base_url else "",
        },
    )
    assert response.status_code == 200, response.text


def agent_ws_url(project_id: int | None = 1) -> str:
    parts = urlsplit(settings.API_BASE_URL)
    scheme = "wss" if parts.scheme == "https" else "ws"
    query = "" if project_id is None else f"?project_id={project_id}"
    return f"{scheme}://{parts.netloc}/api/v1/agent/ws{query}"


@asynccontextmanager
async def agent_ws(token: str, project_id: int | None = 1) -> AsyncIterator[Any]:
    async with connect(agent_ws_url(project_id), max_size=1 << 20) as ws:
        await ws.send(json.dumps({"type": "auth", "token": token}))
        ready = json.loads(await ws.recv())
        assert ready["type"] == "ready", ready
        yield ws


def bearer(headers: dict[str, str]) -> str:
    return headers["Authorization"].split(" ", 1)[1]


async def ai_headers(client: AsyncClient, username: str) -> dict[str, str]:
    """登录指定种子用户并补上 ai:use 权限位（AI 能力门禁）。"""
    headers = await auth_headers(client, username)
    async with system_session() as session:
        user_id = await session.scalar(select(User.id).where(User.username == username))
        assert user_id is not None, f"user {username} not found"
        await grant_permissions(session, user_id, ("ai:use",))
    return headers


async def run_turn(
    ws: Any,
    *,
    conversation_id: int,
    content: str,
    turn_id: str,
) -> list[tuple[str, dict]]:
    await ws.send(
        json.dumps(
            {
                "type": "turn.start",
                "turn_id": turn_id,
                "conversation_id": conversation_id,
                "content": content,
            }
        )
    )
    events: list[tuple[str, dict]] = []
    while True:
        frame = json.loads(await ws.recv())
        if frame["type"] == "turn.started":
            assert frame["turn_id"] == turn_id
            continue
        if frame["type"] == "turn.rejected":
            raise AssertionError(f"turn rejected: {frame}")
        assert frame["type"] == "turn.event", frame
        assert frame["turn_id"] == turn_id
        events.append((frame["event"], frame["data"]))
        if frame["event"] == "done":
            return events


async def test_agent_chat_streams_tool_call_and_persists_history(client: AsyncClient) -> None:
    stub = LLMStub()
    stub.responses.append(tool_call_chunks("purchase_search_plans", {"query": "WS 测试物资"}))
    stub.responses.append(content_chunks("查询完成。"))
    await _point_llm_at_stub(client, stub.base_url)
    try:
        purchase_headers = await ai_headers(client, "purchase")
        profile = await client.get("/api/v1/agent/profile", headers=purchase_headers)
        assert profile.status_code == 200, profile.text
        payload = profile.json()
        assert payload["llm_configured"] is True
        assert payload["available"] is True
        assert payload["name"] == "申购助手"
        assert payload["tool_count"] == 13

        created_plan = await client.post(
            "/api/v1/procurement/plans",
            headers=purchase_headers,
            json={
                "name": "WS 测试物资",
                "model_spec": "WS-1",
                "unit_name": "个",
                "planned_qty": "1",
                "usage": "测试",
            },
        )
        assert created_plan.status_code == 201, created_plan.text

        conversation = await client.post(
            "/api/v1/agent/conversations",
            headers=purchase_headers,
        )
        assert conversation.status_code == 201, conversation.text
        conversation_id = conversation.json()["id"]

        turn_key = f"turn-{uuid.uuid4().hex}"
        async with agent_ws(bearer(purchase_headers)) as ws:
            events = await run_turn(
                ws,
                conversation_id=conversation_id,
                content="查询 WS 测试物资的申购计划",
                turn_id=turn_key,
            )
            kinds = [event for event, _ in events]
            assert "tool" in kinds and "delta" in kinds and "done" in kinds
            tool_events = [data for event, data in events if event == "tool"]
            assert any(item["status"] == "running" for item in tool_events)
            assert any(item["status"] == "done" for item in tool_events)
            assert "".join(data["text"] for event, data in events if event == "delta") == "查询完成。"
            done = next(data for event, data in events if event == "done")
            assert done["status"] == "COMPLETE"

            assert len(stub.requests) == 2
            first_request = stub.requests[0]
            assert any(
                tool["function"]["name"] == "purchase_search_plans"
                for tool in first_request["tools"]
            )
            second_messages = stub.requests[1]["messages"]
            assert any(
                msg.get("role") == "tool" and "items" in msg.get("content", "")
                for msg in second_messages
            )

            # 同一 turn_id 重放：不再请求模型，直接回放已保存结果。
            replay_events = await run_turn(
                ws,
                conversation_id=conversation_id,
                content="查询 WS 测试物资的申购计划",
                turn_id=turn_key,
            )
            assert len(stub.requests) == 2
            assert (
                "".join(data["text"] for event, data in replay_events if event == "delta")
                == "查询完成。"
            )

            # 同一连接并发第二个回合：直接拒绝，不影响已有连接。
            slow_stub = LLMStub(delay=0.5)
            slow_stub.responses.append(content_chunks("慢"))
            await _point_llm_at_stub(client, slow_stub.base_url)
            second_key = f"turn-{uuid.uuid4().hex}"
            await ws.send(
                json.dumps(
                    {
                        "type": "turn.start",
                        "turn_id": second_key,
                        "conversation_id": conversation_id,
                        "content": "继续",
                    }
                )
            )
            started = json.loads(await ws.recv())
            assert started["type"] == "turn.started", started
            await ws.send(
                json.dumps(
                    {
                        "type": "turn.start",
                        "turn_id": f"turn-{uuid.uuid4().hex}",
                        "conversation_id": conversation_id,
                        "content": "并发",
                    }
                )
            )
            rejected = None
            while rejected is None:
                frame = json.loads(await ws.recv())
                if frame["type"] == "turn.rejected":
                    rejected = frame
            assert rejected["code"] == "RESOURCE_BUSY"
            while True:
                frame = json.loads(await ws.recv())
                if frame["type"] == "turn.event" and frame["event"] == "done":
                    break
            slow_stub.close()
            await _point_llm_at_stub(client, stub.base_url)

        detail = await client.get(
            f"/api/v1/agent/conversations/{conversation_id}", headers=purchase_headers
        )
        assert detail.status_code == 200, detail.text
        data = detail.json()
        assert [msg["role"] for msg in data["messages"][:2]] == ["user", "assistant"]
        answer = data["messages"][1]
        assert answer["content"] == "查询完成。"
        assert answer["status"] == "COMPLETE"
        assert answer["tool_trace"][0]["name"] == "purchase_search_plans"
        assert answer["tool_trace"][0]["status"] == "done"
        assert answer["error_message"] is None

        # 其它用户不能在 WS 中向该会话发送消息，也看不到会话。
        readonly_headers = await ai_headers(client, "readonly")
        async with agent_ws(bearer(readonly_headers)) as ws:
            await ws.send(
                json.dumps(
                    {
                        "type": "turn.start",
                        "turn_id": f"turn-{uuid.uuid4().hex}",
                        "conversation_id": conversation_id,
                        "content": "越权访问",
                    }
                )
            )
            rejected = json.loads(await ws.recv())
            assert rejected["type"] == "turn.rejected"
            assert rejected["code"] == "NOT_FOUND"
        hidden = await client.get(
            f"/api/v1/agent/conversations/{conversation_id}", headers=readonly_headers
        )
        assert hidden.status_code == 400
        assert hidden.json()["code"] == "NOT_FOUND"

        listed = await client.get("/api/v1/agent/conversations", headers=purchase_headers)
        assert listed.status_code == 200
        assert listed.json()["total"] == 1

        deleted = await client.delete(
            f"/api/v1/agent/conversations/{conversation_id}", headers=purchase_headers
        )
        assert deleted.status_code == 204
        missing = await client.get(
            f"/api/v1/agent/conversations/{conversation_id}", headers=purchase_headers
        )
        assert missing.status_code == 400
        assert missing.json()["code"] == "NOT_FOUND"
    finally:
        await _point_llm_at_stub(client, "")
        stub.close()


async def test_agent_turn_cancel_persists_interrupted(client: AsyncClient) -> None:
    stub = LLMStub(delay=0.5)
    stub.responses.append(content_chunks("不会完成"))
    await _point_llm_at_stub(client, stub.base_url)
    try:
        purchase_headers = await ai_headers(client, "purchase")
        conversation = await client.post(
            "/api/v1/agent/conversations",
            headers=purchase_headers,
        )
        conversation_id = conversation.json()["id"]
        turn_key = f"turn-{uuid.uuid4().hex}"
        async with agent_ws(bearer(purchase_headers)) as ws:
            await ws.send(
                json.dumps(
                    {
                        "type": "turn.start",
                        "turn_id": turn_key,
                        "conversation_id": conversation_id,
                        "content": "停止测试",
                    }
                )
            )
            started = json.loads(await ws.recv())
            assert started["type"] == "turn.started", started
            await ws.send(json.dumps({"type": "turn.cancel", "turn_id": turn_key}))
            events: list[tuple[str, dict]] = []
            while True:
                frame = json.loads(await ws.recv())
                if frame["type"] == "turn.event":
                    events.append((frame["event"], frame["data"]))
                    if frame["event"] == "done":
                        break
            done = next(data for event, data in events if event == "done")
            assert done["status"] == "INTERRUPTED"
            assert any(
                event == "error" and data["code"] == "AGENT_INTERRUPTED"
                for event, data in events
            )

        detail = await client.get(
            f"/api/v1/agent/conversations/{conversation_id}", headers=purchase_headers
        )
        assistant = detail.json()["messages"][1]
        assert assistant["status"] == "INTERRUPTED"
    finally:
        await _point_llm_at_stub(client, "")
        stub.close()


async def test_agent_ws_rejects_bad_token_and_defaults_optional_project(client: AsyncClient) -> None:
    async with connect(agent_ws_url(1), max_size=1 << 20) as ws:
        await ws.send(json.dumps({"type": "auth", "token": "not-a-valid-token"}))
        frame = json.loads(await ws.recv())
        assert frame["type"] == "error"
        assert frame["code"] in ("INVALID_TOKEN", "UNAUTHORIZED")

    purchase_headers = await ai_headers(client, "purchase")
    # 智能体不分项目：不传 project_id 时自动使用默认项目；传无效 id 同样回退默认项目。
    async with connect(agent_ws_url(None), max_size=1 << 20) as ws:
        await ws.send(json.dumps({"type": "auth", "token": bearer(purchase_headers)}))
        ready = json.loads(await ws.recv())
        assert ready["type"] == "ready"
        assert ready["project_id"] == 1

    async with connect(agent_ws_url(999), max_size=1 << 20) as ws:
        await ws.send(json.dumps({"type": "auth", "token": bearer(purchase_headers)}))
        ready = json.loads(await ws.recv())
        assert ready["type"] == "ready"
        assert ready["project_id"] == 1


async def test_agent_requires_ai_permission(client: AsyncClient) -> None:
    await _point_llm_at_stub(client, "")
    headers = await auth_headers(client, "purchase")
    profile = await client.get("/api/v1/agent/profile", headers=headers)
    assert profile.status_code == 403, profile.text
    assert profile.json()["code"] == "PERMISSION_DENIED"
    tools = await client.get("/api/v1/agent/tools", headers=headers)
    assert tools.status_code == 403, tools.text
    assert tools.json()["code"] == "PERMISSION_DENIED"

    async with connect(agent_ws_url(1), max_size=1 << 20) as ws:
        await ws.send(json.dumps({"type": "auth", "token": bearer(headers)}))
        frame = json.loads(await ws.recv())
        assert frame["type"] == "error"
        assert frame["code"] == "PERMISSION_DENIED"
        await ws.wait_closed()


async def test_agent_chat_requires_configured_model(client: AsyncClient) -> None:
    await _point_llm_at_stub(client, "")
    purchase_headers = await ai_headers(client, "purchase")
    profile = await client.get("/api/v1/agent/profile", headers=purchase_headers)
    assert profile.status_code == 200
    assert profile.json()["llm_configured"] is False
    created = await client.post(
        "/api/v1/agent/conversations",
        headers=purchase_headers,
    )
    assert created.status_code == 503
    assert created.json()["code"] == "AGENT_NOT_CONFIGURED"


async def test_agent_profiles_admin_crud_and_usable_checks(client: AsyncClient) -> None:
    await _point_llm_at_stub(client, "")
    admin_headers = await ai_headers(client, "admin")
    purchase_headers = await ai_headers(client, "purchase")

    listed = await client.get("/api/v1/agent/agents", headers=purchase_headers)
    assert listed.status_code == 200, listed.text
    payload = listed.json()
    assert payload["llm_configured"] is False
    assert payload["tool_count"] == 13
    assert len(payload["items"]) == 1
    assert payload["items"][0]["name"] == "申购助手"
    assert payload["items"][0]["usable"] is True
    assert payload["items"][0]["system_prompt"] == ""

    admin_listed = await client.get("/api/v1/agent/agents", headers=admin_headers)
    assert admin_listed.status_code == 200, admin_listed.text
    assert admin_listed.json()["items"][0]["system_prompt"].strip()

    forbidden = await client.post(
        "/api/v1/agent/agents",
        headers=purchase_headers,
        json={"name": "无权限助手", "system_prompt": "提示词"},
    )
    assert forbidden.status_code == 403, forbidden.text

    invalid = await client.post(
        "/api/v1/agent/agents",
        headers=admin_headers,
        json={"name": "空提示词助手", "system_prompt": "   "},
    )
    assert invalid.status_code == 422, invalid.text

    created = await client.post(
        "/api/v1/agent/agents",
        headers=admin_headers,
        json={
            "name": "采购分析助手",
            "description": "分析采购进度",
            "system_prompt": "你是采购分析助手，回答前必须调用工具核对数据。",
        },
    )
    assert created.status_code == 201, created.text
    created_agent = created.json()
    agent_id = created_agent["id"]
    assert created_agent["usable"] is True
    assert created_agent["version"] == 1
    assert created_agent["enabled"] is True

    duplicate = await client.post(
        "/api/v1/agent/agents",
        headers=admin_headers,
        json={"name": "采购分析助手", "system_prompt": "提示词"},
    )
    assert duplicate.status_code == 409, duplicate.text
    assert duplicate.json()["code"] == "DATA_CONFLICT"

    blank_patch = await client.patch(
        f"/api/v1/agent/agents/{agent_id}",
        headers=admin_headers,
        json={"system_prompt": " ", "version": 1},
    )
    assert blank_patch.status_code == 422, blank_patch.text

    disabled = await client.patch(
        f"/api/v1/agent/agents/{agent_id}",
        headers=admin_headers,
        json={"enabled": False, "version": 1},
    )
    assert disabled.status_code == 200, disabled.text
    assert disabled.json()["usable"] is False
    assert disabled.json()["version"] == 2

    stub = LLMStub()
    stub.responses.append(content_chunks("好的"))
    await _point_llm_at_stub(client, stub.base_url)
    try:
        unavailable = await client.post(
            "/api/v1/agent/conversations",
            headers=purchase_headers,
            json={"agent_id": agent_id},
        )
        assert unavailable.status_code == 400, unavailable.text
        assert unavailable.json()["code"] == "AGENT_UNAVAILABLE"

        default_conv = await client.post(
            "/api/v1/agent/conversations",
            headers=purchase_headers,
        )
        assert default_conv.status_code == 201, default_conv.text
        assert default_conv.json()["agent_id"] == 1
        assert default_conv.json()["agent_name"] == "申购助手"

        enabled = await client.patch(
            f"/api/v1/agent/agents/{agent_id}",
            headers=admin_headers,
            json={"enabled": True, "version": 2},
        )
        assert enabled.status_code == 200, enabled.text
        second_conv = await client.post(
            "/api/v1/agent/conversations",
            headers=purchase_headers,
            json={"agent_id": agent_id},
        )
        assert second_conv.status_code == 201, second_conv.text
        second_payload = second_conv.json()
        assert second_payload["agent_id"] == agent_id
        assert second_payload["agent_name"] == "采购分析助手"

        detail = await client.get(
            f"/api/v1/agent/conversations/{second_payload['id']}",
            headers=purchase_headers,
        )
        assert detail.status_code == 200, detail.text
        assert detail.json()["agent_id"] == agent_id

        async with agent_ws(bearer(purchase_headers)) as ws:
            await run_turn(
                ws,
                conversation_id=second_payload["id"],
                content="打个招呼",
                turn_id=f"turn-{uuid.uuid4().hex}",
            )
        system_prompt = next(
            msg["content"]
            for msg in stub.requests[0]["messages"]
            if msg.get("role") == "system"
        )
        assert "你是采购分析助手" in system_prompt

        in_use = await client.delete(
            f"/api/v1/agent/agents/{agent_id}?version={enabled.json()['version']}",
            headers=admin_headers,
        )
        assert in_use.status_code == 409, in_use.text
        assert in_use.json()["code"] == "AGENT_IN_USE"

        extra = await client.post(
            "/api/v1/agent/agents",
            headers=admin_headers,
            json={"name": "临时助手", "system_prompt": "提示词"},
        )
        assert extra.status_code == 201, extra.text
        extra_payload = extra.json()
        deleted = await client.delete(
            f"/api/v1/agent/agents/{extra_payload['id']}?version={extra_payload['version']}",
            headers=admin_headers,
        )
        assert deleted.status_code == 204, deleted.text
    finally:
        stub.close()
        await _point_llm_at_stub(client, "")


@pytest.mark.asyncio
async def test_agent_conversation_archive_and_maintenance(client: AsyncClient) -> None:
    await _point_llm_at_stub(client, "http://127.0.0.1:1")
    try:
        headers = await ai_headers(client, "purchase")
        created = await client.post("/api/v1/agent/conversations", headers=headers)
        assert created.status_code == 201, created.text
        conversation_id = created.json()["id"]
        original_updated_at = created.json()["updated_at"]

        archived = await client.patch(
            f"/api/v1/agent/conversations/{conversation_id}",
            headers=headers,
            json={"archived": True},
        )
        assert archived.status_code == 200, archived.text
        assert archived.json()["archived_at"] is not None
        assert archived.json()["updated_at"] == original_updated_at

        async with agent_ws(bearer(headers)) as ws:
            await ws.send(
                json.dumps(
                    {
                        "type": "turn.start",
                        "turn_id": f"turn-{uuid.uuid4().hex}",
                        "conversation_id": conversation_id,
                        "content": "归档会话不应发送",
                    }
                )
            )
            rejected = json.loads(await ws.recv())
            assert rejected["type"] == "turn.rejected", rejected
            assert rejected["code"] == "CONVERSATION_ARCHIVED"

        active = await client.get("/api/v1/agent/conversations", headers=headers)
        assert active.json()["total"] == 0
        archived_list = await client.get(
            "/api/v1/agent/conversations", headers=headers, params={"archived": True}
        )
        assert archived_list.json()["total"] == 1
        assert archived_list.json()["items"][0]["id"] == conversation_id

        async with system_session() as session:
            await session.execute(
                text(
                    "UPDATE agent_conversation SET updated_at = (now() AT TIME ZONE 'utc') - interval '10 days' "
                    "WHERE id = :id"
                ),
                {"id": conversation_id},
            )
            await session.commit()

        restored = await client.patch(
            f"/api/v1/agent/conversations/{conversation_id}",
            headers=headers,
            json={"archived": False},
        )
        assert restored.status_code == 200, restored.text
        assert restored.json()["archived_at"] is None
        assert restored.json()["updated_at"] != original_updated_at

        async with system_session() as session:
            await session.execute(
                text(
                    "UPDATE agent_conversation SET updated_at = (now() AT TIME ZONE 'utc') - interval '4 days' "
                    "WHERE id = :id"
                ),
                {"id": conversation_id},
            )
            await session.commit()
        maintenance = await client.post("/api/v1/__test__/agent/conversation-maintenance")
        assert maintenance.status_code == 200, maintenance.text
        assert maintenance.json()["archived"] == 1
        detail = await client.get(
            f"/api/v1/agent/conversations/{conversation_id}", headers=headers
        )
        assert detail.status_code == 200, detail.text
        assert detail.json()["archived_at"] is not None

        second = await client.post("/api/v1/agent/conversations", headers=headers)
        assert second.status_code == 201, second.text
        second_id = second.json()["id"]
        async with system_session() as session:
            await session.execute(
                text(
                    "UPDATE agent_conversation SET archived_at = (now() AT TIME ZONE 'utc') - interval '8 days' "
                    "WHERE id = :id"
                ),
                {"id": second_id},
            )
            await session.commit()
        maintenance2 = await client.post("/api/v1/__test__/agent/conversation-maintenance")
        assert maintenance2.status_code == 200, maintenance2.text
        assert maintenance2.json()["deleted"] == 1
        missing = await client.get(f"/api/v1/agent/conversations/{second_id}", headers=headers)
        assert missing.status_code == 400
        assert missing.json()["code"] == "NOT_FOUND"
    finally:
        await _point_llm_at_stub(client, "")


@pytest.mark.asyncio
async def test_ai_capability_reads_allow_admin_without_ai_use(client: AsyncClient) -> None:
    await _point_llm_at_stub(client, "")
    headers = await auth_headers(client, "admin")
    async with system_session() as session:
        admin_id = await session.scalar(select(User.id).where(User.username == "admin"))
        assert admin_id is not None
        await set_permissions(session, admin_id, ("system:admin",))

    for path in (
        "/api/v1/agent/agents",
        "/api/v1/agent/tools",
        "/api/v1/agent/resources",
        "/api/v1/agent/prompt-templates",
    ):
        response = await client.get(path, headers=headers)
        assert response.status_code == 200, (path, response.text)

    conversations = await client.get("/api/v1/agent/conversations", headers=headers)
    assert conversations.status_code == 403, conversations.text
    assert conversations.json()["code"] == "PERMISSION_DENIED"
