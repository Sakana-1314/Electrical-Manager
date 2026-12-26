from __future__ import annotations

import asyncio
import csv
from io import BytesIO, StringIO

import pytest
import xlwt
from httpx import AsyncClient
from openpyxl import Workbook, load_workbook
from sqlalchemy import select

from tests.conftest import api_client, auth_headers, project_session
from tests.testkit.accounts import grant_permissions
from tests.testkit.models import User


async def warehouse_headers(client: AsyncClient) -> dict[str, str]:
    """华星导入由 huaxing:write 发起（自动带 huaxing:read）；测试操作者补上导入位。"""
    headers = await auth_headers(client, "warehouse")
    async with project_session() as session:
        user_id = await session.scalar(select(User.id).where(User.username == "warehouse"))
        assert user_id is not None
        await grant_permissions(session, user_id, ("huaxing:write",))
    return headers


REPORT_HEADERS = [
    "首次入库日期",
    "货主",
    "仓库",
    "作业状态",
    "库位代码",
    "货品编码",
    "货品名称",
    "型号",
    "单位",
    "数量",
    "包装数量",
    "是否保税",
    "库存状态",
    "生产日期",
    "过期日期",
    "申购人",
    "申购部门",
    "追溯码",
    "子项号名称",
    "唛头号",
]


def build_report(rows: list[list[object]], *, first_header: str = "首次入库日期") -> bytes:
    workbook = Workbook()
    worksheet = workbook.active
    headers = list(REPORT_HEADERS)
    headers[0] = first_header
    worksheet.append(headers)
    for row in rows:
        worksheet.append(row)
    content = BytesIO()
    workbook.save(content)
    workbook.close()
    return content.getvalue()


def build_report_csv(rows: list[list[object]]) -> bytes:
    buffer = StringIO()
    writer = csv.writer(buffer)
    writer.writerow(REPORT_HEADERS)
    for row in rows:
        writer.writerow(row)
    return buffer.getvalue().encode("utf-8")


def build_report_xls(rows: list[list[object]]) -> bytes:
    workbook = xlwt.Workbook()
    worksheet = workbook.add_sheet("Sheet1")
    for column, value in enumerate(REPORT_HEADERS):
        worksheet.write(0, column, value)
    for row_index, row in enumerate(rows, start=1):
        for column, value in enumerate(row):
            worksheet.write(row_index, column, value)
    buffer = BytesIO()
    workbook.save(buffer)
    return buffer.getvalue()


def _row(
    material_code: str,
    name: str,
    *,
    warehouse: str = "P05综合仓",
    model_spec: str = "DN15",
    quantity: int = 25,
    unit: str = "个",
    purchaser: str = "吴冰",
    department: str = "生产调度中心",
    first_inbound_date: str | None = "2022-10-28",
    subitem: str = "201-冶炼主厂房",
) -> list[object]:
    return [
        first_inbound_date,
        "华星P05项目",
        warehouse,
        "正常",
        "HX-I2-05-00",
        material_code,
        name,
        model_spec,
        unit,
        quantity,
        quantity,
        "否",
        "良品",
        None,
        None,
        purchaser,
        department,
        "WJH00650076",
        subitem,
        "-",
    ]


async def _submit_import(
    client: AsyncClient, headers: dict[str, str], filename: str, content: bytes
):
    return await client.post(
        "/api/v1/warehouse/huaxing-inventory/import",
        headers=headers,
        files={"file": (filename, content, "application/octet-stream")},
    )


async def _wait_job(client: AsyncClient, headers: dict[str, str], job_id: int) -> dict[str, object]:
    for _ in range(200):
        response = await client.get(
            f"/api/v1/warehouse/huaxing-inventory/import-jobs/{job_id}", headers=headers
        )
        if response.status_code == 200:
            data = response.json()
            if data["status"] in ("SUCCEEDED", "FAILED"):
                return data
        await asyncio.sleep(0.05)
    raise AssertionError("import job did not reach terminal state in time")


async def _import_ok(
    client: AsyncClient, headers: dict[str, str], content: bytes, filename: str = "stock.xlsx"
) -> None:
    response = await _submit_import(client, headers, filename, content)
    assert response.status_code == 202, response.text
    job = await _wait_job(client, headers, response.json()["id"])
    assert job["status"] == "SUCCEEDED", job


