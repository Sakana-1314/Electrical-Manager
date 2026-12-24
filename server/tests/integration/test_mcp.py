from __future__ import annotations

import json

from httpx import AsyncClient

from tests.conftest import SECOND_PROJECT_ID, auth_headers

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


def error_payload(result: dict) -> dict:
    assert result["isError"] is True, result
    return json.loads(result["content"][0]["text"])


async def test_mcp_streamable_http_requires_api_token(client: AsyncClient) -> None:
    response = await client.post(
        "/api/v1/mcp/",
        headers=MCP_HEADERS,
        json=mcp_request("initialize", {"protocolVersion": "2025-06-18"}),
    )
    assert response.status_code == 401
    assert response.json()["code"] == "INVALID_TOKEN"


async def test_mcp_accepts_token_in_query_or_headers(client: AsyncClient) -> None:
    token = await _issue_api_token(client, "admin")
    payload = mcp_request("tools/list")
    requests = (
        ("/api/v1/mcp/", {**MCP_HEADERS, "X-API-Token": token}, None),
        ("/api/v1/mcp/", {**MCP_HEADERS, "Authorization": f"Bearer {token}"}, None),
        ("/api/v1/mcp/", MCP_HEADERS, {"token": token}),
    )
    for url, headers, params in requests:
        response = await client.post(url, headers=headers, params=params, json=payload)
        assert response.status_code == 200, response.text
        result = response.json()["result"]
        assert any(item["name"] == "purchase_search_plans" for item in result["tools"])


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


