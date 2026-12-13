"""测试直连数据库时的项目隔离（testkit.project_scope）自检 + 申购域唯一键。

只有申购域表按项目隔离；仓库 / 隐患 / 台账 / 工作等全局表不读项目上下文：
1. 未设定项目上下文时，申购表的读写 fail-closed 报 `PROJECT_REQUIRED`；
2. 设定上下文后，申购表的查/取主键/聚合/列查询只看到当前项目的数据；
3. `system_scope()` 显式跨项目（系统级任务）能看全量；
4. 跨项目对象写入被 `before_flush` 守卫拦下（`PROJECT_MISMATCH`）；
5. 全局表在任何项目上下文下都读写同一份数据。
"""

from __future__ import annotations

from datetime import date
from decimal import Decimal

import pytest
from httpx import AsyncClient
from sqlalchemy import func, select

from tests.conftest import DEFAULT_PROJECT_ID, SECOND_PROJECT_ID, project_session, system_session
from tests.testkit.database import SessionLocal
from tests.testkit.models import Ledger, PurchaseMaterial, StockMaterial, User
from tests.testkit.project_scope import (
    ProjectScopeError,
    current_project_id,
    project_scope,
    system_scope,
)


def purchase_plan(plan_no: str, name: str) -> PurchaseMaterial:
    return PurchaseMaterial(
        plan_no=plan_no,
        plan_date=date(2026, 1, 1),
        name=name,
        model_spec="A",
        unit_name="个",
        actual_demand_person="张三",
        purchase_responsible="李四",
        planned_qty=Decimal("1"),
        usage="项目隔离用例",
    )


@pytest.mark.asyncio
async def test_project_required_when_context_missing(client: AsyncClient) -> None:
    # 故意不声明任何项目上下文（既不是请求上下文，也不是 system_scope）。
    async with SessionLocal() as session:
        with pytest.raises(ProjectScopeError) as read_error:
            await session.scalars(select(PurchaseMaterial))
        assert read_error.value.code == "PROJECT_REQUIRED"

        with pytest.raises(ProjectScopeError) as write_error:
            session.add(purchase_plan("P-REQ", "无上下文计划"))
            await session.flush()
        assert write_error.value.code == "PROJECT_REQUIRED"
        await session.rollback()

        # 全局表不受影响：仓库物资、用户、项目列表都不需要项目上下文。
        session.add(StockMaterial(name="X", model_spec="Y", unit_name="个", identity_hash="h"))
        await session.flush()
        assert await session.scalar(select(func.count()).select_from(User)) == 7


@pytest.mark.asyncio
async def test_reads_are_filtered_by_current_project(client: AsyncClient) -> None:
    async with project_session(DEFAULT_PROJECT_ID) as session:
        session.add(purchase_plan("P-001", "默认项目计划"))
        await session.commit()
    async with project_session(SECOND_PROJECT_ID) as session:
        other = purchase_plan("P-001", "二期项目计划")
        session.add(other)
        await session.commit()
        other_id = other.id

    async with project_session(DEFAULT_PROJECT_ID) as session:
        rows = list((await session.scalars(select(PurchaseMaterial))).all())
        assert [row.name for row in rows] == ["默认项目计划"]
        assert await session.scalar(select(func.count()).select_from(PurchaseMaterial)) == 1
        # 取主键 / 只取列 / 聚合都被过滤：别的项目的主键在本项目看来「不存在」。
        assert await session.get(PurchaseMaterial, other_id) is None
        by_id = select(PurchaseMaterial.id).where(PurchaseMaterial.id == other_id)
        by_name = select(PurchaseMaterial.name).where(PurchaseMaterial.id == other_id)
        assert await session.scalar(by_id) is None
        assert await session.scalar(by_name) is None


@pytest.mark.asyncio
async def test_same_plan_no_allowed_in_other_project(client: AsyncClient) -> None:
    """申购计划号按项目唯一：两个项目可以各自有 P-SAME。"""
    for project_id, name in ((DEFAULT_PROJECT_ID, "默认项目计划"), (SECOND_PROJECT_ID, "二期计划")):
        async with project_session(project_id) as session:
            session.add(purchase_plan("P-SAME", name))
            await session.commit()
    with system_scope():
        async with system_session() as session:
            assert await session.scalar(select(func.count()).select_from(PurchaseMaterial)) == 2


@pytest.mark.asyncio
async def test_global_tables_ignore_project_context(client: AsyncClient) -> None:
    """仓库 / 台账是全局数据：不设项目上下文也能写，在任何项目上下文里读到的都是同一份。"""
    async with SessionLocal() as session:
        session.add(
            StockMaterial(name="全局物资", model_spec="A", unit_name="个", identity_hash="global")
        )
        session.add(Ledger(name="全局台账", model_spec="B", unit_name="台", usage="全局数据"))
        await session.commit()

    for project_id in (DEFAULT_PROJECT_ID, SECOND_PROJECT_ID):
        async with project_session(project_id) as session:
            assert [row.name for row in (await session.scalars(select(StockMaterial))).all()] == [
                "全局物资"
            ]
            assert [row.name for row in (await session.scalars(select(Ledger))).all()] == ["全局台账"]


@pytest.mark.asyncio
async def test_system_scope_sees_every_project(client: AsyncClient) -> None:
    async with project_session(DEFAULT_PROJECT_ID) as session:
        session.add(purchase_plan("P-SYS-1", "默认项目计划"))
        await session.commit()
    async with project_session(SECOND_PROJECT_ID) as session:
        session.add(purchase_plan("P-SYS-2", "二期项目计划"))
        await session.commit()

    with system_scope():
        async with system_session() as session:
            names = sorted(row.name for row in (await session.scalars(select(PurchaseMaterial))).all())
            assert names == ["二期项目计划", "默认项目计划"]

    async with project_session(DEFAULT_PROJECT_ID) as session:
        assert [row.name for row in (await session.scalars(select(PurchaseMaterial))).all()] == [
            "默认项目计划"
        ]


@pytest.mark.asyncio
async def test_cross_project_write_is_rejected(client: AsyncClient) -> None:
    async with project_session(SECOND_PROJECT_ID) as session:
        session.add(purchase_plan("P-X", "二期项目计划"))
        await session.commit()

    async with project_session(DEFAULT_PROJECT_ID) as session:
        # 显式写别的项目的数据：守卫必须拦下，避免跨项目写入/删除。
        item = purchase_plan("P-X", "越界计划")
        item.project_id = SECOND_PROJECT_ID
        with pytest.raises(ProjectScopeError) as mismatch:
            session.add(item)
            await session.flush()
        assert mismatch.value.code == "PROJECT_MISMATCH"


@pytest.mark.asyncio
async def test_context_is_restored_after_scope_exits(client: AsyncClient) -> None:
    with project_scope(SECOND_PROJECT_ID):
        assert current_project_id() == SECOND_PROJECT_ID
    with pytest.raises(ProjectScopeError) as missing:
        current_project_id()
    assert missing.value.code == "PROJECT_REQUIRED"