@pytest.mark.asyncio
async def test_warehouse_import_and_search(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    await _import_ok(
        client,
        headers,
        build_report(
            [
                _row("L012-05048", "内丝三通", quantity=54506.04),
                _row(
                    "W004-00003",
                    "稀释剂",
                    warehouse="P06综合仓",
                    department="HXNI冶炼厂",
                    purchaser="夏军",
                    unit="桶",
                    quantity=3,
                ),
                _row("B001-00001", "接线端子", warehouse="P07综合仓"),
            ]
        ),
    )

    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"page_size": 50}
    )
    assert listed.status_code == 200, listed.text
    assert listed.json()["total"] == 3

    by_name = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=headers,
        params={"name": "内丝三通"},
    )
    assert by_name.status_code == 200, by_name.text
    assert by_name.json()["total"] == 1
    item = by_name.json()["items"][0]
    assert item["material_code"] == "L012-05048"
    assert item["first_inbound_date"] == "2022-10-28"
    assert item["warehouse"] == "P05综合仓"
    assert item["name"] == "内丝三通"
    assert item["model_spec"] == "DN15"
    assert item["quantity"] == "54506.04"
    assert item["unit_name"] == "个"
    assert item["purchaser"] == "吴冰"
    assert item["purchase_department"] == "生产调度中心"
    assert item["subitem_no_name"] == "201-冶炼主厂房"

    by_warehouse_removed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"warehouse": "P06"}
    )
    # 仓库筛选已移除：未知参数被忽略，仍返回全部数据。
    assert by_warehouse_removed.status_code == 200
    assert by_warehouse_removed.json()["total"] == 3

    # 申购部门为下拉多选，按精确值匹配。
    by_department = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=headers,
        params={"purchase_department": "HXNI冶炼厂"},
    )
    assert by_department.json()["total"] == 1
    assert by_department.json()["items"][0]["material_code"] == "W004-00003"

    # | 分隔多值做 OR：生产调度中心（2 条）+ HXNI冶炼厂（1 条）。
    by_departments = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=headers,
        params={"purchase_department": "生产调度中心|HXNI冶炼厂"},
    )
    assert by_departments.json()["total"] == 3

    # 申购人同为下拉多选精确匹配。
    by_purchasers = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"purchaser": "吴冰|夏军"}
    )
    assert by_purchasers.json()["total"] == 3

    no_match = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"name": "不存在"}
    )
    assert no_match.json()["items"] == []

    # 筛选下拉选项：申购部门/申购人 distinct 去空。
    options = await client.get("/api/v1/warehouse/huaxing-inventory/filter-options", headers=headers)
    assert options.status_code == 200, options.text
    assert options.json()["purchase_departments"] == ["HXNI冶炼厂", "生产调度中心"]
    assert options.json()["purchasers"] == ["吴冰", "夏军"]


@pytest.mark.asyncio
async def test_import_replaces_existing_rows(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    await _import_ok(
        client,
        headers,
        build_report([_row("Y001", "按钮"), _row("Y002", "接触器")]),
    )
    await _import_ok(
        client,
        headers,
        build_report([_row("Y999", "替换件")]),
    )
    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"page_size": 50}
    )
    assert listed.json()["total"] == 1
    assert listed.json()["items"][0]["material_code"] == "Y999"


@pytest.mark.asyncio
async def test_header_alias_first_inbound_time(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    await _import_ok(
        client,
        headers,
        build_report([_row("Y001", "按钮")], first_header="首次入库时间"),
    )
    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"material_code": "Y001"}
    )
    assert listed.json()["total"] == 1


@pytest.mark.asyncio
async def test_import_deduplicates_fully_identical_rows(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    dup = _row("Y001", "按钮")
    await _import_ok(
        client,
        headers,
        build_report([dup, dup, dup, _row("Y002", "接触器")]),
    )
    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"page_size": 50}
    )
    assert listed.status_code == 200, listed.text
    assert listed.json()["total"] == 2
    # 完全相同行只保留一条；跨引用行数不受影响。
    by_code = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"material_code": "Y001"}
    )
    assert by_code.json()["total"] == 1


