"""写接口幂等：同一 Idempotency-Key 重放原响应，不同请求体拒绝复用。"""

from __future__ import annotations

import uuid

import pytest
from httpx import AsyncClient

from tests.conftest import api_client, auth_headers


async def _setup_dictionaries(client: AsyncClient, admin: dict[str, str]) -> tuple[int, int]:
    unit = await client.post(
        "/api/v1/hazards/units",
        headers=admin,
        json={"name": "电气车间", "person": "李建军"},
    )
    hazard_type = await client.post(
        "/api/v1/hazards/types",
        headers=admin,
        json={"major": "电气设备", "minor": "绝缘破损"},
    )
    assert unit.status_code == 201, unit.text
    assert hazard_type.status_code == 201, hazard_type.text
    return int(unit.json()["id"]), int(hazard_type.json()["id"])


async def test_idempotency_key_replays_original_response(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    unit_id, type_id = await _setup_dictionaries(client, admin)
    key = str(uuid.uuid4())
    payload = {
        "description": "3 号配电柜电缆绝缘破损",
        "hazard_unit_id": unit_id,
        "hazard_type_id": type_id,
    }
    headers = {**admin, "Idempotency-Key": key}

    first = await client.post("/api/v1/hazards", headers=headers, json=payload)
    assert first.status_code == 201, first.text
    assert first.headers.get("Idempotent-Replay") is None

    second = await client.post("/api/v1/hazards", headers=headers, json=payload)
    assert second.status_code == 201, second.text
    assert second.headers.get("Idempotent-Replay") == "true"
    assert second.json()["id"] == first.json()["id"]

    listed = await client.get(
        "/api/v1/hazards", headers=admin, params={"keyword": payload["description"]}
    )
    assert listed.status_code == 200, listed.text
    assert listed.json()["total"] == 1

    # 同一个键换了请求体：必须拒绝，避免把上一次的结果当成这一次的。
    changed = await client.post(
        "/api/v1/hazards",
        headers=headers,
        json={**payload, "description": "另一条隐患"},
    )
    assert changed.status_code == 409, changed.text
    assert changed.json()["code"] == "IDEMPOTENCY_KEY_REUSED"


async def test_idempotent_replay_keeps_error_status(client: AsyncClient) -> None:
    """业务校验失败的请求不保存占位：修正后可用同一个键重试。"""
    admin = await auth_headers(client, "admin")
    key = str(uuid.uuid4())
    headers = {**admin, "Idempotency-Key": key}
    invalid = await client.post(
        "/api/v1/hazards",
        headers=headers,
        json={"description": "缺少责任单位与隐患类型"},
    )
    assert invalid.status_code == 422, invalid.text

    unit_id, type_id = await _setup_dictionaries(client, admin)
    fixed = await client.post(
        "/api/v1/hazards",
        headers=headers,
        json={
            "description": "修正后的隐患",
            "hazard_unit_id": unit_id,
            "hazard_type_id": type_id,
        },
    )
    assert fixed.status_code == 201, fixed.text


@pytest.mark.asyncio
async def test_write_requires_idempotency_key(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    async with api_client() as bare:
        missing = await bare.post(
            "/api/v1/hazards",
            headers=admin,
            json={
                "description": "缺少 Idempotency-Key",
                "hazard_unit_id": 1,
                "hazard_type_id": 1,
            },
        )
    assert missing.status_code == 400, missing.text
    assert missing.json()["code"] == "IDEMPOTENCY_KEY_REQUIRED"


@pytest.mark.asyncio
async def test_multipart_upload_idempotency_replays_original_response(
    client: AsyncClient,
) -> None:
    import base64

    png = base64.b64decode(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8AAAwAB/AF+7gAAAABJRU5ErkJggg=="
    )
    headers = await auth_headers(client, "warehouse")
    keyed = {**headers, "Idempotency-Key": "upload-replay-key-1"}
    first = await client.post(
        "/api/v1/files/images",
        headers=keyed,
        files={"file": ("upload-replay.png", png, "image/png")},
    )
    assert first.status_code == 201, first.text
    second = await client.post(
        "/api/v1/files/images",
        headers=keyed,
        files={"file": ("upload-replay.png", png, "image/png")},
    )
    assert second.status_code == 201, second.text
    assert second.headers.get("Idempotent-Replay") == "true"
    assert second.json()["id"] == first.json()["id"]
