from __future__ import annotations

import json
import threading
import uuid
from collections import deque
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from httpx import AsyncClient

from tests.conftest import auth_headers


def parse_sse(text: str) -> list[tuple[str, dict]]:
    events: list[tuple[str, dict]] = []
    event = ""
    for raw in text.splitlines():
        line = raw.strip()
        if line.startswith("event:"):
            event = line[len("event:") :].strip()
        elif line.startswith("data:"):
            payload = line[len("data:") :].strip()
            if payload:
                events.append((event, json.loads(payload)))
    return events


class LLMStub:
    """最小 OpenAI 兼容流式模型桩：按队列返回预设 SSE 分片并记录请求。"""

    def __init__(self) -> None:
        self.responses: deque[list[dict]] = deque()
        self.requests: list[dict] = []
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
                for chunk in chunks:
                    self.wfile.write(f"data: {json.dumps(chunk, ensure_ascii=False)}\n\n".encode())
                    self.wfile.flush()
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()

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


async def test_agent_chat_streams_tool_call_and_persists_history(client: AsyncClient) -> None:
    stub = LLMStub()
    stub.responses.append(
        tool_call_chunks("purchase_search_plans", {"query": "SSE 测试物资"})
    )
    stub.responses.append(content_chunks("查询完成。"))
    await _point_llm_at_stub(client, stub.base_url)
    try:
        purchase_headers = await auth_headers(client, "purchase")
        agents = await client.get("/api/v1/agent/builtin-agents", headers=purchase_headers)
        assert agents.status_code == 200, agents.text
        payload = agents.json()
        assert payload["llm_configured"] is True
        assistant = next(item for item in payload["items"] if item["id"] == "purchase-assistant")
        assert assistant["available"] is True
        assert assistant["tool_count"] == 11

        created_plan = await client.post(
            "/api/v1/procurement/plans",
            headers=purchase_headers,
            json={
                "name": "SSE 测试物资",
                "model_spec": "SSE-1",
                "unit_name": "个",
                "planned_qty": "1",
                "usage": "测试",
            },
        )
        assert created_plan.status_code == 201, created_plan.text

        conversation = await client.post(
            "/api/v1/agent/conversations",
            headers=purchase_headers,
            json={"agent_id": "purchase-assistant"},
        )
        assert conversation.status_code == 201, conversation.text
        conversation_id = conversation.json()["id"]

        turn_key = f"turn-{uuid.uuid4().hex}"
        stream_headers = {**purchase_headers, "Idempotency-Key": turn_key}
        message = await client.post(
            f"/api/v1/agent/conversations/{conversation_id}/messages?project_id=1",
            headers=stream_headers,
            json={"content": "查询 SSE 测试物资的申购计划"},
        )
        assert message.status_code == 200, message.text
        assert message.headers["content-type"].startswith("text/event-stream")
        events = parse_sse(message.text)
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
        assert any(tool["function"]["name"] == "purchase_search_plans" for tool in first_request["tools"])
        second_messages = stub.requests[1]["messages"]
        assert any(msg.get("role") == "tool" and "items" in msg.get("content", "") for msg in second_messages)

        detail = await client.get(
            f"/api/v1/agent/conversations/{conversation_id}", headers=purchase_headers
        )
        assert detail.status_code == 200, detail.text
        data = detail.json()
        assert [msg["role"] for msg in data["messages"]] == ["user", "assistant"]
        answer = data["messages"][1]
        assert answer["content"] == "查询完成。"
        assert answer["status"] == "COMPLETE"
        assert answer["tool_trace"][0]["name"] == "purchase_search_plans"
        assert answer["tool_trace"][0]["status"] == "done"
        assert answer["error_message"] is None

        # 同一 Idempotency-Key 重放：不再请求模型，直接回放已保存结果。
        replay = await client.post(
            f"/api/v1/agent/conversations/{conversation_id}/messages?project_id=1",
            headers=stream_headers,
            json={"content": "查询 SSE 测试物资的申购计划"},
        )
        assert replay.status_code == 200, replay.text
        assert len(stub.requests) == 2
        replay_events = parse_sse(replay.text)
        assert "".join(data["text"] for event, data in replay_events if event == "delta") == "查询完成。"

        # 其它用户看不到这个会话。
        readonly_headers = await auth_headers(client, "readonly")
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


async def test_agent_chat_requires_configured_model(client: AsyncClient) -> None:
    await _point_llm_at_stub(client, "")
    purchase_headers = await auth_headers(client, "purchase")
    agents = await client.get("/api/v1/agent/builtin-agents", headers=purchase_headers)
    assert agents.status_code == 200
    assert agents.json()["llm_configured"] is False
    created = await client.post(
        "/api/v1/agent/conversations",
        headers=purchase_headers,
        json={"agent_id": "purchase-assistant"},
    )
    assert created.status_code == 503
    assert created.json()["code"] == "AGENT_NOT_CONFIGURED"
