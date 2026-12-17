"""管理端自定义推送渠道：加密回显、事件勾选、测试发送与事件投递。"""

from __future__ import annotations

import json

import httpx
import pytest
from httpx import AsyncClient
from sqlalchemy import select

from tests.conftest import auth_headers, project_session
from tests.go_upstream import (  # noqa: F401  （go_upstream 是 fixture）
    StartUpstream,
    deliver_pending_once,
    go_upstream,
)
from tests.integration.test_hazards import create_hazard, create_type, create_unit
from tests.testkit.models import PushChannel, WebhookDelivery

WEBHOOK_URL = "https://oapi.dingtalk.com/robot/send?access_token=push-channel-token"


@pytest.mark.asyncio
async def test_push_channel_crud_echoes_credentials(client: AsyncClient) -> None:
    admin = await auth_headers(client, "admin")
    events = await client.get("/api/v1/system/push-events", headers=admin)
    assert events.status_code == 200, events.text
    keys = {item["key"] for item in events.json()["events"]}
    assert {"stock.outbound.created", "hazard.created"} <= keys

    created = await client.post(
        "/api/v1/system/push-channels",
        headers=admin,
        json={
            "name": "电气车间钉钉群",
            "platform": "DINGTALK",
            "webhook_url": WEBHOOK_URL,
            "secret": "SECpush-channel-secret",
            "enabled": True,
            "events": ["stock.outbound.created", "hazard.created"],
        },
    )
    assert created.status_code == 201, created.text
    body = created.json()
    # 凭证必须加密入库、读取时回显明文（用户不需要每次重新生成 / 输入）。
    assert body["webhook_url"] == WEBHOOK_URL
    assert body["secret"] == "SECpush-channel-secret"
    assert body["events"] == ["stock.outbound.created", "hazard.created"]

    async with project_session() as session:
        stored = await session.scalar(select(PushChannel).where(PushChannel.id == body["id"]))
        assert stored is not None
        assert stored.webhook_url_enc != WEBHOOK_URL
        assert "push-channel-token" not in stored.webhook_url_enc

    duplicate = await client.post(
        "/api/v1/system/push-channels",
        headers=admin,
        json={
            "name": "电气车间钉钉群",
            "platform": "DINGTALK",
            "webhook_url": WEBHOOK_URL,
            "events": [],
        },
    )
    assert duplicate.status_code == 409, duplicate.text
    assert duplicate.json()["code"] == "DUPLICATE_PUSH_CHANNEL"

    updated = await client.patch(
        f"/api/v1/system/push-channels/{body['id']}",
        headers=admin,
        json={"enabled": False, "events": ["hazard.created"], "version": body["version"]},
    )
    assert updated.status_code == 200, updated.text
    assert updated.json()["enabled"] is False
    assert updated.json()["events"] == ["hazard.created"]

    stale = await client.patch(
        f"/api/v1/system/push-channels/{body['id']}",
        headers=admin,
        json={"enabled": True, "version": body["version"]},
    )
    assert stale.status_code == 409, stale.text
    assert stale.json()["code"] == "VERSION_CONFLICT"

    removed = await client.delete(f"/api/v1/system/push-channels/{body['id']}", headers=admin)
    assert removed.status_code == 204, removed.text


@pytest.mark.asyncio
async def test_push_channel_receives_matching_events(
    client: AsyncClient, go_upstream: StartUpstream
) -> None:
    admin = await auth_headers(client, "admin")
    # 先清掉此前用例留下的待投递事件，避免新渠道收到历史事件。
    assert (await client.post("/api/v1/__test__/events/dispatch")).status_code == 200
    created = await client.post(
        "/api/v1/system/push-channels",
        headers=admin,
        json={
            "name": "隐患推送群",
            "platform": "DINGTALK",
            "webhook_url": WEBHOOK_URL,
            "events": ["hazard.created"],
        },
    )
    assert created.status_code == 201, created.text

    # 测试发送：上游桩返回钉钉成功体。
    captured: list[httpx.Request] = []

    async def handler(request: httpx.Request) -> httpx.Response:
        captured.append(request)
        return httpx.Response(200, json={"errcode": 0, "errmsg": "ok"})

    await go_upstream("webhook", handler)
    tested = await client.post(f"/api/v1/system/push-channels/{created.json()['id']}/test", headers=admin)
    assert tested.status_code == 200, tested.text
    assert tested.json()["status_code"] == 200
    assert captured

    # 隐患登记走领域事件 → dispatcher → 该渠道的 webhook_delivery。
    unit = await create_unit(client, admin, name="推送测试单位")
    hazard_type = await create_type(client, admin, major="推送测试", minor="事件")
    hazard = await create_hazard(
        client,
        admin,
        unit_id=unit["id"],
        type_id=hazard_type["id"],
        description="推送渠道测试隐患",
    )
    dispatched = await client.post("/api/v1/__test__/events/dispatch")
    assert dispatched.status_code == 200, dispatched.text

    async with project_session() as session:
        rows = list(
            (
                await session.scalars(
                    select(WebhookDelivery)
                    .where(WebhookDelivery.channel_id == created.json()["id"])
                    .order_by(WebhookDelivery.id)
                )
            ).all()
        )
    assert len(rows) == 1
    assert rows[0].event_type.value == "hazard.created"
    assert rows[0].payload["data"]["description"] == "推送渠道测试隐患"

    while await deliver_pending_once(client):
        pass
    async with project_session() as session:
        delivered = await session.scalar(
            select(WebhookDelivery.status).where(
                WebhookDelivery.channel_id == created.json()["id"]
            )
        )
    assert delivered is not None
    assert delivered.value == "SUCCEEDED"
