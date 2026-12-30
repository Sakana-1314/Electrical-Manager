from __future__ import annotations

import base64
import hashlib
import hmac
import io
import json
import time

from httpx import AsyncClient
from PIL import Image

from tests.conftest import SECOND_PROJECT_ID, auth_headers
from tests.testkit import settings

MCP_HEADERS = {
    "Accept": "application/json, text/event-stream",
    "Content-Type": "application/json",
}

INTERNAL_ID_KEYS = {
    "id",
    "line_id",
    "plan_id",
    "plan_ids",
    "purchase_request_id",
    "project_id",
    "source_plan_id",
    "tag_id",
    "tag_ids",
    "parent_id",
    "file_id",
    "image_id",
    "image_ids",
}


def assert_no_internal_ids(value: object, path: str = "$") -> None:
    """MCP 工具输出不向模型暴露数据库内部 id，只返回可由模型直接复用的业务字段。"""
    if isinstance(value, dict):
        for key, item in value.items():
            assert key not in INTERNAL_ID_KEYS, f"unexpected internal id key {key!r} at {path}"
            assert_no_internal_ids(item, f"{path}.{key}")
    elif isinstance(value, list):
        for index, item in enumerate(value):
            assert_no_internal_ids(item, f"{path}[{index}]")


def _signed_ref(kind: str, entity_id: int, project_id: int, expires_at: int) -> str:
    """按服务端协议构造 ref，用于验证过期与跨项目校验。"""
    key = hmac.new(
        settings.JWT_SECRET.encode(), b"electrical-manager:agent-ref:v1", hashlib.sha256
    ).digest()
    raw = json.dumps(
        {"k": kind, "i": entity_id, "p": project_id, "e": expires_at}, separators=(",", ":")
    ).encode()
    payload = base64.urlsafe_b64encode(raw).rstrip(b"=").decode()
    sig = (
        base64.urlsafe_b64encode(hmac.new(key, payload.encode(), hashlib.sha256).digest())
        .rstrip(b"=")
        .decode()
    )
    return f"{payload}.{sig}"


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
        "ledger_get_workbench",
        "ledger_search_tags",
        "ledger_search_items",
        "ledger_get_item",
        "ledger_create_item",
        "ledger_update_item",
        "ledger_create_tag",
        "ledger_add_item_image",
        "ledger_remove_item_image",
        "ledger_reorder_item_images",
        "resource_search",
        "resource_read",
    } == names
    assert "get_current_user" not in names
    assert "call_api_operation" not in names
    search_tool = next(item for item in tools if item["name"] == "purchase_search_plans")
    assert search_tool["annotations"]["readOnlyHint"] is True
    assert search_tool["annotations"]["idempotentHint"] is True
    assert search_tool["inputSchema"]["type"] == "object"
    for tool in tools:
        props = tool["inputSchema"].get("properties", {})
        for key in ("id", "line_id", "plan_ids"):
            assert key not in props, f"{tool['name']} 不应再接收 {key}"
    props_by_tool = {item["name"]: item["inputSchema"].get("properties", {}) for item in tools}
    assert "ref" in props_by_tool["purchase_get_plan"] and "ref" in props_by_tool["purchase_get_record"]
    assert "ref" in props_by_tool["purchase_update_plan"] and "ref" in props_by_tool["purchase_update_record"]
    assert "refs" in props_by_tool["purchase_transfer_plans"]
    assert "plans" not in props_by_tool["purchase_transfer_plans"]
    assert "fields" in props_by_tool["ledger_update_item"]
    assert "tag_ids" not in props_by_tool["ledger_update_item"]
    assert "image_ids" not in props_by_tool["ledger_update_item"]
    assert "data_base64" in props_by_tool["ledger_add_item_image"]
    assert "source_url" in props_by_tool["ledger_add_item_image"]

    # 工作台：MCP 固定使用默认项目，链接里的 project_id 参数不再生效；不返回内部 id。
    default = await _mcp_call(client, token, "purchase_get_workbench", {})
    assert default["isError"] is False, default
    workbench = default["structuredContent"]
    assert_no_internal_ids(workbench)
    assert workbench["context"]["user"]["username"] == "admin"
    assert workbench["context"]["project"]["name"] == "华星现有项目"
    assert workbench["context"]["project"]["source"] == "default"
    assert workbench["counts"]["active"] == 0

    ignored = await _mcp_call(
        client, token, "purchase_get_workbench", {}, url="/api/v1/mcp/?project_id=2"
    )
    ignored_body = ignored["structuredContent"]
    assert_no_internal_ids(ignored_body)
    assert ignored_body["context"]["project"]["name"] == "华星现有项目"
    assert ignored_body["context"]["project"]["source"] == "default"

    # 新建申购计划（无物料编码）→ 带限时签名 ref → 待编码阶段。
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
    assert_no_internal_ids(created["structuredContent"])
    plan = created["structuredContent"]["item"]
    assert "id" not in plan
    plan_ref = plan["ref"]
    assert plan_ref and "." in plan_ref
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
    assert_no_internal_ids(body)
    assert body["total"] == 1
    assert body["items"][0]["name"] == plan["name"]
    assert body["items"][0]["model_spec"] == plan["model_spec"]
    assert body["items"][0]["ref"]
    assert body["items"][0]["workflow_stage"] == "uncoded"
    assert body["items"][0]["blocking_reasons"]

    looked_up = await _mcp_call(
        client, token, "purchase_lookup_material_code", {"query": "MCP 测试保险丝"}
    )
    assert looked_up["isError"] is False, looked_up
    assert looked_up["structuredContent"]["items"] == []

    # 预检转入：未编码计划必须被阻塞且不写库；blocked 回显可继续使用的 ref。
    precheck = await _mcp_call(
        client, token, "purchase_transfer_plans", {"refs": [plan_ref], "dry_run": True}
    )
    assert precheck["isError"] is False, precheck
    assert_no_internal_ids(precheck["structuredContent"])
    assert precheck["structuredContent"]["can_execute"] is False
    blocked_plan = precheck["structuredContent"]["blocked"][0]
    assert blocked_plan["codes"] == ["MATERIAL_CODE_REQUIRED"]
    assert blocked_plan["ref"] == plan_ref
    assert blocked_plan["name"] == "MCP 测试保险丝"
    assert blocked_plan["version"] == plan["version"]

    # 补编码：版本冲突返回 current_version 与可复用的 ref。
    updated = await _mcp_call(
        client,
        token,
        "purchase_update_plan",
        {"ref": plan_ref, "version": plan["version"], "material_code": "MCP-CODE-001"},
    )
    assert updated["isError"] is False, updated
    assert_no_internal_ids(updated["structuredContent"])
    plan_v2 = updated["structuredContent"]["item"]
    assert updated["structuredContent"]["changed_fields"] == ["material_code"]
    assert plan_v2["workflow_stage"] == "ready_to_transfer"
    assert plan_v2["version"] == plan["version"] + 1

    conflict = await _mcp_call(
        client,
        token,
        "purchase_update_plan",
        {"ref": plan_ref, "version": plan["version"], "remark": "过期版本"},
    )
    payload = error_payload(conflict)
    assert_no_internal_ids(payload)
    assert payload["code"] == "VERSION_CONFLICT"
    assert payload["details"]["current_version"] == plan_v2["version"]
    assert payload["details"]["ref"] == plan_ref
    assert payload["suggested_next"][0]["tool"] == "purchase_get_plan"
    assert payload["suggested_next"][0]["arguments"]["ref"] == plan_ref

    # 篡改 ref 任一字符都返回 REF_INVALID 并要求重新查询，防止模型擅自修改引用。
    mid = len(plan_ref) // 2
    tampered_ref = (
        plan_ref[:mid] + ("A" if plan_ref[mid] != "A" else "B") + plan_ref[mid + 1 :]
    )
    tampered = await _mcp_call(client, token, "purchase_get_plan", {"ref": tampered_ref})
    tampered_payload = error_payload(tampered)
    assert_no_internal_ids(tampered_payload)
    assert tampered_payload["code"] == "REF_INVALID"
    assert tampered_payload["suggested_next"][0]["tool"] == "purchase_search_plans"

    # ref 有时效且绑定项目：过期返回 REF_EXPIRED，其它项目的 ref 返回 REF_INVALID。
    expired_ref = _signed_ref("plan", 1, 1, int(time.time()) - 60)
    expired = await _mcp_call(client, token, "purchase_get_plan", {"ref": expired_ref})
    expired_payload = error_payload(expired)
    assert_no_internal_ids(expired_payload)
    assert expired_payload["code"] == "REF_EXPIRED"
    assert expired_payload["suggested_next"][0]["tool"] == "purchase_search_plans"
    other_project_ref = _signed_ref("plan", 1, SECOND_PROJECT_ID, int(time.time()) + 600)
    other_project = await _mcp_call(
        client, token, "purchase_get_plan", {"ref": other_project_ref}
    )
    other_project_payload = error_payload(other_project)
    assert_no_internal_ids(other_project_payload)
    assert other_project_payload["code"] == "REF_INVALID"

    # 按名称模糊查详情：唯一时返回计划详情；按 ref 精确查同样命中。
    detail = await _mcp_call(
        client, token, "purchase_get_plan", {"query": "MCP 测试保险丝"}
    )
    assert detail["isError"] is False, detail
    assert_no_internal_ids(detail["structuredContent"])
    assert detail["structuredContent"]["item"]["name"] == plan["name"]
    assert "id" not in detail["structuredContent"]["item"]
    assert "related_records" not in detail["structuredContent"]
    assert detail["structuredContent"]["suggested_next"][0]["tool"] == "purchase_transfer_plans"

    by_plan = await _mcp_call(client, token, "purchase_get_plan", {"ref": plan_ref})
    assert by_plan["isError"] is False, by_plan
    assert by_plan["structuredContent"]["item"]["version"] == plan_v2["version"]

    # 再次预检通过 → 正式转入（dry_run=false 才写库）。
    precheck_ok = await _mcp_call(
        client, token, "purchase_transfer_plans", {"refs": [plan_ref], "dry_run": True}
    )
    assert_no_internal_ids(precheck_ok["structuredContent"])
    assert precheck_ok["structuredContent"]["can_execute"] is True
    assert precheck_ok["structuredContent"]["ready"][0]["name"] == "MCP 测试保险丝"
    assert precheck_ok["structuredContent"]["ready"][0]["ref"]
    still_ready = await _mcp_call(
        client, token, "purchase_search_plans", {"bucket": "ready_to_transfer", "query": "MCP 测试保险丝"}
    )
    assert still_ready["structuredContent"]["total"] == 1

    moved = await _mcp_call(
        client,
        token,
        "purchase_transfer_plans",
        {"refs": [plan_ref], "dry_run": False},
    )
    assert moved["isError"] is False, moved
    moved_body = moved["structuredContent"]
    assert_no_internal_ids(moved_body)
    assert moved_body["count"] == 1
    record_item = moved_body["records"][0]
    assert record_item["status"] == "已申购"
    assert record_item["material_name"] == "MCP 测试保险丝"
    assert record_item["material_code"] == "MCP-CODE-001"
    assert "line_id" not in record_item
    assert record_item["ref"]
    record_ref = record_item["ref"]

    # 转入后计划立即删除，再用旧 ref 查看返回不存在（ref 签名仍有效）。
    detail_after = await _mcp_call(client, token, "purchase_get_plan", {"ref": plan_ref})
    assert detail_after["isError"] is True
    detail_after_payload = error_payload(detail_after)
    assert_no_internal_ids(detail_after_payload)
    assert detail_after_payload["code"] == "PLAN_NOT_FOUND"

    # 查询记录：按 query 唯一命中 → 详情 → 编辑记录（乐观锁冲突也有可行动信息）。
    records = await _mcp_call(
        client, token, "purchase_search_records", {"query": "MCP 测试保险丝"}
    )
    assert records["isError"] is False, records
    assert_no_internal_ids(records["structuredContent"])
    record_body = records["structuredContent"]
    assert record_body["total"] == 1
    record = record_body["items"][0]
    assert record["material_name"] == "MCP 测试保险丝"
    assert record["model_spec"] == "RT18-32"
    assert record["status"] == "已申购"
    assert "line_id" not in record
    assert record["ref"]
    assert record_body["suggested_next"][0]["tool"] == "purchase_get_record"
    assert record_body["suggested_next"][0]["arguments"]["ref"]

    record_detail = await _mcp_call(
        client, token, "purchase_get_record", {"ref": record_ref}
    )
    assert record_detail["isError"] is False, record_detail
    assert_no_internal_ids(record_detail["structuredContent"])
    assert record_detail["structuredContent"]["item"]["material_code"] == "MCP-CODE-001"
    assert "purchase_request_id" not in record_detail["structuredContent"]["item"]
    assert "line_id" not in record_detail["structuredContent"]["item"]

    # ref 绑定实体类型：把记录 ref 用于计划工具返回 REF_INVALID。
    wrong_kind = await _mcp_call(client, token, "purchase_get_plan", {"ref": record_ref})
    wrong_kind_payload = error_payload(wrong_kind)
    assert_no_internal_ids(wrong_kind_payload)
    assert wrong_kind_payload["code"] == "REF_INVALID"

    record_updated = await _mcp_call(
        client,
        token,
        "purchase_update_record",
        {"ref": record_ref, "version": record["version"], "status": "已采购"},
    )
    assert record_updated["isError"] is False, record_updated
    assert_no_internal_ids(record_updated["structuredContent"])
    assert record_updated["structuredContent"]["item"]["status"] == "已采购"
    assert record_updated["structuredContent"]["changed_fields"] == ["status"]

    record_conflict = await _mcp_call(
        client,
        token,
        "purchase_update_record",
        {"ref": record_ref, "version": record["version"], "status": "已入库"},
    )
    conflict_payload = error_payload(record_conflict)
    assert_no_internal_ids(conflict_payload)
    assert conflict_payload["code"] == "VERSION_CONFLICT"
    assert conflict_payload["details"]["ref"] == record_ref
    assert conflict_payload["suggested_next"][0]["tool"] == "purchase_get_record"
    assert conflict_payload["suggested_next"][0]["arguments"]["ref"] == record_ref

    # 已转入计划已删除，再次转入会被预检阻塞为不存在。
    again = await _mcp_call(
        client, token, "purchase_transfer_plans", {"refs": [plan_ref], "dry_run": True}
    )
    assert_no_internal_ids(again["structuredContent"])
    assert again["structuredContent"]["can_execute"] is False
    assert again["structuredContent"]["blocked"][0]["codes"] == ["PLAN_NOT_FOUND"]
    assert again["structuredContent"]["blocked"][0]["ref"] == plan_ref

    # 已转入计划立即删除，同名新计划只有一条时按 ref 直接返回详情。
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
    second_ref = second["structuredContent"]["item"]["ref"]
    unique = await _mcp_call(
        client,
        token,
        "purchase_get_plan",
        {"ref": second_ref},
    )
    assert unique["isError"] is False, unique
    assert unique["structuredContent"]["item"]["model_spec"] == "RT18-63"

    # 当前仍存在两条同名计划时，按名称模糊查询返回带 ref 的候选而不是猜测；用候选 ref 可定位。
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
    assert_no_internal_ids(ambiguous_payload)
    assert ambiguous_payload["code"] == "PLAN_AMBIGUOUS"
    candidates = ambiguous_payload["details"]["candidates"]
    assert len(candidates) == 2
    assert all(candidate["ref"] for candidate in candidates)
    assert ambiguous_payload["suggested_next"][0]["tool"] == "purchase_get_plan"
    target = next(candidate for candidate in candidates if candidate["model_spec"] == "RT18-63B")
    resolved = await _mcp_call(
        client,
        token,
        "purchase_get_plan",
        {"ref": target["ref"]},
    )
    assert resolved["isError"] is False, resolved
    assert resolved["structuredContent"]["item"]["model_spec"] == "RT18-63B"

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


