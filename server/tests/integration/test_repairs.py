"""检修接口基础校验测试。"""

from __future__ import annotations

import pytest
from httpx import AsyncClient

from tests.conftest import auth_headers


@pytest.mark.asyncio
async def test_repair_list_accepts_empty_status(client: AsyncClient) -> None:
    headers = await auth_headers(client, "admin")
    response = await client.get("/api/v1/repairs", headers=headers, params={"status": ""})
    assert response.status_code == 200, response.text
    assert response.json()["items"] == []
