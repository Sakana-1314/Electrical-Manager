from __future__ import annotations

import asyncio
import io
from datetime import date, datetime
from decimal import Decimal

import pytest
from httpx import AsyncClient
from PIL import Image
from sqlalchemy import select

from tests.conftest import (
    DEFAULT_ORGANIZATION_ID,
    DEFAULT_PROJECT_ID,
    GUEST_ORGANIZATION_ID,
    api_client,
    auth_headers,
    project_session,
)
from tests.go_upstream import StartWechat
from tests.go_upstream import go_wechat as _go_wechat_fixture
from tests.testkit.accounts import grant_permissions
from tests.testkit.database import system_session
from tests.testkit.enums import MiniProgramCodeEnv, WebhookEventType
from tests.testkit.models import HuaXingInventory, User, WebhookDelivery
from tests.testkit.security import create_mini_program_registration_token

go_wechat = _go_wechat_fixture  # 微信接口桩（pytest fixture）


@pytest.mark.asyncio
async def test_wechat_profile_registration_scan_and_outbound_flow(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        assert code == "temporary-login-code"
        return app_id or "wx-test-primary", "openid-for-scan-user"

    await go_wechat(exchange=fake_exchange_wechat_code)
    admin = await auth_headers(client, "admin")
    warehouse = await auth_headers(client, "warehouse")

    login = await client.post(
        "/api/v1/auth/wechat/login",
        json={"code": "temporary-login-code"},
    )
    assert login.status_code == 200, login.text
    assert login.json()["requires_profile"] is True
    assert login.json()["access_token"] is None
    assert login.json()["user"] is None
    registration_token = login.json()["registration_token"]
    assert registration_token
    organizations = await client.get(
        "/api/v1/organizations",
        headers={"Authorization": f"Bearer {registration_token}"},
    )
    assert organizations.status_code == 200, organizations.text
    assert {"检修维护部", "游客"} <= {item["name"] for item in organizations.json()}

    users_before_profile = await client.get(
        "/api/v1/users", params={"keyword": "扫码出库员"}, headers=admin
    )
    assert users_before_profile.status_code == 200
    assert users_before_profile.json()["total"] == 0

    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {registration_token}"},
        json={
            "display_name": "扫码出库员",
            "organization_id": DEFAULT_ORGANIZATION_ID,
        },
    )
    assert profile.status_code == 200, profile.text
    assert profile.json()["requires_profile"] is False
    assert profile.json()["registration_token"] is None
    created_user = profile.json()["user"]
    assert created_user["display_name"] == "扫码出库员"
    assert created_user["organization_id"] == DEFAULT_ORGANIZATION_ID
    assert created_user["organization_name"] == "检修维护部"
    # 新注册用户默认只读：出库是写操作，给该用户追加二级库读写权限位。
    async with project_session() as session:
        await grant_permissions(session, created_user["id"], ("warehouse:read", "warehouse:write"))
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}

    replayed_profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {registration_token}"},
        json={
            "display_name": "试图修改姓名",
            "organization_id": GUEST_ORGANIZATION_ID,
        },
    )
    assert replayed_profile.status_code == 200, replayed_profile.text
    assert replayed_profile.json()["user"]["id"] == created_user["id"]
    assert replayed_profile.json()["user"]["display_name"] == "扫码出库员"
    assert replayed_profile.json()["user"]["organization_id"] == DEFAULT_ORGANIZATION_ID

    material = await client.post(
        "/api/v1/warehouse/materials",
        headers=warehouse,
        json={
            "name": "扫码测试物资",
            "model_spec": "SCAN-001",
            "unit_name": "个",
            "image_ids": [],
        },
    )
    assert material.status_code == 201, material.text
    material_data = material.json()

    # 小程序码由微信接口桩生成；体验版环境来自服务端环境变量（APP_WECHAT_MINI_PROGRAM_CODE_ENV），AppID 取第一个已配置项。
    def fake_material_code(body: dict[str, object]) -> bytes:
        assert body["scene"] == str(material_data["uuid"]).replace("-", "")
        assert body["env_version"] == MiniProgramCodeEnv.TRIAL.value
        return b"mini-program-code"

    wechat_stub = await go_wechat(
        exchange=fake_exchange_wechat_code, material_code=fake_material_code
    )
    mini_program_code_entry_url = (
        f"/api/v1/warehouse/materials/{material_data['id']}/mini-program-code"
    )
    mini_program_code_url = (
        f"/api/v1/warehouse/materials/mini-program-codes/{material_data['uuid']}"
    )
    redirect = await client.get(mini_program_code_entry_url, headers=warehouse)
    missing_env = await client.get(mini_program_code_url, headers=warehouse)
    invalid_env = await client.get(
        mini_program_code_url,
        headers=warehouse,
        params={"env": "develop", "appid": "wx-test-secondary"},
    )
    assert redirect.status_code == 307
    assert redirect.headers["cache-control"] == "no-store"
    assert redirect.headers["location"] == (
        f"/api/v1/warehouse/materials/mini-program-codes/{material_data['uuid']}"
        "?env=trial&appid=wx-test-primary"
    )
    assert missing_env.status_code == 422
    assert invalid_env.status_code == 422

    material_code = await client.get(
        redirect.headers["location"],
        headers=warehouse,
    )
    assert material_code.status_code == 200, material_code.text
    assert material_code.headers["content-type"] == "image/png"
    assert material_code.headers["cache-control"] == (
        "public, max-age=31536000, s-maxage=31536000, immutable"
    )
    assert material_code.content == b"mini-program-code"
    assert [
        request.url.params["appid"]
        for request in wechat_stub.requests
        if request.url.path == "/cgi-bin/token"
    ] == ["wx-test-primary"]

    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=warehouse,
        json={
            "client_request_id": "mini-program-seed-inbound",
            "occurred_at": "2026-07-25T10:00:00+08:00",
            "source_type": "MANUAL",
            "business_reason": "扫码出库测试入库",
            "lines": [{"stock_material_id": material_data["id"], "quantity": "10"}],
        },
    )
    assert inbound.status_code == 201, inbound.text

    # 统一令牌：网页端令牌也能读小程序接口（按权限位）；小程序令牌访问管理端接口时按权限位拒绝，
    # 不再有「令牌类型不对」的 401。
    admin_on_mini = await client.get(
        f"/api/v1/warehouse/materials/by-uuid/{material_data['uuid']}", headers=admin
    )
    assert admin_on_mini.status_code == 200, admin_on_mini.text
    mini_on_management = await client.get("/api/v1/users", headers=mini_headers)
    assert mini_on_management.status_code == 403, mini_on_management.text
    assert mini_on_management.json()["code"] == "PERMISSION_DENIED"

    scanned = await client.get(
        f"/api/v1/warehouse/materials/by-uuid/{material_data['uuid']}", headers=mini_headers
    )
    assert scanned.status_code == 200, scanned.text
    scanned_body = scanned.json()
    assert scanned_body["id"] == material_data["id"]
    assert scanned_body["uuid"] == material_data["uuid"]
    assert scanned_body["name"] == "扫码测试物资"
    assert scanned_body["model_spec"] == "SCAN-001"
    assert scanned_body["unit_name"] == "个"
    assert scanned_body["current_qty"] == "10"
    assert scanned_body["stock_status"] == "normal"
    assert scanned_body["replenishment_policy"] is None
    assert scanned_body["remark"] is None
    assert scanned_body["images"] == []

    forged_source = await client.post(
        "/api/v1/warehouse/inventory/outbounds",
        headers=warehouse,
        json={
            "client_request_id": "forged-reversal-source",
            "occurred_at": "2026-07-25T10:30:00+08:00",
            "source_type": "REVERSAL",
            "business_reason": "冲销只能由冲销接口创建",
            "receiver_name": "管理端用户",
            "lines": [{"stock_material_id": material_data["id"], "quantity": "1"}],
        },
    )
    assert forged_source.status_code == 400
    assert forged_source.json()["code"] == "INVALID_SOURCE_TYPE"

    payload = {
        "client_request_id": "mini-program-outbound-001",
        "occurred_at": "2026-07-25T11:00:00+08:00",
        "source_type": "MINI_PROGRAM",
        "business_reason": "现场检修领用",
        "receiver_name": "扫码出库员",
        "subitem_no": "01-01",
        "lines": [{"stock_material_id": material_data["id"], "quantity": "2"}],
    }
    outbound = await client.post(
        "/api/v1/warehouse/inventory/outbounds", headers=mini_headers, json=payload
    )
    repeated = await client.post(
        "/api/v1/warehouse/inventory/outbounds", headers=mini_headers, json=payload
    )
    assert outbound.status_code == repeated.status_code == 201
    assert outbound.json()["id"] == repeated.json()["id"]
    assert outbound.json()["lines"][0]["after_qty"] == "8"
    assert outbound.json()["mini_program_user_name"] == "扫码出库员"
    assert outbound.json()["receiver_name"] == "扫码出库员"
    assert outbound.json()["receiver_unit"] is None

    operation = await client.get(
        f"/api/v1/warehouse/inventory/operations/{outbound.json()['id']}", headers=warehouse
    )
    assert operation.status_code == 200, operation.text
    assert operation.json()["source_type"] == "MINI_PROGRAM"
    assert operation.json()["mini_program_user_name"] == "扫码出库员"
    assert operation.json()["receiver_unit"] is None

    mini_program_operations = await client.get(
        "/api/v1/warehouse/inventory/operations",
        headers=warehouse,
        params={"source_type": "MINI_PROGRAM"},
    )
    manual_operations = await client.get(
        "/api/v1/warehouse/inventory/operations",
        headers=warehouse,
        params={"source_type": "MANUAL"},
    )
    assert mini_program_operations.status_code == manual_operations.status_code == 200
    assert outbound.json()["id"] in {
        item["id"] for item in mini_program_operations.json()["items"]
    }
    assert outbound.json()["id"] not in {
        item["id"] for item in manual_operations.json()["items"]
    }

    for index, reason in enumerate(["全员用途一", "全员用途二", "全员用途三", "全员用途四"]):
        system_outbound = await client.post(
            "/api/v1/warehouse/inventory/outbounds",
            headers=warehouse,
            json={
                "client_request_id": f"system-reason-{index}",
                "occurred_at": f"2026-07-25T{12 + index}:00:00+08:00",
                "source_type": "MANUAL",
                "business_reason": reason,
                "receiver_name": "系统用户",
                "lines": [{"stock_material_id": material_data["id"], "quantity": "1"}],
            },
        )
        assert system_outbound.status_code == 201, system_outbound.text

    reason_options = await client.get(
        "/api/v1/warehouse/inventory/outbound-reasons", headers=mini_headers
    )
    assert reason_options.status_code == 200, reason_options.text
    assert reason_options.json() == {
        "personal_reasons": [{"subitem_no": "01-01", "reason": "现场检修领用"}],
        "system_reasons": [
            {"subitem_no": None, "reason": "全员用途四"},
            {"subitem_no": None, "reason": "全员用途三"},
            {"subitem_no": None, "reason": "全员用途二"},
        ],
    }

    # 按姓名匹配查询出入库记录（此时用户仍是「扫码出库员」）
    operations = await client.get(
        "/api/v1/warehouse/inventory/operations",
        headers=mini_headers,
        params={"mine": True},
    )
    assert operations.status_code == 200, operations.text
    assert operations.json()["total"] >= 1
    assert all(
        item["mini_program_user_name"] == "扫码出库员"
        for item in operations.json()["items"]
    )
    assert outbound.json()["operation_no"] in {
        item["operation_no"] for item in operations.json()["items"]
    }

    rename = await client.patch(
        f"/api/v1/users/{created_user['id']}",
        headers=admin,
        json={
            "display_name": "管理员修改",
            "organization_id": GUEST_ORGANIZATION_ID,
            "version": created_user["version"],
        },
    )
    assert rename.status_code == 200, rename.text
    assert rename.json()["display_name"] == "管理员修改"
    assert rename.json()["organization_id"] == GUEST_ORGANIZATION_ID
    assert rename.json()["organization_name"] == "游客"

    replayed_after_rename = await client.post(
        "/api/v1/warehouse/inventory/outbounds", headers=mini_headers, json=payload
    )
    assert replayed_after_rename.status_code == 201, replayed_after_rename.text
    assert replayed_after_rename.json()["id"] == outbound.json()["id"]

    # 按流水号查询出库明细（分享结果页恢复数据）：统一流水列表按 operation_no 过滤
    by_no = await client.get(
        "/api/v1/warehouse/inventory/operations",
        headers=mini_headers,
        params={"operation_no": outbound.json()["operation_no"], "page": 1, "page_size": 20},
    )
    assert by_no.status_code == 200, by_no.text
    matched = next(
        item for item in by_no.json()["items"]
        if item["operation_no"] == outbound.json()["operation_no"]
    )
    assert matched["id"] == outbound.json()["id"]
    assert matched["lines"][0]["material_name"] == outbound.json()["lines"][0]["material_name"]
    assert matched["lines"][0]["quantity"] == outbound.json()["lines"][0]["quantity"]

    missing_no = await client.get(
        "/api/v1/warehouse/inventory/operations",
        headers=mini_headers,
        params={"operation_no": "NO-SUCH-OPERATION"},
    )
    assert missing_no.status_code == 200
    assert missing_no.json()["total"] == 0
    assert replayed_after_rename.json()["mini_program_user_name"] == "扫码出库员"

    repeated_login = await client.post(
        "/api/v1/auth/wechat/login",
        json={"code": "temporary-login-code"},
    )
    assert repeated_login.status_code == 200, repeated_login.text
    assert repeated_login.json()["requires_profile"] is False
    assert repeated_login.json()["registration_token"] is None
    assert repeated_login.json()["user"]["id"] == created_user["id"]
    assert repeated_login.json()["user"]["display_name"] == "管理员修改"

    deleted = await client.delete(
        f"/api/v1/users/{created_user['id']}",
        headers={**admin, "If-Match": str(rename.json()["version"])},
    )
    assert deleted.status_code == 204, deleted.text
    historical_operation = await client.get(
        f"/api/v1/warehouse/inventory/operations/{outbound.json()['id']}", headers=warehouse
    )
    assert historical_operation.status_code == 200
    assert historical_operation.json()["source_type"] == "MINI_PROGRAM"
    assert historical_operation.json()["mini_program_user_name"] == "扫码出库员"

    login_after_delete = await client.post(
        "/api/v1/auth/wechat/login",
        json={"code": "temporary-login-code"},
    )
    assert login_after_delete.status_code == 200
    assert login_after_delete.json()["requires_profile"] is True
    rebound = await client.post(
        "/api/v1/auth/registration",
        headers={
            "Authorization": f"Bearer {login_after_delete.json()['registration_token']}"
        },
        json={
            "display_name": "重新绑定姓名",
        },
    )
    assert rebound.status_code == 200, rebound.text
    assert rebound.json()["user"]["display_name"] == "重新绑定姓名"