@pytest.mark.asyncio
async def test_missing_headers_marks_job_failed(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    workbook = Workbook()
    worksheet = workbook.active
    worksheet.append(["编码", "名称"])  # 缺大部分必需列
    worksheet.append(["Y001", "按钮"])
    content = BytesIO()
    workbook.save(content)
    workbook.close()
    response = await _submit_import(client, headers, "bad.xlsx", content.getvalue())
    assert response.status_code == 202, response.text
    job = await _wait_job(client, headers, response.json()["id"])
    assert job["status"] == "FAILED"
    assert job["error_code"] == "HUAXING_IMPORT_HEADERS_MISSING"


@pytest.mark.asyncio
async def test_export_batch_query_only_selected_rows(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    await _import_ok(
        client,
        headers,
        build_report(
            [
                _row("Q001", "按钮"),
                _row("Q002", "接触器"),
                _row("Q003", "继电器"),
            ]
        ),
    )
    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"page_size": 50}
    )
    assert listed.status_code == 200, listed.text
    ids = {item["material_code"]: item["id"] for item in listed.json()["items"]}

    # 只导出勾选的两行，按勾选顺序输出单列 xlsx：首行「物料编码」，其后每行一个编码。
    response = await client.post(
        "/api/v1/warehouse/huaxing-inventory/export-batch-query",
        headers=headers,
        json={"ids": [ids["Q003"], ids["Q001"]]},
    )
    assert response.status_code == 200, response.text
    assert (
        response.headers["content-type"]
        == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
    )
    sheet = load_workbook(BytesIO(response.content)).active
    assert sheet.max_column == 1
    assert sheet["A1"].value == "物料编码"
    assert [sheet["A2"].value, sheet["A3"].value] == ["Q003", "Q001"]
    assert sheet["A4"].value is None

    # 只读用户（huaxing:read）也可以导出。
    readonly_headers = await auth_headers(client, "readonly")
    readonly_export = await client.post(
        "/api/v1/warehouse/huaxing-inventory/export-batch-query",
        headers=readonly_headers,
        json={"ids": [ids["Q002"]]},
    )
    assert readonly_export.status_code == 200, readonly_export.text

    # 空列表 / 重复 id 按契约校验拒绝。
    empty = await client.post(
        "/api/v1/warehouse/huaxing-inventory/export-batch-query",
        headers=headers,
        json={"ids": []},
    )
    assert empty.status_code == 422, empty.text
    duplicate = await client.post(
        "/api/v1/warehouse/huaxing-inventory/export-batch-query",
        headers=headers,
        json={"ids": [ids["Q001"], ids["Q001"]]},
    )
    assert duplicate.status_code == 422, duplicate.text


@pytest.mark.asyncio
async def test_import_permissions(client: AsyncClient) -> None:
    readonly_headers = await auth_headers(client, "readonly")
    purchase_headers = await auth_headers(client, "purchase")
    content = build_report([_row("Y001", "按钮")])

    listed = await client.get("/api/v1/warehouse/huaxing-inventory", headers=readonly_headers)
    assert listed.status_code == 200

    readonly_import = await _submit_import(client, readonly_headers, "stock.xlsx", content)
    assert readonly_import.status_code == 403

    purchase_import = await _submit_import(client, purchase_headers, "stock.xlsx", content)
    assert purchase_import.status_code == 403


@pytest.mark.asyncio
async def test_import_rejects_unsupported_extension(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    response = await _submit_import(client, headers, "stock.txt", b"not excel")
    assert response.status_code == 400
    assert response.json()["code"] == "UNSUPPORTED_EXCEL_FILE"


@pytest.mark.asyncio
async def test_import_csv(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    response = await _submit_import(
        client, headers, "stock.csv", build_report_csv([_row("C001", "按钮")])
    )
    assert response.status_code == 202, response.text
    job = await _wait_job(client, headers, response.json()["id"])
    assert job["status"] == "SUCCEEDED", job
    assert job["result"]["imported_count"] == 1

    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"material_code": "C001"}
    )
    assert listed.status_code == 200, listed.text
    assert listed.json()["total"] == 1
    assert listed.json()["items"][0]["material_code"] == "C001"


@pytest.mark.asyncio
async def test_import_xls(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    response = await _submit_import(
        client, headers, "stock.xls", build_report_xls([_row("X001", "接触器")])
    )
    assert response.status_code == 202, response.text
    job = await _wait_job(client, headers, response.json()["id"])
    assert job["status"] == "SUCCEEDED", job
    assert job["result"]["imported_count"] == 1

    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"material_code": "X001"}
    )
    assert listed.status_code == 200, listed.text
    assert listed.json()["items"][0]["material_code"] == "X001"


@pytest.mark.asyncio
async def test_filter_by_model_spec(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    await _import_ok(
        client,
        headers,
        build_report(
            [
                _row("M001", "接触器", model_spec="CJX2-2510"),
                _row("M002", "接触器", model_spec="CJX2-1210"),
            ]
        ),
    )
    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"model_spec": "CJX2-25"}
    )
    assert listed.status_code == 200, listed.text
    assert listed.json()["total"] == 1
    assert listed.json()["items"][0]["material_code"] == "M001"


