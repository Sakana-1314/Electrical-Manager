"""微信 ClawBot（iLink Bot API）绑定与消息中继的黑盒契约测试。

服务端在 APP_TEST_HOOKS=1 下注册：
- POST /__test__/agent/wechat/config   把客户端指向本地 iLink 桩；
- POST /__test__/agent/wechat/run-once 手动驱动一轮取消息 / 处理（APP_DISABLE_WORKERS=1 时不跑常驻任务）。
"""

from __future__ import annotations

import json
import threading
import uuid
from collections import deque
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, Iterator
from urllib.parse import parse_qs, urlsplit

import pytest
from httpx import AsyncClient
from sqlalchemy import select

from tests.conftest import auth_headers
from tests.testkit.database import system_session
from tests.testkit.models import AgentBotBinding, AgentBotChat, User
from tests.testkit.accounts import grant_permissions


class LLMStub:
    """最小 OpenAI 兼容流式模型桩（与 test_agent.py 的同名桩一致，避免跨模块导入依赖）。"""

    def __init__(self) -> None:
        self.responses: deque[list[dict]] = deque()
        self.requests: list[dict] = []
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
                        self.wfile.write(
                            f"data: {json.dumps(chunk, ensure_ascii=False)}\n\n".encode()
                        )
                        self.wfile.flush()
                    self.wfile.write(b"data: [DONE]\n\n")
                    self.wfile.flush()
                except (BrokenPipeError, ConnectionResetError, OSError):
                    return

        self._lock = threading.Lock()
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