@pytest.mark.asyncio
async def test_admin_can_merge_accounts_from_different_mini_programs(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"openid-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    admin = await auth_headers(client, "admin")
    warehouse = await auth_headers(client, "warehouse")

    async def register(app_id: str, code: str, display_name: str) -> dict[str, object]:
        login = await client.post(
            "/api/v1/auth/wechat/login",
            json={"code": code, "app_id": app_id},
        )
        assert login.status_code == 200, login.text
        profile = await client.post(
            "/api/v1/auth/registration",
            headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
            json={
                "display_name": display_name,
            },
        )
        assert profile.status_code == 200, profile.text
        return profile.json()

    primary = await register("wx-test-primary", "same-person-1", "同一人员")
    secondary = await register("wx-test-secondary", "same-person-2", "同一人员")
    target_user = primary["user"]
    source_user = secondary["user"]
    assert isinstance(target_user, dict)
    assert isinstance(source_user, dict)

    # 合并方向可任选：这里把 target 的姓名改掉再并回，验证目标资料以「被选定的目标」为准
    renamed_target = await client.patch(
        f"/api/v1/users/{target_user['id']}",
        headers=admin,
        json={"display_name": "同一人员（保留）", "version": target_user["version"]},
    )
    assert renamed_target.status_code == 200, renamed_target.text
    target_user = renamed_target.json()

    # 合并前的小程序出库是写操作：给来源账号追加二级库读写权限位（合并后按位或并集）。
    async with project_session() as session:
        await grant_permissions(session, source_user["id"], ("warehouse:read", "warehouse:write"))

    material = await client.post(
        "/api/v1/warehouse/materials",
        headers=warehouse,
        json={
            "name": "账号合并测试物资",
            "model_spec": "MERGE-001",
            "unit_name": "个",
            "image_ids": [],
        },
    )
    assert material.status_code == 201, material.text
    inbound = await client.post(
        "/api/v1/warehouse/inventory/inbounds",
        headers=warehouse,
        json={
            "client_request_id": "merge-account-seed",
            "occurred_at": "2026-07-29T09:00:00+08:00",
            "source_type": "MANUAL",
            "business_reason": "账号合并测试入库",
            "lines": [{"stock_material_id": material.json()["id"], "quantity": "2"}],
        },
    )
    assert inbound.status_code == 201, inbound.text
    outbound = await client.post(
        "/api/v1/warehouse/inventory/outbounds",
        headers={"Authorization": f"Bearer {secondary['access_token']}"},
        json={
            "client_request_id": "merge-account-outbound",
            "occurred_at": "2026-07-29T10:00:00+08:00",
            "source_type": "MINI_PROGRAM",
            "business_reason": "账号合并前出库",
            "receiver_name": "同一人员",
            "subitem_no": "合并测试",
            "lines": [{"stock_material_id": material.json()["id"], "quantity": "1"}],
        },
    )
    assert outbound.status_code == 201, outbound.text

    merged = await client.post(
        f"/api/v1/users/{target_user['id']}/merge",
        headers=admin,
        json={
            "source_user_id": source_user["id"],
            "source_version": source_user["version"],
            "target_version": target_user["version"],
        },
    )
    assert merged.status_code == 200, merged.text
    assert merged.json()["id"] == target_user["id"]

    users = await client.get("/api/v1/users", params={"keyword": "同一人员"}, headers=admin)
    assert users.status_code == 200
    assert users.json()["total"] == 1
    assert users.json()["items"][0]["id"] == target_user["id"]
    operation = await client.get(
        f"/api/v1/warehouse/inventory/operations/{outbound.json()['id']}",
        headers=warehouse,
    )
    assert operation.status_code == 200
    assert operation.json()["mini_program_user_name"] == "同一人员"

    # 多账号语义：来源用户的三方账号全部转移到目标用户，再次用来源微信登录仍落到目标用户。
    secondary_login = await client.post(
        "/api/v1/auth/wechat/login",
        json={"code": "same-person-2", "app_id": "wx-test-secondary"},
    )
    assert secondary_login.status_code == 200
    assert secondary_login.json()["requires_profile"] is False
    assert secondary_login.json()["user"]["id"] == target_user["id"]


@pytest.mark.asyncio
async def test_mini_program_inventory_search_filters_pagination_and_detail(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"inventory-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    warehouse = await auth_headers(client, "warehouse")
    login = await client.post(
        "/api/v1/auth/wechat/login",
        json={"code": "browser-user"},
    )
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={
            "display_name": "库存浏览员",
        },
    )
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}
    # 标准库存接口按 warehouse:read 门禁；默认注册用户只有精简位，这里补上标准库读权限。
    async with project_session() as session:
        await grant_permissions(
            session, profile.json()["user"]["id"], ("warehouse:read",)
        )

    source = io.BytesIO()
    Image.new("RGB", (32, 24), "blue").save(source, format="PNG")
    uploaded = await client.post(
        "/api/v1/files/images",
        headers=warehouse,
        files={"file": ("inventory.png", source.getvalue(), "image/png")},
    )
    assert uploaded.status_code == 201, uploaded.text
    file_id = uploaded.json()["id"]

    async def create_material(
        name: str,
        model_spec: str,
        *,
        name_id: str | None = None,
        alias: str | None = None,
        image_ids: list[str] | None = None,
    ) -> dict[str, object]:
        response = await client.post(
            "/api/v1/warehouse/materials",
            headers=warehouse,
            json={
                "name": name,
                "name_id": name_id,
                "alias": alias,
                "model_spec": model_spec,
                "unit_name": "个",
                "remark": f"{name}只读详情",
                "image_ids": image_ids or [],
            },
        )
        assert response.status_code == 201, response.text
        return response.json()

    no_stock = await create_material(
        "零库存接触器",
        "ZERO-1",
        name_id="Kontaktor stok kosong",
        image_ids=[file_id],
    )
    low_stock = await create_material("低库存继电器", "LOW-1")
    normal_stock = await create_material("库存充足电机", "NORMAL-1", alias="备用电机")

    for material, quantity in ((low_stock, "2"), (normal_stock, "8")):
        policy = await client.put(
            f"/api/v1/warehouse/materials/{material['id']}/replenishment-policy",
            headers=warehouse,
            json={"minimum_qty": "5", "enabled": True},
        )
        assert policy.status_code == 200, policy.text
        inbound = await client.post(
            "/api/v1/warehouse/inventory/inbounds",
            headers=warehouse,
            json={
                "client_request_id": f"inventory-browser-{material['id']}",
                "occurred_at": "2026-07-26T09:00:00+08:00",
                "source_type": "MANUAL",
                "business_reason": "库存浏览测试",
                "lines": [{"stock_material_id": material["id"], "quantity": quantity}],
            },
        )
        assert inbound.status_code == 201, inbound.text

    first_page = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers=mini_headers,
        params={"page": 1, "page_size": 2},
    )
    second_page = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers=mini_headers,
        params={"page": 2, "page_size": 2},
    )
    assert first_page.status_code == second_page.status_code == 200
    assert first_page.json()["total"] == 3
    assert len(first_page.json()["items"]) == 2
    assert len(second_page.json()["items"]) == 1
    # 统一库存读模型（网页端与小程序共用）：包含标准库存字段与首次入库时间
    assert set(first_page.json()["items"][0]) == {
        "stock_material_id",
        "uuid",
        "name_id",
        "name",
        "alias",
        "model_spec",
        "unit_name",
        "current_qty",
        "minimum_qty",
        "stock_status",
        "is_low_stock",
        "first_inbound_at",
        "updated_at",
    }
    # 首次入库时间取该物资最早一笔入库流水（列表卡左上角展示）；没有入库流水的物资为 null。
    # 按 uuid 建索引，避免展示名带别名后缀影响断言。
    items_by_uuid = {
        item["uuid"]: item
        for item in first_page.json()["items"] + second_page.json()["items"]
    }
    assert items_by_uuid[low_stock["uuid"]]["first_inbound_at"] == "2026-07-26T01:00:00Z"
    assert items_by_uuid[normal_stock["uuid"]]["first_inbound_at"] == "2026-07-26T01:00:00Z"
    assert items_by_uuid[no_stock["uuid"]]["first_inbound_at"] is None

    # 统一接口返回规范字段（name / name_id / alias），本地化展示由客户端按语言选择
    indonesian_inventory = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers={**mini_headers, "Accept-Language": "id-ID,id;q=0.9"},
        params={"keyword": "Kontaktor stok kosong"},
    )
    assert indonesian_inventory.status_code == 200
    assert [item["name_id"] for item in indonesian_inventory.json()["items"]] == [
        "Kontaktor stok kosong"
    ]
    assert [item["name"] for item in indonesian_inventory.json()["items"]] == ["零库存接触器"]

    fallback_inventory = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers={**mini_headers, "Accept-Language": "id-ID"},
        params={"keyword": "LOW-1"},
    )
    assert fallback_inventory.status_code == 200
    assert [item["name"] for item in fallback_inventory.json()["items"]] == ["低库存继电器"]

    alias_inventory = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers=mini_headers,
        params={"keyword": "备用电机"},
    )
    assert alias_inventory.status_code == 200
    assert [item["name"] for item in alias_inventory.json()["items"]] == ["库存充足电机"]
    assert [item["alias"] for item in alias_inventory.json()["items"]] == ["备用电机"]

    searched = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers=mini_headers,
        params={"keyword": "LOW-1"},
    )
    assert searched.status_code == 200
    assert [item["uuid"] for item in searched.json()["items"]] == [low_stock["uuid"]]

    empty_items = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers=mini_headers,
        params={"stock_status": "out_of_stock"},
    )
    low_items = await client.get(
        "/api/v1/warehouse/inventory/balances",
        headers=mini_headers,
        params={"stock_status": "low_stock"},
    )
    assert [item["uuid"] for item in empty_items.json()["items"]] == [no_stock["uuid"]]
    assert [item["uuid"] for item in low_items.json()["items"]] == [low_stock["uuid"]]

    detail = await client.get(
        f"/api/v1/warehouse/materials/by-uuid/{no_stock['uuid']}", headers=mini_headers
    )
    assert detail.status_code == 200, detail.text
    assert detail.json()["stock_status"] == "out_of_stock"
    assert detail.json()["remark"] == "零库存接触器只读详情"
    assert detail.json()["replenishment_policy"] is None
    assert detail.json()["name_id"] == "Kontaktor stok kosong"
    assert [image["id"] for image in detail.json()["images"]] == [file_id]

    indonesian_detail = await client.get(
        f"/api/v1/warehouse/materials/by-uuid/{no_stock['uuid']}",
        headers={**mini_headers, "Accept-Language": "in-ID"},
    )
    assert indonesian_detail.status_code == 200
    assert indonesian_detail.json()["name_id"] == "Kontaktor stok kosong"

    write_attempt = await client.post(
        "/api/v1/warehouse/inventory/balances",
        headers=mini_headers,
        json={"name": "不允许修改"},
    )
    assert write_attempt.status_code == 405