@pytest.mark.asyncio
async def test_filter_code_or_and_cross_field_and(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    await _import_ok(
        client,
        headers,
        build_report(
            [
                _row("L012-05048", "内丝三通", model_spec="DN15"),
                _row("W004-00003", "稀释剂", model_spec="25L", quantity=3),
                _row("L013-05048", "内丝弯头", model_spec="DN15"),
            ]
        ),
    )
    # 同一输入框内用 | 分隔多关键词按 OR 匹配：命中两条含 L012/L013 的编码。
    by_code_or = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=headers,
        params={"material_code": "L012|L013"},
    )
    assert by_code_or.status_code == 200, by_code_or.text
    assert by_code_or.json()["total"] == 2

    # 名称框内 OR：命中 内丝三通/内丝弯头 两条。
    by_name_or = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"name": "内丝三通|内丝弯头"}
    )
    assert by_name_or.json()["total"] == 2

    # 不同输入框之间按 AND：编码 L012 且名称 内丝三通 → 仅一条。
    by_and = await client.get(
        "/api/v1/warehouse/huaxing-inventory",
        headers=headers,
        params={"material_code": "L012", "name": "内丝三通"},
    )
    assert by_and.status_code == 200, by_and.text
    assert by_and.json()["total"] == 1
    assert by_and.json()["items"][0]["material_code"] == "L012-05048"


@pytest.mark.asyncio
async def test_filter_by_first_inbound_date_range(client: AsyncClient) -> None:
    headers = await warehouse_headers(client)
    await _import_ok(
        client,
        headers,
        build_report(
            [
                _row("D001", "早期入库", first_inbound_date="2022-10-28"),
                _row("D002", "区间内入库", first_inbound_date="2023-05-01"),
                _row("D003", "最新入库", first_inbound_date="2024-12-31"),
                _row("D004", "日期缺失", first_inbound_date=None),
            ]
        ),
    )

    async def search(**params: str) -> dict[str, object]:
        response = await client.get("/api/v1/warehouse/huaxing-inventory", headers=headers, params=params)
        assert response.status_code == 200, response.text
        return response.json()

    async def codes(**params: str) -> list[str]:
        payload = await search(page_size="50", **params)
        return [item["material_code"] for item in payload["items"]]

    # 无日期条件：4 条全部返回，日期缺失的行也可见。
    assert len(await codes()) == 4

    # 只填起点：2023-01-01 之后的 2 条（闭区间，起点当天也算命中）。
    assert await codes(date_from="2023-01-01") == ["D002", "D003"]
    assert await codes(date_from="2023-05-01") == ["D002", "D003"]

    # 只填终点：2023-12-31 及之前的 2 条。
    assert await codes(date_to="2023-12-31") == ["D001", "D002"]

    # 两端都填：闭区间命中，起点=终点时仅命中当天那一条。
    assert await codes(date_from="2022-10-28", date_to="2024-12-31") == ["D001", "D002", "D003"]
    assert await codes(date_from="2023-05-01", date_to="2023-05-01") == ["D002"]

    # 日期缺失的行不参与区间匹配：任何一端有值都被排除。
    assert "D004" not in await codes(date_from="2000-01-01")
    assert "D004" not in await codes(date_to="2099-12-31")
    assert len(await codes(date_from="2000-01-01", date_to="2099-12-31")) == 3

    # 起点晚于终点：空结果而不是报错。
    assert await codes(date_from="2024-01-01", date_to="2023-01-01") == []

    # 与其它筛选条件按 AND 组合。
    assert await codes(date_from="2022-10-28", date_to="2023-12-31", name="区间内入库") == ["D002"]

    # 非法日期由契约校验拦下。
    invalid = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=headers, params={"date_from": "2023/05/01"}
    )
    assert invalid.status_code == 422, invalid.text


FEED_ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
PREFIX_ALPHABET = "!#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[]^_`abcdefghijklmnopqrstuvwxyz{|}~"


def _decode_periodic_feed(payload: dict[str, object]) -> tuple[str, list[dict[str, object]]]:
    """按契约格式（v1）解码紧凑数据体：front-coding 字典 + 逐行位流。"""
    assert payload["v"] == 1, payload["v"]
    fields = payload["f"]
    dicts: list[list[str | None]] = []
    for entries in payload["d"]:
        values: list[str | None] = [None]
        prev = ""
        for entry in entries:
            assert isinstance(entry, str) and entry
            first = PREFIX_ALPHABET.index(entry[0])
            pos = 1
            if first == 91:
                q = PREFIX_ALPHABET.index(entry[1])
                r = PREFIX_ALPHABET.index(entry[2])
                prefix_len = 91 + q * 92 + r
                pos = 3
            else:
                prefix_len = first
            assert prefix_len <= len(prev)
            value = prev[:prefix_len] + entry[pos:]
            values.append(value)
            prev = value
        dicts.append(values)

    widths: list[int] = []
    for values in dicts:
        width = 1
        while (1 << width) < len(values):
            width += 1
        widths.append(width)

    bit_text = "".join(f"{FEED_ALPHABET.index(ch):06b}" for ch in str(payload["r"]))
    pos = 0
    rows: list[dict[str, object]] = []
    ids = payload.get("i")
    for row_index in range(int(payload["n"])):
        row: dict[str, object] = {}
        for fi, field in enumerate(fields):
            width = widths[fi]
            index = int(bit_text[pos : pos + width], 2)
            pos += width
            row[field] = dicts[fi][index]
        row["id"] = ids[row_index] if ids else int(payload["b"]) + row_index
        rows.append(row)
    return str(payload["t"]), rows


