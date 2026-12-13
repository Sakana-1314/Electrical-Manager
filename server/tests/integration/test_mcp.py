from __future__ import annotations

from httpx import AsyncClient
from sqlalchemy import select

from tests.conftest import auth_headers, project_session
from tests.testkit.models import User

MCP_HEADERS = {
    "Accept": "application/json, text/event-stream",
    "Content-Type": "application/json",
}


def mcp_request(method: str, params: dict[str, object] | None = None) -> dict[str, object]:
    return {
        "jsonrpc": "2.0",
        "id": 1,
        "method": method,
        "params": params or {},
    }


async def test_mcp_streamable_http_requires_api_token(client: AsyncClient) -> None:
    response = await client.post(
        "/api/v1/mcp/",
        headers=MCP_HEADERS,
        json=mcp_request(
            "initialize",
            {
                "protocolVersion": "2025-06-18",
                "capabilities": {},
                "clientInfo": {"name": "pytest", "version": "1"},
            },
        ),
    )

    assert response.status_code == 401
    assert response.json()["code"] == "INVALID_TOKEN"


async def _issue_admin_api_token(client: AsyncClient) -> str:
    """登录超管并重新生成接口令牌，拿到明文令牌（库里只存哈希，只能一次性获取）。"""
    async with project_session() as session:
        user = await session.scalar(select(User).where(User.username == "admin"))
        assert user is not None
    access_token = (
        await client.post("/api/v1/auth/login", json={"username": "admin", "password": "123456"})
    ).json()["access_token"]
    headers = {"Authorization": f"Bearer {access_token}"}
    users = await client.get("/api/v1/users", headers=headers)
    admin = next(item for item in users.json()["items"] if item["username"] == "admin")
    regenerated = await client.post(
        f"/api/v1/users/{admin['id']}/api-token/regenerate",
        headers=headers,
        json={"version": admin["version"]},
    )
    assert regenerated.status_code == 200, regenerated.text
    token = regenerated.json()["api_token"]
    assert token
    return token