@pytest.mark.asyncio
async def test_mini_program_purchase_plans_only_show_normal_items_with_images_and_next(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"purchase-plan-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    purchase_headers = await auth_headers(client, "purchase")
    login = await client.post("/api/v1/auth/wechat/login", json={"code": "viewer"})
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={
            "display_name": "申购计划查看人",
        },
    )
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}

    source = io.BytesIO()
    Image.new("RGB", (32, 24), "green").save(source, format="PNG")
    uploaded = await client.post(
        "/api/v1/files/images",
        headers=purchase_headers,
        files={"file": ("purchase-plan.png", source.getvalue(), "image/png")},
    )
    file_id = uploaded.json()["id"]

    async def create_plan(name: str, image_ids: list[str] | None = None) -> dict[str, object]:
        response = await client.post(
            "/api/v1/procurement/plans",
            headers=purchase_headers,
            json={
                "plan_date": "2026-08-04",
                "category": "备品备件",
                "name": name,
                "model_spec": f"MODEL-{name}",
                "unit_name": "个",
                "actual_demand_person": "张三",
                "purchase_responsible": "李工",
                "planned_qty": "3",
                "usage": "检修备用",
                "subitem_no": "01-01",
                "remark": "小程序查看测试",
                "image_ids": image_ids or [],
            },
        )
        assert response.status_code == 201, response.text
        return response.json()

    older = await create_plan("正常计划一")
    hidden = await create_plan("暂不申购计划")
    newest = await create_plan("正常计划二", [file_id])
    deferred = await client.patch(
        "/api/v1/procurement/plans/batch",
        headers=purchase_headers,
        json={
            "materials": [{"id": hidden["id"], "version": hidden["version"]}],
            "status": "暂不申购",
        },
    )
    assert deferred.status_code == 200, deferred.text

    plans = await client.get("/api/v1/procurement/plans", headers=mini_headers)
    assert plans.status_code == 200, plans.text
    assert [item["id"] for item in plans.json()["items"]] == [newest["id"], older["id"]]

    detail = await client.get(
        f"/api/v1/procurement/plans/{newest['id']}", headers=mini_headers
    )
    assert detail.status_code == 200, detail.text
    assert [image["id"] for image in detail.json()["images"]] == [file_id]
    assert detail.json()["id"] == newest["id"]

    # 详情端点与管理端统一：按 id 可读任意状态的计划（列表默认仍只展示正常计划）
    hidden_detail = await client.get(
        f"/api/v1/procurement/plans/{hidden['id']}", headers=mini_headers
    )
    assert hidden_detail.status_code == 200, hidden_detail.text
    assert hidden_detail.json()["status"] == "暂不申购"