class ILinkStub:
    """最小微信 ClawBot（iLink Bot API）桩：二维码状态、消息队列与已发送消息。"""

    def __init__(self) -> None:
        self.qr_statuses: deque[str] = deque()
        self.qr_failures: deque[str] = deque()
        self.updates: deque[tuple[list[dict], str]] = deque()
        self.sent: list[dict] = []
        self.status_requests: list[dict] = []
        self.typing: list[dict] = []
        self.requests: list[tuple[str, str, dict]] = []
        self.bot_token = "ilink-bot-token-" + uuid.uuid4().hex
        self.bot_id = "ilink-bot-" + uuid.uuid4().hex[:8]
        self.user_id = "o9cq800kum_test@im.wechat"
        self.expired = False
        self.redirect_host = "127.0.0.1:1"
        self.qr_requests = 0
        self._lock = threading.Lock()
        stub = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, format: str, *args: object) -> None:  # noqa: A002
                pass

            def _read_body(self) -> dict:
                length = int(self.headers.get("Content-Length", "0"))
                return json.loads(self.rfile.read(length) or b"{}")

            def _reply(self, payload: dict) -> None:
                body = json.dumps(payload, ensure_ascii=False).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def do_GET(self) -> None:  # noqa: N802
                parsed = urlsplit(self.path)
                query = {key: values[0] for key, values in parse_qs(parsed.query).items()}
                with stub._lock:
                    stub.requests.append(("GET", parsed.path, query))
                    if parsed.path == "/ilink/bot/get_qrcode_status":
                        stub.status_requests.append(query)
                        if stub.qr_failures:
                            mode = stub.qr_failures.popleft()
                            if mode == "empty":
                                self.send_response(200)
                                self.send_header("Content-Length", "0")
                                self.end_headers()
                                return
                            if mode == "502":
                                raw = b"bad gateway"
                                self.send_response(502)
                                self.send_header("Content-Type", "text/plain")
                                self.send_header("Content-Length", str(len(raw)))
                                self.end_headers()
                                self.wfile.write(raw)
                                return
                            if mode == "html":
                                raw = b"<html>gateway</html>"
                                self.send_response(200)
                                self.send_header("Content-Type", "text/html")
                                self.send_header("Content-Length", str(len(raw)))
                                self.end_headers()
                                self.wfile.write(raw)
                                return
                        status = stub.qr_statuses.popleft() if stub.qr_statuses else "wait"
                        # 与腾讯 iLink 接口一致：confirmed 的凭证在响应顶层，IDC 重定向给 redirect_host
                        payload: dict[str, Any] = {"ret": 0, "status": status}
                        if status == "confirmed":
                            payload["bot_token"] = stub.bot_token
                            payload["ilink_bot_id"] = stub.bot_id
                            payload["ilink_user_id"] = stub.user_id
                            payload["baseurl"] = stub.base_url
                        if status == "scaned_but_redirect":
                            payload["redirect_host"] = stub.redirect_host
                        self._reply(payload)
                        return
                self._reply({"ret": -1})

            def do_POST(self) -> None:  # noqa: N802
                parsed = urlsplit(self.path)
                body = self._read_body()
                with stub._lock:
                    stub.requests.append(("POST", parsed.path, body))
                    if parsed.path == "/ilink/bot/get_bot_qrcode":
                        stub.qr_requests += 1
                        self._reply(
                            {
                                "ret": 0,
                                "qrcode": "qr-token-" + uuid.uuid4().hex[:8],
                                # 每次申请返回不同的绑定链接，渲染出的二维码图片才会变化
                                "qrcode_img_content": f"https://liteapp.weixin.qq.com/q/test-{stub.qr_requests}",
                            }
                        )
                        return
                    if parsed.path == "/ilink/bot/getupdates":
                        if stub.expired:
                            self._reply({"ret": -14})
                            return
                        msgs, cursor = (
                            stub.updates.popleft() if stub.updates else ([], body.get("get_updates_buf", ""))
                        )
                        self._reply({"ret": 0, "msgs": msgs, "get_updates_buf": cursor, "longpolling_timeout_ms": 1000})
                        return
                    if parsed.path == "/ilink/bot/sendmessage":
                        stub.sent.append(body)
                        self._reply({"ret": 0, "message_id": "18446744073709551615"})
                        return
                    if parsed.path == "/ilink/bot/getconfig":
                        self._reply({"ret": 0, "typing_ticket": "typing-ticket"})
                        return
                    if parsed.path == "/ilink/bot/sendtyping":
                        stub.typing.append(body)
                        self._reply({"ret": 0})
                        return
                    if parsed.path in ("/ilink/bot/msg/notifystart", "/ilink/bot/msg/notifystop"):
                        self._reply({"ret": 0})
                        return
                self._reply({"ret": -1})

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

    def push_text(
        self,
        content: str,
        *,
        message_id: str = "1",
        sender: str | None = None,
        message_type: int | None = 1,
        message_state: int | None = 2,
        context_token: str | None = None,
        items: list[dict] | None = None,
    ) -> None:
        message: dict[str, Any] = {
            "seq": int(message_id) if message_id.isdigit() else 1,
            "message_id": message_id,
            "from_user_id": sender or self.user_id,
            "context_token": ("ctx-" + message_id) if context_token is None else context_token,
            "item_list": items if items is not None else [{"type": 1, "text_item": {"text": content}}],
        }
        if message_type is not None:
            message["message_type"] = message_type
        if message_state is not None:
            message["message_state"] = message_state
        self.updates.append(([message], "cursor-" + message_id))

    def push_image(self, *, message_id: str = "img-1") -> None:
        self.updates.append(
            (
                [
                    {
                        "seq": 1,
                        "message_id": message_id,
                        "from_user_id": self.user_id,
                        "message_type": 1,
                        "message_state": 2,
                        "context_token": "ctx-" + message_id,
                        "item_list": [{"type": 2, "image_item": {}}],
                    }
                ],
                "cursor-" + message_id,
            )
        )


@pytest.fixture()
def ilink_stub() -> Iterator[ILinkStub]:
    stub = ILinkStub()
    try:
        yield stub
    finally:
        stub.close()


async def _point_bot_at_stub(client: AsyncClient, stub: ILinkStub) -> None:
    response = await client.post(
        "/api/v1/__test__/agent/wechat/config", json={"base_url": stub.base_url}
    )
    assert response.status_code == 200, response.text


