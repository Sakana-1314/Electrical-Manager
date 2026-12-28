"""项目管理接口 + 跨项目数据隔离的集成测试。"""

from __future__ import annotations

from httpx import AsyncClient
from tests.conftest import (
    DEFAULT_PROJECT_ID,
    SECOND_PROJECT_ID,
    api_client,
    auth_headers,
    project_session,
)
from tests.go_upstream import StartWechat
from tests.go_upstream import go_wechat as _go_wechat_fixture
from tests.testkit.accounts import grant_permissions

go_wechat = _go_wechat_fixture  # 微信接口桩（pytest fixture）


def _headers(user_headers: dict[str, str], project_id: int) -> dict[str, str]:
    # 测试客户端钩子会把这个测试头改写成 ?project_id=。
    return {**user_headers, "X-Test-Project-Id": str(project_id)}


def _plan_payload(name: str) -> dict[str, object]:
    return {
        "plan_date": "2026-08-05",
        "category": "备品备件",
        "name": name,
        "model_spec": "P-1",
        "unit_name": "个",
        "planned_qty": "1",
        "usage": "项目保护测试",
        "actual_demand_person": "张三",
        "purchase_responsible": "李四",
    }


async def test_project_list_is_readable_by_every_role(client: AsyncClient) -> None:
    readonly = await auth_headers(client, "readonly")
    response = await client.get("/api/v1/projects", headers=readonly)
    assert response.status_code == 200, response.text
    names = [item["name"] for item in response.json()]
    assert names == ["华星现有项目", "二期项目"]
    default = [item for item in response.json() if item["is_default"]]
    assert [item["name"] for item in default] == ["华星现有项目"]