@pytest.mark.asyncio
async def test_mini_program_purchase_plans_exclude_converted_plans(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"purchase-plan-moved-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    purchase_headers = await auth_headers(client, "purchase")
    login = await client.post("/api/v1/auth/wechat/login", json={"code": "viewer"})
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={
            "display_name": "申购计划查看人",
        },
    )
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}

    async def create_plan(name: str, code: str) -> dict[str, object]:
        response = await client.post(
            "/api/v1/procurement/plans",
            headers=purchase_headers,
            json={
                "plan_date": "2026-08-04",
                "material_code": code,
                "category": "备品备件",
                "name": name,
                "model_spec": f"MODEL-{name}",
                "unit_name": "个",
                "actual_demand_person": "张三",
                "purchase_responsible": "李工",
                "planned_qty": "3",
                "usage": "检修备用",
                "subitem_no": "01-01",
                "remark": "小程序转记录测试",
                "image_ids": [],
            },
        )
        assert response.status_code == 201, response.text
        return response.json()

    moved_plan = await create_plan("已转记录计划", "DQ-MOVED-001")
    kept_plan = await create_plan("未转记录计划", "DQ-MOVED-002")

    moved = await client.post(
        f"/api/v1/procurement/plans/{moved_plan['id']}/move-to-record",
        headers=purchase_headers,
        json={
            "purchase_order_no": "SG-2026-008",
            "trace_no": "ZS-2026-008",
            "contract_no": "HT-2026-008",
            "vessel_no": "VESSEL-08",
            "consolidation_date": "2026-08-03",
            "consolidation_port": "上海港",
            "sailing_date": "2026-08-04",
            "purchase_date": "2026-08-02",
            "salesperson": "赵经理",
            "status": "已申购",
            "record_remark": "供应商信息待补充",
        },
    )
    assert moved.status_code == 200, moved.text

    plans = await client.get("/api/v1/procurement/plans", headers=mini_headers)
    assert plans.status_code == 200, plans.text
    assert [item["id"] for item in plans.json()["items"]] == [kept_plan["id"]]

    moved_detail = await client.get(
        f"/api/v1/procurement/plans/{moved_plan['id']}", headers=mini_headers
    )
    assert moved_detail.status_code == 400

    kept_detail = await client.get(
        f"/api/v1/procurement/plans/{kept_plan['id']}", headers=mini_headers
    )
    assert kept_detail.status_code == 200, kept_detail.text