async def _ai_headers(client: AsyncClient, username: str) -> dict[str, str]:
    headers = await auth_headers(client, username)
    async with system_session() as session:
        user_id = await session.scalar(select(User.id).where(User.username == username))
        assert user_id is not None
        await grant_permissions(session, user_id, ("ai:use",))
    return headers


async def _bind(client: AsyncClient, headers: dict[str, str], stub: ILinkStub) -> dict:
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    assert response.status_code == 201, response.text
    session = response.json()
    assert session["qrcode_image"].startswith("data:image/png;base64,")
    assert session["content_url"].startswith("https://liteapp.weixin.qq.com/")
    # wait → scaned → need_verifycode → verify → confirmed
    stub.qr_statuses.extend(["wait", "scaned", "need_verifycode"])
    for _ in range(3):
        status = await _poll(client, headers, session["session_id"])
        if status["verify_required"]:
            verify = await client.post(
                f"/api/v1/agent/wechat-bot/qr-sessions/{session['session_id']}/verify",
                headers=headers,
                json={"code": "2468"},
            )
            assert verify.status_code == 204, verify.text
    stub.qr_statuses.append("confirmed")
    status = await _poll(client, headers, session["session_id"])
    assert status["status"] == "confirmed", status
    assert status["binding"]["bound"] is True
    assert stub.status_requests[-1].get("verify_code") == "2468"
    return status["binding"]


async def _poll(client: AsyncClient, headers: dict[str, str], session_id: str) -> dict:
    response = await client.get(
        f"/api/v1/agent/wechat-bot/qr-sessions/{session_id}", headers=headers
    )
    assert response.status_code == 200, response.text
    return response.json()


async def _run_once(client: AsyncClient) -> dict:
    response = await client.post("/api/v1/__test__/agent/wechat/run-once")
    assert response.status_code == 200, response.text
    return response.json()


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


def _reply_texts(stub: ILinkStub) -> list[str]:
    return [
        item["text_item"]["text"]
        for sent in stub.sent
        for item in sent["msg"]["item_list"]
    ]