@pytest.mark.asyncio
async def test_periodic_feed_and_token(client: AsyncClient) -> None:
    readonly_headers = await auth_headers(client, "readonly")
    purchase_headers = await auth_headers(client, "purchase")
    warehouse = await warehouse_headers(client)

    # 获取令牌：必须登录且有 huaxing:read。
    unauthenticated_token = await client.get(
        "/api/v1/warehouse/huaxing-inventory/periodic-token"
    )
    assert unauthenticated_token.status_code == 401, unauthenticated_token.text
    forbidden_token = await client.get(
        "/api/v1/warehouse/huaxing-inventory/periodic-token", headers=purchase_headers
    )
    assert forbidden_token.status_code == 403, forbidden_token.text
    token_response = await client.get(
        "/api/v1/warehouse/huaxing-inventory/periodic-token", headers=readonly_headers
    )
    assert token_response.status_code == 200, token_response.text
    token_body = token_response.json()
    token = token_body["token"]
    assert isinstance(token, str) and token
    assert token_body["expires_at"]

    async with api_client() as anon:
        # 缺少 / 伪造 / 篡改 token 均按 401 拒绝。
        missing = await anon.get("/api/v1/warehouse/huaxing-inventory/periodic-feed")
        assert missing.status_code == 401, missing.text
        invalid = await anon.get(
            "/api/v1/warehouse/huaxing-inventory/periodic-feed", params={"token": "not-valid"}
        )
        assert invalid.status_code == 401, invalid.text
        assert invalid.json()["code"] == "INVALID_TOKEN"
        tampered_token = ("A" if token[0] != "A" else "B") + token[1:]
        tampered = await anon.get(
            "/api/v1/warehouse/huaxing-inventory/periodic-feed",
            params={"token": tampered_token},
        )
        assert tampered.status_code == 401, tampered.text

        # 空库也能返回合法载荷（n=0、无导入时间）。
        empty = await anon.get(
            "/api/v1/warehouse/huaxing-inventory/periodic-feed",
            params={"token": token, "appid": "wx-test", "timestamp": 1766726400000},
        )
        assert empty.status_code == 200, empty.text
        empty_last_import, empty_rows = _decode_periodic_feed(empty.json())
        assert empty_rows == []
        assert empty_last_import == ""

    # 导入几行（包含 null、空串与特殊字符）后校验下载数据与列表接口一致。
    special_row = _row("S001-001", "特殊件", model_spec='含"引号"与\反斜杠', unit="", purchaser=None, department=None, subitem=None)
    null_date_row = _row("S002-002", "无日期", first_inbound_date=None)
    await _import_ok(
        client,
        warehouse,
        build_report([_row("L012-05048", "内丝三通", quantity=54506.04), special_row, null_date_row]),
    )

    listed = await client.get(
        "/api/v1/warehouse/huaxing-inventory", headers=warehouse, params={"page_size": 50}
    )
    assert listed.status_code == 200, listed.text
    expected_items = listed.json()["items"]
    last_import = await client.get(
        "/api/v1/warehouse/huaxing-inventory/last-import", headers=warehouse
    )
    assert last_import.status_code == 200, last_import.text

    async with api_client() as anon:
        feed = await anon.get(
            "/api/v1/warehouse/huaxing-inventory/periodic-feed",
            params={"token": token, "appid": "wx-test", "timestamp": 1766726400000},
        )
    assert feed.status_code == 200, feed.text
    assert feed.headers["content-type"].startswith("application/json")
    assert feed.headers.get("cache-control") == "no-store"
    assert len(feed.content) <= 256 * 1024
    feed_last_import, decoded_rows = _decode_periodic_feed(feed.json())
    assert feed_last_import == last_import.json()["last_import_at"]
    assert decoded_rows == expected_items