@pytest.mark.asyncio
async def test_mini_program_purchase_records_search_status_and_pagination(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"purchase-record-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    purchase_headers = await auth_headers(client, "purchase")
    login = await client.post("/api/v1/auth/wechat/login", json={"code": "viewer"})
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={
            "display_name": "申购记录查看人",
        },
    )
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}

    source = io.BytesIO()
    Image.new("RGB", (32, 24), "blue").save(source, format="PNG")
    uploaded = await client.post(
        "/api/v1/files/images",
        headers=purchase_headers,
        files={"file": ("purchase-record.png", source.getvalue(), "image/png")},
    )
    assert uploaded.status_code == 201, uploaded.text
    file_id = uploaded.json()["id"]

    async def create_plan(
        name: str, code: str, image_ids: list[str] | None = None
    ) -> dict[str, object]:
        response = await client.post(
            "/api/v1/procurement/plans",
            headers=purchase_headers,
            json={
                "plan_date": "2026-08-04",
                "material_code": code,
                "category": "备品备件",
                "name": name,
                "model_spec": f"MODEL-{name}",
                "unit_name": "个",
                "actual_demand_person": "张三",
                "purchase_responsible": "李工",
                "planned_qty": "3",
                "usage": "检修备用",
                "subitem_no": "01-01",
                "remark": "申购记录测试",
                "image_ids": image_ids or [],
            },
        )
        assert response.status_code == 201, response.text
        return response.json()

    async def move(
        plan: dict[str, object],
        purchase_order_no: str,
        trace_no: str,
        status: str,
    ) -> dict[str, object]:
        response = await client.post(
            f"/api/v1/procurement/plans/{plan['id']}/move-to-record",
            headers=purchase_headers,
            json={
                "purchase_order_no": purchase_order_no,
                "trace_no": trace_no,
                "purchase_date": "2026-08-02",
                "salesperson": "赵经理",
                "status": status,
                "record_remark": "申购记录测试",
            },
        )
        assert response.status_code == 200, response.text
        return response.json()

    plan_a = await create_plan("记录电机A", "DQ-REC-A")
    plan_b = await create_plan("记录电机B", "DQ-REC-B", image_ids=[file_id])
    record_a = await move(plan_a, "SG-2026-100", "ZS-2026-100", "已申购")
    record_b = await move(plan_b, "SG-2026-200", "ZS-2026-200", "已采购")

    # 列表 + 倒序 + 序列化（数量为字符串、日期为日期串）
    records = await client.get("/api/v1/procurement/records", headers=mini_headers)
    assert records.status_code == 200, records.text
    body = records.json()
    assert body["total"] == 2
    assert [item["line_id"] for item in body["items"]] == [
        record_b["line_id"],
        record_a["line_id"],
    ]
    item = body["items"][0]
    # 与网页端共用同一份申购记录读模型（含历史备注、版本等完整字段）
    assert set(item.keys()) == {
        "line_id",
        "project_id",
        "purchase_request_id",
        "material_name",
        "model_spec",
        "purchase_order_no",
        "trace_no",
        "status",
        "unit_name",
        "purchase_qty",
        "plan_date",
        "subitem_no",
        "material_code",
        "category",
        "demand_department",
        "actual_demand_person",
        "purchase_responsible",
        "usage",
        "plan_remark",
        "record_remark",
        "purchase_date",
        "salesperson",
        # 采购 / 发运信息（同步脚本回写，小程序详情页展示）
        "contract_no",
        "vessel_no",
        "consolidation_date",
        "consolidation_port",
        "sailing_date",
        "contract_sign_date",
        "unit_price",
        "images",
        "created_at",
        "updated_at",
        "version",
    }
    assert item["purchase_qty"] == "3"
    assert item["plan_date"] == "2026-08-04"
    assert item["subitem_no"] == "01-01"
    # 详情弹窗所需字段：提报员工 / 实际需求人 / 图片 等快照与单据信息
    assert item["actual_demand_person"] == "张三"
    assert item["purchase_responsible"] == "李工"
    assert item["material_code"] == "DQ-REC-B"
    assert item["category"] == "备品备件"
    assert item["demand_department"] == "HXNI 检修维护部"
    assert item["usage"] == "检修备用"
    assert item["record_remark"] == "申购记录测试"
    assert item["purchase_date"] == "2026-08-02"
    assert item["salesperson"] == "赵经理"
    assert len(item["images"]) == 1
    assert item["images"][0]["id"] == file_id
    assert item["images"][0]["original_name"] == "purchase-record.png"
    assert item["images"][0]["width"] == 32
    assert item["images"][0]["height"] == 24
    # 无图片记录返回空列表
    no_image = body["items"][1]
    assert no_image["images"] == []

    # 详情接口：按 line_id 返回完整记录（对齐申购计划详情页）
    detail = await client.get(
        f"/api/v1/procurement/records/{record_b['line_id']}",
        headers=mini_headers,
    )
    assert detail.status_code == 200, detail.text
    detail_body = detail.json()
    assert detail_body["line_id"] == record_b["line_id"]
    assert detail_body["material_name"] == "记录电机B"
    assert detail_body["actual_demand_person"] == "张三"
    assert detail_body["purchase_responsible"] == "李工"
    assert detail_body["salesperson"] == "赵经理"
    assert detail_body["purchase_date"] == "2026-08-02"
    assert detail_body["record_remark"] == "申购记录测试"
    assert len(detail_body["images"]) == 1
    assert detail_body["images"][0]["id"] == file_id

    # 采购 / 发运字段（同步脚本回写）在小程序详情里原样下发
    synced = await client.post(
        "/api/v1/procurement/record-sync/trace/ZS-2026-100",
        headers=purchase_headers,
        json={
            "contract_no": "HT-MINI-1",
            "vessel_no": "MV-MINI",
            "consolidation_date": "2026-08-20",
            "consolidation_port": "Morowali",
            "sailing_date": "2026-08-25",
            "contract_sign_date": "2026-08-18",
            "unit_price": "46.55",
        },
    )
    assert synced.status_code == 200, synced.text
    synced_detail = await client.get(
        f"/api/v1/procurement/records/{record_a['line_id']}",
        headers=mini_headers,
    )
    assert synced_detail.status_code == 200, synced_detail.text
    synced_body = synced_detail.json()
    assert synced_body["contract_no"] == "HT-MINI-1"
    assert synced_body["vessel_no"] == "MV-MINI"
    assert synced_body["consolidation_date"] == "2026-08-20"
    assert synced_body["consolidation_port"] == "Morowali"
    assert synced_body["sailing_date"] == "2026-08-25"
    assert synced_body["contract_sign_date"] == "2026-08-18"
    assert synced_body["unit_price"] == "46.55"

    # 不存在的 line_id → 400 + code=NOT_FOUND（本项目禁用 404）
    missing = await client.get(
        "/api/v1/procurement/records/999999999",
        headers=mini_headers,
    )
    assert missing.status_code == 400, missing.text
    assert missing.json()["code"] == "NOT_FOUND"

    # keyword 分别命中名称/型号/追溯号/申购单号
    by_name = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"keyword": "记录电机A"},
    )
    assert [i["line_id"] for i in by_name.json()["items"]] == [record_a["line_id"]]
    by_spec = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"keyword": "MODEL-记录电机B"},
    )
    assert [i["line_id"] for i in by_spec.json()["items"]] == [record_b["line_id"]]
    by_trace = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"keyword": "ZS-2026-200"},
    )
    assert [i["line_id"] for i in by_trace.json()["items"]] == [record_b["line_id"]]
    by_po = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"keyword": "SG-2026-100"},
    )
    assert [i["line_id"] for i in by_po.json()["items"]] == [record_a["line_id"]]

    # | OR 命中两条
    by_or = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"keyword": "ZS-2026-100|SG-2026-200"},
    )
    assert by_or.json()["total"] == 2

    # status 筛选
    by_status = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"status": "已采购"},
    )
    assert [i["line_id"] for i in by_status.json()["items"]] == [record_b["line_id"]]
    none_status = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"status": "已入库"},
    )
    assert none_status.json()["total"] == 0
    assert none_status.json()["items"] == []

    # subitem_no 筛选
    by_subitem = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"subitem_no": "01-01"},
    )
    assert by_subitem.json()["total"] == 2
    none_subitem = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"subitem_no": "99-99"},
    )
    assert none_subitem.json()["total"] == 0
    assert none_subitem.json()["items"] == []

    # filter-options 返回子项号
    filter_options = await client.get(
        "/api/v1/procurement/records/filter-options",
        headers=mini_headers,
    )
    assert filter_options.status_code == 200, filter_options.text
    assert filter_options.json()["subitem_nos"] == ["01-01"]

    # 分页
    page1 = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"page": 1, "page_size": 1},
    )
    assert [i["line_id"] for i in page1.json()["items"]] == [record_b["line_id"]]
    page2 = await client.get(
        "/api/v1/procurement/records",
        headers=mini_headers,
        params={"page": 2, "page_size": 1},
    )
    assert [i["line_id"] for i in page2.json()["items"]] == [record_a["line_id"]]

    # filter-options
    options = await client.get(
        "/api/v1/procurement/records/filter-options", headers=mini_headers
    )
    assert options.status_code == 200, options.text
    assert "已申购" in options.json()["statuses"]
    assert "已采购" in options.json()["statuses"]

    # 统一令牌：网页端 purchase 用户可以直接读小程序申购记录接口
    allowed = await client.get(
        "/api/v1/procurement/records", headers=purchase_headers
    )
    assert allowed.status_code == 200, allowed.text