async def test_bind_chat_and_commands(client: AsyncClient, ilink_stub: ILinkStub) -> None:
    headers = await _ai_headers(client, "admin")
    await _point_bot_at_stub(client, ilink_stub)
    binding = await _bind(client, headers, ilink_stub)
    assert binding["provider"] == "wechat_clawbot"
    assert binding["external_user_id"] != ilink_stub.user_id
    assert "token" not in json.dumps(binding)
    assert any(cmd["usage"] == "/help" for cmd in binding["commands"])

    # 凭证加密入库，接口不回显
    async with system_session() as session:
        row = (await session.execute(select(AgentBotBinding))).scalar_one()
        assert row.token_enc
        assert row.token_enc != ilink_stub.bot_token
        assert row.external_user_id == ilink_stub.user_id
        assert row.bot_id == ilink_stub.bot_id
    read = await client.get("/api/v1/agent/wechat-bot", headers=headers)
    assert read.json()["bound"] is True

    llm = LLMStub()
    try:
        llm.responses.append(content_chunks("这是微信里的回复"))
        await _point_llm_at_stub(client, llm.base_url)
        ilink_stub.push_text("查一下最近的申购计划", message_id="101")
        result = await _run_once(client)
        assert result["bindings"] == 1
        assert result["messages"] == 1
        assert _reply_texts(ilink_stub) == ["这是微信里的回复"]
        assert ilink_stub.sent[0]["msg"]["context_token"] == "ctx-101"
        assert len(llm.requests) == 1

        conversations = (await client.get("/api/v1/agent/conversations", headers=headers)).json()
        assert len(conversations["items"]) == 1
        conversation_id = conversations["items"][0]["id"]
        assert conversations["items"][0]["title"].startswith("查一下最近的申购计划")
        detail = (
            await client.get(f"/api/v1/agent/conversations/{conversation_id}", headers=headers)
        ).json()
        assert [msg["role"] for msg in detail["messages"]] == ["user", "assistant"]
        assert detail["messages"][1]["content"] == "这是微信里的回复"

        # 普通消息只发一次；命令不进入模型
        before = len(llm.requests)
        for content, message_id in (
            ("/help", "102"),
            ("/status", "103"),
            ("/unknown", "104"),
            ("/agent", "105"),
            ("/agent 申购助手", "106"),
        ):
            ilink_stub.push_text(content, message_id=message_id)
            await _run_once(client)
        assert len(llm.requests) == before
        replies = _reply_texts(ilink_stub)
        assert any("/clear" in reply for reply in replies)
        assert any(reply.startswith("智能体：") for reply in replies)
        assert any("未知命令" in reply for reply in replies)
        assert any("可用智能体" in reply for reply in replies)
        assert any("已经是当前智能体" in reply for reply in replies)

        # /clear 归档旧会话并新建
        ilink_stub.push_text("/clear", message_id="107")
        await _run_once(client)
        active = (await client.get("/api/v1/agent/conversations", headers=headers)).json()["items"]
        archived = (
            await client.get("/api/v1/agent/conversations?archived=true", headers=headers)
        ).json()["items"]
        assert any(item["id"] == conversation_id for item in archived)
        assert len(active) == 1 and active[0]["id"] != conversation_id

        # 图片消息只提示、不调用模型
        ilink_stub.push_image(message_id="img-1")
        await _run_once(client)
        assert "暂时只能处理文字消息" in _reply_texts(ilink_stub)[-1]
        assert len(llm.requests) == before
    finally:
        llm.close()
        await _point_llm_at_stub(client, "")

    # 解绑删除绑定与会话映射，历史会话保留
    response = await client.delete("/api/v1/agent/wechat-bot", headers=headers)
    assert response.status_code == 204, response.text
    async with system_session() as session:
        assert (await session.scalar(select(AgentBotBinding.id))) is None
        assert (await session.scalar(select(AgentBotChat.id))) is None
    conversations = (await client.get("/api/v1/agent/conversations", headers=headers)).json()
    assert conversations["items"]


async def test_verify_code_and_session_expiry(client: AsyncClient, ilink_stub: ILinkStub) -> None:
    headers = await _ai_headers(client, "admin")
    await _point_bot_at_stub(client, ilink_stub)
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    session_id = response.json()["session_id"]

    ilink_stub.qr_statuses.append("need_verifycode")
    status = await _poll(client, headers, session_id)
    assert status["verify_required"] is True

    bad = await client.post(
        f"/api/v1/agent/wechat-bot/qr-sessions/{session_id}/verify",
        headers=headers,
        json={"code": "abcd"},
    )
    assert bad.status_code == 400, bad.text
    assert bad.json()["code"] == "WECHAT_BOT_VERIFY_CODE_INVALID"

    await _bind_after_verify(client, headers, ilink_stub, session_id)

    # token 失效 → 绑定标记 EXPIRED
    ilink_stub.expired = True
    await _run_once(client)
    binding = (await client.get("/api/v1/agent/wechat-bot", headers=headers)).json()
    assert binding["status"] == "EXPIRED"
    assert binding["last_error"]


async def test_qr_status_transient_failures_are_waited_out(
    client: AsyncClient, ilink_stub: ILinkStub
) -> None:
    """上游长轮询 502 / 空响应 / 非 JSON 不应把绑定流程打断成 502。"""
    headers = await _ai_headers(client, "admin")
    await _point_bot_at_stub(client, ilink_stub)
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    assert response.status_code == 201, response.text
    session_id = response.json()["session_id"]

    for mode in ("502", "empty", "html"):
        ilink_stub.qr_failures.append(mode)
        status = await _poll(client, headers, session_id)
        assert status["status"] == "wait", status


