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
        json=mcp_request("initialize", {"protocolVersion": "2025-06-18"}),
    )
    assert response.status_code == 401
    assert response.json()["code"] == "INVALID_TOKEN"


async def _issue_api_token(client: AsyncClient, username: str = "admin") -> str:
    """以管理员身份为指定用户重新生成接口令牌并返回明文。"""
    admin_access = (
        await client.post("/api/v1/auth/login", json={"username": "admin", "password": "123456"})
    ).json()["access_token"]
    admin_headers = {"Authorization": f"Bearer {admin_access}"}
    users = await client.get("/api/v1/users", headers=admin_headers)
    target = next(item for item in users.json()["items"] if item["username"] == username)
    regenerated = await client.post(
        f"/api/v1/users/{target['id']}/api-token/regenerate",
        headers=admin_headers,
        json={"version": target["version"]},
    )
    assert regenerated.status_code == 200, regenerated.text
    token = regenerated.json()["api_token"]
    assert token
    return token


async def _mcp_call(
    client: AsyncClient,
    token: str,
    name: str,
    arguments: dict,
    *,
    url: str = "/api/v1/mcp/",
) -> dict:
    response = await client.post(
        url,
        headers={**MCP_HEADERS, "X-API-Token": token},
        json=mcp_request("tools/call", {"name": name, "arguments": arguments}),
    )
    assert response.status_code == 200, response.text
    return response.json()["result"]


async def test_mcp_tools_list_project_resolution_and_purchase_writes(
    client: AsyncClient,
) -> None:
    token = await _issue_api_token(client, "admin")
    client.headers.pop("X-Project-Id", None)
    try:
        listed = await client.post(
            "/api/v1/mcp/",
            headers={**MCP_HEADERS, "X-API-Token": token},
            json=mcp_request("tools/list"),
        )
        assert listed.status_code == 200, listed.text
        tools = listed.json()["result"]["tools"]
        names = {item["name"] for item in tools}
        assert {
            "get_current_user",
            "list_projects",
            "search_purchase_plans",
            "get_purchase_plan",
            "create_purchase_plan",
            "update_purchase_plan",
            "move_purchase_plans_to_record",
            "search_purchase_records",
            "get_purchase_record",
            "update_purchase_record",
            "list_uncoded_purchase_plans",
            "search_material_codes",
            "search_purchase_templates",
        } <= names
        assert "call_api_operation" not in names
        assert "find_api_operations" not in names
        search_tool = next(item for item in tools if item["name"] == "search_purchase_plans")
        assert search_tool["annotations"]["readOnlyHint"] is True
        assert search_tool["inputSchema"]["type"] == "object"

        # 项目解析仍按「链接 ?project_id= → 默认项目」，并由 get_current_user 回显来源。
        default = await _mcp_call(client, token, "get_current_user", {})
        assert default["structuredContent"]["project_id"] == 1
        assert default["structuredContent"]["project_name"] == "华星现有项目"
        assert default["structuredContent"]["project_source"] == "default"

        from_link = await _mcp_call(
            client, token, "get_current_user", {}, url="/api/v1/mcp/?project_id=2"
        )
        assert from_link["structuredContent"]["project_id"] == 2
        assert from_link["structuredContent"]["project_name"] == "二期项目"
        assert from_link["structuredContent"]["project_source"] == "link"

        # 新建申购计划 → 查询 → 单条编辑 → 转入申购记录，全部直接走工具能力。
        created = await _mcp_call(
            client,
            token,
            "create_purchase_plan",
            {
                "name": "MCP 测试保险丝",
                "model_spec": "RT18-32",
                "unit_name": "只",
                "planned_qty": "2.5",
                "usage": "测试",
                "material_code": "MCP-CODE-001",
            },
        )
        assert created["isError"] is False, created
        plan = created["structuredContent"]["item"]
        assert plan["plan_no"].startswith("PLAN-")
        assert plan["status"] == "正常"

        found = await _mcp_call(
            client,
            token,
            "search_purchase_plans",
            {"keyword": "MCP 测试保险丝"},
        )
        assert found["isError"] is False, found
        assert found["structuredContent"]["total"] == 1
        assert found["structuredContent"]["items"][0]["id"] == plan["id"]

        updated = await _mcp_call(
            client,
            token,
            "update_purchase_plan",
            {"id": plan["id"], "version": plan["version"], "remark": "MCP 已更新"},
        )
        assert updated["isError"] is False, updated
        assert updated["structuredContent"]["item"]["remark"] == "MCP 已更新"
        assert updated["structuredContent"]["item"]["version"] == plan["version"] + 1

        moved = await _mcp_call(
            client,
            token,
            "move_purchase_plans_to_record",
            {"material_ids": [plan["id"]]},
        )
        assert moved["isError"] is False, moved
        assert moved["structuredContent"]["count"] == 1
        assert moved["structuredContent"]["items"][0]["status"] == "已申购"

        records = await _mcp_call(
            client,
            token,
            "search_purchase_records",
            {"trace_no": "", "keyword": "MCP 测试保险丝"},
        )
        assert records["isError"] is False, records
        assert records["structuredContent"]["total"] == 1

        # 项目隔离：在二期项目新建的计划不会出现在默认项目查询里。
        created2 = await _mcp_call(
            client,
            token,
            "create_purchase_plan",
            {
                "name": "MCP 二期物资",
                "model_spec": "P2",
                "unit_name": "个",
                "planned_qty": "1",
                "usage": "测试",
            },
            url="/api/v1/mcp/?project_id=2",
        )
        assert created2["isError"] is False, created2
        default_search = await _mcp_call(
            client, token, "search_purchase_plans", {"keyword": "MCP 二期物资"}
        )
        assert default_search["structuredContent"]["total"] == 0
    finally:
        client.headers["X-Project-Id"] = "1"


