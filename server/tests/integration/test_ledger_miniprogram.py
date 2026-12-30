"""小程序台账查看接口集成测试：列表搜索分页、详情字段、项目隔离与权限。

台账数据完全由管理端接口写入（小程序只读）；网页端与小程序端共用同一枚访问令牌。
"""

from __future__ import annotations

from httpx import AsyncClient

from tests.conftest import SECOND_PROJECT_ID, auth_headers, project_session
from tests.testkit.accounts import create_mini_program_user, grant_permissions
from tests.testkit.security import (
    create_access_token,
    create_mini_program_access_token,
)


async def mini_headers(display_name: str = "台账查看员") -> dict[str, str]:
    """直接造一个已启用的小程序用户（默认「只读用户」角色）并签发令牌。"""
    async with project_session() as session:
        user_id = await create_mini_program_user(
            session, display_name, permissions=("ledger:read",)
        )
    return {"Authorization": f"Bearer {create_mini_program_access_token(user_id)}"}


async def create_ledger_tag(
    client: AsyncClient, admin: dict[str, str], name: str, parent_id: int | None = None
) -> dict:
    payload: dict[str, object] = {"name": name}
    if parent_id is not None:
        payload["parent_id"] = parent_id
    response = await client.post("/api/v1/ledger/tags", headers=admin, json=payload)
    assert response.status_code == 201, response.text
    return response.json()


async def create_ledger_item(
    client: AsyncClient, admin: dict[str, str], **overrides: object
) -> dict:
    payload: dict[str, object] = {
        "name": "交流接触器",
        "model_spec": "LC1D32 AC220V",
        "quantity": 4,
        "unit_name": "台",
        "usage": "1# 回转窑主电机控制柜检修备件",
    }
    payload.update(overrides)
    response = await client.post("/api/v1/ledger/items", headers=admin, json=payload)
    assert response.status_code == 201, response.text
    return response.json()