async def _bind_after_verify(
    client: AsyncClient, headers: dict[str, str], stub: ILinkStub, session_id: str
) -> None:
    verify = await client.post(
        f"/api/v1/agent/wechat-bot/qr-sessions/{session_id}/verify",
        headers=headers,
        json={"code": "2468"},
    )
    assert verify.status_code == 204, verify.text
    stub.qr_statuses.append("confirmed")
    status = await _poll(client, headers, session_id)
    assert status["status"] == "confirmed"


async def test_unbind_and_isolation(client: AsyncClient, ilink_stub: ILinkStub) -> None:
    headers = await _ai_headers(client, "admin")
    other = await _ai_headers(client, "purchase")
    await _point_bot_at_stub(client, ilink_stub)
    await _bind(client, headers, ilink_stub)

    # 其他用户看不到、也解绑不了我的绑定
    assert (await client.get("/api/v1/agent/wechat-bot", headers=other)).json()["bound"] is False
    assert (
        await client.delete("/api/v1/agent/wechat-bot", headers=other)
    ).status_code == 204
    assert (await client.get("/api/v1/agent/wechat-bot", headers=headers)).json()["bound"] is True

    # 非本人微信发送：只提示不处理
    ilink_stub.push_text("你好", message_id="201", sender="someone-else@im.wechat")
    await _run_once(client)
    assert "尚未绑定系统账号" in _reply_texts(ilink_stub)[-1]

    # 解绑：绑定与会话映射删除，历史会话保留
    # 有绑定但还没收到消息时没有会话映射；解绑后映射被级联删除。
    response = await client.delete("/api/v1/agent/wechat-bot", headers=headers)
    assert response.status_code == 204, response.text
    assert (await client.get("/api/v1/agent/wechat-bot", headers=headers)).json()["bound"] is False
    async with system_session() as session:
        assert (await session.scalar(select(AgentBotBinding.id))) is None
        assert (await session.scalar(select(AgentBotChat.id))) is None


async def test_requires_ai_permission(client: AsyncClient, ilink_stub: ILinkStub) -> None:
    headers = await auth_headers(client, "readonly")
    await _point_bot_at_stub(client, ilink_stub)
    response = await client.get("/api/v1/agent/wechat-bot", headers=headers)
    assert response.status_code == 403, response.text
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    assert response.status_code == 403, response.text


async def test_qr_redirect_then_confirmed_uses_top_level_credentials(
    client: AsyncClient, ilink_stub: ILinkStub
) -> None:
    """IDC 重定向后继续轮询；confirmed 的凭证在响应顶层（线上曾因读嵌套 credentials 而 502）。"""
    headers = await _ai_headers(client, "admin")
    await _point_bot_at_stub(client, ilink_stub)
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    assert response.status_code == 201, response.text
    session_id = response.json()["session_id"]

    ilink_stub.qr_statuses.extend(["scaned_but_redirect", "wait"])
    status = await _poll(client, headers, session_id)
    assert status["status"] == "wait"
    assert status["qrcode_image"] is None
    status = await _poll(client, headers, session_id)
    assert status["status"] == "wait"
    assert ilink_stub.qr_requests == 1

    ilink_stub.qr_statuses.append("confirmed")
    status = await _poll(client, headers, session_id)
    assert status["status"] == "confirmed", status
    binding = status["binding"]
    assert binding["bound"] is True
    assert binding["bot_id"] == ilink_stub.bot_id
    async with system_session() as session:
        row = (await session.execute(select(AgentBotBinding))).scalar_one()
        assert row.token_enc and row.token_enc != ilink_stub.bot_token
        # 机器人接口地址取 confirmed 的 baseurl，而不是 IDC 跳转主机
        assert row.base_url == ilink_stub.base_url
    # 再次打开：本地 ACTIVE token 回传 → 微信提示已绑定，直接复用现有绑定
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    again = response.json()["session_id"]
    ilink_stub.qr_statuses.append("binded_redirect")
    status = await _poll(client, headers, again)
    assert status["status"] == "confirmed"
    assert status["binding"]["bot_id"] == ilink_stub.bot_id


