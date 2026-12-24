"""申购接口依赖顺序：未登录请求先鉴权，不能通过项目参数探测项目是否存在。"""

from __future__ import annotations

import pytest
from httpx import AsyncClient


@pytest.mark.asyncio
@pytest.mark.parametrize(
    ("method", "path", "body"),
    [
        ("GET", "/api/v1/procurement/plans", None),
        ("PATCH", "/api/v1/procurement/plans/1", {"version": 1}),
        ("POST", "/api/v1/procurement/plan-templates/1/generate", {}),
        ("POST", "/api/v1/procurement/plan-templates/batch-generate", {"template_ids": [1]}),
        ("GET", "/api/v1/procurement/records", None),
        ("POST", "/api/v1/procurement/record-sync/trace/ANY", {}),
    ],
)
async def test_anonymous_project_param_returns_unauthorized_first(
    client: AsyncClient, method: str, path: str, body: dict | None
) -> None:
    response = await client.request(
        method,
        path,
        params={"project_id": "999999"},
        json=body,
    )
    assert response.status_code == 401, response.text
    assert response.json()["code"] == "UNAUTHORIZED"
