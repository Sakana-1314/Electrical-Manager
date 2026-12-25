"""黑盒契约测试：通过真实 HTTP 调用独立运行的服务（启动方式见 tools/run_contract_tests.sh）。

服务与用例共用 API_DATABASE_URL 指向的 PostgreSQL（结构来自 init.sql）：每个用例前清空全部表、
清空上传目录，再写入固定的项目与账号种子数据；用例可以直接读写数据库造数据或核对落库结果。
"""

from __future__ import annotations

import asyncio
import shutil
import time
import uuid
from collections.abc import AsyncIterator

import pytest
import pytest_asyncio
from httpx import AsyncClient

from tests.testkit import settings
from tests.testkit.database import project_session as _project_session
from tests.testkit.database import sync_sequence, system_session, truncate_all_tables
from tests.testkit.enums import SEED_USER_PERMISSIONS
from tests.testkit.models import AgentProfile, Organization, Project, User
from tests.testkit.security import hash_password

# 测试库固定两个项目：默认项目（等同于线上现有项目）与第二个项目（用于隔离用例）。
# `client` fixture 为未显式指定项目的请求自动补 `?project_id=1`，模拟网页端统一注入项目参数。
DEFAULT_PROJECT_ID = 1
SECOND_PROJECT_ID = 2

# 测试库组织架构：现有账号统一归「检修维护部」；「游客」是默认组织（与 init.sql 种子一致）。
DEFAULT_ORGANIZATION_ID = 1
GUEST_ORGANIZATION_ID = 2
DEFAULT_AGENT_PROFILE_ID = 1
DEFAULT_AGENT_SYSTEM_PROMPT = """你是华星镍业检修维护部电气自动化车间的智能助手，帮助用户查询与处理申购计划、申购记录、物料编码库和周期性计划模板，并读取管理员提供的知识资源。

工作规则：
1. 用中文简洁回答；所有业务数据必须来自工具返回，不得编造单号、名称、数量或状态。工具不使用数据库内部 id：定位计划用名称 + 型号（或物料编码），定位记录用采购单号、追溯号与物资名称；遇到 AMBIGUOUS 时从候选中补充业务字段，不要猜测。
2. 先调用 purchase_get_workbench 了解当前项目、待办数量和下一步建议；按业务阶段查询用 purchase_search_plans 的 bucket，不要机械照搬网页筛选。
3. 用户询问流程、制度或说明且已配置相关资源时，先用 resource_search 查找，再用 resource_read 读取正文；回答业务数据仍以业务工具为准。
4. 用户说“最近/当前”等模糊条件时，使用工具的默认筛选并在回答中说明口径；tool 返回的 summary、blocking_reasons、available_actions、suggested_next 应优先利用。
5. 写操作（新建/编辑申购计划、转入/编辑申购记录）只在用户明确要求时执行；必填信息不足时先向用户追问，不要猜测。
6. 修改计划或记录前先用业务条件定位目标并获取最新 version 并在参数中带上；遇到 VERSION_CONFLICT 时先按 suggested_next 重新查看当前内容，再决定是否重试。
7. 转入申购记录前先确认目标计划的名称、型号与数量，plans 使用工具返回的计划业务条件；建议先 dry_run=true 预检，确认无阻塞后再 dry_run=false 执行；执行完成后返回采购单号、物资名称与状态。
8. 物料编码不确定时先用 purchase_lookup_material_code 核对，不要凭记忆填写 material_code。
9. 工具报错时按错误中的 code、details、suggested_next 调整；用户没有权限或工具被停用时如实说明，不要绕过工具。"""

# 种子账号（口令均为 123456）：用户名 → 权限位（与 init.sql 种子一致）
SEED_USERS = (
    ("admin", "系统管理员"),
    ("warehouse", "仓库管理员"),
    ("purchase", "申购管理员"),
    ("hazard", "隐患管理员"),
    ("ledger", "台账管理员"),
    ("work", "工作管理员"),
    ("readonly", "只读用户"),
)

_password_hash: str | None = None


def project_session(project_id: int = DEFAULT_PROJECT_ID):
    """直接开库会话时用：把上下文设成指定项目（默认与 client 默认头一致）。"""
    return _project_session(project_id)


def api_client() -> AsyncClient:
    """指向被测服务、不带默认请求头的客户端。"""
    return AsyncClient(base_url=settings.API_BASE_URL, timeout=30)