async def test_expired_qr_is_refreshed_automatically(
    client: AsyncClient, ilink_stub: ILinkStub
) -> None:
    """二维码过期 / 配对数字被封锁：自动换码并在轮询响应里带新图片，最多 3 次。"""
    headers = await _ai_headers(client, "admin")
    await _point_bot_at_stub(client, ilink_stub)
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    session_id = response.json()["session_id"]
    first_image = response.json()["qrcode_image"]

    for upstream in ("expired", "verify_code_blocked", "expired"):
        ilink_stub.qr_statuses.append(upstream)
        status = await _poll(client, headers, session_id)
        assert status["status"] == "wait", status
        assert status["verify_required"] is False
        assert status["qrcode_image"].startswith("data:image/png;base64,")
        assert status["qrcode_image"] != first_image
        assert status["content_url"].startswith("https://liteapp.weixin.qq.com/")
    assert ilink_stub.qr_requests == 4

    # 第 4 次过期：换码次数用尽，会话结束
    ilink_stub.qr_statuses.append("expired")
    status = await _poll(client, headers, session_id)
    assert status["status"] == "expired"
    assert status["qrcode_image"] is None
    assert ilink_stub.qr_requests == 4
    gone = await client.get(f"/api/v1/agent/wechat-bot/qr-sessions/{session_id}", headers=headers)
    assert gone.status_code == 400
    assert gone.json()["code"] == "WECHAT_BOT_BIND_SESSION_EXPIRED"


async def test_wrong_verify_code_three_times_refreshes_qr(
    client: AsyncClient, ilink_stub: ILinkStub
) -> None:
    headers = await _ai_headers(client, "admin")
    await _point_bot_at_stub(client, ilink_stub)
    response = await client.post("/api/v1/agent/wechat-bot/qr-sessions", headers=headers)
    session_id = response.json()["session_id"]

    ilink_stub.qr_statuses.append("need_verifycode")
    assert (await _poll(client, headers, session_id))["verify_required"] is True

    # 连续输错两次：每次都重新要求输入，并把新数字带给微信
    for code in ("1111", "2222"):
        verify = await client.post(
            f"/api/v1/agent/wechat-bot/qr-sessions/{session_id}/verify",
            headers=headers,
            json={"code": code},
        )
        assert verify.status_code == 204, verify.text
        ilink_stub.qr_statuses.append("need_verifycode")
        status = await _poll(client, headers, session_id)
        assert status["verify_required"] is True
        assert ilink_stub.status_requests[-1].get("verify_code") == code

    # 第三次输错：换新二维码，而不是继续要求输入
    verify = await client.post(
        f"/api/v1/agent/wechat-bot/qr-sessions/{session_id}/verify",
        headers=headers,
        json={"code": "3333"},
    )
    assert verify.status_code == 204, verify.text
    ilink_stub.qr_statuses.append("need_verifycode")
    status = await _poll(client, headers, session_id)
    assert status["status"] == "wait", status
    assert status["qrcode_image"].startswith("data:image/png;base64,")

    # 换码后配对数字状态重置：正确数字被接受并完成绑定
    verify = await client.post(
        f"/api/v1/agent/wechat-bot/qr-sessions/{session_id}/verify",
        headers=headers,
        json={"code": "2468"},
    )
    assert verify.status_code == 204, verify.text
    ilink_stub.qr_statuses.extend(["scaned", "confirmed"])
    assert (await _poll(client, headers, session_id))["status"] == "scaned"
    status = await _poll(client, headers, session_id)
    assert status["status"] == "confirmed"
    assert status["binding"]["bound"] is True