async def test_project_crud_and_guards(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")

    created = await client.post(
        "/api/v1/projects",
        headers=admin,
        json={"name": "三期项目", "remark": "新项目"},
    )
    assert created.status_code == 201, created.text
    project = created.json()
    # 项目只对外显示名称；新项目默认启用、非默认项目。
    assert project["name"] == "三期项目"
    assert project["enabled"] is True
    assert project["is_default"] is False

    duplicate = await client.post(
        "/api/v1/projects", headers=admin, json={"name": "三期项目"}
    )
    assert duplicate.status_code == 409, duplicate.text
    assert duplicate.json()["code"] == "DUPLICATE_PROJECT_NAME"

    blank_name = await client.post("/api/v1/projects", headers=admin, json={"name": "   "})
    assert blank_name.status_code == 422, blank_name.text

    updated = await client.patch(
        f"/api/v1/projects/{project['id']}",
        headers=admin,
        json={"name": "三期项目（改名）", "enabled": False, "version": project["version"]},
    )
    assert updated.status_code == 200, updated.text
    assert updated.json()["name"] == "三期项目（改名）"
    assert updated.json()["enabled"] is False

    stale_patch = await client.patch(
        f"/api/v1/projects/{project['id']}",
        headers=admin,
        json={"name": "过期版本", "version": project["version"]},
    )
    assert stale_patch.status_code == 409, stale_patch.text
    assert stale_patch.json()["code"] == "VERSION_CONFLICT"

    # 停用的项目不能再作为当前项目使用。
    disabled_use = await client.get(
        "/api/v1/procurement/plans", headers=_headers(admin, project["id"])
    )
    assert disabled_use.status_code == 400, disabled_use.text
    assert disabled_use.json()["code"] == "PROJECT_DISABLED"

    stale_delete = await client.delete(
        f"/api/v1/projects/{project['id']}",
        headers={**admin, "If-Match": str(project["version"])},
    )
    assert stale_delete.status_code == 409, stale_delete.text
    assert stale_delete.json()["code"] == "VERSION_CONFLICT"

    removed = await client.delete(
        f"/api/v1/projects/{project['id']}",
        headers={**admin, "If-Match": str(updated.json()["version"])},
    )
    assert removed.status_code == 204, removed.text


async def test_project_guards_for_default_and_non_empty_project(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")

    default_disable = await client.patch(
        f"/api/v1/projects/{DEFAULT_PROJECT_ID}",
        headers=admin,
        json={"enabled": False, "version": 1},
    )
    assert default_disable.status_code == 409, default_disable.text
    assert default_disable.json()["code"] == "PROJECT_IS_DEFAULT"

    default_delete = await client.delete(
        f"/api/v1/projects/{DEFAULT_PROJECT_ID}", headers={**admin, "If-Match": "1"}
    )
    assert default_delete.status_code == 409, default_delete.text
    assert default_delete.json()["code"] == "PROJECT_IS_DEFAULT"

    # 第二个项目有业务数据后不能删除（避免连带丢数据）。
    created = await client.post(
        "/api/v1/procurement/plans",
        headers=_headers(admin, SECOND_PROJECT_ID),
        json=_plan_payload("二期计划"),
    )
    assert created.status_code == 201, created.text
    in_use = await client.delete(
        f"/api/v1/projects/{SECOND_PROJECT_ID}", headers={**admin, "If-Match": "1"}
    )
    assert in_use.status_code == 409, in_use.text
    assert in_use.json()["code"] == "PROJECT_IN_USE"

    # 删除前的统计要覆盖全部项目域表，不能只看主表：换成隐患责任单位这类「字典表」同样要拦住。
    # （只建一个新项目，避免污染 SECOND_PROJECT_ID 的现有数据。）
    empty_project = await client.post(
        "/api/v1/projects", headers=admin, json={"name": "空项目（可删除）"}
    )
    assert empty_project.status_code == 201, empty_project.text
    empty_id = empty_project.json()["id"]
    unit = await client.post(
        "/api/v1/procurement/plans",
        headers=_headers(admin, empty_id),
        json=_plan_payload("空项目计划"),
    )
    assert unit.status_code == 201, unit.text
    blocked = await client.delete(
        f"/api/v1/projects/{empty_id}", headers={**admin, "If-Match": "1"}
    )
    assert blocked.status_code == 409, blocked.text
    assert blocked.json()["code"] == "PROJECT_IN_USE"

    # 清掉这条数据后同一个项目就能删掉（证明拦的是「有数据」，不是项目本身）。
    deleted_unit = await client.delete(
        f"/api/v1/procurement/plans/{unit.json()['id']}",
        headers={**_headers(admin, empty_id), "If-Match": str(unit.json()["version"])},
    )
    assert deleted_unit.status_code == 204, deleted_unit.text
    removed_empty = await client.delete(
        f"/api/v1/projects/{empty_id}", headers={**admin, "If-Match": "1"}
    )
    assert removed_empty.status_code == 204, removed_empty.text


async def test_business_list_defaults_to_all_projects(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    # 申购计划 / 记录列表不传 project_id 时默认全部项目；X-Project-Id 头不再参与项目解析。
    async with api_client() as bare:
        response = await bare.get("/api/v1/procurement/plans", headers=admin)
        global_ok = await bare.get("/api/v1/warehouse/materials", headers=admin)
        legacy_header = await bare.get(
            "/api/v1/procurement/plans",
            headers={**admin, "X-Project-Id": str(DEFAULT_PROJECT_ID)},
        )
    assert response.status_code == 200, response.text
    assert global_ok.status_code == 200, global_ok.text
    assert legacy_header.status_code == 200, legacy_header.text

    unknown = await client.get("/api/v1/procurement/plans", headers=_headers(admin, 999))
    assert unknown.status_code == 400, unknown.text
    assert unknown.json()["code"] == "PROJECT_NOT_FOUND"


async def test_project_query_parameter_selects_project(client: AsyncClient) -> None:
    """项目只由业务查询字段 ?project_id= 决定，不再读取 X-Project-Id 头。"""
    admin = await auth_headers(client, "admin")
    created = await client.post(
        "/api/v1/procurement/plans",
        headers=_headers(admin, SECOND_PROJECT_ID),
        json=_plan_payload("二期查询参数计划"),
    )
    assert created.status_code == 201, created.text

    listing = await client.get(
        "/api/v1/procurement/plans", headers=admin, params={"project_id": SECOND_PROJECT_ID}
    )
    assert listing.status_code == 200, listing.text
    assert [item["name"] for item in listing.json()["items"]] == ["二期查询参数计划"]


async def test_data_is_isolated_between_projects(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    payload = {
        "plan_date": "2026-08-05",
        "category": "备品备件",
        "name": "交流接触器",
        "model_spec": "CJX2-2510",
        "unit_name": "个",
        "planned_qty": "1",
        "usage": "项目隔离测试",
        "actual_demand_person": "张三",
        "purchase_responsible": "李四",
    }

    created = await client.post(
        "/api/v1/procurement/plans", headers=_headers(admin, DEFAULT_PROJECT_ID), json=payload
    )
    assert created.status_code == 201, created.text

    # 同名计划在另一个项目可以再建一份（申购域唯一键只在项目内生效）。
    same_name = await client.post(
        "/api/v1/procurement/plans", headers=_headers(admin, SECOND_PROJECT_ID), json=payload
    )
    assert same_name.status_code == 201, same_name.text

    # 清单接口各自只看到自己项目的计划。
    for project_id in (DEFAULT_PROJECT_ID, SECOND_PROJECT_ID):
        listing = await client.get(
            "/api/v1/procurement/plans", headers=_headers(admin, project_id)
        )
        assert listing.status_code == 200, listing.text
        assert listing.json()["total"] == 1

    # 另一个项目里看不到默认项目的计划详情（id 归属不跨项目）。
    plan_id = created.json()["id"]
    other_detail = await client.get(
        f"/api/v1/procurement/plans/{plan_id}", headers=_headers(admin, SECOND_PROJECT_ID)
    )
    assert other_detail.status_code == 400, other_detail.text
    assert other_detail.json()["code"] == "NOT_FOUND"


async def test_memo_stays_personal_and_not_project_scoped(client: AsyncClient) -> None:
    """备忘录按用户隔离、不随项目切换（用户已确认的例外项）。"""
    admin = await auth_headers(client, "admin")
    created = await client.post(
        "/api/v1/memos",
        headers=_headers(admin, DEFAULT_PROJECT_ID),
        json={"title": "跨项目备忘录", "content": "内容"},
    )
    assert created.status_code == 201, created.text

    switched = await client.get("/api/v1/memos", headers=_headers(admin, SECOND_PROJECT_ID))
    assert switched.status_code == 200, switched.text
    titles = [item["title"] for item in switched.json()]
    assert "跨项目备忘录" in titles


async def test_share_link_reads_its_own_project_anonymously(client: AsyncClient) -> None:
    """分享链接的记录在第二个项目，匿名读取（不带项目头）也必须读到该项目的数据。"""
    purchase = await auth_headers(client, "purchase")
    created = await client.post(
        "/api/v1/procurement/plans",
        headers=_headers(purchase, SECOND_PROJECT_ID),
        json={
            "plan_date": "2026-08-05",
            "category": "备品备件",
            "name": "二期分享物资",
            "model_spec": "SHARE-1",
            "unit_name": "个",
            "planned_qty": "3",
            "usage": "分享测试",
            "actual_demand_person": "张三",
            "purchase_responsible": "李四",
        },
    )
    assert created.status_code == 201, created.text
    plan_id = created.json()["id"]

    share = await client.post(
        "/api/v1/procurement/shares",
        headers=_headers(purchase, SECOND_PROJECT_ID),
        json={"share_type": "purchase_plan", "item_ids": [plan_id], "expires_in": "24h"},
    )
    assert share.status_code == 201, share.text
    token = share.json()["token"]

    # 匿名读取分享。
    view = await client.get(f"/api/v1/procurement/shares/{token}")
    assert view.status_code == 200, view.text
    payload = view.json()
    assert payload["item_count"] == 1
    assert [item["name"] for item in payload["items"]] == ["二期分享物资"]


async def test_mini_program_follows_project_query(
    client: AsyncClient, go_wechat: StartWechat
) -> None:
    """小程序与网页端共用项目查询参数 ?project_id=：按项目隔离读取申购数据。"""
    async def fake_exchange(code: str, app_id: str | None = None) -> tuple[str, str]:
        return app_id or "wx-test-primary", f"openid-{code}"

    await go_wechat(exchange=fake_exchange)

    login = await client.post("/api/v1/auth/wechat/login", json={"code": "project-test"})
    profile = await client.post(
        "/api/v1/auth/registration",
        headers={"Authorization": f"Bearer {login.json()['registration_token']}"},
        json={"display_name": "项目切换测试"},
    )
    mini_headers = {"Authorization": f"Bearer {profile.json()['access_token']}"}
    # 小程序申购列表按 purchase:read 门禁；默认注册用户只有精简位，这里补上申购读权限。
    async with project_session() as session:
        await grant_permissions(
            session, profile.json()["user"]["id"], ("purchase:read",)
        )

    # 项目列表对小程序可读，只给名称（排序：默认项目在前）。
    projects = await client.get("/api/v1/projects", headers=mini_headers)
    assert projects.status_code == 200, projects.text
    assert [item["name"] for item in projects.json()] == ["华星现有项目", "二期项目"]

    admin = await auth_headers(client, "admin")
    plan_payload = {
        "plan_date": "2026-08-05",
        "category": "备品备件",
        "name": "默认项目计划",
        "model_spec": "P-M",
        "unit_name": "个",
        "planned_qty": "1",
        "usage": "小程序项目隔离",
        "actual_demand_person": "张三",
        "purchase_responsible": "李四",
    }
    for project_id, name in ((DEFAULT_PROJECT_ID, "默认项目计划"), (SECOND_PROJECT_ID, "二期项目计划")):
        created = await client.post(
            "/api/v1/procurement/plans",
            headers=_headers(admin, project_id),
            json={**plan_payload, "name": name},
        )
        assert created.status_code == 201, created.text

    # 不带 ?project_id=：小程序落默认项目，只看到默认项目的计划。
    default_view = await client.get("/api/v1/procurement/plans", headers=mini_headers)
    assert default_view.status_code == 200, default_view.text
    assert [item["name"] for item in default_view.json()["items"]] == ["默认项目计划"]

    # 带第二个项目的查询参数：切换后只看得到该项目的计划。
    switched = await client.get(
        "/api/v1/procurement/plans", headers=_headers(mini_headers, SECOND_PROJECT_ID)
    )
    assert switched.status_code == 200, switched.text
    assert [item["name"] for item in switched.json()["items"]] == ["二期项目计划"]

    # 项目已停用时明确报错，小程序据此清掉本地项目并回落默认项目。
    admin_headers = {**admin}
    disabled = await client.patch(
        f"/api/v1/projects/{SECOND_PROJECT_ID}",
        headers=admin_headers,
        json={"enabled": False, "version": 1},
    )
    assert disabled.status_code == 200, disabled.text
    rejected = await client.get(
        "/api/v1/procurement/plans", headers=_headers(mini_headers, SECOND_PROJECT_ID)
    )
    assert rejected.status_code == 400, rejected.text
    assert rejected.json()["code"] == "PROJECT_DISABLED"


async def test_purchase_plan_can_change_project(client: AsyncClient) -> None:
    """申购计划编辑可修改所属项目：改后归入目标项目、原项目不可见。"""
    admin = await auth_headers(client, "admin")
    created = await client.post(
        "/api/v1/procurement/plans",
        headers=_headers(admin, DEFAULT_PROJECT_ID),
        json=_plan_payload("待迁移项目计划"),
    )
    assert created.status_code == 201, created.text
    plan = created.json()
    assert plan["project_id"] == DEFAULT_PROJECT_ID

    def update_body(project_id: int) -> dict[str, object]:
        return {
            "plan_date": plan["plan_date"],
            "material_code": plan["material_code"],
            "category": plan["category"],
            "urgency": plan["urgency"],
            "demand_department": plan["demand_department"],
            "name": plan["name"],
            "model_spec": plan["model_spec"],
            "unit_name": plan["unit_name"],
            "actual_demand_person": plan["actual_demand_person"],
            "purchase_responsible": plan["purchase_responsible"],
            "planned_qty": plan["planned_qty"],
            "usage": plan["usage"],
            "subitem_no": plan["subitem_no"],
            "remark": plan["remark"],
            "project_id": project_id,
            "version": plan["version"],
        }

    moved = await client.patch(
        f"/api/v1/procurement/plans/{plan['id']}",
        headers=_headers(admin, DEFAULT_PROJECT_ID),
        json=update_body(SECOND_PROJECT_ID),
    )
    assert moved.status_code == 200, moved.text
    assert moved.json()["project_id"] == SECOND_PROJECT_ID

    old_list = await client.get(
        "/api/v1/procurement/plans", headers=_headers(admin, DEFAULT_PROJECT_ID)
    )
    assert old_list.status_code == 200, old_list.text
    assert plan["id"] not in {item["id"] for item in old_list.json()["items"]}
    new_list = await client.get(
        "/api/v1/procurement/plans", headers=_headers(admin, SECOND_PROJECT_ID)
    )
    assert new_list.status_code == 200, new_list.text
    assert [item["id"] for item in new_list.json()["items"]] == [plan["id"]]
    old_detail = await client.get(
        f"/api/v1/procurement/plans/{plan['id']}",
        headers=_headers(admin, DEFAULT_PROJECT_ID),
    )
    assert old_detail.status_code == 400, old_detail.text
    assert old_detail.json()["code"] == "NOT_FOUND"

    # 目标项目不存在时拒绝修改，计划仍留在当前项目。
    missing = await client.patch(
        f"/api/v1/procurement/plans/{plan['id']}",
        headers=_headers(admin, SECOND_PROJECT_ID),
        json={**update_body(999), "version": moved.json()["version"]},
    )
    assert missing.status_code == 400, missing.text
    assert missing.json()["code"] == "PROJECT_NOT_FOUND"
    still = await client.get(
        f"/api/v1/procurement/plans/{plan['id']}",
        headers=_headers(admin, SECOND_PROJECT_ID),
    )
    assert still.status_code == 200, still.text
    assert still.json()["project_id"] == SECOND_PROJECT_ID
