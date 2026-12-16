"""端到端模拟用户操作脚本。

由 GitHub Actions（e2e-simulation.yml）在真实 PostgreSQL + 后端实例上运行：
通过 HTTP 模拟六种角色用户的核心操作（仓库 / 申购 / 隐患 / 台账 / 工作 / 只读 / 超管），
验证主流程可用，并验证「申购数据按项目隔离、仓库等全局数据不隔离」这条主线。
任一步骤失败即以非零码退出。

写库的可见性也在验证范围内：出入库返回后**立刻**回读余额必须是提交后的值，不对这种情况
做重试或等待——「返回 2xx」与「写库可见」必须同时成立（见 `_post`）。

项目上下文：只有申购域接口（申购计划 / 申购记录 / 编码库 / 分享 / 导出任务）需要项目，
用查询参数 `?project_id=`。仓库、隐患、台账、工作、
检修作业与组织架构都是全局数据，不带项目参数、也不按项目过滤。脚本先用超管读项目列表、
取默认项目（init.sql 种子的那个），之后申购请求都带上它。用法：
    E2E_BASE_URL=http://127.0.0.1:8000 python scripts/e2e_simulation.py
"""

from __future__ import annotations

import os
import sys
import uuid

import httpx

BASE_URL = os.environ.get("E2E_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
PASSWORD = "123456"


def _auth(client: httpx.Client, username: str) -> dict[str, str]:
    """登录并返回请求头。

    小程序 / 网页端共用同一枚访问令牌，接口放行只看 `app_user.permissions`；
    项目上下文不是请求头，申购请求用 `_params(project_id)` 拼查询参数。
    """
    response = client.post(
        "/api/v1/auth/login", json={"username": username, "password": PASSWORD}
    )
    response.raise_for_status()
    token = response.json().get("access_token")
    if not token:
        raise RuntimeError(f"登录 {username} 未返回 access_token")
    return {"Authorization": f"Bearer {token}"}


def _params(project_id: int, **extra: object) -> dict[str, object]:
    """申购接口的查询参数：项目是业务查询字段 `?project_id=`，默认项目由脚本显式带上。"""
    return {**extra, "project_id": project_id}


def _post(
    client: httpx.Client,
    path: str,
    headers: dict[str, str],
    json: dict[str, object],
    *,
    expect: int = 201,
    params: dict[str, object] | None = None,
) -> httpx.Response:
    """POST 并断言期望状态码。

    不做重试：写接口返回 2xx 时事务必须已经提交（`CommitBeforeResponseMiddleware`），
    所以「刚建好的物资」紧接着入库不能再出现 `BALANCE_MISSING`(409) 这类可见性竞态。
    """
    response = client.post(path, headers=headers, json=json, params=params)
    assert response.status_code == expect, response.text
    return response


def _attach_idempotency_key(request: httpx.Request) -> None:
    """给所有写请求带上幂等键（与网页端 / 小程序同一约定）。"""
    if request.method in ("POST", "PUT", "PATCH", "DELETE") and "Idempotency-Key" not in request.headers:
        request.headers["Idempotency-Key"] = uuid.uuid4().hex


def main() -> int:
    run = uuid.uuid4().hex[:8]
    with httpx.Client(
        base_url=BASE_URL, timeout=30.0, event_hooks={"request": [_attach_idempotency_key]}
    ) as client:
        # 1. 健康检查（匿名）
        health = client.get("/health")
        assert health.status_code == 200 and health.json()["status"] == "ok", "健康检查失败"
        print("✅ 健康检查")

        # 2. 默认项目与七种角色登录
        admin = _auth(client, "admin")
        listed_projects = client.get("/api/v1/projects", headers=admin)
        assert listed_projects.status_code == 200, listed_projects.text
        default_projects = [item for item in listed_projects.json() if item["is_default"]]
        assert default_projects, f"项目列表里没有默认项目: {listed_projects.text}"
        project_id = int(default_projects[0]["id"])

        warehouse = _auth(client, "warehouse")
        purchase = _auth(client, "purchase")
        hazard = _auth(client, "hazard")
        ledger = _auth(client, "ledger")
        work = _auth(client, "work")
        readonly = _auth(client, "readonly")
        print(f"✅ 默认项目 {default_projects[0]['name']}（#{project_id}）与七种角色登录")

        # 2.1 只有申购接口需要项目上下文（fail-closed）；仓库等全局接口不带项目参数也能读
        no_project = client.get("/api/v1/procurement/plans", headers=readonly)
        assert no_project.status_code == 400, no_project.text
        assert no_project.json()["code"] == "PROJECT_REQUIRED", no_project.text
        unknown_project = client.get(
            "/api/v1/procurement/plans", headers=readonly, params=_params(999999)
        )
        assert unknown_project.status_code == 400, unknown_project.text
        assert unknown_project.json()["code"] == "PROJECT_NOT_FOUND", unknown_project.text
        global_read = client.get("/api/v1/warehouse/materials", headers=readonly)
        assert global_read.status_code == 200, global_read.text
        print("✅ 申购接口缺项目被拒绝，仓库等全局接口不要求项目")

        # 3. 只读用户越权创建物资应 403
        denied = client.post(
            "/api/v1/warehouse/materials",
            headers=readonly,
            json={
                "name": f"E2E-越权-{run}",
                "model_spec": "E2E",
                "unit_name": "个",
                "image_ids": [],
            },
        )
        assert denied.status_code == 403, f"只读用户越权未被拒绝: {denied.text}"
        print("✅ 只读用户越权拦截")

        # 4. 仓库管理员创建物资（仓库数据是全局的：不传项目）
        material = client.post(
            "/api/v1/warehouse/materials",
            headers=warehouse,
            json={
                "name": f"E2E 测试物资 {run}",
                "model_spec": "E2E-MODEL",
                "unit_name": "个",
                "remark": "端到端模拟",
                "image_ids": [],
            },
        )
        assert material.status_code == 201, material.text
        material_id = material.json()["id"]
        print(f"✅ 创建物资 #{material_id}")

        # 5. 入库 10
        _post(
            client,
            "/api/v1/warehouse/inventory/inbounds",
            headers=warehouse,
            json={
                "client_request_id": uuid.uuid4().hex,
                "occurred_at": "2026-08-15T10:00:00+08:00",
                "source_type": "MANUAL",
                "business_reason": "E2E 入库",
                "lines": [{"stock_material_id": material_id, "quantity": "10"}],
            },
        )
        print("✅ 入库 10")

        # 5.1 刚入库就回读必须看到 10（写接口返回时事务已提交，见 _post 文档）
        after_inbound = client.get(
            f"/api/v1/warehouse/inventory/balances/{material_id}", headers=warehouse
        )
        assert after_inbound.status_code == 200, after_inbound.text
        assert after_inbound.json()["current_qty"] == "10", after_inbound.json()
        print("✅ 入库后立刻回读 = 10")

        # 6. 出库 3
        _post(
            client,
            "/api/v1/warehouse/inventory/outbounds",
            headers=warehouse,
            json={
                "client_request_id": uuid.uuid4().hex,
                "occurred_at": "2026-08-15T11:00:00+08:00",
                "source_type": "MANUAL",
                "business_reason": "E2E 出库",
                "receiver_name": "E2E 领用人",
                "lines": [{"stock_material_id": material_id, "quantity": "3"}],
            },
        )
        print("✅ 出库 3")

        # 7. 余额应为 7（不等待、不重试：出库返回成功时新余额就应该已经可见）
        balance = client.get(f"/api/v1/warehouse/inventory/balances/{material_id}", headers=warehouse)
        assert balance.status_code == 200, balance.text
        assert balance.json()["current_qty"] == "7", balance.json()
        print("✅ 出库后立刻回读余额 = 7")

        # 8. 库存列表查询
        inventory = client.get(
            "/api/v1/warehouse/inventory/balances", headers=warehouse, params={"page": 1, "page_size": 20}
        )
        assert inventory.status_code == 200, inventory.text
        print("✅ 库存列表查询")

        # 9. 出入库记录查询
        records = client.get(
            "/api/v1/warehouse/inventory/operations", headers=warehouse, params={"page": 1, "page_size": 20}
        )
        assert records.status_code == 200, records.text
        print("✅ 出入库记录查询")

        # 10. 申购管理员在默认项目里创建申购计划（申购是唯一按项目隔离的模块）
        plan = client.post(
            "/api/v1/procurement/plans",
            headers=purchase,
            params=_params(project_id),
            json={
                "plan_date": "2026-08-20",
                "name": f"E2E 申购物资 {run}",
                "model_spec": "E2E-MODEL",
                "unit_name": "个",
                "actual_demand_person": "E2E 需求人",
                "purchase_responsible": "E2E 负责人",
                "planned_qty": "5",
                "usage": "端到端模拟",
                "image_ids": [],
            },
        )
        assert plan.status_code == 201, plan.text
        plan_id = plan.json()["id"]
        plan_detail = client.get(
            f"/api/v1/procurement/plans/{plan_id}", headers=purchase, params=_params(project_id)
        )
        assert plan_detail.status_code == 200, plan_detail.text
        assert plan_detail.json()["name"] == f"E2E 申购物资 {run}", plan_detail.text
        print(f"✅ 创建申购计划 #{plan_id} 并回读详情")

        # 11. 超级管理员查询申购计划
        plans = client.get(
            "/api/v1/procurement/plans",
            headers=admin,
            params=_params(project_id, page=1, page_size=20),
        )
        assert plans.status_code == 200, plans.text
        assert any(row["id"] == plan_id for row in plans.json()["items"]), plans.text
        print("✅ 申购计划列表查询")

        # 12. 隐患管理员登记责任单位与隐患类型
        unit = client.post(
            "/api/v1/hazards/units",
            headers=hazard,
            json={"name": f"E2E 责任单位 {run}", "person": "E2E 责任人"},
        )
        assert unit.status_code == 201, unit.text
        unit_id = unit.json()["id"]
        hazard_type = client.post(
            "/api/v1/hazards/types",
            headers=hazard,
            json={"major": "E2E 大类", "minor": f"E2E 小类 {run}"},
        )
        assert hazard_type.status_code == 201, hazard_type.text
        print("✅ 创建责任单位与隐患类型")

        # 13. 登记隐患（默认值由服务端兜底：区域/检查人员/要求完成时间=检查日期+7 天）
        created = client.post(
            "/api/v1/hazards",
            headers=hazard,
            json={
                "description": f"E2E 隐患 {run}",
                "hazard_unit_id": unit_id,
                "hazard_type_id": hazard_type.json()["id"],
            },
        )
        assert created.status_code == 201, created.text
        hazard_row = created.json()
        assert hazard_row["person"] == "E2E 责任人" and hazard_row["status"] == "待整改"
        print(f"✅ 登记隐患 #{hazard_row['id']}")

        # 14. 只读用户不能写隐患，但可以看到统计
        denied_hazard = client.post(
            "/api/v1/hazards",
            headers=readonly,
            json={
                "description": "E2E 越权",
                "hazard_unit_id": unit_id,
                "hazard_type_id": hazard_type.json()["id"],
            },
        )
        assert denied_hazard.status_code == 403, denied_hazard.text
        stats = client.get("/api/v1/hazards/stats", headers=readonly)
        assert stats.status_code == 200, stats.text
        print("✅ 隐患写权限拦截与工作台统计")

        # 15. 被隐患引用的责任单位不可删除
        in_use = client.delete(
            f"/api/v1/hazards/units/{unit_id}",
            headers={**hazard, "If-Match": str(unit.json()["version"])},
        )
        assert in_use.status_code == 409, in_use.text
        print("✅ 责任单位引用保护")

        # 16. 整改闭环：更新状态为已整改并删除隐患
        updated = client.patch(
            f"/api/v1/hazards/{hazard_row['id']}",
            headers=hazard,
            json={"status": "已整改", "version": hazard_row["version"]},
        )
        assert updated.status_code == 200, updated.text
        deleted = client.delete(
            f"/api/v1/hazards/{hazard_row['id']}",
            headers={**hazard, "If-Match": str(updated.json()["version"])},
        )
        assert deleted.status_code == 204, deleted.text
        print("✅ 隐患整改与删除")

        # 17. 台账管理员建标签（配电柜 / 低压柜两级）并登记台账记录
        root_tag = client.post(
            "/api/v1/ledger/tags",
            headers=ledger,
            json={"name": f"E2E 配电柜 {run}"},
        )
        assert root_tag.status_code == 201, root_tag.text
        child_tag = client.post(
            "/api/v1/ledger/tags",
            headers=ledger,
            json={"name": "E2E 低压柜", "parent_id": root_tag.json()["id"]},
        )
        assert child_tag.status_code == 201, child_tag.text
        assert child_tag.json()["level"] == 2, child_tag.text
        # 三层已是最深层级：再挂子标签应被拒绝
        too_deep = client.post(
            "/api/v1/ledger/tags",
            headers=ledger,
            json={"name": "E2E 抽屉柜", "parent_id": child_tag.json()["id"]},
        )
        assert too_deep.status_code == 201, too_deep.text
        over_deep = client.post(
            "/api/v1/ledger/tags",
            headers=ledger,
            json={"name": "E2E 第四层", "parent_id": too_deep.json()["id"]},
        )
        assert over_deep.status_code == 400, over_deep.text
        assert over_deep.json()["code"] == "LEDGER_TAG_MAX_LEVEL", over_deep.text
        print("✅ 台账标签三级层级与超限拦截")

        # 18. 登记台账记录：多标签以逗号分隔 id 落库，选父标签能筛到子标签的记录
        item = client.post(
            "/api/v1/ledger/items",
            headers=ledger,
            json={
                "name": f"E2E 抽屉柜 {run}",
                "model_spec": "MNS-400",
                "subitem_no": f"TG-E2E-{run}",
                "quantity": 2,
                "unit_name": "面",
                "usage": "E2E 台账用途",
                "tag_ids": [child_tag.json()["id"], too_deep.json()["id"]],
            },
        )
        assert item.status_code == 201, item.text
        item_row = item.json()
        assert item_row["tag_ids"] == sorted([child_tag.json()["id"], too_deep.json()["id"]])
        # 子项号 / 单位 / 用途随台账一起回读（列表按「2 面」展示）
        assert item_row["subitem_no"] == f"TG-E2E-{run}", item_row
        assert (item_row["quantity"], item_row["unit_name"]) == (2, "面"), item_row
        assert item_row["usage"] == "E2E 台账用途", item_row
        listed = client.get(
            "/api/v1/ledger/items",
            headers=readonly,
            params={"tag_ids": str(root_tag.json()["id"])},
        )
        assert listed.status_code == 200 and item_row["id"] in [
            row["id"] for row in listed.json()["items"]
        ], listed.text
        # 标签上的使用数量只算直接挂了该标签的记录：父标签不因子标签被引用而计数
        tag_counts = {
            row["id"]: row["item_count"]
            for row in client.get("/api/v1/ledger/tags", headers=ledger).json()
            if row["id"] in {root_tag.json()["id"], child_tag.json()["id"], too_deep.json()["id"]}
        }
        assert tag_counts == {
            root_tag.json()["id"]: 0,
            child_tag.json()["id"]: 1,
            too_deep.json()["id"]: 1,
        }, tag_counts
        print(f"✅ 登记台账 #{item_row['id']} 与父标签筛选、标签使用数量")

        # 19. 只读用户不能写台账；被台账引用的标签不能删除
        denied_item = client.post(
            "/api/v1/ledger/items",
            headers=readonly,
            json={
                "name": "E2E 越权",
                "model_spec": "X",
                "unit_name": "台",
                "usage": "越权用例",
            },
        )
        assert denied_item.status_code == 403, denied_item.text
        tag_in_use = client.delete(
            f"/api/v1/ledger/tags/{too_deep.json()['id']}",
            headers={**ledger, "If-Match": str(too_deep.json()["version"])},
        )
        assert tag_in_use.status_code == 409, tag_in_use.text
        print("✅ 台账写权限拦截与标签引用保护")

        # 清理本次模拟创建的数据（标签树自底向上删）
        removed_item = client.delete(
            f"/api/v1/ledger/items/{item_row['id']}",
            headers={**ledger, "If-Match": str(item_row["version"])},
        )
        assert removed_item.status_code == 204, removed_item.text
        for tag in (too_deep.json(), child_tag.json(), root_tag.json()):
            response = client.delete(
                f"/api/v1/ledger/tags/{tag['id']}",
                headers={**ledger, "If-Match": str(tag["version"])},
            )
            assert response.status_code == 204, response.text
        print("✅ 台账模拟数据清理")

        # 20. 工作管理：建任务（标签 + 完成度）→ 按标签 / 完成状态筛选 → 更新完成度
        #     → 只读用户不能写 → 清理
        task = client.post(
            "/api/v1/work/tasks",
            headers=work,
            json={
                "name": f"E2E 主电机轴承更换 {run}",
                "steps": "E2E 覆盖停机窗口更换轴承",
                "start_date": "2026-09-07",
                "end_date": "2026-09-18",
                "owner": "李建军，王海涛",
                "progress": 40,
                "remark": "E2E 备注",
                "tags": "E2E标签,检修",
            },
        )
        assert task.status_code == 201, task.text
        task_row = task.json()
        assert task_row["tags"] == "E2E标签,检修", task_row

        tags = client.get("/api/v1/work/tags", headers=readonly)
        assert tags.status_code == 200 and "E2E标签" in tags.json(), tags.text

        listed = client.get(
            "/api/v1/work/tasks",
            headers=readonly,
            params={"tags": "E2E标签", "status": "未完成"},
        )
        assert listed.status_code == 200, listed.text
        assert any(row["id"] == task_row["id"] for row in listed.json()["items"]), listed.text
        print(f"✅ 工作管理：任务 #{task_row['id']} 的标签与完成状态筛选一致")

        # 只读用户不能写工作数据
        denied_task = client.post(
            "/api/v1/work/tasks", headers=readonly, json={"name": "E2E 越权任务"}
        )
        assert denied_task.status_code == 403, denied_task.text

        updated = client.patch(
            f"/api/v1/work/tasks/{task_row['id']}",
            headers=work,
            json={"progress": 100, "version": task_row["version"]},
        )
        assert updated.status_code == 200 and updated.json()["progress"] == 100, updated.text
        removed_task = client.delete(
            f"/api/v1/work/tasks/{task_row['id']}",
            headers={**work, "If-Match": str(updated.json()["version"])},
        )
        assert removed_task.status_code == 204, removed_task.text
        print("✅ 工作管理写权限拦截、完成度更新与模拟数据清理")

        # 21. 检修作业：报修 → 接单 → 完成 → 验收（五人权限位：自己 / 全部 × 读 / 写 / 登记）
        #     报修人用临时账号（只有 repair:read/create/write），检修处理用超管（含 write_all），
        #     这样「自己提交的单」与「全部工单」两条权限路径都会被真正走到。
        organizations = client.get("/api/v1/organizations", headers=readonly)
        assert organizations.status_code == 200 and organizations.json(), organizations.text
        org_id = int(
            next(
                (row["id"] for row in organizations.json() if row["name"] == "检修维护部"),
                organizations.json()[0]["id"],
            )
        )
        reporter_name = f"e2e-repair-{run}"
        reporter_user = client.post(
            "/api/v1/users",
            headers=admin,
            json={
                "username": reporter_name,
                "password": PASSWORD,
                "display_name": "E2E 报修人",
                "organization_id": org_id,
                "permissions": ["repair:read", "repair:create", "repair:write"],
            },
        )
        assert reporter_user.status_code == 201, reporter_user.text
        reporter = _auth(client, reporter_name)

        # 报修登记：报修人 / 报修单位（默认取登录用户所属组织）/ 任务单号由服务端生成
        order = client.post(
            "/api/v1/repairs",
            headers=reporter,
            json={
                "equipment_name": f"E2E 1# 主电机 {run}",
                "equipment_no": "M-E2E-01",
                "fault_description": "运行中异响，轴承温度偏高",
                "risk_control": "断电挂牌后检查",
            },
        )
        assert order.status_code == 201, order.text
        order_row = order.json()
        assert order_row["status"] == "待接单", order_row
        assert order_row["organization_id"] == org_id, order_row
        assert order_row["reporter_name"] == "E2E 报修人", order_row

        # 报修页固定只看自己提交的单；全部工单在接单 / 统计页（read_all）
        mine = client.get("/api/v1/repairs", headers=reporter, params={"mine": True})
        assert mine.status_code == 200, mine.text
        assert any(row["id"] == order_row["id"] for row in mine.json()["items"]), mine.text

        # 没有 write_all 的报修人不能接单
        denied_accept = client.post(
            f"/api/v1/repairs/{order_row['id']}/accept",
            headers=reporter,
            json={"version": order_row["version"]},
        )
        assert denied_accept.status_code == 403, denied_accept.text

        accepted = client.post(
            f"/api/v1/repairs/{order_row['id']}/accept",
            headers=admin,
            json={"version": order_row["version"]},
        )
        assert accepted.status_code == 200, accepted.text
        accepted_row = accepted.json()
        assert accepted_row["status"] == "维修中", accepted_row
        assert accepted_row["maintenance_leader_name"] == "系统管理员", accepted_row

        # 完成检修需要 write_all：报修人自己也不能点
        denied_complete = client.post(
            f"/api/v1/repairs/{order_row['id']}/complete",
            headers=reporter,
            json={"handling_method": "越权完成", "version": accepted_row["version"]},
        )
        assert denied_complete.status_code == 403, denied_complete.text

        completed = client.post(
            f"/api/v1/repairs/{order_row['id']}/complete",
            headers=admin,
            json={
                "handling_method": "更换 6314 轴承并加注润滑脂，复测振动值正常",
                "fault_cause": "轴承磨损",
                "fault_phenomenon": "运行异响",
                "maintenance_participants": "李建军，王海涛",
                "personnel_evacuated": True,
                "materials_checked": True,
                "temporary_facilities_removed": True,
                "site_cleaned": True,
                "trial_run": True,
                "delivered": True,
                "version": accepted_row["version"],
            },
        )
        assert completed.status_code == 200, completed.text
        assert completed.json()["status"] == "待验收", completed.text

        # 验收：报修人本人 + repair:write 即可（不需要 write_all）
        verified = client.post(
            f"/api/v1/repairs/{order_row['id']}/verify",
            headers=reporter,
            json={"acceptance_result": "验收通过", "version": completed.json()["version"]},
        )
        assert verified.status_code == 200, verified.text
        assert verified.json()["status"] == "已关闭", verified.text
        assert verified.json()["acceptance_result"] == "验收通过", verified.text

        # 待接单可直接撤销（本人 repair:write），已关闭的单不能再撤销
        cancel_order = client.post(
            "/api/v1/repairs",
            headers=reporter,
            json={"equipment_name": f"E2E 2# 主电机 {run}", "fault_description": "误报，撤销"},
        )
        assert cancel_order.status_code == 201, cancel_order.text
        cancelled = client.post(
            f"/api/v1/repairs/{cancel_order.json()['id']}/cancel",
            headers=reporter,
            json={"cancel_reason": "重复报修", "version": cancel_order.json()["version"]},
        )
        assert cancelled.status_code == 200, cancelled.text
        assert cancelled.json()["status"] == "已取消", cancelled.text
        assert cancelled.json()["cancel_reason"] == "重复报修", cancelled.text

        # 统计与全部工单需要 read_all：只读用户没有任何检修权限位
        denied_stats = client.get("/api/v1/repairs/stats", headers=readonly)
        assert denied_stats.status_code == 403, denied_stats.text
        denied_list = client.get("/api/v1/repairs", headers=readonly)
        assert denied_list.status_code == 403, denied_list.text
        repair_stats = client.get("/api/v1/repairs/stats", headers=admin)
        assert repair_stats.status_code == 200, repair_stats.text
        assert repair_stats.json()["month_reported"] >= 2, repair_stats.text
        print(f"✅ 检修作业：报修 #{order_row['id']} 接单 / 完成 / 验收闭环与撤销、权限位拦截")

        # 临时报修账号清理：任务单保留（reporter_id 置空，姓名快照不变），只删账号
        removed_user = client.delete(
            f"/api/v1/users/{reporter_user.json()['id']}", headers=admin
        )
        assert removed_user.status_code == 204, removed_user.text

        # 22. 项目隔离：只在申购域生效
        #     新项目看不到本项目的申购计划，同 id 计划在别的项目里「不存在」；
        #     但仓库 / 台账等全局数据在任何项目下一模一样。
        new_project = client.post(
            "/api/v1/projects",
            headers=admin,
            json={"name": f"E2E 临时项目 {run}"},
        )
        assert new_project.status_code == 201, new_project.text
        other_project = int(new_project.json()["id"])

        other_plans = client.get(
            "/api/v1/procurement/plans",
            headers=admin,
            params=_params(other_project, page=1, page_size=20),
        )
        assert other_plans.status_code == 200, other_plans.text
        assert other_plans.json()["total"] == 0, other_plans.text
        cross_read = client.get(
            f"/api/v1/procurement/plans/{plan_id}",
            headers=admin,
            params=_params(other_project),
        )
        assert cross_read.status_code == 400, cross_read.text
        assert cross_read.json()["code"] == "NOT_FOUND", cross_read.text
        # 全局数据：带着别的项目 id 读仓库，仍然能看到本项目建的物资
        shared_balance = client.get(
            f"/api/v1/warehouse/inventory/balances/{material_id}",
            headers=warehouse,
            params={"project_id": other_project},
        )
        assert shared_balance.status_code == 200, shared_balance.text
        assert shared_balance.json()["current_qty"] == "7", shared_balance.text
        print(
            f"✅ 项目隔离：临时项目（#{other_project}）读不到本项目（#{project_id}）的申购计划"
            f"（total=0，跨项目读详情 400 NOT_FOUND），仓库数据仍然全局可见"
        )

        removed_project = client.delete(
            f"/api/v1/projects/{other_project}",
            headers={**admin, "If-Match": str(new_project.json()["version"])},
        )
        assert removed_project.status_code == 204, removed_project.text
        print("✅ 临时项目清理")

    print(f"🎉 模拟用户操作全部通过（run={run}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