async def test_mcp_ai_workflow_and_project_isolation(client: AsyncClient) -> None:
    token = await _issue_api_token(client, "admin")
    listed = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": token},
        json=mcp_request("tools/list"),
    )
    assert listed.status_code == 200, listed.text
    tools = listed.json()["result"]["tools"]
    names = {item["name"] for item in tools}
    assert {
        "purchase_get_workbench",
        "purchase_search_plans",
        "purchase_get_plan",
        "purchase_lookup_material_code",
        "purchase_create_plan",
        "purchase_update_plan",
        "purchase_transfer_plans",
        "purchase_search_records",
        "purchase_get_record",
        "purchase_update_record",
        "purchase_search_templates",
        "resource_search",
        "resource_read",
    } == names
    assert "get_current_user" not in names
    assert "call_api_operation" not in names
    search_tool = next(item for item in tools if item["name"] == "purchase_search_plans")
    assert search_tool["annotations"]["readOnlyHint"] is True
    assert search_tool["annotations"]["idempotentHint"] is True
    assert search_tool["inputSchema"]["type"] == "object"

    # 工作台：MCP 固定使用默认项目，链接里的 project_id 参数不再生效。
    default = await _mcp_call(client, token, "purchase_get_workbench", {})
    assert default["isError"] is False, default
    workbench = default["structuredContent"]
    assert workbench["context"]["project"]["id"] == 1
    assert workbench["context"]["project"]["name"] == "华星现有项目"
    assert workbench["context"]["project"]["source"] == "default"
    assert workbench["counts"]["active"] == 0

    ignored = await _mcp_call(
        client, token, "purchase_get_workbench", {}, url="/api/v1/mcp/?project_id=2"
    )
    assert ignored["structuredContent"]["context"]["project"]["id"] == 1
    assert ignored["structuredContent"]["context"]["project"]["source"] == "default"

    # 新建申购计划（无物料编码）→ 按 query 查看 → 待编码阶段。
    created = await _mcp_call(
        client,
        token,
        "purchase_create_plan",
        {
            "name": "MCP 测试保险丝",
            "model_spec": "RT18-32",
            "unit_name": "只",
            "planned_qty": "2.5",
            "usage": "测试",
        },
    )
    assert created["isError"] is False, created
    plan = created["structuredContent"]["item"]
    assert plan["status"] == "正常"
    assert plan["workflow_stage"] == "uncoded"
    assert "purchase_lookup_material_code" in plan["available_actions"]

    found_uncoded = await _mcp_call(
        client,
        token,
        "purchase_search_plans",
        {"bucket": "uncoded", "query": "MCP 测试保险丝"},
    )
    assert found_uncoded["isError"] is False, found_uncoded
    body = found_uncoded["structuredContent"]
    assert body["total"] == 1
    assert body["items"][0]["id"] == plan["id"]
    assert body["items"][0]["workflow_stage"] == "uncoded"
    assert body["items"][0]["blocking_reasons"]

    looked_up = await _mcp_call(
        client, token, "purchase_lookup_material_code", {"query": "MCP 测试保险丝"}
    )
    assert looked_up["isError"] is False, looked_up
    assert looked_up["structuredContent"]["items"] == []

    # 预检转入：未编码计划必须被阻塞且不写库。
    precheck = await _mcp_call(
        client, token, "purchase_transfer_plans", {"plan_ids": [plan["id"]], "dry_run": True}
    )
    assert precheck["isError"] is False, precheck
    assert precheck["structuredContent"]["can_execute"] is False
    assert precheck["structuredContent"]["blocked"][0]["codes"] == ["MATERIAL_CODE_REQUIRED"]

    # 补编码：版本冲突返回 current_version 与下一步建议。
    updated = await _mcp_call(
        client,
        token,
        "purchase_update_plan",
        {"id": plan["id"], "version": plan["version"], "material_code": "MCP-CODE-001"},
    )
    assert updated["isError"] is False, updated
    plan_v2 = updated["structuredContent"]["item"]
    assert updated["structuredContent"]["changed_fields"] == ["material_code"]
    assert plan_v2["workflow_stage"] == "ready_to_transfer"
    assert plan_v2["version"] == plan["version"] + 1

    conflict = await _mcp_call(
        client,
        token,
        "purchase_update_plan",
        {"id": plan["id"], "version": plan["version"], "remark": "过期版本"},
    )
    payload = error_payload(conflict)
    assert payload["code"] == "VERSION_CONFLICT"
    assert payload["details"]["current_version"] == plan_v2["version"]
    assert payload["suggested_next"][0]["tool"] == "purchase_get_plan"

    # 按名称查详情：唯一时返回计划详情；
    detail = await _mcp_call(
        client, token, "purchase_get_plan", {"query": "MCP 测试保险丝"}
    )
    assert detail["isError"] is False, detail
    assert detail["structuredContent"]["item"]["id"] == plan["id"]
    assert "related_records" not in detail["structuredContent"]
    assert detail["structuredContent"]["suggested_next"][0]["tool"] == "purchase_transfer_plans"

    # 再次预检通过 → 正式转入（dry_run=false 才写库）。
    precheck_ok = await _mcp_call(
        client, token, "purchase_transfer_plans", {"plan_ids": [plan["id"]], "dry_run": True}
    )
    assert precheck_ok["structuredContent"]["can_execute"] is True
    assert precheck_ok["structuredContent"]["ready"][0]["id"] == plan["id"]
    still_ready = await _mcp_call(
        client, token, "purchase_search_plans", {"bucket": "ready_to_transfer", "query": "MCP 测试保险丝"}
    )
    assert still_ready["structuredContent"]["total"] == 1

    moved = await _mcp_call(
        client,
        token,
        "purchase_transfer_plans",
        {"plan_ids": [plan["id"]], "dry_run": False},
    )
    assert moved["isError"] is False, moved
    moved_body = moved["structuredContent"]
    assert moved_body["count"] == 1
    assert moved_body["records"][0]["status"] == "已申购"
    record_line_id = moved_body["records"][0]["line_id"]

    # 转入后计划立即删除，再按 id 查看返回不存在。
    detail_after = await _mcp_call(
        client, token, "purchase_get_plan", {"id": plan["id"]}
    )
    assert detail_after["isError"] is True
    assert error_payload(detail_after)["code"] == "PLAN_NOT_FOUND"

    # 查询记录：按 query 唯一命中 → 详情 → 编辑记录（乐观锁冲突也有可行动信息）。
    records = await _mcp_call(
        client, token, "purchase_search_records", {"query": "MCP 测试保险丝"}
    )
    assert records["isError"] is False, records
    record_body = records["structuredContent"]
    assert record_body["total"] == 1
    record = record_body["items"][0]
    assert record["line_id"] == record_line_id
    assert record["status"] == "已申购"

    record_detail = await _mcp_call(
        client, token, "purchase_get_record", {"query": "MCP 测试保险丝"}
    )
    assert record_detail["isError"] is False, record_detail
    assert "plan_id" not in record_detail["structuredContent"]["item"]

    record_updated = await _mcp_call(
        client,
        token,
        "purchase_update_record",
        {"line_id": record_line_id, "version": record["version"], "status": "已采购"},
    )
    assert record_updated["isError"] is False, record_updated
    assert record_updated["structuredContent"]["item"]["status"] == "已采购"
    assert record_updated["structuredContent"]["changed_fields"] == ["status"]

    record_conflict = await _mcp_call(
        client,
        token,
        "purchase_update_record",
        {"line_id": record_line_id, "version": record["version"], "status": "已入库"},
    )
    conflict_payload = error_payload(record_conflict)
    assert conflict_payload["code"] == "VERSION_CONFLICT"
    assert conflict_payload["suggested_next"][0]["tool"] == "purchase_get_record"

    # 已转入计划已删除，再次转入会被预检阻塞为不存在。
    again = await _mcp_call(
        client, token, "purchase_transfer_plans", {"plan_ids": [plan["id"]], "dry_run": True}
    )
    assert again["structuredContent"]["can_execute"] is False
    assert again["structuredContent"]["blocked"][0]["codes"] == ["PLAN_NOT_FOUND"]

    # 已转入计划立即删除，同名新计划只有一条时按 query 直接返回详情。
    second = await _mcp_call(
        client,
        token,
        "purchase_create_plan",
        {
            "name": "MCP 测试保险丝",
            "model_spec": "RT18-63",
            "unit_name": "只",
            "planned_qty": "1",
            "usage": "测试",
            "material_code": "MCP-CODE-002",
        },
    )
    assert second["isError"] is False, second
    unique = await _mcp_call(
        client, token, "purchase_get_plan", {"query": "MCP 测试保险丝"}
    )
    assert unique["isError"] is False, unique
    assert unique["structuredContent"]["item"]["id"] == second["structuredContent"]["item"]["id"]

    # 当前仍存在两条同名计划时，按 query 查找返回候选而不是猜测。
    third = await _mcp_call(
        client,
        token,
        "purchase_create_plan",
        {
            "name": "MCP 测试保险丝",
            "model_spec": "RT18-63B",
            "unit_name": "只",
            "planned_qty": "1",
            "usage": "测试",
            "material_code": "MCP-CODE-003",
        },
    )
    assert third["isError"] is False, third
    ambiguous = await _mcp_call(
        client, token, "purchase_get_plan", {"query": "MCP 测试保险丝"}
    )
    ambiguous_payload = error_payload(ambiguous)
    assert ambiguous_payload["code"] == "PLAN_AMBIGUOUS"
    assert len(ambiguous_payload["details"]["candidates"]) == 2

    # 项目隔离：在二期项目新建的计划不会出现在 MCP 默认项目查询里。
    admin = await auth_headers(client, "admin")
    created2 = await client.post(
        "/api/v1/procurement/plans",
        headers={**admin, "X-Test-Project-Id": str(SECOND_PROJECT_ID)},
        json={
            "plan_date": "2026-12-24",
            "category": "备品备件",
            "name": "MCP 二期物资",
            "model_spec": "P2",
            "unit_name": "个",
            "planned_qty": "1",
            "usage": "测试",
            "actual_demand_person": "测试员",
            "purchase_responsible": "测试采购",
        },
    )
    assert created2.status_code == 201, created2.text
    default_search = await _mcp_call(
        client, token, "purchase_search_plans", {"query": "MCP 二期物资", "bucket": "all"}
    )
    assert default_search["structuredContent"]["total"] == 0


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
    assert "purchase_search_plans" in names
    assert "purchase_create_plan" not in names

    denied = await _mcp_call(
        client,
        readonly_token,
        "purchase_create_plan",
        {
            "name": "只读用户不能建",
            "model_spec": "X",
            "unit_name": "个",
            "planned_qty": "1",
            "usage": "测试",
        },
    )
    denied_payload = error_payload(denied)
    assert denied_payload["code"] == "PERMISSION_DENIED"
    assert "Error executing tool" not in denied["content"][0]["text"]

    admin_headers = await auth_headers(client, "admin")
    catalog = await client.get("/api/v1/agent/tools", headers=admin_headers)
    assert catalog.status_code == 200, catalog.text
    body = catalog.json()
    assert any(item["name"] == "purchase_search_plans" and item["enabled"] for item in body["items"])

    disabled = await client.patch(
        "/api/v1/agent/tools/purchase_search_plans",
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
        assert "purchase_search_plans" not in tool_names(hidden.json())
        blocked = await _mcp_call(
            client, purchase_token, "purchase_search_plans", {"query": "x"}
        )
        blocked_payload = error_payload(blocked)
        assert blocked_payload["code"] == "TOOL_DISABLED"
    finally:
        restored = await client.patch(
            "/api/v1/agent/tools/purchase_search_plans",
            headers=admin_headers,
            json={"enabled": True, "version": new_version},
        )
        assert restored.status_code == 200, restored.text

    # 非管理员不能启停工具。
    forbidden = await client.patch(
        "/api/v1/agent/tools/purchase_search_plans",
        headers={"Authorization": f"Bearer {purchase_token}"},
        json={"enabled": False, "version": 99},
    )
    assert forbidden.status_code == 403


async def test_mcp_resources_and_prompt_templates(client: AsyncClient) -> None:
    token = await _issue_api_token(client, "admin")
    admin_access = (
        await client.post("/api/v1/auth/login", json={"username": "admin", "password": "123456"})
    ).json()["access_token"]
    admin_headers = {"Authorization": f"Bearer {admin_access}"}

    created_resource = await client.post(
        "/api/v1/agent/resources",
        headers=admin_headers,
        json={
            "name": "purchase_guide",
            "title": "申购流程说明",
            "description": "转记录前检查物料编码",
            "content": "转记录前必须维护物料编码。",
            "mime_type": "text/markdown",
            "permission": "",
            "enabled": True,
        },
    )
    assert created_resource.status_code == 201, created_resource.text

    created_prompt = await client.post(
        "/api/v1/agent/prompt-templates",
        headers=admin_headers,
        json={
            "name": "query_material",
            "title": "按物资查询",
            "description": "查询指定物资的申购计划",
            "content": "查一下 {{material_name}} 的申购计划",
            "arguments": [
                {"name": "material_name", "description": "物资名称", "required": True}
            ],
            "permission": "",
            "enabled": True,
        },
    )
    assert created_prompt.status_code == 201, created_prompt.text

    initialized = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": token},
        json=mcp_request("initialize", {"protocolVersion": "2025-06-18"}),
    )
    capabilities = initialized.json()["result"]["capabilities"]
    assert "resources" in capabilities and "prompts" in capabilities

    listed_resources = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": token},
        json=mcp_request("resources/list"),
    )
    resources = listed_resources.json()["result"]["resources"]
    resource = next(item for item in resources if item["name"] == "purchase_guide")
    assert resource["uri"] == "electrical://agent-resources/purchase_guide"

    read_resource = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": token},
        json=mcp_request("resources/read", {"uri": resource["uri"]}),
    )
    assert read_resource.status_code == 200
    contents = read_resource.json()["result"]["contents"]
    assert contents[0]["text"] == "转记录前必须维护物料编码。"

    prompt_result = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": token},
        json=mcp_request(
            "prompts/get",
            {"name": "query_material", "arguments": {"material_name": "交流接触器"}},
        ),
    )
    prompt_payload = prompt_result.json()["result"]
    assert prompt_payload["messages"][0]["content"]["text"] == "查一下 交流接触器 的申购计划"

    rendered = await client.post(
        "/api/v1/agent/prompt-templates/query_material/render",
        headers=admin_headers,
        json={"arguments": {"material_name": "中间继电器"}},
    )
    assert rendered.status_code == 200, rendered.text
    assert rendered.json()["content"] == "查一下 中间继电器 的申购计划"

    disabled = await client.patch(
        "/api/v1/agent/resources/purchase_guide",
        headers=admin_headers,
        json={"enabled": False, "version": 1},
    )
    assert disabled.status_code == 200, disabled.text

    hidden = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": token},
        json=mcp_request("resources/list"),
    )
    assert all(
        item["name"] != "purchase_guide" for item in hidden.json()["result"]["resources"]
    )