@pytest.mark.asyncio
async def test_mini_program_material_codes_search_and_pagination(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    from tests.integration.test_material_code_library import build_workbook

    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"material-code-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    purchase_headers = await auth_headers(client, "purchase")
    login = await client.post("/api/v1/auth/wechat/login", json={"code": "viewer"})
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={
            "display_name": "编码查看人",
        },
    )
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}

    imported = await client.post(
        "/api/v1/procurement/material-codes/import",
        headers=purchase_headers,
        files={
            "file": (
                "codes.xlsx",
                build_workbook(
                    [
                        ["生效", "DQ-0001", "交流接触器", "个", "CJX2-2510", "忽略"],
                        ["生效", "DQ-0002", "控制电缆", "米", "KVV 4×1.5", "忽略"],
                    ]
                ),
                "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
            )
        },
    )
    assert imported.status_code == 202, imported.text
    for _ in range(200):
        job_response = await client.get(
            f"/api/v1/procurement/material-codes/import-jobs/{imported.json()['id']}",
            headers=purchase_headers,
        )
        assert job_response.status_code == 200, job_response.text
        if job_response.json()["status"] in ("SUCCEEDED", "FAILED"):
            break
        await asyncio.sleep(0.05)
    assert job_response.json()["status"] == "SUCCEEDED", job_response.text

    all_codes = await client.get("/api/v1/procurement/material-codes", headers=mini_headers)
    assert all_codes.status_code == 200, all_codes.text
    assert all_codes.json()["total"] == 2

    by_code = await client.get(
        "/api/v1/procurement/material-codes",
        headers=mini_headers,
        params={"keyword": "DQ-0001"},
    )
    assert [item["material_code"] for item in by_code.json()["items"]] == ["DQ-0001"]
    by_name = await client.get(
        "/api/v1/procurement/material-codes",
        headers=mini_headers,
        params={"keyword": "接触器"},
    )
    assert [item["material_code"] for item in by_name.json()["items"]] == ["DQ-0001"]
    by_spec = await client.get(
        "/api/v1/procurement/material-codes",
        headers=mini_headers,
        params={"keyword": "KVV"},
    )
    assert [item["material_code"] for item in by_spec.json()["items"]] == ["DQ-0002"]

    page1 = await client.get(
        "/api/v1/procurement/material-codes",
        headers=mini_headers,
        params={"page": 1, "page_size": 1},
    )
    assert len(page1.json()["items"]) == 1

    allowed = await client.get("/api/v1/procurement/material-codes", headers=purchase_headers)
    assert allowed.status_code == 200, allowed.text