async def test_mcp_streamable_http_with_user_token_lists_tools_and_resolves_project(
    client: AsyncClient,
) -> None:
    """MCP 端到端：工具清单可读、项目按「链接 ?project_id= → 默认项目」解析，
    并能用 call_api_operation 完成一次带 If-Match 的真实写入。
    """
    token = await _issue_admin_api_token(client)
    client.headers.pop("X-Project-Id", None)  # 真实 MCP 客户端只配置地址，不发项目头
    try:
        response = await client.post(
            "/api/v1/mcp/",
            headers={**MCP_HEADERS, "X-API-Token": token},
            json=mcp_request("tools/list"),
        )
        assert response.status_code == 200, response.text
        tools = response.json()["result"]["tools"]
        # 业务工具一跳完成常见操作，高级工具保留「任意管理端接口」的兜底能力。
        names = {item["name"] for item in tools}
        assert {
            "get_current_user",
            "list_projects",
            "find_api_operations",
            "describe_api_operation",
            "call_api_operation",
            "list_purchase_plans",
            "list_purchase_records",
            "list_inventory_balances",
            "create_inventory_inbound",
            "list_hazards",
        } <= names
        # call_api_operation 必须能接受请求头，否则带乐观锁的写操作在 MCP 侧无法完成
        arguments = next(item for item in tools if item["name"] == "call_api_operation")[
            "inputSchema"
        ]["properties"]
        assert "headers" in arguments

        async def whoami(url: str, extra_headers: dict[str, str] | None = None) -> dict:
            call = await client.post(
                url,
                headers={**MCP_HEADERS, "X-API-Token": token, **(extra_headers or {})},
                json=mcp_request(
                    "tools/call", {"name": "get_current_user", "arguments": {}}
                ),
            )
            assert call.status_code == 200, call.text
            return call.json()["result"]["structuredContent"]

        async def call_operation(operation_id: str, arguments: dict) -> dict:
            call = await client.post(
                "/api/v1/mcp/",
                headers={**MCP_HEADERS, "X-API-Token": token},
                json=mcp_request(
                    "tools/call",
                    {
                        "name": "call_api_operation",
                        "arguments": {"operation_id": operation_id, **arguments},
                    },
                ),
            )
            assert call.status_code == 200, call.text
            return call.json()["result"]["structuredContent"]

        # 既不带头也不带链接：落 conftest 里的默认项目
        default = await whoami("/api/v1/mcp/")
        assert default["project_id"] == 1
        assert default["project_name"] == "华星现有项目"
        assert default["project_source"] == "default"

        # 链接带 project_id：切到第二个项目（网页端复制的 MCP 地址就是这个形式）
        from_link = await whoami("/api/v1/mcp/?project_id=2")
        assert from_link["project_id"] == 2
        assert from_link["project_name"] == "二期项目"
        assert from_link["project_source"] == "link"

        # 旧 X-Project-Id 请求头不再参与 MCP 项目解析：仍以链接为准
        ignored_header = await whoami("/api/v1/mcp/?project_id=2", {"X-Project-Id": "1"})
        assert ignored_header["project_id"] == 2
        assert ignored_header["project_name"] == "二期项目"
        assert ignored_header["project_source"] == "link"

        # 未知 id 不落到别的项目，而是回退默认项目
        unknown = await whoami("/api/v1/mcp/?project_id=999999")
        assert unknown["project_id"] == 1
        assert unknown["project_name"] == "华星现有项目"
        assert unknown["project_source"] == "default"

        # call_api_operation 完整跑通一次带 If-Match 的写入：新建标签 → 按版本号删除
        created = await call_operation(
            "create_ledger_tag_api_v1_ledger_tags_post", {"body": {"name": "MCP 端到端"}}
        )
        assert created["status_code"] == 201, created
        tag = created["data"]
        deleted = await call_operation(
            "delete_ledger_tag_api_v1_ledger_tags__tag_id__delete",
            {
                "path_params": {"tag_id": tag["id"]},
                "headers": {"If-Match": str(tag["version"])},
            },
        )
        assert deleted == {"status_code": 204, "data": None}
    finally:
        client.headers["X-Project-Id"] = "1"


async def test_mcp_operation_call_sends_if_match_header(client: AsyncClient) -> None:
    """call_api_operation 把 If-Match 送到业务接口：版本不符 409 VERSION_CONFLICT，版本正确 204。"""
    token = await _issue_admin_api_token(client)
    headers = await auth_headers(client, "admin")
    created = await client.post(
        "/api/v1/ledger-tags", headers=headers, json={"name": "MCP 版本校验"}
    )
    assert created.status_code == 201, created.text
    tag = created.json()

    # 经 MCP HTTP 端点调用 call_api_operation 工具。
    async def operation_call(operation_id: str, **arguments: object) -> dict:
        call = await client.post(
            "/api/v1/mcp/",
            headers={**MCP_HEADERS, "X-API-Token": token},
            json=mcp_request(
                "tools/call",
                {
                    "name": "call_api_operation",
                    "arguments": {"operation_id": operation_id, **arguments},
                },
            ),
        )
        assert call.status_code == 200, call.text
        return call.json()["result"]["structuredContent"]

    conflict = await operation_call(
        "delete_ledger_tag_api_v1_ledger_tags__tag_id__delete",
        path_params={"tag_id": tag["id"]},
        headers={"If-Match": str(tag["version"] + 1)},
    )
    assert conflict["status_code"] == 409
    assert conflict["data"]["code"] == "VERSION_CONFLICT"
    deleted = await operation_call(
        "delete_ledger_tag_api_v1_ledger_tags__tag_id__delete",
        path_params={"tag_id": tag["id"]},
        headers={"If-Match": str(tag["version"])},
    )
    assert deleted == {"status_code": 204, "data": None}
    assert (await client.get("/api/v1/ledger-tags", headers=headers)).json() == []