async def test_ledger_list_search_pagination_and_detail(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    await create_ledger_item(client, admin, name="交流接触器", model_spec="LC1D32 AC220V")
    await create_ledger_item(
        client, admin, name="熔断器芯", model_spec="RT18-32 6A", quantity=20, unit_name="个",
        subitem_no="305", usage="配电柜检修", remark="库存偏低，注意补库",
        maker="王工", reviewer="李工",
    )
    await create_ledger_item(client, admin, name="指示灯", model_spec="AD16-22DS", quantity=10, unit_name="个")

    headers = await mini_headers()

    # 全部：按创建时间倒序分页
    listing = await client.get("/api/v1/ledger/items", headers=headers)
    assert listing.status_code == 200, listing.text
    body = listing.json()
    assert body["total"] == 3
    assert [row["name"] for row in body["items"]] == ["指示灯", "熔断器芯", "交流接触器"]
    # 与网页端共用同一份台账读模型（列表行含用途 / 备注 / 标签 / 图片等完整字段）
    row = body["items"][0]
    assert set(row) == {
        "id", "parent_id", "parent", "child_count", "children",
        "name", "model_spec", "subitem_no", "quantity", "unit_name",
        "usage", "remark", "maker", "reviewer", "tag_ids", "tags", "images",
        "created_at", "updated_at", "version",
    }
    assert row["quantity"] == 10 and row["unit_name"] == "个"

    # 分页：每页 2 条，第 2 页只剩 1 条
    first_page = await client.get(
        "/api/v1/ledger/items", headers=headers, params={"page": 1, "page_size": 2}
    )
    second_page = await client.get(
        "/api/v1/ledger/items", headers=headers, params={"page": 2, "page_size": 2}
    )
    assert len(first_page.json()["items"]) == 2
    assert len(second_page.json()["items"]) == 1
    assert first_page.json()["total"] == second_page.json()["total"] == 3

    # 关键字：名称命中
    by_name = await client.get(
        "/api/v1/ledger/items", headers=headers, params={"keyword": "熔断"}
    )
    assert [row["name"] for row in by_name.json()["items"]] == ["熔断器芯"]

    # 关键字：型号命中（与网页端同一份搜索口径）
    by_model = await client.get(
        "/api/v1/ledger/items", headers=headers, params={"keyword": "AD16"}
    )
    assert [row["name"] for row in by_model.json()["items"]] == ["指示灯"]

    # 关键字：备注命中
    by_remark = await client.get(
        "/api/v1/ledger/items", headers=headers, params={"keyword": "补库"}
    )
    assert [row["name"] for row in by_remark.json()["items"]] == ["熔断器芯"]

    # 关键字：制作人 / 审核人 / 子项号命中
    for keyword in ("王工", "李工", "305"):
        by_person = await client.get(
            "/api/v1/ledger/items", headers=headers, params={"keyword": keyword}
        )
        assert [row["name"] for row in by_person.json()["items"]] == ["熔断器芯"]

    # 搜不到时返回空页而不是报错
    empty = await client.get(
        "/api/v1/ledger/items", headers=headers, params={"keyword": "不存在的物资"}
    )
    assert empty.status_code == 200
    assert empty.json()["items"] == [] and empty.json()["total"] == 0

    # 详情：补齐用途 / 备注 / 标签路径 / 图片
    target = next(row for row in body["items"] if row["name"] == "熔断器芯")
    detail = await client.get(
        f"/api/v1/ledger/items/{target['id']}", headers=headers
    )
    assert detail.status_code == 200, detail.text
    payload = detail.json()
    assert payload["name"] == "熔断器芯"
    assert payload["model_spec"] == "RT18-32 6A"
    assert payload["subitem_no"] == "305"
    assert payload["quantity"] == 20 and payload["unit_name"] == "个"
    assert payload["usage"] == "配电柜检修"
    assert payload["remark"] == "库存偏低，注意补库"
    assert payload["maker"] == "王工" and payload["reviewer"] == "李工"
    assert payload["tags"] == [] and payload["images"] == []


async def test_ledger_detail_carries_tag_paths_and_images(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    root = await create_ledger_tag(client, admin, "一级：电气")
    child = await create_ledger_tag(client, admin, "二级：低压电器", parent_id=root["id"])
    item = await create_ledger_item(client, admin, tag_ids=[child["id"]])

    headers = await mini_headers()
    detail = await client.get(
        f"/api/v1/ledger/items/{item['id']}", headers=headers
    )
    assert detail.status_code == 200, detail.text
    # 标签带回完整层级路径，小程序端不用再自行拼树
    assert detail.json()["tags"] == [
        {"id": child["id"], "name": "二级：低压电器", "path": "一级：电气 / 二级：低压电器"}
    ]


async def test_ledger_detail_missing_returns_not_found(client: AsyncClient) -> None:
    headers = await mini_headers()
    response = await client.get("/api/v1/ledger/items/999999", headers=headers)
    assert response.status_code == 400, response.text
    assert response.json()["code"] == "NOT_FOUND"


async def test_ledger_list_is_global(client: AsyncClient) -> None:
    """台账是全局数据：另一个项目头也看到同一条记录，详情可读。"""
    admin = await auth_headers(client, "admin")
    item = await create_ledger_item(client, admin, name="全局台账")

    headers = await mini_headers()
    other_params = {"project_id": SECOND_PROJECT_ID}
    other_list = await client.get(
        "/api/v1/ledger/items", headers=headers, params=other_params
    )
    assert other_list.status_code == 200, other_list.text
    assert [row["id"] for row in other_list.json()["items"]] == [item["id"]]

    other_detail = await client.get(
        f"/api/v1/ledger/items/{item['id']}", headers=headers, params=other_params
    )
    assert other_detail.status_code == 200, other_detail.text
async def test_ledger_endpoints_accept_unified_token(client: AsyncClient) -> None:
    """网页端登录令牌可以直接读小程序台账端点；能读与否只看权限位。"""
    async with project_session() as session:
        user_id = await create_mini_program_user(
            session, "统一令牌台账", permissions=("ledger:read",)
        )
    headers = {"Authorization": f"Bearer {create_access_token(user_id)}"}
    response = await client.get("/api/v1/ledger/items", headers=headers)
    assert response.status_code == 200, response.text

    anonymous = await client.get("/api/v1/ledger/items")
    assert anonymous.status_code == 401, anonymous.text


async def test_ledger_endpoints_require_ledger_read_permission(
    client: AsyncClient,
) -> None:
    """台账读取由权限位决定：没有 ledger:read 返回 403，补上权限位后立即可读。
    功能是否展示由权限位决定，不再有公开运行模式端点。
    """
    async with project_session() as session:
        user_id = await create_mini_program_user(session, "无台账权限", permissions=())
    headers = {"Authorization": f"Bearer {create_mini_program_access_token(user_id)}"}

    denied = await client.get("/api/v1/ledger/items", headers=headers)
    assert denied.status_code == 403, denied.text
    assert denied.json()["code"] == "PERMISSION_DENIED"

    async with project_session() as session:
        await grant_permissions(session, user_id, ("ledger:read",))
    allowed = await client.get("/api/v1/ledger/items", headers=headers)
    assert allowed.status_code == 200, allowed.text