@pytest.mark.asyncio
async def test_mini_program_huaxing_inventory_search_and_pagination(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"huaxing-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    async with project_session() as session:
        session.add_all(
            [
                HuaXingInventory(
                    first_inbound_date=date(2022, 10, 28),
                    warehouse="P05综合仓",
                    material_code="L012-05048",
                    name="内丝三通",
                    model_spec="DN15",
                    quantity=Decimal("25"),
                    unit_name="个",
                    purchaser="吴冰",
                    purchase_department="生产调度中心",
                    subitem_no_name="201-冶炼主厂房",
                ),
                HuaXingInventory(
                    first_inbound_date=date(2025, 11, 16),
                    warehouse="P06综合仓",
                    material_code="W004-00003",
                    name="稀释剂",
                    model_spec="20L",
                    quantity=Decimal("3"),
                    unit_name="桶",
                    purchaser="夏军",
                    purchase_department="HXNI冶炼厂",
                    subitem_no_name="201-冶炼主厂房 Smelting Plant",
                ),
            ]
        )
        await session.commit()

    login = await client.post("/api/v1/auth/wechat/login", json={"code": "viewer"})
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={"display_name": "库存查看人"},
    )
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}

    all_items = await client.get("/api/v1/warehouse/huaxing-inventory", headers=mini_headers)
    assert all_items.status_code == 200, all_items.text
    assert all_items.json()["total"] == 2

    by_name = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=mini_headers,
        params={"keyword": "内丝三通"},
    )
    assert by_name.json()["total"] == 1
    item = by_name.json()["items"][0]
    assert item["material_code"] == "L012-05048"
    assert item["warehouse"] == "P05综合仓"
    assert item["quantity"] == "25"
    assert item["first_inbound_date"] == "2022-10-28"

    by_code = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=mini_headers,
        params={"keyword": "W004"},
    )
    assert by_code.json()["total"] == 1
    assert by_code.json()["items"][0]["material_code"] == "W004-00003"

    page1 = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=mini_headers,
        params={"page": 1, "page_size": 1},
    )
    assert len(page1.json()["items"]) == 1

    denied = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=await auth_headers(client, "purchase"),
    )
    assert denied.status_code == 403, denied.text


@pytest.mark.asyncio
async def test_advanced_setting_can_close_new_mini_program_bindings(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"openid-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)
    admin = await auth_headers(client, "admin")

    existing_login = await client.post(
        "/api/v1/auth/wechat/login", json={"code": "existing"}
    )
    existing_profile = await client.post(
        "/api/v1/auth/registration",
        headers={
            "Authorization": f"Bearer {existing_login.json()['registration_token']}"
        },
        json={
            "display_name": "已绑定用户",
        },
    )
    assert existing_profile.status_code == 200, existing_profile.text

    pending_login = await client.post(
        "/api/v1/auth/wechat/login", json={"code": "pending"}
    )
    pending_token = pending_login.json()["registration_token"]

    current = await client.get(
        "/api/v1/system/settings/advanced", headers=admin
    )
    settings = await client.put(
        "/api/v1/system/settings/advanced",
        headers=admin,
        json={
            "mini_program_registration_enabled": False,
            "version": current.json()["version"],
        },
    )
    assert settings.status_code == 200, settings.text

    existing_again = await client.post(
        "/api/v1/auth/wechat/login", json={"code": "existing"}
    )
    assert existing_again.status_code == 200
    assert existing_again.json()["requires_profile"] is False

    new_login = await client.post(
        "/api/v1/auth/wechat/login", json={"code": "new"}
    )
    assert new_login.status_code == 403
    assert new_login.json()["code"] == "MINI_PROGRAM_REGISTRATION_DISABLED"

    stale_registration = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {pending_token}"},
        json={
            "display_name": "未完成绑定用户",
        },
    )
    assert stale_registration.status_code == 403
    assert stale_registration.json()["code"] == "MINI_PROGRAM_REGISTRATION_DISABLED"


@pytest.mark.asyncio
async def test_new_mini_program_user_gets_default_permissions(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    """新用户注册后能做什么由默认权限位决定（没有账号状态开关）。"""

    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"status-{code}"

    await go_wechat(exchange=fake_exchange_wechat_code)

    login = await client.post("/api/v1/auth/wechat/login", json={"code": "status"})
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={"display_name": "默认启用用户"},
    )
    assert profile.status_code == 200, profile.text
    user = profile.json()["user"]
    # 默认权限来自高级设置（测试库种子 = 精简二级库 / 申购 / 华星只读）
    assert user["permissions"] == ["lite:read", "purchase:read", "huaxing:read"]
    # 未指定所属组织时落组织架构的默认组织
    assert user["organization_id"] == GUEST_ORGANIZATION_ID
    assert user["organization_name"] == "游客"


@pytest.mark.asyncio
async def test_user_management_requires_super_admin(client: AsyncClient) -> None:
    warehouse = await auth_headers(client, "warehouse")
    response = await client.get("/api/v1/users", headers=warehouse)
    assert response.status_code == 403
    deleted = await client.delete(
        "/api/v1/users/1", headers={**warehouse, "If-Match": "1"}
    )
    assert deleted.status_code == 403
    merged = await client.post(
        "/api/v1/users/1/merge",
        headers=warehouse,
        json={"source_user_id": 2, "source_version": 1, "target_version": 1},
    )
    assert merged.status_code == 403