def _png_data_url(color: str) -> str:
    buf = io.BytesIO()
    Image.new("RGB", (12, 10), color).save(buf, format="PNG")
    return "data:image/png;base64," + base64.b64encode(buf.getvalue()).decode()


async def test_mcp_ledger_partial_update_and_images(client: AsyncClient) -> None:
    token = await _issue_api_token(client, "admin")
    headers = await auth_headers(client, "admin")

    root = (
        await client.post("/api/v1/ledger/tags", headers=headers, json={"name": "MCP 配电柜"})
    ).json()
    child = (
        await client.post(
            "/api/v1/ledger/tags",
            headers=headers,
            json={"name": "MCP 低压柜", "parent_id": root["id"]},
        )
    ).json()
    old_tag = (
        await client.post("/api/v1/ledger/tags", headers=headers, json={"name": "MCP 旧分类"})
    ).json()
    root_path = f"MCP 配电柜 / MCP 低压柜"

    workbench = (
        await _mcp_call(client, token, "ledger_get_workbench", {})
    )["structuredContent"]
    assert_no_internal_ids(workbench)
    assert workbench["context"]["can_write"] is True

    tags = await _mcp_call(client, token, "ledger_search_tags", {"query": "MCP 低压"})
    assert tags["structuredContent"]["items"][0]["path"] == root_path

    created = await _mcp_call(
        client,
        token,
        "ledger_create_item",
        {
            "name": "MCP 台账测试电机",
            "model_spec": "YKK-355",
            "unit_name": "台",
            "usage": "测试用途",
            "quantity": 2,
            "subitem_no": "TG-MCP-1",
            "remark": "原始备注",
            "maker": "王工",
            "reviewer": "李工",
            "tag_paths": [root_path, "MCP 旧分类"],
        },
    )
    assert created["isError"] is False, created
    item = created["structuredContent"]["item"]
    assert_no_internal_ids(created["structuredContent"])
    assert item["tags"] == ["MCP 配电柜 / MCP 低压柜", "MCP 旧分类"]
    assert item["maker"] == "王工" and item["reviewer"] == "李工"
    ref, version = item["ref"], item["version"]

    # 只改数量：其他字段、标签、图片数量都保持原值
    updated = await _mcp_call(
        client, token, "ledger_update_item",
        {"ref": ref, "version": version, "fields": {"quantity": 7}},
    )
    assert updated["isError"] is False, updated
    item = updated["structuredContent"]["item"]
    assert item["quantity"] == 7
    assert item["name"] == "MCP 台账测试电机"
    assert item["usage"] == "测试用途"
    assert item["remark"] == "原始备注"
    assert item["maker"] == "王工" and item["reviewer"] == "李工"
    assert item["tags"] == ["MCP 配电柜 / MCP 低压柜", "MCP 旧分类"]
    assert updated["structuredContent"]["changed_fields"] == ["quantity"]

    # 显式清空备注与审核人，标签按路径增删；不传的字段继续保留
    version = item["version"]
    updated = await _mcp_call(
        client, token, "ledger_update_item",
        {
            "ref": ref,
            "version": version,
            "clear_fields": ["remark", "reviewer"],
            "add_tags": ["MCP 配电柜"],
            "remove_tags": ["MCP 旧分类"],
        },
    )
    assert updated["isError"] is False, updated
    item = updated["structuredContent"]["item"]
    assert item.get("remark") is None and item.get("reviewer") is None
    assert item["maker"] == "王工"
    assert item["subitem_no"] == "TG-MCP-1"
    assert item["tags"] == ["MCP 配电柜", "MCP 配电柜 / MCP 低压柜"]

    # 版本冲突不会写入
    conflict = await _mcp_call(
        client, token, "ledger_update_item",
        {"ref": ref, "version": version, "fields": {"quantity": 99}},
    )
    assert error_payload(conflict)["code"] == "VERSION_CONFLICT"

    # 图片：新增两张、排序、删除，其他字段不受影响
    version = item["version"]
    added1 = await _mcp_call(
        client, token, "ledger_add_item_image",
        {
            "ref": ref, "version": version, "filename": "first.png",
            "data_base64": _png_data_url("red"),
        },
    )
    assert added1["isError"] is False, added1
    item = added1["structuredContent"]["item"]
    assert len(item["images"]) == 1
    assert added1["structuredContent"]["image_ref"] == item["images"][0]["image_ref"]
    assert item["name"] == "MCP 台账测试电机" and item["maker"] == "王工"
    version = item["version"]
    added2 = await _mcp_call(
        client, token, "ledger_add_item_image",
        {
            "ref": ref, "version": version, "filename": "second.png",
            "data_base64": _png_data_url("blue"),
        },
    )
    assert added2["isError"] is False, added2
    item = added2["structuredContent"]["item"]
    assert [img["original_name"] for img in item["images"]] == ["first.png", "second.png"]
    refs = [img["image_ref"] for img in item["images"]]
    version = item["version"]
    reordered = await _mcp_call(
        client, token, "ledger_reorder_item_images",
        {"ref": ref, "version": version, "image_refs": [refs[1], refs[0]]},
    )
    assert reordered["isError"] is False, reordered
    item = reordered["structuredContent"]["item"]
    assert [img["original_name"] for img in item["images"]] == ["second.png", "first.png"]
    version = item["version"]
    removed = await _mcp_call(
        client, token, "ledger_remove_item_image",
        {"ref": ref, "version": version, "image_ref": item["images"][0]["image_ref"]},
    )
    assert removed["isError"] is False, removed
    item = removed["structuredContent"]["item"]
    assert [img["original_name"] for img in item["images"]] == ["first.png"]
    assert item["tags"] == ["MCP 配电柜", "MCP 配电柜 / MCP 低压柜"]
    assert item["quantity"] == 7 and item["maker"] == "王工"

    # 查询列表：按标签路径（含子标签）与关键字都能找到
    found = await _mcp_call(
        client, token, "ledger_search_items",
        {"query": "MCP 台账测试", "tag_paths": ["MCP 配电柜 / MCP 低压柜"]},
    )
    assert found["isError"] is False, found
    assert found["structuredContent"]["total"] == 1
    assert_no_internal_ids(found["structuredContent"])

    detail = await _mcp_call(client, token, "ledger_get_item", {"ref": ref})
    assert detail["structuredContent"]["item"]["images"][0]["original_name"] == "first.png"
    assert detail["structuredContent"]["item"]["tags"] == ["MCP 配电柜", "MCP 配电柜 / MCP 低压柜"]


