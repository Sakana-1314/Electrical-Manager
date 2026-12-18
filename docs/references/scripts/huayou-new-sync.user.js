// ==UserScript==
// @name         华友印尼数据平台同步脚本
// @namespace    https://materials-manager.qcloud.19890605.xyz/
// @version      4.4.4
// @description  从华友印尼数据平台“物料申购跟踪”同步采购人、申购人、状态、合同号、合同签订日期、采购单价、集港日期、集港港口和船名（按申购单号整单查询、整单批量回写，平台每 1 秒至多查询 1 次），并可从“物料编码”报表导出整表同步本系统物料编码库（自动排除名称以 (停) 结尾的停用编码）；支持把抓包的物资平台 JWT 写入平台站点登录态 cookie（fine_auth_token）。本系统登录态通过网页弹窗授权获取，无需手工粘贴令牌；物资平台可粘贴抓包 JWT 或自行登录。
// @match        http://43.154.152.157:8080/*
// @updateURL    https://raw.githubusercontent.com/Sakana-1314/Electrical-Manager/main/docs/references/scripts/huayou-new-sync.user.js
// @downloadURL  https://raw.githubusercontent.com/Sakana-1314/Electrical-Manager/main/docs/references/scripts/huayou-new-sync.user.js
// @connect      electrical.yangrucheng.top
// @connect      electrical.797966.xyz
// @connect      43.154.152.157
// @grant        GM_xmlhttpRequest
// @grant        GM_getValue
// @grant        GM_setValue
// @grant        GM_deleteValue
// @grant        GM_openInTab
// @grant        GM_registerMenuCommand
// @run-at       document-idle
// ==/UserScript==

