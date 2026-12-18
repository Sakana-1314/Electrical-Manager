/**
 * 小程序智能体 WebSocket 客户端（与网页端共用同一套帧协议）。
 *
 * - 建连后首帧 auth 携带 access token（URL 不携带令牌），等待 ready 后才发送 turn.start；
 * - 首帧鉴权失败（INVALID_TOKEN / UNAUTHORIZED）时刷新令牌并重连一次，沿用同一个 turn_id；
 * - 每 20 秒应用层 ping / pong 保活，60 秒无帧或心跳超时由服务端 / 客户端断开；
 * - 停止生成发送 turn.cancel，不直接断开连接；页面隐藏 / 卸载时由页面调用 close() 取消当前回合。
 */
const { apiBaseUrl } = require('../config/api');

const HEARTBEAT_INTERVAL_MS = 20000;
const HEARTBEAT_TIMEOUT_MS = 10000;
const READY_TIMEOUT_MS = 10000;

function makeError(code, message) {
  const error = new Error(message || '智能体请求失败，请稍后重试');
  error.code = code;
  return error;
}

function abortError() {
  const error = new Error('已停止生成');
  error.name = 'AbortError';
  error.code = 'AGENT_INTERRUPTED';
  return error;
}

function networkError(message) {
  return makeError('NETWORK_ERROR', message || '无法连接智能体服务，请检查网络后重试');
}

function buildWsUrl(projectId) {
  const base = String(apiBaseUrl || '').replace(/\/+$/, '');
  if (!base) return '';
  const wsBase = base.replace(/^https:/i, 'wss:').replace(/^http:/i, 'ws:');
  const id = Number(projectId);
  const query = Number.isInteger(id) && id > 0 ? `?project_id=${encodeURIComponent(String(id))}` : '';
  return `${wsBase}/agent/ws${query}`;
}