async def test_mcp_tool_permissions_and_admin_toggle(client: AsyncClient) -> None:
    purchase_token = await _issue_api_token(client, "purchase")
    readonly_token = await _issue_api_token(client, "readonly")

    def tool_names(result: dict) -> set[str]:
        return {item["name"] for item in result["result"]["tools"]}

    listed = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": readonly_token},
        json=mcp_request("tools/list"),
    )
    names = tool_names(listed.json())
    assert "search_purchase_plans" in names
    assert "create_purchase_plan" not in names

    denied = await _mcp_call(
        client,
        readonly_token,
        "create_purchase_plan",
        {
            "name": "只读用户不能建",
            "model_spec": "X",
            "unit_name": "个",
            "planned_qty": "1",
            "usage": "测试",
        },
    )
    assert denied["isError"] is True
    assert "PERMISSION_DENIED" in denied["content"][0]["text"]

    admin_headers = await auth_headers(client, "admin")
    catalog = await client.get("/api/v1/agent-tools", headers=admin_headers)
    assert catalog.status_code == 200, catalog.text
    body = catalog.json()
    assert any(item["name"] == "search_purchase_plans" and item["enabled"] for item in body["items"])

    disabled = await client.patch(
        "/api/v1/agent-tools/search_purchase_plans",
        headers=admin_headers,
        json={"enabled": False, "version": body["version"]},
    )
    assert disabled.status_code == 200, disabled.text
    new_version = disabled.json()["version"]

    try:
        hidden = await client.post(
            "/api/v1/mcp/",
            headers={**MCP_HEADERS, "X-API-Token": purchase_token},
            json=mcp_request("tools/list"),
        )
        assert "search_purchase_plans" not in tool_names(hidden.json())
        blocked = await _mcp_call(
            client, purchase_token, "search_purchase_plans", {"keyword": "x"}
        )
        assert blocked["isError"] is True
        assert "TOOL_DISABLED" in blocked["content"][0]["text"]
    finally:
        restored = await client.patch(
            "/api/v1/agent-tools/search_purchase_plans",
            headers=admin_headers,
            json={"enabled": True, "version": new_version},
        )
        assert restored.status_code == 200, restored.text

    # 非管理员不能启停工具。
    forbidden = await client.patch(
        "/api/v1/agent-tools/search_purchase_plans",
        headers={"Authorization": f"Bearer {purchase_token}"},
        json={"enabled": False, "version": 99},
    )
    assert forbidden.status_code == 403