(() => {
  "use strict";

  const PLATFORM_ORIGIN = "http://43.154.152.157:8080";
  const PLATFORM_BASE = `${PLATFORM_ORIGIN}/webroot/decision`;
  // 自研系统前后端分离：前端域名只用于打开登录授权页，接口直接请求后端域名。
  // 登录态通过「网页弹窗授权」交接，不再让用户手工粘贴接口令牌，也不在设置里填写域名。
  const FRONTEND_ORIGIN = "https://electrical.yangrucheng.top";
  const API_BASE = "https://electrical.797966.xyz/api/v1";
  const AUTH_TIMEOUT_MS = 5 * 60 * 1000;
  const AUTH_WINDOW_WIDTH = 460;
  const AUTH_WINDOW_HEIGHT = 760;
  // 同步字段白名单：按后端支持能力动态拼装（见 activeSyncFields）。
  // 集港日期 / 集港港口是单据级字段，后端白名单早于本脚本支持，故直接放进基础字段。
  const BASE_SYNC_FIELDS =
    "contract_no,vessel_no,salesperson,status,consolidation_date,consolidation_port";
  const SIGN_DATE_FIELD = "contract_sign_date";
  const UNIT_PRICE_FIELD = "unit_price";
  const PURCHASE_RESPONSIBLE_FIELD = "purchase_responsible";
  // 平台“物料申购跟踪”报表里的合同签订日期列。列名来自真实 HAR（page/data）：
  // 该报表第 32 列（1-based）紧跟“采购合同号”之后，表头文本为「合同签订时间」；
  // 其余候选用于兼容平台模板的轻微改名。
  const CONTRACT_SIGN_DATE_COLUMNS = [
    "合同签订时间",
    "合同签订日期",
    "签订日期",
    "合同日期",
  ];
  // 平台“物料申购跟踪”报表里的采购单价列。真实 HAR（page/data）中表头文本是
  // 「采购单价\nCNY」——`\n` 是字面反斜杠 + n 两个字符（不是换行），故除精确匹配外还按
  // 「采购单价」前缀兜底，兼容平台在列名后追加币种/单位后缀。
  const UNIT_PRICE_COLUMNS = ["采购单价", "采购单价\\nCNY", "单价"];
  // 平台报表里的集港信息列（真实 HAR 表头：`国内集港日期`、`国内港口`），
  // 对应本系统申购单头的 `consolidation_date` / `consolidation_port`（单据级，只补空值）。
  const CONSOLIDATION_DATE_COLUMNS = ["国内集港日期", "集港日期", "到港日期"];
  const CONSOLIDATION_PORT_COLUMNS = ["国内港口", "集港港口", "集港口岸"];
  // 平台报表里的入库时间列。只有该列有有效日期才认为实际发生了入库：
  // 平台可能只登记了「入库数量」而没写入库时间（物资可能仍在发运途中），
  // 这种行不能据此判定为已入库 / 部分入库。
  const INBOUND_TIME_COLUMNS = ["入库时间", "入库日期"];
  // 报表解析（worker 页内）命中的列名；空表示该报表没有对应列。
  let contractSignDateColumn = "";
  let unitPriceColumn = "";
  let consolidationDateColumn = "";
  let consolidationPortColumn = "";
  let inboundTimeColumn = "";
  // 服务端是否支持新增同步字段：被拒（旧后端）时各自置 false，自动降级为旧字段列表。
  let signDateSyncSupported = true;
  let unitPriceSyncSupported = true;
  let purchaseResponsibleSyncSupported = true;
  const activeSyncFields = () =>
    [
      BASE_SYNC_FIELDS,
      ...(signDateSyncSupported ? [SIGN_DATE_FIELD] : []),
      ...(unitPriceSyncSupported ? [UNIT_PRICE_FIELD] : []),
      ...(purchaseResponsibleSyncSupported ? [PURCHASE_RESPONSIBLE_FIELD] : []),
    ].join(",");
  const VIEWLET =
    "%252F%25E6%2595%25B0%25E6%258D%25AE%25E5%2588%2586%25E6%259E%2590" +
    "%252F%25E4%25BB%2593%25E5%2582%25A8%25E7%25AE%25A1%25E7%2590%2586" +
    "%252F%25E7%2589%25A9%25E6%2596%2599%25E7%2594%25B3%25E8%25B4%25AD" +
    "%252F%25E7%2589%25A9%25E6%2596%2599%25E7%2594%25B3%25E8%25B4%25AD%25E8%25B7%259F%25E8%25B8%25AA.cpt";
  // “物料编码”报表模板路径（数据分析/仓储管理/库存查询/物料编码.cpt），同样按双层 URL 编码传给平台。
  const MATERIAL_CODE_VIEWLET = encodeURIComponent(
    encodeURIComponent("/数据分析/仓储管理/库存查询/物料编码.cpt"),
  );
  const PREFIX = "huaxing_tracking_sync_";
  const TASK_KEY = `${PREFIX}task`;
  const RESPONSE_PREFIX = `${PREFIX}response_`;
  const PROGRESS_SUFFIX = "_progress";
  const WORKER_PARAM = "huaxingSyncTask";
  // 平台限频：任意两次报表查询（每个申购单号一次）之间固定间隔 1 秒。
  const MIN_PLATFORM_GAP_MS = 1000;
  // 自动模式在凌晨窗口内重复触发的最小间隔（不再提供设置项）。
  const AUTO_RUN_INTERVAL_MS = 10 * 60 * 1000;
  const REPORT_LOAD_DEADLINE_MS = 60000;
  const ORDER_QUERY_DEADLINE_MS = 120000;
  // 物料编码整表导出 + 上传导入的等待上限；平台同一 IP 导出限流约 60 秒，失败会等待后重试一次。
  const MATERIAL_EXPORT_DEADLINE_MS = 5 * 60 * 1000;
  const EXPORT_RATE_LIMIT_WAIT_MS = 65 * 1000;
  const ORDER_TARGETS_PAGE_SIZE = 200;
  const defaults = {
    // 网页弹窗授权拿到的会话（JWT）：只存脚本管理器私有存储，不写页面 localStorage。
    sessionToken: "",
    sessionUsername: "",
    // 抓包得到的物资平台 JWT：保存后写入平台站点 cookie fine_auth_token 作为网页登录态。
    platformJwt: "",
    // 当前项目 id（0 = 未选择）：后端按项目隔离申购数据，业务接口都要带 ?project_id=。
    projectId: 0,
    minPurchaseOrderNo: "P05SG0300",
    autoEnabled: false,
    dryRun: false,
    minimized: false,
    panelRight: 20,
    panelBottom: 20,
  };

  const key = (name) => `${PREFIX}${name}`;
  const loadConfig = () =>
    Object.fromEntries(
      Object.entries(defaults).map(([name, value]) => [
        name,
        GM_getValue(key(name), value),
      ]),
    );
  const saveConfig = (values) => {
    config = { ...config, ...values };
    Object.entries(config).forEach(([name, value]) =>
      GM_setValue(key(name), value),
    );
  };
  const saveField = (name, value) => {
    config = { ...config, [name]: value };
    GM_setValue(key(name), value);
  };
  // 当前项目 id（0 = 未选择）：本地同步状态（翻页游标、3 天冷却记录）一律按项目隔离。
  const projectStateId = () => Number(config.projectId) || 0;
  const int = (value, fallback, min, max) => {
    const parsed = Number.parseInt(String(value), 10);
    return Number.isFinite(parsed)
      ? Math.min(max, Math.max(min, parsed))
      : fallback;
  };
  const clean = (value) =>
    String(value ?? "")
      .replace(/\s+/g, " ")
      .trim();
  const joined = (values) => {
    const value = [...new Set(values.map(clean).filter(Boolean))].join(" / ");
    return value.length <= 128 ? value : `${value.slice(0, 127)}…`;
  };
  // —— 物资平台登录态写入（抓包 JWT → cookie fine_auth_token）——
  // 平台前端/后端用 cookie `fine_auth_token` 作为登录态（DecCst.Cookie.TOKEN，BI.Cache.getCookie），
  // 公司不提供账号密码时，用户可以把抓包的 JWT 粘贴到设置里，由脚本写入平台站点 cookie。
  const PLATFORM_JWT_COOKIE = "fine_auth_token";
  const PLATFORM_JWT_RELOAD_GUARD = "huaxing_platform_jwt_reloaded";
  const normalizePlatformJwt = (value) => {
    let text = String(value ?? "").replace(/\s+/g, "");
    text = text.replace(/^["']|["']$/g, "");
    return text
      .replace(/^authorization:bearer/i, "")
      .replace(/^bearer/i, "")
      .replace(/^fine_auth_token=/i, "");
  };
  const decodePlatformJwtPayload = (token) => {
    const parts = token.split(".");
    if (parts.length !== 3) return null;
    try {
      const base64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
      const padded = base64 + "=".repeat((4 - (base64.length % 4)) % 4);
      const binary = atob(padded);
      const bytes = Uint8Array.from(binary, (ch) => ch.charCodeAt(0));
      const payload = JSON.parse(new TextDecoder().decode(bytes));
      return payload && typeof payload === "object" ? payload : null;
    } catch {
      return null;
    }
  };
  const platformJwtStatus = (raw) => {
    const token = normalizePlatformJwt(raw);
    if (!token) return null;
    const payload = decodePlatformJwtPayload(token);
    if (!payload) return null;
    const exp = Number(payload.exp) || 0;
    const now = Math.floor(Date.now() / 1000);
    const expired = exp > 0 && exp <= now;
    return {
      token,
      payload,
      exp,
      expired,
      maxAge: exp > now ? exp - now : 0,
    };
  };
  const formatPlatformJwtExpiry = (exp) =>
    exp
      ? new Date(exp * 1000).toLocaleString("zh-CN", { hour12: false })
      : "";
  const writePlatformJwtCookie = (raw) => {
    const status = platformJwtStatus(raw);
    if (!status) return { ok: false, error: "平台 JWT 格式无效（应为三段式 JWT）" };
    if (status.expired) {
      return {
        ok: false,
        expired: true,
        exp: status.exp,
        error: "平台 JWT 已过期",
      };
    }
    const parts = [
      `${PLATFORM_JWT_COOKIE}=${encodeURIComponent(status.token)}`,
      "path=/",
      ...(status.maxAge > 0 ? [`max-age=${status.maxAge}`] : []),
      "SameSite=Lax",
    ];
    const cookie = parts.join("; ");
    const targets = [document];
    try {
      if (typeof unsafeWindow !== "undefined" && unsafeWindow.document)
        targets.push(unsafeWindow.document);
    } catch {}
    let written = false;
    for (const doc of targets) {
      try {
        // 清掉可能残留的子路径同名 cookie，避免旧登录态盖住新写入的值。
        doc.cookie = `${PLATFORM_JWT_COOKIE}=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/webroot/decision`;
        doc.cookie = cookie;
        written = true;
      } catch {}
    }
    if (!written) return { ok: false, error: "浏览器禁止写入 cookie" };
    return { ok: true, exp: status.exp };
  };
  const applyPlatformJwt = (raw, { previous = "", reloadOnLogin = false } = {}) => {
    const token = normalizePlatformJwt(raw);
    if (!token) return { ok: false, error: "平台 JWT 为空" };
    const result = writePlatformJwtCookie(token);
    if (!result.ok) return result;
    const expiry = result.exp
      ? `，有效期至 ${formatPlatformJwtExpiry(result.exp)}`
      : "";
    log(`已写入平台站点登录态（cookie ${PLATFORM_JWT_COOKIE}${expiry}）`, "success");
    if (
      reloadOnLogin &&
      token !== previous &&
      location.pathname.startsWith("/webroot/decision/login")
    ) {
      location.reload();
      return { ...result, reloaded: true };
    }
    return result;
  };
  const syncPlatformJwtOnLoad = () => {
    const stored = normalizePlatformJwt(GM_getValue(key("platformJwt"), ""));
    if (!stored) return;
    const current = platformJwtStatus(cookieValue(PLATFORM_JWT_COOKIE));
    if (current && !current.expired) return;
    const result = writePlatformJwtCookie(stored);
    if (!result.ok) return;
    if (!location.pathname.startsWith("/webroot/decision/login")) return;
    try {
      if (sessionStorage.getItem(PLATFORM_JWT_RELOAD_GUARD) === "1") return;
      sessionStorage.setItem(PLATFORM_JWT_RELOAD_GUARD, "1");
      location.reload();
    } catch {}
  };
  // 报表里的日期列解析为 ISO 日期（YYYY-MM-DD）：平台可能给「2026-08-20」「2026/8/20」
  // 「2026年8月20日」「2026-08-20 00:00:00」或「20260820」，后端只接受 ISO 日期。
  // 无法识别的值（如平台返回未格式化的日期序列号）一律返回空串——宁可不填，也不写错日期。
  // 平台把「无日期」写成 1900-01-01 之类的占位值时同样跳过（年份 < 2000 一律不认）。
  const toIsoDate = (value) => {
    const text = clean(value);
    if (!text) return "";
    const matched =
      text.match(/^(\d{4})\D+(\d{1,2})\D+(\d{1,2})/) ||
      text.match(/^(\d{4})(\d{2})(\d{2})$/);
    if (!matched) return "";
    const year = Number(matched[1]);
    const month = Number(matched[2]);
    const day = Number(matched[3]);
    if (year < 2000) return "";
    const date = new Date(Date.UTC(year, month - 1, day));
    if (
      date.getUTCFullYear() !== year ||
      date.getUTCMonth() !== month - 1 ||
      date.getUTCDate() !== day
    )
      return "";
    return `${year}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}`;
  };
  // 同一追溯号可能有多批次行：日期取最新的有效值。
  const latestDate = (values) => {
    const dates = values.map(toIsoDate).filter(Boolean).sort();
    return dates.at(-1) || "";
  };
  // 报表里的价格列解析为「最多两位小数的正数文本」（后端是 DECIMAL(18,2)，多余位数会被拒）。
  // 平台可能给「46.55」「1,280.00」「¥46.55」；无法识别的值（空、单位文本、负数）一律返回空串。
  // 0 视为未填（0 元单价多为平台占位值，写入后会挡住后续真实价格），宁可不填，也不写错价格。
  const toUnitPrice = (value) => {
    const text = clean(value)
      .replace(/[,，\s]/g, "")
      .replace(/^[¥￥]/, "")
      .replace(/(?:元|CNY|RMB)$/i, "");
    const matched = text.match(/^\d+(?:\.\d+)?$/);
    if (!matched) return "";
    const parsed = Number(text);
    if (!Number.isFinite(parsed) || parsed <= 0) return "";
    return parsed.toFixed(2);
  };
  // 表头列名匹配：先精确命中候选名，再按首个候选做前缀兜底（平台可能给列名加后缀）。
  const matchColumn = (headers, candidates) =>
    candidates.find((name) => headers.includes(name)) ||
    headers.find((header) => header.startsWith(candidates[0])) ||
    "";
  // 一次性解析报表表头里所有同步列的命中情况（空 = 该报表没有这一列）。
  // 结果既用于逐字段取值，也回传给主脚本做「报表缺列」提示。
  const matchedColumns = (headers) => ({
    contractSignDate: CONTRACT_SIGN_DATE_COLUMNS.find((name) => headers.includes(name)) || "",
    unitPrice: matchColumn(headers, UNIT_PRICE_COLUMNS),
    consolidationDate: matchColumn(headers, CONSOLIDATION_DATE_COLUMNS),
    consolidationPort: matchColumn(headers, CONSOLIDATION_PORT_COLUMNS),
    inboundTime: matchColumn(headers, INBOUND_TIME_COLUMNS),
  });
  const sleep = (milliseconds) =>
    new Promise((resolve) => setTimeout(resolve, milliseconds));
  // 结构性错误：报表模板/接口契约与脚本不符，属于系统性问题，出现即应终止本次同步。
  const structuralError = (message) =>
    Object.assign(new Error(`【结构异常】${message}`), { structural: true });
  // 项目相关问题（后端多项目隔离）：请求失败时只给一条中文提示并终止本次同步，
  // 不把原始「HTTP 400：{"code":"PROJECT_REQUIRED",…}」报文抛给用户。
  const PROJECT_ERROR_CODES = [
    "PROJECT_REQUIRED",
    "PROJECT_NOT_FOUND",
    "PROJECT_DISABLED",
  ];
  const PROJECT_ERROR_TEXT =
    "项目未选择或已失效：请在悬浮窗的“设置”里重新选择项目后重试";
  const projectError = (message) => {
    const code = PROJECT_ERROR_CODES.find((item) =>
      String(message ?? "").includes(item),
    );
    return code
      ? Object.assign(new Error(PROJECT_ERROR_TEXT), { project: code })
      : null;
  };

  // —— 本地更新记录（IndexedDB）：每个申购单记录最近成功同步时间，冷却期内不再请求平台 ——
  // 记录按「项目 + 申购单号」隔离：同一申购单号可能同时存在于多个项目（项目域唯一键带
  // project_id、跨项目允许同号），共享去重记录会把另一个项目里没同步过的单当成「已更新」跳过。
  const IDB_NAME = `${PREFIX}order_sync`;
  const IDB_STORE = "orders";
  // 2 = 记录键改为「项目 + 申购单号」（多项目隔离），升级时重建该 store。
  const IDB_VERSION = 2;
  const ORDER_COOLDOWN_DAYS = 3;
  const ORDER_COOLDOWN_MS = ORDER_COOLDOWN_DAYS * 24 * 60 * 60 * 1000;
  const idbRecordKey = (projectId, orderNo) => `${projectId}\u0000${orderNo}`;
  // 油猴隔离沙箱里可能拿不到页面的 indexedDB，需回退到 unsafeWindow（同源页面）。
  const idbFactory = () => {
    if (typeof indexedDB !== "undefined") return indexedDB;
    try {
      if (typeof unsafeWindow !== "undefined" && unsafeWindow.indexedDB)
        return unsafeWindow.indexedDB;
    } catch {}
    return null;
  };
  const openIdb = () =>
    new Promise((resolve, reject) => {
      const factory = idbFactory();
      if (!factory) {
        reject(new Error("IndexedDB 不可用，本环境无法做 3 天去重"));
        return;
      }
      let openRequest;
      try {
        openRequest = factory.open(IDB_NAME, IDB_VERSION);
      } catch (error) {
        reject(error);
        return;
      }
      openRequest.onupgradeneeded = () => {
        const db = openRequest.result;
        // 旧结构（keyPath=orderNo，跨项目共享去重）直接重建：冷却记录本身只有 3 天，丢了无妨。
        if (db.objectStoreNames.contains(IDB_STORE)) db.deleteObjectStore(IDB_STORE);
        db.createObjectStore(IDB_STORE, { keyPath: "key" });
      };
      openRequest.onsuccess = () => resolve(openRequest.result);
      openRequest.onerror = () =>
        reject(openRequest.error || new Error("IndexedDB 打开失败"));
    });
  const idbRecentOrderNos = async (projectId, cooldownMs) => {
    const db = await openIdb();
    try {
      return await new Promise((resolve, reject) => {
        const transaction = db.transaction(IDB_STORE, "readonly");
        const store = transaction.objectStore(IDB_STORE);
        const request = store.getAll();
        request.onsuccess = () => {
          const now = Date.now();
          const recent = new Set();
          for (const record of request.result || []) {
            // 只认当前项目的记录，避免跨项目“误判已同步”。
            if (Number(record.projectId) !== Number(projectId)) continue;
            if (now - Number(record.updatedAt) < cooldownMs) {
              recent.add(String(record.orderNo));
            }
          }
          resolve(recent);
        };
        request.onerror = () =>
          reject(request.error || new Error("读取本地更新记录失败"));
      });
    } finally {
      db.close();
    }
  };
  const idbRememberOrder = async (projectId, orderNo) => {
    const db = await openIdb();
    try {
      return await new Promise((resolve, reject) => {
        const transaction = db.transaction(IDB_STORE, "readwrite");
        transaction.objectStore(IDB_STORE).put({
          key: idbRecordKey(projectId, orderNo),
          projectId: Number(projectId),
          orderNo: String(orderNo),
          updatedAt: Date.now(),
        });
        transaction.oncomplete = () => resolve();
        transaction.onerror = () =>
          reject(transaction.error || new Error("写入本地更新记录失败"));
      });
    } finally {
      db.close();
    }
  };
  // 清除当前项目的 3 天冷却记录（只删本项目，别的项目的去重状态不受影响），返回删除条数。
  const idbClearCooldown = async (projectId) => {
    const db = await openIdb();
    try {
      return await new Promise((resolve, reject) => {
        const transaction = db.transaction(IDB_STORE, "readwrite");
        let removed = 0;
        const request = transaction.objectStore(IDB_STORE).openCursor();
        request.onsuccess = () => {
          const cursor = request.result;
          if (!cursor) return;
          if (Number(cursor.value?.projectId) === Number(projectId)) {
            cursor.delete();
            removed += 1;
          }
          cursor.continue();
        };
        request.onerror = () =>
          reject(request.error || new Error("读取本地更新记录失败"));
        transaction.oncomplete = () => resolve(removed);
        transaction.onerror = () =>
          reject(transaction.error || new Error("清除本地更新记录失败"));
      });
    } finally {
      db.close();
    }
  };

  // —— 请求调试日志：每次网络请求（备件 API / 平台登录 / 报表拉取）统一打印参数与输出 ——
  // 注意：按需求为全量明文输出，请求日志会包含密码、接口令牌、accessToken 等敏感凭证，
  // 仅用于个人电脑上的联调核对，勿在共享/生产控制台长时间留存。
  let requestSeq = 0;
  const clipText = (text, max = 5000) => {
    const value = String(text ?? "");
    return value.length > max
      ? `${value.slice(0, max)}\n…（响应截断，共 ${value.length} 字符）`
      : value;
  };
  const request = ({
    method = "GET",
    url,
    headers = {},
    data,
    responseType,
    timeout = 45000,
  }) =>
    new Promise((resolve, reject) => {
      const no = ++requestSeq;
      console.info(`[华友印尼] → 请求 #${no}`, {
        method,
        url,
        headers,
        body: data,
      });
      GM_xmlhttpRequest({
        method,
        url,
        headers,
        data,
        responseType,
        timeout,
        anonymous: false,
        onload(response) {
          const text = String(response.responseText || response.response || "");
          console.info(`[华友印尼] ← 响应 #${no}`, {
            status: response.status,
            text: clipText(text),
          });
          if (response.status >= 200 && response.status < 300) resolve(response);
          else {
            const detail = text.slice(0, 300);
            reject(new Error(`HTTP ${response.status}：${detail}`));
          }
        },
        ontimeout: () => {
          console.info(`[华友印尼] ✗ 超时 #${no}`, { method, url });
          reject(new Error(`请求超时：${url}`));
        },
        onerror: (error) => {
          const detail = error?.error || error?.message || "网络请求失败";
          const target = error?.finalUrl || url;
          const suffix = error?.status ? `（HTTP ${error.status}）` : "";
          console.info(`[华友印尼] ✗ 失败 #${no}`, {
            method,
            url: target,
            status: error?.status,
            detail,
          });
          reject(new Error(`${detail}：${target}${suffix}`));
        },
      });
    });
  const json = async (options) => {
    const response = await request(options);
    const text = String(response.responseText || response.response || "");
    try {
      return JSON.parse(text);
    } catch {
      throw new Error(`接口返回的不是有效 JSON：${text.slice(0, 200)}`);
    }
  };

  const parseCsv = (text) => {
    const rows = [];
    let row = [];
    let cell = "";
    let quoted = false;
    for (let index = 0; index < text.length; index += 1) {
      const char = text[index];
      if (quoted) {
        if (char === '"' && text[index + 1] === '"') {
          cell += '"';
          index += 1;
        } else if (char === '"') quoted = false;
        else cell += char;
      } else if (char === '"') quoted = true;
      else if (char === ",") {
        row.push(cell);
        cell = "";
      } else if (char === "\n") {
        row.push(cell.replace(/\r$/, ""));
        rows.push(row);
        row = [];
        cell = "";
      } else cell += char;
    }
    if (cell || row.length) {
      row.push(cell.replace(/\r$/, ""));
      rows.push(row);
    }
    return rows;
  };
  const reportSections = (text) => {
    const sections = [];
    for (const row of parseCsv(text.replace(/^\uFEFF/, ""))) {
      if (clean(row[0]) === "序号") {
        sections.push({ headers: row.map(clean), rows: [] });
        continue;
      }
      const section = sections.at(-1);
      if (!section || !row.some((value, index) => index > 0 && clean(value))) continue;
      section.rows.push(
        Object.fromEntries(
          section.headers.map((header, index) => [header, clean(row[index])]),
        ),
      );
    }
    return sections;
  };
  const rowKey = (row) =>
    [row["申购单号"], row["申购物料编码"], row["申购物料名称"]]
      .map(clean).join("\u0000");
  const quantity = (value) => {
    const parsed = Number(String(value ?? "").replace(/,/g, ""));
    return Number.isFinite(parsed) ? parsed : 0;
  };
  const progressStatus = (trackingRows, quantityRows) => {
    let rank = 0;
    const byKey = new Map(quantityRows.map((row) => [rowKey(row), row]));
    for (const tracking of trackingRows) {
      const quantities = byKey.get(rowKey(tracking));
      const requested = quantity(quantities?.["申购数量"]);
      const purchased = quantity(quantities?.["采购数量"]);
      const inbound = quantity(quantities?.["入库数量"]);
      // 只有「入库时间」有有效日期才算实际入库：平台可能只登记了入库数量、
      // 入库时间为空（例如物资仍在发运途中），这种数据最多按采购状态记。
      const inboundConfirmed = Boolean(toIsoDate(quantities?.[inboundTimeColumn]));
      if (inboundConfirmed && inbound > 0 && requested > 0 && inbound >= requested) rank = Math.max(rank, 3);
      else if (inboundConfirmed && inbound > 0) rank = Math.max(rank, 2);
      else if (purchased > 0 || tracking["采购合同号"]) rank = Math.max(rank, 1);
    }
    return ["已申购", "已采购", "部分入库", "已入库"][rank];
  };
  const resultFor = (rows, quantityRows) => ({
    count: rows.length,
    salesperson: joined(rows.map((row) => row["采购人"])),
    // 平台的“申购人”对应本系统申购记录的“实际需求人”（purchase_responsible），非空时覆盖写入。
    purchaseResponsible: joined(rows.map((row) => row["申购人"])),
    contractNo: joined(rows.map((row) => row["采购合同号"])),
    // 船名为物资级字段：同一申购单可能有多条船，按追溯号（行）回写，后端只补空值。
    vesselNo: joined(rows.map((row) => row["船名"])),
    // 合同签订日期为物资级字段：按追溯号（行）回写，后端只补空值。
    contractSignDate: latestDate(rows.map((row) => row[contractSignDateColumn])),
    // 采购单价同为物资级字段：同一追溯号多批次行的单价一致，取首个有效值即可（缺失则跳过该字段）。
    unitPrice: rows.map((row) => toUnitPrice(row[unitPriceColumn])).find(Boolean) || "",
    // 集港日期 / 集港港口是单据级字段（同一申购单下多行取同一值，回写到申购单头，只补空值）：
    // 日期取最新有效值，港口去重后按「/」合并。
    consolidationDate: latestDate(rows.map((row) => row[consolidationDateColumn])),
    consolidationPort: joined(rows.map((row) => row[consolidationPortColumn])),
    status: progressStatus(rows, quantityRows),
  });
  // 按申购单号查询一次，返回该单下每个追溯码的聚合结果（追溯码 -> 结果）。
  const parseOrderReport = (text) => {
    if (!/序号/.test(text)) {
      throw structuralError("导出内容缺少“序号”表头，可能未登录或报表模板已变化");
    }
    const sections = reportSections(text);
    // 报表可能分多个 canvas 块（表头重复），逐个块的表头里找一个命中的列名。
    const headerNames = [...new Set(sections.flatMap((section) => section.headers))];
    const columns = matchedColumns(headerNames);
    contractSignDateColumn = columns.contractSignDate;
    unitPriceColumn = columns.unitPrice;
    consolidationDateColumn = columns.consolidationDate;
    consolidationPortColumn = columns.consolidationPort;
    inboundTimeColumn = columns.inboundTime;
    const trackingRows = [];
    const quantityRows = [];
    for (const section of sections) {
      if (section.headers.includes("追溯码")) trackingRows.push(...section.rows);
      if (section.headers.includes("入库数量")) quantityRows.push(...section.rows);
    }
    // 表头正常但无有效数据行（多为“该单在平台无记录”），不属于结构异常：
    // 返回空结果，由调用方视作“平台未查询到记录”，不应终止整批同步。
    if (!trackingRows.length && !quantityRows.length) return {};
    const traces = new Map();
    for (const row of trackingRows) {
      const trace = clean(row["追溯码"]);
      if (!trace) continue;
      const group = traces.get(trace) || [];
      group.push(row);
      traces.set(trace, group);
    }
    const results = {};
    for (const [trace, rows] of traces) {
      results[trace] = resultFor(rows, quantityRows);
    }
    return results;
  };
  const reportUrl = (task) => {
    const parameters = encodeURIComponent(
      encodeURIComponent(
        JSON.stringify({
          申购单号: task.orderNo,
          申购日期开始: "2020-01-01",
          申购日期截止: "2035-12-31",
          __pi__: true,
        }),
      ),
    );
    return `${PLATFORM_BASE}/view/report?viewlet=${VIEWLET}&__parameters__=${parameters}&${WORKER_PARAM}=${encodeURIComponent(task.id)}`;
  };
  // —— 报表 JSON 数据接口：与真实平台内置报表 viewer 一致（不再走导出接口）——
  // viewer 打开报表后自行发起 page/data（JSON）；cid 取自页面已发出的 page/data 资源 URL（保留原始编码原样回传）。
  const reportPageDataUrl = () => {
    const entry = performance
      .getEntriesByType("resource")
      .map((resource) => resource.name)
      .filter(
        (url) =>
          url.includes("/url/report/v10/page/data") && /[?&]cid=/.test(url),
      )
      .pop();
    return entry || "";
  };
  const reportPage = async (template, sid, pn) => {
    const url =
      template
        .replace(/sessionID=[^&]*/, `sessionID=${encodeURIComponent(sid)}`)
        .replace(/([?&])pn=\d+/, `$1pn=${pn}`) + `&_=${Date.now()}`;
    const response = await request({ method: "GET", url });
    const text = String(response.responseText || response.response || "");
    try {
      return JSON.parse(text);
    } catch {
      throw structuralError(
        `报表 page/data 返回的不是有效 JSON：${text.slice(0, 200)}`,
      );
    }
  };
  const cellText = (value) => {
    if (value == null) return "";
    if (typeof value === "object") return String(value?.value ?? "");
    if (typeof value === "string") {
      try {
        return String(JSON.parse(value)?.value ?? "");
      } catch {
        return value;
      }
    }
    return String(value);
  };
  const csvCell = (value) => {
    const text = String(value ?? "");
    return /[",\n\r]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
  };
  // 把一个 page/data 页（可含多个 canvas 块、冻结表头重复）还原为 {header, rows}
  const pageToRows = (pageJson) => {
    const grid = {};
    for (const block of pageJson?.pageResult || []) {
      for (const cell of block || []) {
        const y = cell?.position?.y;
        const x = cell?.position?.x;
        if (y == null || x == null) continue;
        (grid[y] ||= {})[x] = cellText(cell.value);
      }
    }
    const ys = Object.keys(grid).map(Number).sort((a, b) => a - b);
    if (!ys.length) return { header: [], rows: [] };
    const headerY = ys[0];
    const headerXs = Object.keys(grid[headerY])
      .map(Number)
      .sort((a, b) => a - b);
    const header = headerXs.map((x) => grid[headerY][x]);
    const rows = [];
    for (const y of ys) {
      if (y === headerY) continue;
      if (!Object.values(grid[y]).some((text) => clean(text))) continue;
      rows.push(headerXs.map((x) => grid[y][x] ?? ""));
    }
    return { header, rows };
  };
  const sessionId = () => {
    for (const script of document.scripts) {
      if (script.src) continue;
      const match = script.textContent.match(/var\s+sid\s*=\s*"([^"]+)"/);
      if (match) return match[1];
    }
    return "";
  };
  const waitForReport = async () => {
    const startedAt = Date.now();
    const deadline = startedAt + REPORT_LOAD_DEADLINE_MS;
    while (Date.now() < deadline) {
      const text = document.body?.innerText || "";
      const hasCanvas = !!document.querySelector(".sheet-table-canvas");
      if (sessionId() && /共\d+行/.test(text) && hasCanvas) {
        await sleep(800);
        return;
      }
      // 页面呈现登录表单（无报表画布）→ 明确未登录，提示用户自行登录平台
      if (!hasCanvas && document.querySelector('input[type="password"]')) {
        throw new Error("【未登录】物资平台未登录：请先在浏览器登录印尼数据平台后重试");
      }
      if (
        !hasCanvas &&
        Date.now() - startedAt > 5000 &&
        /(登\s*录|用户名|密\s*码)/.test(text)
      ) {
        throw new Error("【未登录】物资平台未登录：请先在浏览器登录印尼数据平台后重试");
      }
      await sleep(300);
    }
    const text = document.body?.innerText || "";
    if (/(无权限|无权访问|没有权限|权限不足)/.test(text)) {
      throw new Error("【无权限】当前账号无权访问“物料申购跟踪”报表");
    }
    throw new Error("【未登录】物资平台未登录或报表加载失败（未取得报表会话）");
  };
  const cookieValue = (name) => {
    const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const match = document.cookie.match(
      new RegExp(`(?:^|;\\s*)${escaped}=([^;]*)`),
    );
    if (!match) return "";
    try {
      return decodeURIComponent(match[1]);
    } catch {
      return match[1];
    }
  };
  /** 写请求的统一幂等键（所有非 GET 请求都要带 Idempotency-Key）。 */
  const newIdempotencyKey = () =>
    globalThis.crypto && typeof globalThis.crypto.randomUUID === "function"
      ? globalThis.crypto.randomUUID()
      : `sync-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  const progressKey = (taskId) =>
    `${RESPONSE_PREFIX}${taskId}${PROGRESS_SUFFIX}`;
  const setTaskProgress = (taskId, text) => {
    try {
      GM_setValue(progressKey(taskId), String(text ?? ""));
    } catch {}
  };
  const MATERIAL_NOT_LOGGED_IN =
    "【未登录】物资平台未登录：请先在浏览器登录印尼数据平台后重试";
  const waitForMaterialCodeSession = async () => {
    const startedAt = Date.now();
    const deadline = startedAt + REPORT_LOAD_DEADLINE_MS;
    while (Date.now() < deadline) {
      const sid = sessionId();
      if (sid) return sid;
      const text = document.body?.innerText || "";
      if (document.querySelector('input[type="password"]')) {
        throw new Error(MATERIAL_NOT_LOGGED_IN);
      }
      if (/(无权限|无权访问|没有权限|权限不足)/.test(text)) {
        throw new Error("【无权限】当前账号无权访问“物料编码”报表");
      }
      if (
        Date.now() - startedAt > 5000 &&
        /(登\s*录|用户名|密\s*码)/.test(text)
      ) {
        throw new Error(MATERIAL_NOT_LOGGED_IN);
      }
      await sleep(200);
    }
    throw new Error("【未登录】物资平台未登录或物料编码报表加载失败（未取得报表会话）");
  };
  const exportMaterialCodeWorkbook = async (taskId, sid) => {
    const url = `${PLATFORM_BASE}/url/report/v10/export`;
    const body = new URLSearchParams({
      sessionID: sid,
      format: "excel",
      extype: "simple",
    }).toString();
    const headers = { "Content-Type": "application/x-www-form-urlencoded" };
    const authToken = cookieValue("fine_auth_token");
    if (authToken) headers.Authorization = `Bearer ${authToken}`;
    let lastError;
    for (let attempt = 1; attempt <= 2; attempt += 1) {
      if (attempt > 1) {
        setTaskProgress(taskId, "平台导出限流，等待 65 秒后重试…");
        await sleep(EXPORT_RATE_LIMIT_WAIT_MS);
        setTaskProgress(taskId, "正在重试导出物料编码表…");
      } else {
        setTaskProgress(taskId, "正在从平台导出物料编码表…");
      }
      try {
        const response = await fetch(url, {
          method: "POST",
          credentials: "include",
          headers,
          body,
        });
        if (!response.ok) {
          throw Object.assign(new Error(`导出接口 HTTP ${response.status}`), {
            noRetry: response.status >= 400 && response.status < 500,
          });
        }
        const blob = await response.blob();
        const head = new Uint8Array(await blob.slice(0, 2).arrayBuffer());
        if (blob.size < 1000 || head[0] !== 0x50 || head[1] !== 0x4b) {
          let preview = "";
          try {
            preview = (await blob.slice(0, 200).text())
              .replace(/\s+/g, " ")
              .trim();
          } catch {}
          throw Object.assign(
            new Error(`平台导出不是有效的 Excel 文件${preview ? `：${preview}` : ""}`),
            { noRetry: true },
          );
        }
        return blob;
      } catch (error) {
        lastError = error;
        if (attempt >= 2 || error?.noRetry) break;
        setTaskProgress(
          taskId,
          `平台导出失败（${error.message || error}），准备重试…`,
        );
      }
    }
    throw new Error(
      `平台导出物料编码失败（已重试）：${lastError?.message || lastError}`,
    );
  };
  const uploadMaterialCodeWorkbook = async (task, blob) => {
    setTaskProgress(task.id, "正在上传物料编码表到本系统…");
    const form = new FormData();
    const stamp = new Date().toISOString().slice(0, 10);
    form.append(
      "file",
      new File([blob], `物料编码-${stamp}.xlsx`, {
        type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
      }),
    );
    const projectId = Number(task.projectId) || 0;
    const url = `${API_BASE}/procurement/material-codes/import?table=material${
      projectId > 0 ? `&project_id=${encodeURIComponent(String(projectId))}` : ""
    }`;
    const response = await fetch(url, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${task.token}`,
        "Idempotency-Key": newIdempotencyKey(),
      },
      body: form,
    });
    let payload = null;
    try {
      payload = await response.json();
    } catch {}
    if (!response.ok) {
      const detail =
        payload?.message || payload?.errorMsg || `HTTP ${response.status}`;
      const code = payload?.code ? `[${payload.code}] ` : "";
      throw new Error(`上传物料编码表失败：${code}${detail}`);
    }
    if (!payload || typeof payload !== "object" || payload.id == null) {
      throw new Error("上传物料编码表失败：接口未返回导入任务");
    }
    return payload;
  };
  const runMaterialCodeWorker = async (task) => {
    const responseKey = `${RESPONSE_PREFIX}${task.id}`;
    try {
      const sid = await waitForMaterialCodeSession();
      const blob = await exportMaterialCodeWorkbook(task.id, sid);
      const job = await uploadMaterialCodeWorkbook(task, blob);
      GM_setValue(responseKey, { id: task.id, ok: true, job });
    } catch (error) {
      GM_setValue(responseKey, {
        id: task.id,
        ok: false,
        error: error?.message || String(error),
      });
    } finally {
      GM_deleteValue(progressKey(task.id));
      setTimeout(() => window.close(), 150);
    }
  };
  const runWorker = async (taskId) => {
    const task = GM_getValue(TASK_KEY, null);
    if (!task || task.id !== taskId) return;
    if (task.kind === "material-code") {
      await runMaterialCodeWorker(task);
      return;
    }
    const responseKey = `${RESPONSE_PREFIX}${taskId}`;
    try {
      await waitForReport();
      const sid = sessionId();
      // 复用页面已发出的 page/data 资源 URL（含报表实例 cid），逐页拉全量 JSON，不用导出接口
      const pageDataTemplate = reportPageDataUrl();
      if (!pageDataTemplate) {
        throw new Error("报表页尚未发起 page/data，未能取得报表实例 cid");
      }
      const first = await reportPage(pageDataTemplate, sid, 1);
      const totalPages = Math.min(Number(first?.totalPage) || 1, 200);
      const allRows = [];
      let header = [];
      for (let pn = 1; pn <= totalPages; pn += 1) {
        const page = pn === 1 ? first : await reportPage(pageDataTemplate, sid, pn);
        const pageRows = pageToRows(page);
        if (pn === 1) header = pageRows.header;
        allRows.push(...pageRows.rows);
      }
      if (!header.length) {
        throw structuralError("报表未返回表头，模板或权限可能已变化");
      }
      if (!allRows.length) {
        // 表头正常但无任何数据行：该申购单在平台无记录，返回空结果（不终止整批）
        GM_setValue(responseKey, {
          id: taskId,
          ok: true,
          result: {},
          syncColumns: matchedColumns(header),
        });
        return;
      }
      const text = [
        header.map(csvCell).join(","),
        ...allRows.map((row) => row.map(csvCell).join(",")),
      ].join("\n");
      GM_setValue(responseKey, {
        id: taskId,
        ok: true,
        result: parseOrderReport(text),
        // 上报命中的列名（空 = 报表没有该列），供主脚本提示一次
        syncColumns: matchedColumns(header),
      });
    } catch (error) {
      GM_setValue(responseKey, {
        id: taskId,
        ok: false,
        error: error?.message || String(error),
      });
    } finally {
      setTimeout(() => window.close(), 150);
    }
  };

  const workerTaskId = new URLSearchParams(location.search).get(WORKER_PARAM);
  if (workerTaskId && location.origin === PLATFORM_ORIGIN) {
    runWorker(workerTaskId);
    return;
  }

  // 印尼数据平台会把报表等页面嵌进 iframe，脚本在每个 frame 都会执行：
  // 只在最外层窗口注入悬浮窗，避免同一页面出现多份重复悬浮窗。
  // 后台 worker 标签页（带任务参数的新标签页）已在上面处理，不受此判断影响。
  const isTopFrame = () => {
    try {
      return window.top === window.self;
    } catch {
      return false;
    }
  };
  if (!isTopFrame()) return;

  let config = loadConfig();
  let running = false;
  let timer = null;
  let host;
  let ui;
  const logs = [];
  let stats = { scanned: 0, found: 0, updated: 0, skipped: 0, failed: 0 };

  // 页面加载时如果平台登录 cookie 缺失/过期，用已保存的抓包 JWT 自动补写。
  syncPlatformJwtOnLoad();

  /** 已登录授权：拿到 JWT 才算就绪。 */
  const hasSession = () => Boolean(clean(config.sessionToken));
  const apiRequest = async (options) => {
    let result;
    try {
      const projectQuery =
        Number(config.projectId) > 0
          ? `project_id=${encodeURIComponent(String(config.projectId))}`
          : "";
      const url = projectQuery
        ? `${options.url}${options.url.includes("?") ? "&" : "?"}${projectQuery}`
        : options.url;
      const method = String(options.method || "GET").toUpperCase();
      result = await json({
        ...options,
        url,
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${config.sessionToken}`,
          ...(method === "GET" ? {} : { "Idempotency-Key": newIdempotencyKey() }),
          ...(options.headers || {}),
        },
      });
    } catch (error) {
      throw projectError(error?.message) || error;
    }
    if (result?.code && result?.message) {
      throw projectError(result.code) || new Error(result.message);
    }
    return result;
  };
  // —— 网页弹窗授权（替代手工粘贴接口令牌）——
  // 先建服务端一次性会话，再打开本系统登录页（带 userscript=1 / origin / session）；
  // 用户在弹窗里正常登录（可扫码）并点「授权」后，由这里轮询会话取走令牌。
  // 不依赖窗口关系，所以用户刷新了平台页、opener 被浏览器切断也照样能收到。
  const AUTH_POLL_INTERVAL_MS = 2000;
  const AUTH_POLL_DEADLINE_MS = AUTH_TIMEOUT_MS;
  /** 建一个授权会话：返回 session id；失败抛错由调用方提示。 */
  const createAuthSession = async () => {
    const payload = await json({
      method: "POST",
      url: `${API_BASE}/auth/userscript-sessions`,
      headers: {
        "Content-Type": "application/json",
        "Idempotency-Key": newIdempotencyKey(),
      },
      data: JSON.stringify({ origin: window.location.origin }),
    });
    const id = clean(payload?.session_id);
    if (!id) throw new Error("授权会话创建失败：接口没有返回 session_id");
    return id;
  };
  /** 轮询授权会话：confirmed 时返回登录态，expired 抛错，其余继续等。 */
  const pollAuthSession = async (sessionId) => {
    const payload = await json({
      method: "GET",
      url: `${API_BASE}/auth/userscript-sessions/${encodeURIComponent(sessionId)}`,
      headers: { "Content-Type": "application/json" },
    });
    const status = clean(payload?.status);
    if (status === "confirmed" && clean(payload?.access_token)) {
      const user = payload.user || {};
      return {
        token: clean(payload.access_token),
        user: {
          username: clean(user.username),
          display_name: clean(user.display_name),
          permissions: Array.isArray(user.permissions) ? user.permissions : [],
        },
      };
    }
    if (status === "expired") {
      throw new Error("授权会话已过期，请重新点「网页授权登录」");
    }
    return null;
  };
  const buildAuthUrl = (sessionId) => {
    const params = new URLSearchParams({
      userscript: "1",
      origin: window.location.origin,
      session: sessionId,
    });
    return `${FRONTEND_ORIGIN}/login?${params.toString()}`;
  };
  const rememberSession = (session) => {
    saveField("sessionToken", clean(session?.token));
    saveField(
      "sessionUsername",
      clean(session?.user?.display_name || session?.user?.username),
    );
  };
  const renderAuthState = () => {
    if (!ui?.authState) return;
    const name = clean(config.sessionUsername);
    ui.authState.textContent = hasSession()
      ? name
        ? `已授权：${name}`
        : "已授权"
      : "未授权";
    ui.authState.dataset.kind = hasSession() ? "success" : "idle";
  };
  let pendingAuth = null;
  /**
   * 打开授权弹窗并等待登录态。
   *
   * 先建会话再把 session id 带进弹窗地址：网页确认后由这里轮询取走令牌，
   * 因此发起窗口被刷新 / opener 被切断也不影响送达。
   * 成功后写入 sessionToken 并刷新项目列表；失败把原因抛给调用方。
   */
  const openWebAuth = async () => {
    if (pendingAuth) return pendingAuth;
    const sessionId = await createAuthSession();
    let popup = null;
    try {
      popup = window.open(
        buildAuthUrl(sessionId),
        // 每次都用新窗口名，避免复用旧同名窗口。
        `hxni-userscript-auth-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`,
        `popup=yes,width=${AUTH_WINDOW_WIDTH},height=${AUTH_WINDOW_HEIGHT}`,
      );
    } catch (_error) {
      popup = null;
    }
    if (!popup) {
      return Promise.reject(new Error("浏览器拦截了授权弹窗：请允许本站弹窗后重试"));
    }
    const state = { popup, settled: false };
    state.promise = new Promise((resolve, reject) => {
      const finish = (ok, value) => {
        if (state.settled) return;
        state.settled = true;
        window.clearTimeout(state.pollTimer);
        if (pendingAuth === state) pendingAuth = null;
        try {
          if (!popup.closed) popup.close();
        } catch (_error) {
          /* 关窗失败不影响结果 */
        }
        if (ok) resolve(value);
        else reject(value);
      };
      const accept = (session) => {
        if (!clean(session?.token)) {
          finish(false, new Error("网页没有下发登录态，请重试"));
          return;
        }
        rememberSession(session);
        renderAuthState();
        finish(true, session);
      };
      // 轮询会话。弹窗关掉也继续等到超时——用户可能在别的标签页完成授权。
      const deadline = Date.now() + AUTH_POLL_DEADLINE_MS;
      const poll = async () => {
        if (state.settled) return;
        try {
          const session = await pollAuthSession(sessionId);
          if (state.settled) return;
          if (session) {
            accept(session);
            return;
          }
        } catch (error) {
          finish(false, error);
          return;
        }
        if (state.settled) return;
        if (Date.now() >= deadline) {
          finish(false, new Error("等待网页授权超时，请重试"));
          return;
        }
        state.pollTimer = setTimeout(poll, AUTH_POLL_INTERVAL_MS);
      };
      state.pollTimer = setTimeout(poll, AUTH_POLL_INTERVAL_MS);
    });
    pendingAuth = state;
    return state.promise;
  };
  // —— 项目（多项目隔离）——
  // 项目列表接口本身不带 project_id；业务接口通过 apiRequest 统一带上。
  let projects = [];
  const enabledProjects = () => projects.filter((item) => item?.enabled === true);
  // 项目没有编码，界面一律只显示名称（下拉项本身就是名称，状态栏是「项目：<名称>」）。
  const projectOptionLabel = (project) =>
    clean(project?.name) || `#${project?.id ?? ""}`;
  const projectLabel = (project) =>
    project ? `项目：${clean(project?.name) || `#${project.id}`}` : "项目：未选择";
  const activeProject = () =>
    projects.find((item) => Number(item.id) === Number(config.projectId)) || null;
  const fetchProjects = async () => {
    if (!hasSession()) return projects;
    const payload = await json({
      method: "GET",
      url: `${API_BASE}/projects`,
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${config.sessionToken}`,
      },
    });
    if (!Array.isArray(payload)) throw new Error("项目列表接口返回的不是数组");
    projects = payload.filter((item) => item && Number.isFinite(Number(item.id)));
    return projects;
  };
  // 解析本次同步使用的项目：已保存的项目仍启用则沿用；否则回退到系统默认项目，
  // 再退到第一个启用项目，并把结果写回本地存储（与网页端右上角项目切换器一致）。
  const resolveProject = async () => {
    if (!hasSession()) return null;
    if (!projects.length) await fetchProjects();
    const enabled = enabledProjects();
    const picked =
      enabled.find((item) => Number(item.id) === Number(config.projectId)) ||
      enabled.find((item) => item.is_default === true) ||
      enabled[0] ||
      null;
    if (!picked) throw new Error("没有已启用的项目，请在管理端启用项目后重试");
    if (Number(config.projectId) !== Number(picked.id)) {
      saveField("projectId", Number(picked.id));
    }
    return picked;
  };
  const renderProjectOptions = () => {
    if (!ui?.project) return;
    const enabled = enabledProjects();
    const options = enabled.map((project) => {
      const option = document.createElement("option");
      option.value = String(project.id);
      option.textContent = projectOptionLabel(project);
      return option;
    });
    if (!options.length) {
      const option = document.createElement("option");
      option.value = "0";
      option.textContent = projects.length
        ? "（无已启用项目）"
        : hasSession()
          ? "（项目未加载）"
          : "（请先点「网页授权登录」）";
      options.push(option);
    }
    const values = options.map((option) => option.value);
    ui.project.replaceChildren(...options);
    ui.project.value = values.includes(String(config.projectId))
      ? String(config.projectId)
      : values[0];
    ui.project.disabled = !enabled.length;
  };
  // 面板打开 / 保存设置后重新拉取项目列表并刷新下拉框；失败只提示，不影响其余功能。
  const refreshProjects = async () => {
    if (hasSession()) {
      try {
        await fetchProjects();
        await resolveProject();
      } catch (error) {
        log(`项目列表获取失败：${error.message}`, "warn");
      }
    }
    renderProjectOptions();
    renderStats();
  };
  const requireShape = (payload, label) => {
    if (!payload || typeof payload !== "object")
      throw structuralError(`${label}不是 JSON 对象`);
    return payload;
  };
  // 翻页游标按项目隔离：line.id 游标只在同一个项目里有意义，跨项目共享会让切项目后跳过一片目标。
  const readCursor = () =>
    Number(GM_getValue(`${key("cursor")}_${projectStateId()}`, 0)) || 0;
  const writeCursor = (value) =>
    GM_setValue(`${key("cursor")}_${projectStateId()}`, Number(value) || 0);
  const orderTargets = async (cursorValue = readCursor()) => {
    const limit = ORDER_TARGETS_PAGE_SIZE;
    const cursor = Math.max(0, Number(cursorValue) || 0);
    const minPo = clean(config.minPurchaseOrderNo);
    const targetsUrl = (fieldList) => {
      const base = `${API_BASE}/procurement/record-sync/order-targets?limit=${limit}&cursor=${cursor}&fields=${encodeURIComponent(fieldList)}`;
      return minPo ? `${base}&min_purchase_order_no=${encodeURIComponent(minPo)}` : base;
    };
    // 服务端尚未更新（不认识采购单价 / 合同签订日期）时逐个去掉新字段重试：
    // 本次同步其余字段照常，不会整批中断；后端更新后重新拉起脚本即可自动恢复。
    let payload;
    for (;;) {
      try {
        payload = await apiRequest({ method: "GET", url: targetsUrl(activeSyncFields()) });
        break;
      } catch (error) {
        const unknownField = /未知同步字段/.test(error?.message || "");
        if (unknownField && unitPriceSyncSupported) {
          unitPriceSyncSupported = false;
          log(
            "服务端暂不支持采购单价字段（未知同步字段），本次不同步单价；请更新后端后重试",
            "warn",
          );
          continue;
        }
        if (unknownField && signDateSyncSupported) {
          signDateSyncSupported = false;
          log(
            "服务端暂不支持合同签订日期字段（未知同步字段），本次不同步该字段；请更新后端后重试",
            "warn",
          );
          continue;
        }
        if (unknownField && purchaseResponsibleSyncSupported) {
          purchaseResponsibleSyncSupported = false;
          log(
            "服务端暂不支持实际需求人字段（未知同步字段），本次不同步该字段；请更新后端后重试",
            "warn",
          );
          continue;
        }
        throw error;
      }
    }
    const result = requireShape(payload, "整单目标接口");
    if (!Array.isArray(result.items))
      throw structuralError("整单目标接口缺少 items 数组");
    for (const item of result.items) {
      if (!item || typeof item.purchase_order_no !== "string" || !item.purchase_order_no.trim())
        throw structuralError("整单目标接口存在缺少申购单号的目标");
      if (!Array.isArray(item.trace_nos))
        throw structuralError("整单目标缺少追溯号列表");
    }
    const rows = result.items;
    const hasMore = result.has_more === true;
    const nextCursorValue = Number(result.next_cursor);
    const pageCursorIds = rows
      .map((order) => Number(order.cursor_id))
      .filter(Number.isFinite);
    const fallbackNextCursor = pageCursorIds.length
      ? Math.min(...pageCursorIds)
      : 0;
    return {
      orders: rows,
      hasMore,
      // 最后一页处理完后调用方把游标归零，下一次从最新目标重新开始。
      nextCursor: hasMore
        ? Number.isFinite(nextCursorValue) && nextCursorValue > 0
          ? nextCursorValue
          : fallbackNextCursor
        : 0,
    };
  };
  // 回写只补空值、状态只进不退，天然幂等：瞬时网络错误可安全重试一次；
  // 每次重试沿用同一个 Idempotency-Key，服务端按键去重避免重复写入。
  const applyOrder = async (orderNo, items, attempt = 1, idempotencyKey = newIdempotencyKey()) => {
    try {
      const payload = requireShape(
        await apiRequest({
          method: "POST",
          url: `${API_BASE}/procurement/record-sync/orders/${encodeURIComponent(orderNo)}/apply`,
          headers: { "Idempotency-Key": idempotencyKey },
          data: JSON.stringify({ items }),
        }),
        "整单回写接口",
      );
      for (const field of ["applied", "not_found", "affected_headers", "affected_lines"]) {
        if (!Number.isFinite(Number(payload[field])))
          throw structuralError(`整单回写接口缺少 ${field}`);
      }
      return payload;
    } catch (error) {
      if (attempt < 2 && !error?.structural && !error?.project) {
        log(`申购单 ${orderNo}：回写请求失败（${error.message}），短暂等待后重试一次`, "warn");
        await sleep(1500);
        return applyOrder(orderNo, items, attempt + 1, idempotencyKey);
      }
      throw error;
    }
  };
  // 平台限频：相邻两次报表查询固定间隔 1 秒。每个申购单号只发起一次平台查询。
  const pacer = (() => {
    let last = 0;
    return async () => {
      const wait = Math.max(0, MIN_PLATFORM_GAP_MS - (Date.now() - last));
      if (wait > 0) {
        status(`限频等待 ${Math.ceil(wait / 1000)} 秒`, "running");
        await sleep(wait);
      }
      last = Date.now();
    };
  })();
  // 每个申购单号只发起一次平台查询；复用浏览器现有平台登录态，未登录时由用户自行登录。
  const queryOrder = async (orderNo) => {
    await pacer();
    const id = `${Date.now()}_${Math.random().toString(36).slice(2)}`;
    const task = { id, kind: "order", orderNo };
    const responseKey = `${RESPONSE_PREFIX}${id}`;
    GM_deleteValue(responseKey);
    GM_setValue(TASK_KEY, task);
    const tab = GM_openInTab(reportUrl(task), {
      active: false,
      insert: true,
      setParent: true,
    });
    const deadline = Date.now() + ORDER_QUERY_DEADLINE_MS;
    try {
      while (Date.now() < deadline) {
        const response = GM_getValue(responseKey, null);
        if (response?.id === id) {
          if (!response.ok) {
            const detail = response.error || "报表查询失败";
            throw Object.assign(new Error(detail), {
              structural: /【结构异常】/.test(detail),
              auth: /【未登录】/.test(detail),
            });
          }
          // 返回完整响应：result（追溯号 → 结果）+ contractSignDateColumn（命中的平台列名）
          return response;
        }
        await sleep(400);
      }
      throw new Error("等待物资平台查询结果超时");
    } finally {
      GM_deleteValue(responseKey);
      GM_deleteValue(TASK_KEY);
      try {
        tab?.close();
      } catch {}
    }
  };

  const log = (message, level = "info") => {
    logs.push({
      time: new Date().toLocaleTimeString("zh-CN", { hour12: false }),
      message: String(message),
      level,
    });
    if (logs.length > 200) logs.splice(0, logs.length - 200);
    if (!ui) return;
    ui.logs.replaceChildren(
      ...logs.map((line) => {
        const item = document.createElement("div");
        item.className = line.level;
        item.textContent = `[${line.time}] ${line.message}`;
        return item;
      }),
    );
    ui.logs.scrollTop = ui.logs.scrollHeight;
  };
  const renderStats = () => {
    if (ui) {
      ui.stats.textContent = `${projectLabel(activeProject())} · 申购单 ${stats.scanned} · 追溯号命中 ${stats.found} · 更新 ${stats.updated} · 跳过 ${stats.skipped} · 失败 ${stats.failed}`;
    }
  };
  const status = (text, kind = "idle") => {
    if (!ui) return;
    ui.status.textContent = text;
    ui.status.dataset.kind = kind;
  };
  const credentials = () => {
    if (!hasSession()) {
      throw new Error("请先点「网页授权登录」完成本系统授权");
    }
  };
  const summarize = (result) =>
    [
      ["采购人", result.salesperson],
      ["实际需求人", result.purchaseResponsible],
      ["状态", result.status],
      ["合同号", result.contractNo],
      ["合同签订日期", result.contractSignDate],
      ["单价", result.unitPrice],
      ["集港日期", result.consolidationDate],
      ["集港港口", result.consolidationPort],
      ["船名", result.vesselNo],
    ]
      .filter(([, value]) => value)
      .map(([label, value]) => `${label}=${value}`)
      .join("，");
  const buildItem = (trace, result) => {
    const payload = {};
    for (const [field, value] of [
      ["contract_no", result.contractNo],
      ["vessel_no", result.vesselNo],
      ["salesperson", result.salesperson],
      ["status", result.status],
      // 集港日期 / 集港港口是单据级字段（后端白名单一直支持，无需降级开关）
      ["consolidation_date", result.consolidationDate],
      ["consolidation_port", result.consolidationPort],
      // 旧后端不支持这些字段时跳过，避免整单回写被 422 拒绝
      ...(signDateSyncSupported ? [[SIGN_DATE_FIELD, result.contractSignDate]] : []),
      ...(unitPriceSyncSupported ? [[UNIT_PRICE_FIELD, result.unitPrice]] : []),
      ...(purchaseResponsibleSyncSupported
        ? [[PURCHASE_RESPONSIBLE_FIELD, result.purchaseResponsible]]
        : []),
    ]) {
      if (value) payload[field] = value;
    }
    return Object.keys(payload).length
      ? { trace_no: trace, ...payload }
      : null;
  };
  const run = async (trigger = "manual") => {
    if (running) return log("已有同步任务正在执行", "warn");
    running = true;
    clearTimeout(timer);
    stats = { scanned: 0, found: 0, updated: 0, skipped: 0, failed: 0 };
    renderStats();
    ui.run.disabled = true;
    ui.syncCodes.disabled = true;
    ui.run.textContent = "同步中…";
    status("连接中", "running");
    try {
      credentials();
      const project = await resolveProject();
      if (project) log(`项目：${clean(project.name)}`);
      log(`${trigger === "auto" ? "自动" : "手动"}同步开始（按申购单号整单同步，不设单次数量上限）`);
      // 3 天冷却去重：最近一次成功同步过的申购单本次跳过，避免频繁请求平台。
      let recentOrderNos = new Set();
      let idbAvailable = true;
      try {
        recentOrderNos = await idbRecentOrderNos(projectStateId(), ORDER_COOLDOWN_MS);
      } catch (error) {
        idbAvailable = false;
        log(`本地更新记录不可用（${error.message}），本次不做 3 天去重`, "warn");
      }
      // 复用浏览器现有平台登录态；未登录时由用户自行在浏览器登录平台。
      log("查询将复用浏览器平台登录态；如提示未登录，请先在浏览器登录印尼数据平台");
      let cursor = readCursor();
      let pageCount = 0;
      let orderIndex = 0;
      let processedAny = 0;
      let cooldownSkipped = 0;
      let nonPTotal = 0;
      const nonPExamples = [];
      let aborted = false;
      let missingColumnsWarned = false;
      for (;;) {
        const page = await orderTargets(cursor);
        if (!page.orders.length && cursor > 0) {
          writeCursor(0);
          cursor = 0;
          continue;
        }
        pageCount += 1;
        if (pageCount > 10000) {
          aborted = true;
          log("分页超过 10000 页，已停止本轮同步（请检查整单目标接口游标）", "error");
          break;
        }
        // 只处理申购单号以 P 开头的申购单（如 P05SG0398），其余一律跳过，不发起平台查询。
        const pOrders = page.orders.filter((order) =>
          /^P/i.test(clean(order.purchase_order_no)),
        );
        const nonP = page.orders.filter(
          (order) => !/^P/i.test(clean(order.purchase_order_no)),
        );
        if (nonP.length) {
          nonPTotal += nonP.length;
          for (const order of nonP) {
            const orderNo = clean(order.purchase_order_no);
            if (orderNo && nonPExamples.length < 3 && !nonPExamples.includes(orderNo)) {
              nonPExamples.push(orderNo);
            }
          }
        }
        stats.scanned += pOrders.length;
        renderStats();
        let pendingOrders = pOrders;
        if (idbAvailable) {
          pendingOrders = pOrders.filter((order) => {
            const orderNo = clean(order.purchase_order_no);
            if (recentOrderNos.has(orderNo)) {
              cooldownSkipped += 1;
              stats.skipped += 1;
              return false;
            }
            return true;
          });
        }
        renderStats();
        if (pendingOrders.length) {
          for (const order of pendingOrders) {
            orderIndex += 1;
            processedAny += 1;
            const orderNo = clean(order.purchase_order_no);
            const traceNos = (order.trace_nos || []).map(clean).filter(Boolean);
            const orderTargetsCount = traceNos.length;
            status(`${orderNo}（第 ${pageCount} 页）`, "running");
            try {
              const queryResult = await queryOrder(orderNo);
              const perTrace = queryResult.result || {};
              if (!missingColumnsWarned) {
                const syncColumns = queryResult.syncColumns || {};
                const missing = [
                  ["合同签订日期", CONTRACT_SIGN_DATE_COLUMNS, syncColumns.contractSignDate],
                  ["采购单价", UNIT_PRICE_COLUMNS, syncColumns.unitPrice],
                  ["集港日期", CONSOLIDATION_DATE_COLUMNS, syncColumns.consolidationDate],
                  ["集港港口", CONSOLIDATION_PORT_COLUMNS, syncColumns.consolidationPort],
                  ["入库时间（状态判定）", INBOUND_TIME_COLUMNS, syncColumns.inboundTime],
                ].filter(([, , matched]) => !matched);
                if (missing.length) {
                  missingColumnsWarned = true;
                  log(
                    `平台报表未包含：${missing
                      .map(([label, candidates]) => `${label}（候选：${candidates.join("、")}）`)
                      .join("；")}，缺失项本次不写入或不作为入库判定依据，其余字段照常同步`,
                    "warn",
                  );
                }
              }
              const items = [];
              for (const traceNo of traceNos) {
                const result = perTrace[traceNo];
                if (!result || !result.count) {
                  stats.skipped += 1;
                  log(`${orderNo} ${traceNo}：平台未查询到记录`, "warn");
                  continue;
                }
                stats.found += 1;
                const summary = summarize(result);
                if (config.dryRun) {
                  stats.skipped += 1;
                  log(`${orderNo} ${traceNo}：演练模式，${summary}`);
                  continue;
                }
                const item = buildItem(traceNo, result);
                if (!item) {
                  stats.skipped += 1;
                  log(`${orderNo} ${traceNo}：可同步字段均为空`, "warn");
                  continue;
                }
                items.push(item);
              }
              if (!items.length) {
                if (config.dryRun) {
                  log(
                    `申购单 ${orderNo}（${orderTargetsCount} 个追溯号）：演练完成，未写库`,
                    "success",
                  );
                } else {
                  log(
                    `申购单 ${orderNo}（${orderTargetsCount} 个追溯号）：本单无需回写`,
                    "warn",
                  );
                }
              } else {
                const applied = await applyOrder(orderNo, items);
                const changed = applied.affected_headers + applied.affected_lines;
                if (changed > 0) {
                  stats.updated += items.length;
                  log(
                    `申购单 ${orderNo}：整单回写 ${items.length}/${orderTargetsCount} 个追溯号` +
                      `（头表 ${applied.affected_headers}、明细 ${applied.affected_lines}）`,
                    "success",
                  );
                } else {
                  stats.skipped += items.length;
                  log(`申购单 ${orderNo}：回写 ${items.length} 项均无变化`, "warn");
                }
                if (applied.not_found > 0) {
                  log(`申购单 ${orderNo}：${applied.not_found} 个追溯号未命中本地记录`, "warn");
                }
              }
              // 查询与（如需）回写都成功后才记录最近更新时间；演练模式不记，避免挡住后续正式同步。
              if (!config.dryRun) {
                try {
                  await idbRememberOrder(projectStateId(), orderNo);
                } catch (error) {
                  log(`申购单 ${orderNo}：写入本地更新记录失败：${error.message}`, "warn");
                }
              }
            } catch (error) {
              stats.failed += 1;
              if (error?.project) {
                aborted = true;
                status("同步中止", "error");
                log(`申购单 ${orderNo}：${error.message}`, "error");
                log("项目已失效，已终止本次同步", "error");
                break;
              }
              if (error?.structural) {
                aborted = true;
                status("同步中止", "error");
                log(`申购单 ${orderNo}：${error.message}`, "error");
                log("报表结构异常属系统性问题，已终止本次同步", "error");
                break;
              }
              if (error?.auth) {
                aborted = true;
                status("同步中止", "error");
                log(`申购单 ${orderNo}：${error.message}`, "error");
                log("物资平台未登录，已终止本次同步；请先在浏览器登录印尼数据平台后重试", "error");
                break;
              }
              log(
                `申购单 ${orderNo}：${error.message}（已计入失败，继续处理其余申购单）`,
                "error",
              );
            }
            renderStats();
          }
        }
        if (aborted) break;
        if (!page.hasMore) {
          writeCursor(0);
          break;
        }
        const next = Number(page.nextCursor);
        if (!Number.isFinite(next) || next <= 0 || (cursor > 0 && next >= cursor)) {
          writeCursor(0);
          log(`整单目标接口返回的下一页游标异常（${page.nextCursor}），已停止本轮分页`, "warn");
          break;
        }
        writeCursor(next);
        cursor = next;
      }
      if (nonPTotal) {
        log(
          `跳过 ${nonPTotal} 个非 P 开头申购单${nonPExamples.length ? `（如 ${nonPExamples.join("、")}）` : ""}，不查询平台`,
          "warn",
        );
      }
      if (cooldownSkipped) {
        log(
          `跳过 ${cooldownSkipped} 个 ${ORDER_COOLDOWN_DAYS} 天内已更新的申购单（避免重复请求）`,
          "warn",
        );
      }
      if (aborted) {
        log(
          `已中止：进度 ${orderIndex} 个申购单（失败 ${stats.failed}）`,
          "error",
        );
      } else if (!processedAny) {
        if (cooldownSkipped) {
          status("全部在冷却期内", "success");
          log(
            `共 ${cooldownSkipped} 个 P 开头申购单均在 ${ORDER_COOLDOWN_DAYS} 天冷却期内，已跳过，本次未请求平台`,
            "warn",
          );
        } else if (nonPTotal) {
          status("无需同步", "success");
          log("本批申购单均非 P 开头，已跳过并推进批次，本次未请求平台", "warn");
        } else {
          status("无需同步", "success");
          log("没有需要补齐的申购单");
        }
      } else {
        status(stats.failed ? "完成（有失败）" : "同步完成", stats.failed ? "warn" : "success");
        log(
          `同步完成：申购单 ${stats.scanned}，追溯号命中 ${stats.found}，更新 ${stats.updated}，失败 ${stats.failed}`,
          stats.failed ? "warn" : "success",
        );
      }
    } catch (error) {
      stats.failed += 1;
      renderStats();
      if (error?.project) {
        // 项目失效（未选择 / 已停用 / 不存在）：只提示一次，清掉本地选择并重新解析项目。
        status("同步中止", "error");
        log(error.message, "error");
        saveField("projectId", 0);
        await refreshProjects();
      } else {
        status("同步失败", "error");
        log(error.message, "error");
      }
    } finally {
      running = false;
      ui.run.disabled = false;
      ui.syncCodes.disabled = false;
      ui.run.textContent = "同步一次";
      if (config.autoEnabled) schedule();
    }
  };
  const materialCodeReportUrl = (task) =>
    `${PLATFORM_BASE}/view/report?viewlet=${MATERIAL_CODE_VIEWLET}&${WORKER_PARAM}=${encodeURIComponent(task.id)}`;
  const queryMaterialCodeExport = async () => {
    const id = `${Date.now()}_${Math.random().toString(36).slice(2)}`;
    const task = {
      id,
      kind: "material-code",
      projectId: projectStateId(),
      token: clean(config.sessionToken),
    };
    const responseKey = `${RESPONSE_PREFIX}${id}`;
    const progressKey = `${RESPONSE_PREFIX}${id}${PROGRESS_SUFFIX}`;
    GM_deleteValue(responseKey);
    GM_deleteValue(progressKey);
    GM_setValue(TASK_KEY, task);
    const tab = GM_openInTab(materialCodeReportUrl(task), {
      active: false,
      insert: true,
      setParent: true,
    });
    const deadline = Date.now() + MATERIAL_EXPORT_DEADLINE_MS;
    let lastProgress = "";
    try {
      while (Date.now() < deadline) {
        const progress = clean(GM_getValue(progressKey, ""));
        if (progress && progress !== lastProgress) {
          lastProgress = progress;
          status(progress, "running");
          log(progress);
        }
        const response = GM_getValue(responseKey, null);
        if (response?.id === id) {
          if (!response.ok) {
            const detail = response.error || "物料编码库同步失败";
            const pe = projectError(detail);
            if (pe) throw pe;
            throw new Error(detail);
          }
          return response.job;
        }
        await sleep(400);
      }
      throw new Error("等待平台物料编码导出超时");
    } finally {
      GM_deleteValue(responseKey);
      GM_deleteValue(progressKey);
      GM_deleteValue(TASK_KEY);
      try {
        tab?.close();
      } catch {}
    }
  };
  const importMaterialCodeJob = async (job) => {
    if (!job || typeof job !== "object" || job.id == null) {
      throw structuralError("物料编码导入接口未返回导入任务");
    }
    let current = job;
    while (current.status === "PENDING" || current.status === "RUNNING") {
      status(
        `正在导入物料编码库（${current.status === "RUNNING" ? "处理中" : "排队中"}）`,
        "running",
      );
      await sleep(1500);
      current = requireShape(
        await apiRequest({
          method: "GET",
          url: `${API_BASE}/procurement/material-codes/import-jobs/${encodeURIComponent(String(current.id))}?table=material`,
        }),
        "物料编码导入任务接口",
      );
    }
    if (current.status === "FAILED") {
      throw new Error(current.error_message || current.error_code || "物料编码库导入失败");
    }
    return current.result || {};
  };
  const syncMaterialCodes = async () => {
    if (running) return log("已有同步任务正在执行", "warn");
    running = true;
    clearTimeout(timer);
    ui.run.disabled = true;
    ui.syncCodes.disabled = true;
    ui.syncCodes.textContent = "同步中…";
    status("准备导出物料编码…", "running");
    try {
      credentials();
      const project = await resolveProject();
      if (project) log(`项目：${clean(project.name)}`);
      log("开始同步物料编码库（从平台“物料编码”报表整表导出）");
      const job = await queryMaterialCodeExport();
      const result = await importMaterialCodeJob(job);
      const imported = Number(result.imported_count || 0);
      const blankName = Number(result.blank_name_count || 0);
      const blankModel = Number(result.blank_model_spec_count || 0);
      const truncated = Number(result.truncated_model_spec_count || 0);
      const excludedStopped = Number(result.excluded_stopped_count || 0);
      const notes = [
        `已全量更新 ${imported} 条物料编码`,
        blankName ? `名称空 ${blankName} 条` : "",
        blankModel ? `型号空 ${blankModel} 条` : "",
        truncated ? `型号超长截断 ${truncated} 条` : "",
        excludedStopped ? `名称以 (停) 结尾已排除 ${excludedStopped} 条` : "",
      ]
        .filter(Boolean)
        .join("，");
      status("物料编码同步完成", "success");
      log(`物料编码库同步完成：${notes}`, "success");
    } catch (error) {
      if (error?.project) {
        status("同步中止", "error");
        log(error.message, "error");
        saveField("projectId", 0);
        await refreshProjects();
      } else {
        status("同步失败", "error");
        log(error.message || String(error), "error");
      }
    } finally {
      running = false;
      ui.run.disabled = false;
      ui.syncCodes.disabled = false;
      ui.syncCodes.textContent = "同步编码库";
      if (config.autoEnabled) schedule();
    }
  };
  // 自动模式执行窗口：仅北京时间 02:00–06:00（UTC+8，无夏令时）。
  // 返回距下次应执行的时间（毫秒）：窗口内返回 0；否则返回距下一个窗口开始
  // （当日或次日北京时间 02:00）的毫秒数。
  const autoWindowDelayMs = (nowMs) => {
    const bj = nowMs + 8 * 3600 * 1000; // 北京时间 = UTC+8
    const hour = new Date(bj).getUTCHours();
    if (hour >= 2 && hour < 6) return 0;
    const start = new Date(bj);
    start.setUTCHours(2, 0, 0, 0);
    let next = start.getTime();
    if (next <= bj) next += 24 * 3600 * 1000;
    return next - bj;
  };
  const schedule = (delay) => {
    clearTimeout(timer);
    if (!config.autoEnabled) return;
    const wait = autoWindowDelayMs(Date.now());
    if (wait > 0) {
      timer = setTimeout(() => run("auto"), wait);
      status(`自动模式：等北京时间凌晨2点（约 ${Math.ceil(wait / 60000)} 分钟后）`);
    } else {
      timer = setTimeout(
        () => run("auto"),
        typeof delay === "number" ? delay : AUTO_RUN_INTERVAL_MS,
      );
      status("自动模式：北京时间 2-6 点，每 10 分钟");
    }
  };
  const formConfig = () => ({
    projectId: int(ui.project.value, config.projectId, 0, 2147483647),
    platformJwt: normalizePlatformJwt(ui.platformJwt.value),
    minPurchaseOrderNo: ui.minPurchaseOrderNo.value.trim(),
    dryRun: ui.dryRun.checked,
    autoEnabled: ui.auto.checked,
  });
  const fillForm = () => {
    ui.platformJwt.value = config.platformJwt;
    ui.minPurchaseOrderNo.value = config.minPurchaseOrderNo;
    ui.dryRun.checked = config.dryRun;
    ui.auto.checked = config.autoEnabled;
  };
  // 设置独立成弹窗（不再折叠在悬浮窗里）：打开时按已保存配置回填并刷新项目下拉框。
  const setSettingsOpen = (open) => {
    ui.modalMask.hidden = !open;
    if (!open) return;
    fillForm();
    renderAuthState();
    refreshProjects();
  };
  const debounce = (fn, milliseconds = 500) => {
    let pending = null;
    return (...args) => {
      clearTimeout(pending);
      pending = setTimeout(() => fn(...args), milliseconds);
    };
  };
  const bindAutosave = () => {
    const textBindings = [
      [ui.minPurchaseOrderNo, "minPurchaseOrderNo", (value) => value.trim()],
    ];
    for (const [input, name, normalize] of textBindings) {
      input.addEventListener(
        "input",
        debounce(() => saveField(name, normalize(String(input.value)))),
      );
    }
    if (ui.authButton) {
      ui.authButton.addEventListener("click", async () => {
        try {
          status("等待网页授权…", "warn");
          await openWebAuth();
          await refreshProjects();
          status("授权成功", "success");
          log(`网页授权成功${clean(config.sessionUsername) ? `：${clean(config.sessionUsername)}` : ""}`);
        } catch (error) {
          status("授权失败", "error");
          log(`网页授权失败：${error.message}`, "error");
          renderAuthState();
        }
      });
    }
    ui.dryRun.addEventListener("change", () =>
      saveConfig({ dryRun: ui.dryRun.checked }),
    );
    ui.project.addEventListener("change", () => {
      saveField("projectId", Number(ui.project.value) || 0);
      renderStats();
      log(`已选择${projectLabel(activeProject())}`);
    });
    ui.auto.addEventListener("change", () => {
      saveConfig({ autoEnabled: ui.auto.checked });
      if (config.autoEnabled) {
        log("自动模式已开启（仅北京时间 02:00–06:00 执行）");
        schedule(1500);
      } else {
        clearTimeout(timer);
        status("自动模式已关闭");
        log("自动模式已关闭");
      }
    });
  };
  const minimize = (value = host.dataset.minimized !== "true") => {
    host.dataset.minimized = String(value);
    ui.minimize.textContent = value ? "□" : "—";
    saveConfig({ minimized: value });
  };
  const drag = (handle) => {
    let active = false;
    let startX;
    let startY;
    let startRight;
    let startBottom;
    handle.addEventListener("pointerdown", (event) => {
      if (event.target.closest("button")) return;
      active = true;
      startX = event.clientX;
      startY = event.clientY;
      startRight = Number.parseFloat(host.style.right) || 20;
      startBottom = Number.parseFloat(host.style.bottom) || 20;
      handle.setPointerCapture(event.pointerId);
    });
    handle.addEventListener("pointermove", (event) => {
      if (!active) return;
      host.style.right = `${Math.max(0, startRight - event.clientX + startX)}px`;
      host.style.bottom = `${Math.max(0, startBottom - event.clientY + startY)}px`;
    });
    handle.addEventListener("pointerup", (event) => {
      if (!active) return;
      active = false;
      handle.releasePointerCapture(event.pointerId);
      saveConfig({
        panelRight: Number.parseFloat(host.style.right),
        panelBottom: Number.parseFloat(host.style.bottom),
      });
    });
  };
  const createPanel = () => {
    host = document.createElement("div");
    host.id = "huaxing-tracking-sync-userscript";
    host.style.cssText = `position:fixed;z-index:2147483647;right:${Number(config.panelRight) || 20}px;bottom:${Number(config.panelBottom) || 20}px`;
    const shadow = host.attachShadow({ mode: "open" });
    shadow.innerHTML = `
<style>
:host{all:initial;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","Microsoft YaHei",sans-serif;color:#12161d}*{box-sizing:border-box}.panel{width:380px;overflow:hidden;border:1px solid #e2e7ef;border-radius:10px;background:#fff;box-shadow:0 18px 45px #0f172a38}.head{display:flex;align-items:center;gap:8px;padding:9px 10px 9px 14px;color:#fff;background:#3f63d8;cursor:move;user-select:none}.title{flex:1;font-size:14px;font-weight:700}.status{max-width:170px;overflow:hidden;padding:3px 8px;border-radius:6px;background:#ffffff2e;font-size:11px;text-overflow:ellipsis;white-space:nowrap}.status[data-kind=success]{background:#10b98155}.status[data-kind=warn]{background:#f59e0b66}.status[data-kind=error]{background:#ef444466}.mini{width:28px;height:28px;border:0;border-radius:6px;color:#fff;background:#ffffff22;cursor:pointer}.body{padding:12px}:host([data-minimized=true]) .body{display:none}:host([data-minimized=true]) .panel{width:260px}.toolbar{display:flex;align-items:center;gap:9px}.run,.sync-codes,.save,.settings-open,.clear-cooldown{height:34px;border-radius:6px;padding:0 14px;font-weight:650;cursor:pointer}.run{border:0;color:#fff;background:#3f63d8}.save,.settings-open,.sync-codes{border:1px solid #e2e7ef;color:#2b3340;background:#fff}.sync-codes{color:#3f63d8}.clear-cooldown{border:1px solid #fecaca;color:#b91c1c;background:#fff}.switch{display:flex;align-items:center;gap:6px;margin-left:auto;font-size:12px;color:#5b6472}.switch input,.check input{accent-color:#3f63d8}.stats{margin:10px 0;padding:8px 10px;border-radius:4px;color:#5b6472;background:#f7f9fc;font-size:12px}.settings{display:grid;grid-template-columns:1fr 1fr;gap:9px}label{display:grid;gap:4px;color:#6b7280;font-size:11px}input[type=text],input[type=number],select{width:100%;height:34px;border:1px solid #e2e7ef;border-radius:6px;padding:0 8px;background:#fff;color:#12161d}.full{grid-column:1/-1}.check{display:flex;align-items:center;gap:6px}.auth-row{display:flex;align-items:center;justify-content:space-between;gap:10px}.auth-line{display:flex;align-items:center;gap:8px}.web-auth{height:30px;border:1px solid #3f63d8;border-radius:6px;padding:0 12px;color:#3f63d8;background:#fff;font-weight:650;cursor:pointer}.web-auth:hover{background:#eef2fd}.auth-state{color:#6b7280;font-size:11px}.auth-state[data-kind=success]{color:#0f9d58}.logs{height:170px;margin-top:10px;overflow:auto;border-radius:4px;padding:8px;color:#e2e7ef;background:#20252b;font:11px/1.55 Consolas,"Microsoft YaHei",monospace}.logs div{margin-bottom:2px;overflow-wrap:anywhere}.logs .success{color:#6ee7b7}.logs .warn{color:#fcd34d}.logs .error{color:#fca5a5}button:disabled{opacity:.55;cursor:wait}.modal-mask{position:fixed;inset:0;display:flex;align-items:center;justify-content:center;padding:16px;background:#0f172a66}.modal-mask[hidden]{display:none}.modal{display:flex;flex-direction:column;width:min(520px,calc(100vw - 32px));max-height:calc(100vh - 32px);overflow:auto;border:1px solid #e2e7ef;border-radius:10px;background:#fff;box-shadow:0 24px 60px #0f172a55}.modal-head{display:flex;align-items:center;justify-content:space-between;padding:12px 14px;border-bottom:1px solid #eef1f6;font-size:14px;font-weight:700}.modal-close{width:28px;height:28px;border:0;border-radius:4px;color:#5b6472;background:#f7f9fc;font-size:18px;line-height:1;cursor:pointer}.modal-body{padding:12px 14px}.modal-foot{display:flex;align-items:center;justify-content:space-between;gap:9px;padding:0 14px 14px}
</style>
<section class="panel"><header class="head"><div class="title">华友印尼数据平台同步</div><div class="status">待机</div><button class="mini" title="最小化">—</button></header><div class="body"><div class="toolbar"><button class="run">同步一次</button><button class="sync-codes" title="从平台“物料编码”报表导出并整表更新当前项目的物料编码库">同步编码库</button><label class="switch"><input class="auto" type="checkbox">自动模式</label><button class="settings-open" title="连接与同步设置">设置</button></div><div class="stats">项目：未选择 · 申购单 0 · 追溯号命中 0 · 更新 0 · 跳过 0 · 失败 0</div><div class="logs"></div></div></section><div class="modal-mask" hidden><section class="modal" role="dialog" aria-modal="true" aria-label="连接与同步设置"><header class="modal-head"><span>连接与同步设置</span><button class="modal-close" title="关闭">×</button></header><div class="modal-body"><div class="settings"><label class="full">项目<select class="project"></select></label><label class="full auth-row"><span>登录态</span><div class="auth-line"><button class="web-auth" type="button">网页授权登录</button><span class="auth-state">未授权</span></div></label><label class="full">平台 JWT<input class="platform-jwt" type="text" autocomplete="off" placeholder="粘贴抓包的 JWT（写入 fine_auth_token 登录 cookie）"></label><label class="full">申购单号起始<input class="min-po-no" type="text" placeholder="如 P05SG0300"></label><label class="check full"><input class="dry-run" type="checkbox">演练模式</label></div></div><div class="modal-foot"><button class="clear-cooldown">清除冷却</button><button class="save">保存设置</button></div></section></div>`;
    document.documentElement.append(host);
    ui = {
      status: shadow.querySelector(".status"),
      minimize: shadow.querySelector(".mini"),
      run: shadow.querySelector(".run"),
      syncCodes: shadow.querySelector(".sync-codes"),
      auto: shadow.querySelector(".auto"),
      stats: shadow.querySelector(".stats"),
      logs: shadow.querySelector(".logs"),
      settingsOpen: shadow.querySelector(".settings-open"),
      modalMask: shadow.querySelector(".modal-mask"),
      modalClose: shadow.querySelector(".modal-close"),
      clearCooldown: shadow.querySelector(".clear-cooldown"),
      authButton: shadow.querySelector(".web-auth"),
      authState: shadow.querySelector(".auth-state"),
      project: shadow.querySelector(".project"),
      platformJwt: shadow.querySelector(".platform-jwt"),
      minPurchaseOrderNo: shadow.querySelector(".min-po-no"),
      dryRun: shadow.querySelector(".dry-run"),
      save: shadow.querySelector(".save"),
    };
    fillForm();
    bindAutosave();
    minimize(Boolean(config.minimized));
    drag(shadow.querySelector(".head"));
    ui.minimize.addEventListener("click", () => minimize());
    ui.run.addEventListener("click", () => run());
    ui.syncCodes.addEventListener("click", () => syncMaterialCodes());
    ui.settingsOpen.addEventListener("click", () => setSettingsOpen(true));
    ui.modalClose.addEventListener("click", () => setSettingsOpen(false));
    ui.modalMask.addEventListener("click", (event) => {
      if (event.target === ui.modalMask) setSettingsOpen(false);
    });
    window.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && !ui.modalMask.hidden) setSettingsOpen(false);
    });
    ui.clearCooldown.addEventListener("click", async () => {
      const project = activeProject();
      if (!projectStateId() || !project) {
        log("请先在设置弹窗的“项目”下拉框选择项目，再清除该项目的冷却记录", "warn");
        return;
      }
      ui.clearCooldown.disabled = true;
      try {
        const removed = await idbClearCooldown(projectStateId());
        // 冷却记录清掉后游标也一并重置：否则上次因冷却被跳过的整批不会重新处理。
        writeCursor(0);
        log(
          `已清除项目「${projectOptionLabel(project)}」的 ${removed} 条 3 天冷却记录，批次游标已重置；下次同步会重新查询平台`,
          "success",
        );
      } catch (error) {
        log(`清除冷却记录失败：${error.message}`, "error");
      } finally {
        ui.clearCooldown.disabled = false;
      }
    });
    ui.save.addEventListener("click", () => {
      const previousPlatformJwt = normalizePlatformJwt(config.platformJwt);
      const values = formConfig();
      saveConfig(values);
      fillForm();
      log("设置已保存", "success");
      setSettingsOpen(false);
      if (values.platformJwt) {
        const result = applyPlatformJwt(values.platformJwt, {
          previous: previousPlatformJwt,
          reloadOnLogin: true,
        });
        if (!result.ok) {
          log(
            result.expired
              ? `平台 JWT 已过期（${formatPlatformJwtExpiry(result.exp)}），请重新抓包`
              : `写入平台 JWT 失败：${result.error}`,
            result.expired ? "warn" : "error",
          );
        }
        if (result.reloaded) return;
      }
      refreshProjects();
      if (config.autoEnabled) schedule(1500);
      else {
        clearTimeout(timer);
        status("待机");
      }
    });
    renderStats();
    refreshProjects();
    if (config.autoEnabled) schedule(3000);
  };

  GM_registerMenuCommand("印尼数据平台：同步一次", () => run());
  GM_registerMenuCommand("印尼数据平台：同步物料编码库", () => syncMaterialCodes());
  GM_registerMenuCommand("印尼数据平台：写入平台 JWT", () => {
    const input = window.prompt("粘贴抓包的物资平台 JWT（fine_auth_token）：", "");
    if (input == null) return;
    const token = normalizePlatformJwt(input);
    if (!token) {
      log("平台 JWT 为空，未写入", "warn");
      return;
    }
    const result = applyPlatformJwt(token, { reloadOnLogin: false });
    if (!result.ok) {
      log(
        result.expired
          ? `平台 JWT 已过期（${formatPlatformJwtExpiry(result.exp)}），请重新抓包`
          : `写入平台 JWT 失败：${result.error}`,
        result.expired ? "warn" : "error",
      );
      return;
    }
    saveField("platformJwt", token);
    if (ui?.platformJwt) ui.platformJwt.value = token;
    if (location.pathname.startsWith("/webroot/decision/login")) location.reload();
  });
  GM_registerMenuCommand("印尼数据平台：切换自动模式", () => {
    saveConfig({ autoEnabled: !config.autoEnabled });
    if (ui) ui.auto.checked = config.autoEnabled;
    if (config.autoEnabled) schedule(1000);
    else clearTimeout(timer);
    log(`自动模式已${config.autoEnabled ? "开启" : "关闭"}`);
  });

  createPanel();
})();