async def test_mcp_ledger_permissions(client: AsyncClient) -> None:
    readonly_token = await _issue_api_token(client, "readonly")
    listed = await client.post(
        "/api/v1/mcp/",
        headers={**MCP_HEADERS, "X-API-Token": readonly_token},
        json=mcp_request("tools/list"),
    )
    names = {item["name"] for item in listed.json()["result"]["tools"]}
    assert "ledger_search_items" in names
    assert "ledger_update_item" not in names
    assert "ledger_add_item_image" not in names
    denied = await _mcp_call(
        client, readonly_token, "ledger_create_tag", {"name": "只读不能建标签"}
    )
    assert error_payload(denied)["code"] == "PERMISSION_DENIED"


async def test_mcp_ledger_hierarchy_and_node_scope(client: AsyncClient) -> None:
    token = await _issue_api_token(client, "admin")
    parent = await _mcp_call(
        client, token, "ledger_create_item",
        {
            "name": "MCP 层级配电柜",
            "model_spec": "MCP-CAB-01",
            "unit_name": "台",
            "usage": "层级测试",
        },
    )
    assert parent["isError"] is False, parent
    parent_item = parent["structuredContent"]["item"]
    assert parent_item["child_count"] == 0 and parent_item["children"] == []
    parent_ref, parent_version = parent_item["ref"], parent_item["version"]

    child = await _mcp_call(
        client, token, "ledger_create_item",
        {
            "name": "MCP 层级断路器",
            "model_spec": "MCP-BRK-01",
            "unit_name": "个",
            "usage": "层级测试元器件",
            "parent_ref": parent_ref,
        },
    )
    assert child["isError"] is False, child
    child_item = child["structuredContent"]["item"]
    assert child_item["parent"]["ref"]
    assert child_item["parent"]["name"] == "MCP 层级配电柜"
    child_ref, child_version = child_item["ref"], child_item["version"]

    # 默认只查叶子节点，父台账被隐藏；父台账型号可命中内部元器件
    leaf_search = await _mcp_call(
        client, token, "ledger_search_items", {"query": "MCP 层级"}
    )
    leaf_names = [item["name"] for item in leaf_search["structuredContent"]["items"]]
    assert leaf_names == ["MCP 层级断路器"]
    assert leaf_search["structuredContent"]["node_scope"] == "leaf"
    by_parent = await _mcp_call(
        client, token, "ledger_search_items", {"query": "MCP-CAB-01"}
    )
    assert [item["name"] for item in by_parent["structuredContent"]["items"]] == ["MCP 层级断路器"]

    parent_search = await _mcp_call(
        client, token, "ledger_search_items",
        {"query": "MCP 层级", "node_scope": "parent"},
    )
    assert [item["name"] for item in parent_search["structuredContent"]["items"]] == ["MCP 层级配电柜"]
    assert parent_search["structuredContent"]["items"][0]["child_count"] == 1

    parent_detail = await _mcp_call(client, token, "ledger_get_item", {"ref": parent_ref})
    child_view = parent_detail["structuredContent"]["item"]["children"][0]
    assert child_view["ref"] and child_view["name"] == "MCP 层级断路器"

    # 环校验
    cycle = await _mcp_call(
        client, token, "ledger_update_item",
        {"ref": parent_ref, "version": parent_version, "parent_ref": child_ref},
    )
    assert error_payload(cycle)["code"] == "LEDGER_PARENT_CYCLE"

    # 显式清空父台账
    cleared = await _mcp_call(
        client, token, "ledger_update_item",
        {"ref": child_ref, "version": child_version, "clear_fields": ["parent"]},
    )
    assert cleared["isError"] is False, cleared
    child_item = cleared["structuredContent"]["item"]
    assert child_item.get("parent") is None
    assert "parent" in cleared["structuredContent"]["changed_fields"]
    assert child_item["name"] == "MCP 层级断路器"