async def test_relay_filters_and_plain_text_replies(
    client: AsyncClient, ilink_stub: ILinkStub
) -> None:
    """入站过滤、引用拼接、纯文本回复与缺少 context_token 的处理。"""
    headers = await _ai_headers(client, "admin")
    await _point_bot_at_stub(client, ilink_stub)
    await _bind(client, headers, ilink_stub)

    llm = LLMStub()
    try:
        await _point_llm_at_stub(client, llm.base_url)

        # 机器人自己的回显（message_type=2 或 from 等于 bot_id）与生成中的分段帧都不处理
        # （每次 push 是一个批次，驱动三轮各取一批）
        ilink_stub.push_text("回显", message_id="301", sender=ilink_stub.bot_id, message_type=2)
        ilink_stub.push_text("回显", message_id="302", sender=ilink_stub.bot_id)
        ilink_stub.push_text("生成中", message_id="303", message_state=1)
        total = 0
        for _ in range(3):
            total += (await _run_once(client))["messages"]
        assert total == 3
        assert not llm.requests and not ilink_stub.sent

        # message_type 缺省的用户消息照常处理；引用消息在正文前补 [引用: …]
        llm.responses.append(content_chunks("**加粗** 与 [链接](https://example.com/a_b)\n| 列 |\n| --- |"))
        ilink_stub.push_text(
            "九点",
            message_id="304",
            message_type=None,
            items=[
                {
                    "type": 1,
                    "ref_msg": {"title": "张三", "message_item": {"type": 1, "text_item": {"text": "明天几点？"}}},
                    "text_item": {"text": "九点"},
                }
            ],
        )
        await _run_once(client)
        assert len(llm.requests) == 1
        assert llm.requests[0]["messages"][-1]["content"] == "[引用: 张三 | 明天几点？]\n九点"
        # 微信气泡不渲染 Markdown：回复折成纯文本
        assert _reply_texts(ilink_stub)[-1] == "加粗 与 链接\nhttps://example.com/a_b\n列"
        assert ilink_stub.sent[-1]["msg"]["context_token"] == "ctx-304"
        assert ilink_stub.sent[-1]["msg"]["client_id"].startswith("electrical-manager:")

        # 思考模型：<think>…</think> 不发到微信，只发可见正文（规则与网页端折叠一致）
        llm.responses.append(
            content_chunks(
                "<think>先查一下工作台\n再想想</think>\n\n**最近有 4 条**申购计划"
                "<think>补充说明</think>，都在 P027-1。"
            )
        )
        ilink_stub.push_text("最近有多少申购计划", message_id="307")
        await _run_once(client)
        assert len(llm.requests) == 2
        assert _reply_texts(ilink_stub)[-1] == "最近有 4 条申购计划，都在 P027-1。"
        # 网页端仍保留完整内容（含思考过程）用于折叠展示
        conversations = (
            await client.get("/api/v1/agent/conversations", headers=headers)
        ).json()["items"]
        assert len(conversations) == 1
        detail = (
            await client.get(
                f"/api/v1/agent/conversations/{conversations[0]['id']}", headers=headers
            )
        ).json()
        assert "<think>" in detail["messages"][-1]["content"]

        # 没有 context_token 的消息照常进入模型，但回复无法关联会话、不发送
        before = len(ilink_stub.sent)
        llm.responses.append(content_chunks("无法送达的回复"))
        ilink_stub.push_text("你好", message_id="305", context_token="")
        await _run_once(client)
        assert len(llm.requests) == 3
        assert len(ilink_stub.sent) == before

        # 文件消息：提示里带文件名，不进入模型
        ilink_stub.push_text("", message_id="306", items=[{"type": 4, "file_item": {"file_name": "清单.xlsx"}}])
        await _run_once(client)
        assert "清单.xlsx" in _reply_texts(ilink_stub)[-1]
        assert "暂时只能处理文字消息" in _reply_texts(ilink_stub)[-1]
        assert len(llm.requests) == 3
    finally:
        llm.close()
        await _point_llm_at_stub(client, "")