function isRecord(value) {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function parseAgentEvent(event, rawData) {
  if (typeof event !== 'string' || !isRecord(rawData)) return null;
  const data = rawData;
  if (event === 'delta') {
    return typeof data.text === 'string' ? { type: 'delta', text: data.text } : null;
  }
  if (event === 'tool') {
    if (typeof data.name !== 'string' || !data.name) return null;
    const status =
      data.status === 'running' || data.status === 'done' || data.status === 'error'
        ? data.status
        : 'running';
    const tool = {
      name: data.name,
      title: typeof data.title === 'string' && data.title ? data.title : data.name,
      status,
    };
    if (typeof data.id === 'string' && data.id) tool.id = data.id;
    if (typeof data.duration_ms === 'number' && isFinite(data.duration_ms)) {
      tool.duration_ms = data.duration_ms;
    }
    if (typeof data.error === 'string' && data.error) tool.error = data.error;
    return Object.assign({ type: 'tool' }, tool);
  }
  if (event === 'done') {
    return {
      type: 'done',
      conversation_id:
        typeof data.conversation_id === 'number' && isFinite(data.conversation_id)
          ? data.conversation_id
          : 0,
      message_id: typeof data.message_id === 'number' && isFinite(data.message_id) ? data.message_id : 0,
      status: typeof data.status === 'string' && data.status ? data.status : 'COMPLETE',
    };
  }
  if (event === 'error') {
    return {
      type: 'error',
      code: typeof data.code === 'string' && data.code ? data.code : 'AGENT_ERROR',
      message:
        typeof data.message === 'string' && data.message ? data.message : '生成失败，请稍后重试',
    };
  }
  return null;
}

function errorFromFrame(frame) {
  const code = typeof frame.code === 'string' && frame.code ? frame.code : 'AGENT_ERROR';
  const message =
    typeof frame.message === 'string' && frame.message ? frame.message : '智能体请求失败，请稍后重试';
  return makeError(code, message);
}

function isAuthError(error) {
  return Boolean(error) && (error.code === 'INVALID_TOKEN' || error.code === 'UNAUTHORIZED');
}

/**
 * 创建一个页面级 WebSocket 客户端。一个客户端同一时间只承载一个回合（页面也只允许串行发送）。
 *
 * @param {{ getToken?: () => string, refreshToken?: () => Promise<unknown> }} [options]
 */
function createAgentSocket(options = {}) {
  const getToken =
    options.getToken ||
    (() => {
      try {
        return wx.getStorageSync('miniProgramAccessToken') || '';
      } catch (_error) {
        return '';
      }
    });
  const refreshToken =
    options.refreshToken ||
    (() => {
      const auth = require('./auth');
      return auth.refreshAccessToken();
    });

  let task = null;
  let ready = false;
  let connecting = null;
  let readyWaiter = null;
  let active = null;
  let fatalError = null;
  let pingTimer = null;
  let pongTimer = null;

  function clearPongTimer() {
    if (pongTimer) {
      clearTimeout(pongTimer);
      pongTimer = null;
    }
  }

  function stopHeartbeat() {
    if (pingTimer) {
      clearInterval(pingTimer);
      pingTimer = null;
    }
    clearPongTimer();
  }

  function sendJson(payload) {
    if (!task || !ready) return false;
    try {
      task.send({ data: JSON.stringify(payload) });
      return true;
    } catch (_error) {
      return false;
    }
  }

  function failReady(error) {
    if (!readyWaiter) return;
    const waiter = readyWaiter;
    readyWaiter = null;
    clearTimeout(waiter.timer);
    waiter.reject(error);
  }

  function finishActive(error) {
    if (!active || active.settled) return;
    active.settled = true;
    const current = active;
    active = null;
    if (error) current.reject(error);
    else current.resolve();
  }

  function closeTask() {
    const current = task;
    task = null;
    ready = false;
    stopHeartbeat();
    if (current) {
      try {
        current.close({ code: 1000, reason: 'client close' });
      } catch (_error) {
        // 已关闭时忽略
      }
    }
  }

  function handleTransportError(error) {
    const err = error || fatalError || networkError();
    fatalError = null;
    closeTask();
    failReady(err);
    finishActive(err);
  }

  function startHeartbeat() {
    stopHeartbeat();
    pingTimer = setInterval(() => {
      if (!task || !ready) return;
      if (!sendJson({ type: 'ping', ts: Date.now() })) return;
      if (pongTimer) return;
      pongTimer = setTimeout(() => {
        pongTimer = null;
        handleTransportError(networkError('智能体连接超时，请重试'));
      }, HEARTBEAT_TIMEOUT_MS);
    }, HEARTBEAT_INTERVAL_MS);
  }

  function handleMessage(raw) {
    let parsed = null;
    try {
      parsed = JSON.parse(typeof raw === 'string' ? raw : '');
    } catch (_error) {
      return;
    }
    if (!isRecord(parsed)) return;
    const type = typeof parsed.type === 'string' ? parsed.type : '';
    if (type === 'ready') {
      ready = true;
      fatalError = null;
      if (readyWaiter) {
        const waiter = readyWaiter;
        readyWaiter = null;
        clearTimeout(waiter.timer);
        waiter.resolve();
      }
      startHeartbeat();
      return;
    }
    if (type === 'pong') {
      clearPongTimer();
      return;
    }
    if (type === 'error') {
      const error = errorFromFrame(parsed);
      if (!ready) {
        fatalError = error;
        failReady(error);
        closeTask();
      } else {
        const turnId = typeof parsed.turn_id === 'string' ? parsed.turn_id : '';
        if (turnId && active && active.turnId === turnId) {
          finishActive(error);
        } else {
          handleTransportError(error);
        }
      }
      return;
    }
    if (type === 'turn.rejected') {
      const turnId = typeof parsed.turn_id === 'string' ? parsed.turn_id : '';
      if (active && active.turnId === turnId) finishActive(errorFromFrame(parsed));
      return;
    }
    if (type === 'turn.event') {
      const turnId = typeof parsed.turn_id === 'string' ? parsed.turn_id : '';
      if (!active || active.settled || active.turnId !== turnId) return;
      const event = parseAgentEvent(parsed.event, parsed.data);
      if (!event) return;
      try {
        active.onEvent(event);
      } catch (_error) {
        // 页面回调异常不中断连接
      }
      if (event.type === 'done') finishActive(null);
      return;
    }
  }

  function openSocket(projectId) {
    if (connecting) return connecting;
    const url = buildWsUrl(projectId);
    if (!url) {
      return Promise.reject(networkError('未配置接口地址，无法连接智能体'));
    }
    if (typeof wx.connectSocket !== 'function') {
      return Promise.reject(networkError('当前环境不支持 WebSocket'));
    }
    const promise = new Promise((resolve, reject) => {
      closeTask();
      ready = false;
      fatalError = null;
      let current = null;
      const timer = setTimeout(() => {
        fatalError = networkError('连接智能体服务超时，请稍后重试');
        failReady(fatalError);
        handleTransportError(fatalError);
      }, READY_TIMEOUT_MS);
      readyWaiter = { resolve, reject, timer };
      try {
        current = wx.connectSocket({
          url,
          fail: (error) => {
            if (task !== current) return;
            const message = (error && error.errMsg) || '无法连接智能体服务，请检查网络后重试';
            handleTransportError(networkError(message));
          },
        });
      } catch (error) {
        reject(networkError((error && error.message) || '无法建立智能体连接'));
        readyWaiter = null;
        clearTimeout(timer);
        return;
      }
      if (!current || typeof current.onMessage !== 'function') {
        reject(networkError('无法建立智能体连接'));
        readyWaiter = null;
        clearTimeout(timer);
        return;
      }
      task = current;
      current.onOpen(() => {
        if (task !== current) return;
        try {
          current.send({ data: JSON.stringify({ type: 'auth', token: getToken() || '' }) });
        } catch (_error) {
          handleTransportError(networkError('发送认证消息失败，请重试'));
        }
      });
      current.onMessage((event) => {
        if (task !== current) return;
        handleMessage(event && event.data);
      });
      current.onClose(() => {
        if (task !== current) return;
        handleTransportError(ready ? networkError('智能体连接已断开，请重试') : null);
      });
      current.onError(() => {
        if (task !== current) return;
        handleTransportError(networkError('智能体连接异常，请重试'));
      });
    });
    connecting = promise;
    promise.then(
      () => {
        if (connecting === promise) connecting = null;
      },
      () => {
        if (connecting === promise) connecting = null;
      },
    );
    return promise;
  }

  function ensureReady(projectId) {
    if (task && ready) return Promise.resolve();
    if (connecting) return connecting;
    return openSocket(projectId);
  }

  function reset() {
    fatalError = null;
    closeTask();
    failReady(abortError());
    finishActive(abortError());
  }

  function close() {
    fatalError = null;
    closeTask();
    failReady(abortError());
    finishActive(abortError());
  }

  function sendTurnOnce(turnId, conversationId, content, onEvent) {
    return new Promise((resolve, reject) => {
      if (!task || !ready) {
        reject(networkError('智能体连接已断开，请重新发送'));
        return;
      }
      active = {
        turnId,
        onEvent,
        resolve,
        reject,
        settled: false,
      };
      const sent = sendJson({
        type: 'turn.start',
        turn_id: turnId,
        conversation_id: conversationId,
        content,
      });
      if (!sent) finishActive(networkError('智能体连接已断开，请重新发送'));
    });
  }

  /**
   * 发送一条消息并消费流式事件。
   * @param {{ projectId: number, conversationId: number, content: string, turnId: string, onEvent: Function }} params
   * @returns {{ promise: Promise<void>, cancel: () => void }}
   */
  function streamTurn(params) {
    const projectId = params.projectId;
    const conversationId = params.conversationId;
    const content = params.content;
    const turnId = params.turnId;
    const onEvent = params.onEvent;
    const promise = (async () => {
      let authRetried = false;
      for (;;) {
        try {
          await ensureReady(projectId);
          await sendTurnOnce(turnId, conversationId, content, onEvent);
          return;
        } catch (error) {
          if (!authRetried && isAuthError(error)) {
            authRetried = true;
            try {
              await refreshToken();
            } catch (_refreshError) {
              throw error;
            }
            reset();
            continue;
          }
          throw error;
        }
      }
    })();
    return {
      promise,
      cancel: () => {
        if (active && active.turnId === turnId) {
          sendJson({ type: 'turn.cancel', turn_id: turnId });
        }
      },
    };
  }

  return {
    close,
    ensureReady,
    streamTurn,
  };
}

module.exports = {
  buildWsUrl,
  createAgentSocket,
  parseAgentEvent,
};