@pytest.mark.asyncio
async def test_last_used_at_tracks_mini_program_sign_in(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    """最近使用时间：建档即记录，之后每次登录刷新，且刷新不自增 version。

    version 保持不变是关键约定：用户每次打开小程序都会刷新该字段，若递增，
    管理端的 PATCH / DELETE / merge 会因乐观锁版本频繁过期而报 409。
    """

    async def fake_exchange_wechat_code(
        code: str, app_id: str | None = None
    ) -> tuple[str, str]:
        assert code == "last-used-code"
        return app_id or "wx-test-primary", "openid-last-used"

    await go_wechat(exchange=fake_exchange_wechat_code)
    admin = await auth_headers(client, "admin")

    login = await client.post(
        "/api/v1/auth/wechat/login", json={"code": "last-used-code"}
    )
    assert login.status_code == 200, login.text
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={
            "display_name": "活跃度用户",
        },
    )
    assert profile.status_code == 200, profile.text
    created = profile.json()["user"]
    # 建档就是一次登录：首条记录即带最近使用时间。
    assert created["last_used_at"] is not None
    assert created["version"] == 1

    # 制造「很久没登录」：把最近使用时间改写到 2020 年，再由登录刷新。
    async with project_session() as session:
        row = await session.get(User, created["id"])
        assert row is not None
        row.last_used_at = datetime(2020, 1, 1)
        await session.commit()

    relogin = await client.post(
        "/api/v1/auth/wechat/login", json={"code": "last-used-code"}
    )
    assert relogin.status_code == 200, relogin.text
    refreshed = relogin.json()["user"]
    assert refreshed["last_used_at"] is not None
    assert datetime.fromisoformat(refreshed["last_used_at"]).year > 2020
    assert refreshed["version"] == created["version"]

    users = await client.get(
        "/api/v1/users", params={"keyword": "活跃度用户"}, headers=admin
    )
    assert users.status_code == 200, users.text
    assert users.json()["total"] == 1
    listed = users.json()["items"][0]
    assert listed["id"] == created["id"]
    assert listed["last_used_at"] == refreshed["last_used_at"]


@pytest.mark.asyncio
async def test_wechat_registration_without_project_parameter_falls_back_to_default_project(
    client: AsyncClient,
) -> None:
    """小程序新用户绑定（统一 `/auth/registration`）不带 `?project_id=` 时正常完成，不能 500。

    线上首次绑定就是这种请求：小程序要先拿到项目列表才会缓存项目 id，绑定发生在缓存之前，
    因此 `/auth/registration` 不带项目参数。事件载荷不依赖项目上下文，
    否则新用户绑定会以 500（“服务器异常”）失败。
    """
    admin = await auth_headers(client, "admin")
    configured = await client.post(
        "/__test__/webhook/settings",
        json={
            "platform": "FEISHU",
            "enabled": True,
            "webhook_url": "https://open.feishu.cn/open-apis/bot/v2/hook/bind-without-header",
            "secret": "feishu-secret",
            "subscribed_events": ["mini_program.user.bound"],
        },
    )
    assert configured.status_code == 200, configured.text

    registration_token = create_mini_program_registration_token(
        "wx-test-primary", "openid-without-project-header"
    )
    # 独立客户端：不带 conftest 默认项目，复刻小程序首次绑定的真实请求。
    async with api_client() as anonymous:
        profile = await anonymous.post(
            "/api/v1/auth/registration",
            headers={
                "Authorization": f"Bearer {registration_token}",
                "Idempotency-Key": "reg-without-project-1",
            },
            json={
                "display_name": "不带项目头的新用户",
            },
        )
    assert profile.status_code == 200, profile.text
    assert profile.json()["user"]["display_name"] == "不带项目头的新用户"
    assert profile.json()["access_token"]

    # 查询参数里的项目已不存在（客户端缓存了被删项目的 id）时同样落默认项目，而不是 500。
    stale_token = create_mini_program_registration_token(
        "wx-test-primary", "openid-with-stale-project-header"
    )
    async with api_client() as anonymous:
        stale = await anonymous.post(
            "/api/v1/auth/registration",
            headers={
                "Authorization": f"Bearer {stale_token}",
                "Idempotency-Key": "reg-stale-project-1",
            },
            params={"project_id": 999999},
            json={
                "display_name": "项目参数已失效的新用户",
            },
        )
    assert stale.status_code == 200, stale.text

    dispatched = await client.post("/api/v1/__test__/events/dispatch")
    assert dispatched.status_code == 200, dispatched.text

    async with system_session() as session:
        deliveries = list(
            (
                await session.scalars(
                    select(WebhookDelivery)
                    .where(
                        WebhookDelivery.event_type == WebhookEventType.MINI_PROGRAM_USER_BOUND
                    )
                    .order_by(WebhookDelivery.id)
                )
            ).all()
        )
    assert len(deliveries) == 2
    for delivery in deliveries:
        # 用户绑定是全局事件：不再兜底默认项目。
        assert "project_id" not in delivery.payload["data"]
        assert "project_name" not in delivery.payload["data"]


@pytest.mark.asyncio
async def test_wechat_login_and_registration_issue_unified_tokens(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    """微信登录 / 注册签发与密码登录相同的 access + refresh 令牌对，refresh 可继续续期。"""

    async def fake_exchange(code: str, app_id: str | None = None) -> tuple[str, str]:
        return app_id or "wx-test-primary", "openid-unified-tokens"

    await go_wechat(exchange=fake_exchange)
    pending = await client.post(
        "/api/v1/auth/wechat/login",
        json={"code": "unified-code"},
    )
    assert pending.status_code == 200, pending.text
    assert pending.json()["requires_profile"] is True

    registered = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {pending.json()['registration_token']}"},
        json={"display_name": "统一令牌用户"},
    )
    assert registered.status_code == 200, registered.text
    session = registered.json()
    assert session["token_type"] == "Bearer"
    assert session["access_token"] and session["refresh_token"]
    assert session["requires_profile"] is False
    assert session["user"]["display_name"] == "统一令牌用户"

    refreshed = await client.post(
        "/api/v1/auth/refresh", json={"refresh_token": session["refresh_token"]}
    )
    assert refreshed.status_code == 200, refreshed.text
    assert refreshed.json()["token_type"] == "Bearer"
    assert refreshed.json()["access_token"] != session["access_token"]
    assert refreshed.json()["refresh_token"] != session["refresh_token"]

    relogin = await client.post(
        "/api/v1/auth/wechat/login", json={"code": "unified-code"}
    )
    assert relogin.status_code == 200, relogin.text
    assert relogin.json()["requires_profile"] is False
    assert relogin.json()["access_token"] and relogin.json()["refresh_token"]
    assert relogin.json()["user"]["id"] == session["user"]["id"]