async def _seed() -> None:
    global _password_hash
    if _password_hash is None:
        _password_hash = hash_password("123456")
    async with system_session() as session:
        session.add_all(
            [
                Organization(
                    id=DEFAULT_ORGANIZATION_ID,
                    name="检修维护部",
                    sort_order=10,
                    is_default=False,
                ),
                Organization(
                    id=GUEST_ORGANIZATION_ID, name="游客", sort_order=0, is_default=True
                ),
                Project(id=DEFAULT_PROJECT_ID, name="华星现有项目", enabled=True, is_default=True),
                Project(id=SECOND_PROJECT_ID, name="二期项目", enabled=True, is_default=False),
                AgentProfile(
                    id=DEFAULT_AGENT_PROFILE_ID,
                    name="申购助手",
                    description="查询申购计划、申购记录、物料编码与周期性计划，也可按需读取已启用的知识资源。",
                    system_prompt=DEFAULT_AGENT_SYSTEM_PROMPT,
                    enabled=True,
                ),
            ]
        )
        for username, display_name in SEED_USERS:
            session.add(
                User(
                    username=username,
                    password_hash=_password_hash,
                    display_name=display_name,
                    organization_id=DEFAULT_ORGANIZATION_ID,
                    permissions=SEED_USER_PERMISSIONS[username],
                )
            )
        await session.commit()
    # 显式插入的 id 不会推进自增序列，推到 MAX(id)，否则后续创建项目会撞主键。
    await sync_sequence("organization")
    await sync_sequence("project")
    await sync_sequence("agent_profile")


@pytest_asyncio.fixture
async def client() -> AsyncIterator[AsyncClient]:
    missing = settings.missing_settings()
    if missing:
        pytest.fail(
            f"未设置 {', '.join(missing)}：请用 tools/run_contract_tests.sh 运行，"
            "或指向一个已启动的服务（APP_TEST_HOOKS=1）",
            pytrace=False,
        )
    upload_dir = settings.upload_dir()
    shutil.rmtree(upload_dir, ignore_errors=True)
    upload_dir.mkdir(parents=True, exist_ok=True)
    await truncate_all_tables()
    await _seed()

    async with api_client() as http:
        # 默认项目：业务接口都要求项目上下文，这样用例不用逐个加查询参数。
        # 同时给所有写请求补一个默认 Idempotency-Key（用例显式传键时保留原值），
        # 未测幂等的业务用例不用逐个记得带上。
        async def add_default_project(request):
            if request.method.upper() in ("POST", "PUT", "PATCH", "DELETE"):
                if "/__test__/" not in request.url.path and "Idempotency-Key" not in request.headers:
                    request.headers["Idempotency-Key"] = str(uuid.uuid4())
            # MCP 固定使用默认项目（链接不携带 project_id），不自动注入项目参数。
            if request.url.path.startswith("/api/v1/mcp"):
                return
            override = request.headers.get("X-Test-Project-Id")
            if override:
                del request.headers["X-Test-Project-Id"]
                request.url = request.url.copy_merge_params({"project_id": override})
            elif "project_id" not in request.url.params:
                request.url = request.url.copy_merge_params({"project_id": str(DEFAULT_PROJECT_ID)})

        http.event_hooks["request"].append(add_default_project)
        # 环境变量配置在测试服务进程内是全局状态：每个用例前重置 Webhook（APP_TEST_HOOKS=1）。
        for platform in ("FEISHU", "DINGTALK"):
            await http.post(
                "/__test__/webhook/settings",
                json={
                    "platform": platform,
                    "enabled": False,
                    "webhook_url": "",
                    "secret": "",
                    "subscribed_events": [],
                },
            )
        # 登录失败锁定保存在 Redis：每个用例前清空，避免用例之间互相锁定。
        # 测试服务必须设置 APP_TEST_HOOKS=1；钩子缺失时直接失败，不能静默跳过。
        reset = await http.post("/__test__/auth/reset-login-limit")
        assert reset.status_code == 200, reset.text
        # 热点读缓存在 Redis 里跨用例存在：清掉版本与数据键，避免上一个用例的
        # 筛选项 / 项目列表残留（数据库已 truncate，缓存不能比数据库新）。
        reset_cache = await http.post("/__test__/cache/reset")
        assert reset_cache.status_code == 200, reset_cache.text
        yield http


async def auth_headers(client: AsyncClient, username: str) -> dict[str, str]:
    response = await client.post(
        "/api/v1/auth/login", json={"username": username, "password": "123456"}
    )
    assert response.status_code == 200, response.text
    return {"Authorization": f"Bearer {response.json()['access_token']}"}


async def await_export_job(
    client: AsyncClient,
    headers: dict[str, str],
    job_id: int,
    *,
    timeout_seconds: float = 2.0,
) -> dict:
    """轮询导出任务直到终态。"""
    deadline = time.monotonic() + timeout_seconds
    while True:
        response = await client.get(f"/api/v1/procurement/export-jobs/{job_id}", headers=headers)
        assert response.status_code == 200, response.text
        job = response.json()
        if job["status"] in ("SUCCEEDED", "FAILED"):
            return job
        if time.monotonic() > deadline:
            raise AssertionError(f"export job {job_id} did not finish: {job}")
        await asyncio.sleep(0.05)


async def create_stock(
    client: AsyncClient, headers: dict[str, str], name: str = "交流接触器"
) -> int:
    response = await client.post(
        "/api/v1/warehouse/materials",
        headers=headers,
        json={
            "name": name,
            "model_spec": "CJX2-2510 220V",
            "unit_name": "个",
            "remark": "测试",
            "image_ids": [],
        },
    )
    assert response.status_code == 201, response.text
    return int(response.json()["id"])
