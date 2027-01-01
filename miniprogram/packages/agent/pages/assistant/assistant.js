const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { getMessages, t } = require('../../../../utils/i18n');
const { createAgentSocket } = require('../../../../utils/agentSocket');
const { resolveAgentImageUrls, splitThinkContent } = require('../../../../utils/agentThink');
const { apiBaseUrl } = require('../../../../config/api');
const { canUseAgent } = require('../../../../utils/features');
const { ensureProject, getCurrentProjectId } = require('../../../../utils/project');

const Toast = toastModule.default || toastModule;
const MAX_MESSAGE_LENGTH = 8000;
const AGENT_PAGE_URL = '/packages/agent/pages/assistant/assistant';

function formatDateTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const pad = (part) => String(part).padStart(2, '0');
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function makeTurnId() {
  return `mp-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function isAbortError(error) {
  return Boolean(error) && error.name === 'AbortError';
}

function errorMessage(error, fallback) {
  return (error && error.message) || fallback;
}

function statusLabel(status) {
  if (status === 'STREAMING') return t('agentGenerating');
  if (status === 'INTERRUPTED') return t('agentInterrupted');
  if (status === 'FAILED') return t('agentFailed');
  return '';
}

function toolStatusLabel(status) {
  if (status === 'done') return t('agentToolDone');
  if (status === 'error') return t('agentToolFailed');
  return t('agentToolRunning');
}

function decorateTool(entry, index) {
  const duration = typeof entry.duration_ms === 'number' ? entry.duration_ms : null;
  let durationText = '';
  if (duration !== null) {
    durationText =
      duration >= 1000
        ? t('agentToolDurationSeconds', { value: (duration / 1000).toFixed(1) })
        : t('agentToolDurationMs', { value: duration });
  }
  return {
    id: entry.id || '',
    name: entry.name || '',
    title: entry.title || entry.name || '',
    status: entry.status || 'running',
    statusLabel: toolStatusLabel(entry.status || 'running'),
    duration_ms: duration,
    durationText,
    key: entry.id || `${entry.name || 'tool'}-${index}`,
  };
}

function decorateMessage(message) {
  const status = message.status || 'COMPLETE';
  const rawTrace = Array.isArray(message.tool_trace) ? message.tool_trace : [];
  const toolTrace = rawTrace.map(decorateTool);
  const role = message.role === 'user' ? 'user' : 'assistant';
  const rawContent = message.content || '';
  const parsed =
    role === 'assistant'
      ? splitThinkContent(rawContent, status === 'STREAMING')
      : { visible: rawContent, thinking: '', hasThinking: false };
  const visibleContent =
    role === 'assistant' ? resolveAgentImageUrls(parsed.visible, apiBaseUrl) : parsed.visible;
  return {
    id: String(message.id),
    role,
    content: visibleContent,
    rawContent,
    thinkingText: parsed.thinking,
    hasThinking: parsed.hasThinking,
    status,
    statusLabel: statusLabel(status),
    error_message: message.error_message || '',
    tool_trace: toolTrace,
    hasTools: toolTrace.length > 0,
    thinkingExpanded: false,
    isStreaming: status === 'STREAMING',
    markdownStreaming: status === 'STREAMING' ? { hasNextChunk: true, completeSyntax: false } : null,
    created_at: message.created_at || '',
  };
}

function decorateConversation(item) {
  return {
    id: item.id,
    title: item.title || t('agentConversationUntitled'),
    updatedAtText: formatDateTime(item.updated_at),
  };
}

function upsertToolTrace(trace, event) {
  const next = (trace || []).slice();
  const entry = {
    id: event.id || '',
    name: event.name,
    title: event.title || event.name,
    status: event.status || 'running',
  };
  if (event.duration_ms !== undefined) entry.duration_ms = event.duration_ms;
  const index = entry.id
    ? next.findIndex((item) => item.id === entry.id)
    : next.findIndex((item) => item.name === entry.name && item.status === 'running');
  if (index >= 0) {
    next.splice(index, 1, Object.assign({}, next[index], entry));
  } else {
    next.push(entry);
  }
  return next.map(decorateTool);
}

Page({
  data: {
    i18n: getMessages(),
    loading: true,
    loadFailed: false,
    loadError: '',
    noPermission: false,
    llmConfigured: true,
    agents: [],
    activeAgentId: 0,
    agentName: '',
    agentAvailable: false,
    conversations: [],
    conversationsLoading: false,
    conversationsError: '',
    historyVisible: false,
    activeConversationId: 0,
    detailLoading: false,
    messages: [],
    messageInput: '',
    streaming: false,
    stopping: false,
    canSend: false,
    sendDisabled: true,
    keyboardHeight: 0,
    voiceState: 'idle',
    composerPlaceholder: getMessages().agentInputPlaceholder,
    recordPermissionDenied: false,
    deletingId: 0,
  },

  onLoad(options) {
    this.agentSocket = createAgentSocket();
    this.activeTurn = null;
    this.detailRequestToken = 0;
    this.conversationsRequestToken = 0;
    this.destroyed = false;
    this.voiceManager = null;
    this.voiceActive = false;
    this.voicePendingStop = false;
    this.voiceDiscard = false;
    this.voiceTimer = null;
    this.initialConversationId = options && options.conversation ? Number(options.conversation) : 0;
    void this.bootstrap();
  },

  onShow() {
    if (this.data.recordPermissionDenied) void this.refreshRecordPermission();
  },

  onHide() {
    this.closeSocketAndTurn();
  },

  onUnload() {
    this.destroyed = true;
    this.closeSocketAndTurn();
  },

  toast(message, theme) {
    Toast({
      context: this,
      selector: '#assistant-toast',
      message,
      theme: theme || 'info',
      direction: 'column',
    });
  },

  closeSocketAndTurn() {
    this.discardVoiceRecording();
    if (this.activeTurn) {
      try {
        this.activeTurn.cancel();
      } catch (_error) {
        // 忽略重复取消
      }
      this.activeTurn = null;
    }
    if (this.agentSocket) {
      try {
        this.agentSocket.close();
      } catch (_error) {
        // 已关闭时忽略
      }
    }
  },

  async bootstrap() {
    this.setData({ loading: true, loadFailed: false, loadError: '', noPermission: false });
    try {
      const app = getApp();
      let session = null;
      try {
        session = await app.globalData.authPromise;
      } catch (_error) {
        session = null;
      }
      if (session && session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session && session.requires_profile) {
        wx.reLaunch({
          url: `/pages/bind/bind?redirect=${encodeURIComponent(AGENT_PAGE_URL)}`,
        });
        return;
      }
      // 页面内也按 ai:use 权限位拦截：无权限时只展示无权限提示，不请求智能体接口。
      if (!canUseAgent()) {
        this.setData({ loading: false, noPermission: true });
        return;
      }
      // 项目切换只在申购模块内部；这里静默沿用已选申购项目作为申购工具上下文。
      await ensureProject();
      let agentList = null;
      try {
        agentList = await request({ url: '/agent/agents' });
      } catch (error) {
        const code = error && error.code;
        const status = error && error.status;
        const message = String((error && error.message) || '');
        const unsupported =
          code === 'NOT_FOUND' ||
          code === 'ROUTE_NOT_FOUND' ||
          status === 404 ||
          message.includes('HTTP 404');
        if (!unsupported) throw error;
      }
      let usableAgents = [];
      let llmConfigured = false;
      let toolCount = 0;
      let legacyAvailable = false;
      const legacyProfile = !agentList;
      if (agentList) {
        const items = Array.isArray(agentList.items) ? agentList.items : [];
        usableAgents = items
          .filter((item) => item && item.enabled && item.usable)
          .map((item) => ({
            id: Number(item.id) || 0,
            name: item.name || t('agentTitle'),
            description: item.description || '',
            toolsEnabled: item.tools_enabled !== false,
            toolCount: typeof item.tool_count === 'number' ? item.tool_count : null,
          }));
        llmConfigured = Boolean(agentList.llm_configured);
        toolCount = typeof agentList.tool_count === 'number' ? agentList.tool_count : 0;
      } else {
        // 兼容旧后端：读取单智能体概要并当作唯一可选智能体。
        const profile = await request({ url: '/agent/profile' });
        llmConfigured = Boolean(profile && profile.llm_configured);
        usableAgents = [
          {
            id: 0,
            name: (profile && profile.name) || t('agentTitle'),
            description: (profile && profile.description) || '',
            toolsEnabled: true,
          },
        ];
        legacyAvailable = Boolean(profile && profile.available);
      }
      this.usableAgents = usableAgents;
      this.llmConfigured = llmConfigured;
      this.toolCount = toolCount;
      this.legacyAvailable = legacyAvailable;
      this.legacyProfile = legacyProfile;
      const activeAgent = usableAgents[0] || null;
      this.setData({
        loading: false,
        agents: usableAgents,
        activeAgentId: activeAgent ? activeAgent.id : 0,
        agentName: (activeAgent && activeAgent.name) || t('agentTitle'),
        agentAvailable: this.isAgentReady(activeAgent),
        llmConfigured,
      });
      this.refreshCanSend();
      await this.loadConversations();
      if (
        this.initialConversationId > 0 &&
        this.data.conversations.some((item) => item.id === this.initialConversationId)
      ) {
        await this.selectConversationById(this.initialConversationId);
      }
    } catch (error) {
      this.setData({
        loading: false,
        loadFailed: true,
        loadError: errorMessage(error, t('agentLoadFailed')),
      });
    }
  },

  retryLoad() {
    void this.bootstrap();
  },

  isAgentReady(agent) {
    if (!agent) return false;
    if (this.legacyProfile) {
      // 兼容旧后端：可用性只看旧 profile 接口给出的 available。
      return Boolean(this.llmConfigured && this.legacyAvailable);
    }
    if (!this.llmConfigured) return false;
    if (agent.toolsEnabled === false) return true;
    const count = typeof agent.toolCount === 'number' ? agent.toolCount : this.toolCount || 0;
    return count > 0;
  },

  refreshCanSend() {
    const canSend = Boolean(
      this.data.agentAvailable &&
        this.data.llmConfigured &&
        !this.data.streaming &&
        this.data.voiceState === 'idle',
    );
    const sendDisabled = !canSend || !String(this.data.messageInput || '').trim();
    if (canSend !== this.data.canSend || sendDisabled !== this.data.sendDisabled) {
      this.setData({ canSend, sendDisabled });
    }
  },

  scrollToBottom() {
    if (this.destroyed) return;
    try {
      wx.pageScrollTo({ scrollTop: 999999, duration: 0 });
    } catch (_error) {
      // 页面已销毁时忽略
    }
  },

  async loadConversations() {
    const token = ++this.conversationsRequestToken;
    this.setData({ conversationsLoading: true, conversationsError: '' });
    try {
      const page = await request({
        url: '/agent/conversations',
        data: { page: 1, page_size: 100 },
      });
      if (token !== this.conversationsRequestToken || this.destroyed) return;
      const items = (page && Array.isArray(page.items) ? page.items : []).map(decorateConversation);
      this.setData({ conversations: items, conversationsLoading: false });
    } catch (error) {
      if (token !== this.conversationsRequestToken || this.destroyed) return;
      this.setData({
        conversationsLoading: false,
        conversationsError: errorMessage(error, t('agentConversationsLoadFailed')),
      });
    }
  },

  openHistory() {
    if (this.data.noPermission) return;
    this.setData({ historyVisible: true });
    if (!this.data.conversations.length && !this.data.conversationsLoading) {
      void this.loadConversations();
    }
  },

  closeHistory() {
    this.setData({ historyVisible: false });
  },

  onHistoryVisibleChange(event) {
    this.setData({ historyVisible: Boolean(event.detail && event.detail.visible) });
  },

  newConversation(event) {
    if (this.data.streaming) return;
    const dataset = (event && event.currentTarget && event.currentTarget.dataset) || {};
    const requestedId = Number(dataset.id || 0);
    const availableAgents = this.usableAgents || [];
    const target = requestedId
      ? availableAgents.find((item) => item.id === requestedId) || null
      : availableAgents.find((item) => item.id === this.data.activeAgentId) ||
        availableAgents[0] ||
        null;
    this.detailRequestToken += 1;
    const patch = {
      historyVisible: false,
      activeConversationId: 0,
      messages: [],
      detailLoading: false,
    };
    if (target) {
      patch.activeAgentId = target.id;
      patch.agentName = target.name;
      patch.agentAvailable = this.isAgentReady(target);
    }
    this.setData(patch);
    this.refreshCanSend();
    this.scrollToBottom();
  },

  selectAgent(event) {
    const id = Number(event.currentTarget.dataset.id);
    if (!id || this.data.streaming) return;
    const target = (this.usableAgents || []).find((item) => item.id === id);
    if (!target || id === this.data.activeAgentId) return;
    this.detailRequestToken += 1;
    this.setData({
      activeAgentId: id,
      agentName: target.name,
      agentAvailable: this.isAgentReady(target),
      activeConversationId: 0,
      messages: [],
      detailLoading: false,
    });
    this.refreshCanSend();
    this.scrollToBottom();
  },

  selectConversation(event) {
    const id = Number(event.currentTarget.dataset.id);
    if (!id || this.data.streaming) return;
    this.setData({ historyVisible: false });
    void this.selectConversationById(id);
  },

  async selectConversationById(id) {
    if (!id || this.data.streaming) return;
    const token = ++this.detailRequestToken;
    this.setData({ activeConversationId: id, detailLoading: true });
    try {
      const detail = await request({ url: `/agent/conversations/${id}` });
      if (token !== this.detailRequestToken || this.destroyed) return;
      const patch = {
        detailLoading: false,
        activeConversationId: id,
        messages: (detail && Array.isArray(detail.messages) ? detail.messages : []).map(
          decorateMessage,
        ),
      };
      const detailAgentId =
        detail && detail.agent_id !== undefined && detail.agent_id !== null
          ? Number(detail.agent_id)
          : NaN;
      if (Number.isFinite(detailAgentId) && detailAgentId > 0) {
        const target = (this.usableAgents || []).find((item) => item.id === detailAgentId);
        if (target) {
          patch.activeAgentId = target.id;
          patch.agentName = target.name;
          patch.agentAvailable = this.isAgentReady(target);
        } else if (detail.agent_name) {
          patch.activeAgentId = detailAgentId;
          patch.agentName = detail.agent_name;
          patch.agentAvailable = false;
        }
      }
      this.setData(patch);
      this.refreshCanSend();
      this.scrollToBottom();
    } catch (error) {
      if (token !== this.detailRequestToken || this.destroyed) return;
      this.setData({ detailLoading: false });
      this.toast(errorMessage(error, t('agentLoadFailed')), 'error');
    }
  },

  deleteConversation(event) {
    const id = Number(event.currentTarget.dataset.id);
    if (!id || this.data.streaming || this.data.deletingId) return;
    wx.showModal({
      title: t('agentDeleteTitle'),
      content: t('agentDeleteContent'),
      confirmText: t('confirm'),
      cancelText: t('cancel'),
      success: (result) => {
        if (result && result.confirm) void this.confirmDeleteConversation(id);
      },
    });
  },

  async confirmDeleteConversation(id) {
    if (!id || this.data.deletingId) return;
    this.setData({ deletingId: id });
    try {
      await request({ url: `/agent/conversations/${id}`, method: 'DELETE' });
      if (this.destroyed) return;
      const conversations = this.data.conversations.filter((item) => item.id !== id);
      const patch = { conversations, deletingId: 0 };
      if (this.data.activeConversationId === id) {
        patch.activeConversationId = 0;
        patch.messages = [];
      }
      this.setData(patch);
      this.toast(t('agentDeleteSuccess'), 'success');
    } catch (error) {
      if (this.destroyed) return;
      this.setData({ deletingId: 0 });
      this.toast(errorMessage(error, t('agentDeleteFailed')), 'error');
    }
  },

  toggleThinking(event) {
    const id = String(event.currentTarget.dataset.id || '');
    const index = this.data.messages.findIndex((item) => item.id === id);
    if (index < 0) return;
    this.setData({
      [`messages[${index}].thinkingExpanded`]: !this.data.messages[index].thinkingExpanded,
    });
  },

  onInput(event) {
    const value = (event.detail && event.detail.value) || '';
    this.setData({ messageInput: value });
    this.refreshCanSend();
  },

  onKeyboardHeightChange(event) {
    const height = Number(event.detail && event.detail.height) || 0;
    if (height !== this.data.keyboardHeight) this.setData({ keyboardHeight: height });
  },

  onSendTap() {
    if (this.data.voiceState !== 'idle') return;
    void this.sendMessage();
  },

  voiceCopy(key, fallback) {
    const i18n = this.data.i18n || {};
    const value = i18n[key];
    return typeof value === 'string' && value ? value : fallback || '';
  },

  setVoiceState(state) {
    const key =
      state === 'stopping'
        ? 'agentVoiceTranscribing'
        : state === 'starting' || state === 'recording'
          ? 'agentVoiceRecordingHint'
          : 'agentInputPlaceholder';
    this.setData({
      voiceState: state,
      composerPlaceholder: this.voiceCopy(key, ''),
    });
    this.refreshCanSend();
  },

  clearVoiceTimer() {
    if (this.voiceTimer) {
      clearTimeout(this.voiceTimer);
      this.voiceTimer = null;
    }
  },

  startVoiceTimer(delay, handler) {
    this.clearVoiceTimer();
    this.voiceTimer = setTimeout(() => {
      this.voiceTimer = null;
      handler();
    }, delay);
  },

  resetVoiceSession() {
    this.clearVoiceTimer();
    this.voiceActive = false;
    this.voicePendingStop = false;
    this.voiceDiscard = false;
  },

  applyVoiceIdle(patch) {
    this.resetVoiceSession();
    this.setData(
      Object.assign(
        {
          voiceState: 'idle',
          composerPlaceholder: this.voiceCopy('agentInputPlaceholder', ''),
        },
        patch || {},
      ),
    );
    this.refreshCanSend();
  },

  getVoiceManager() {
    if (this.voiceManager) return this.voiceManager;
    try {
      if (typeof requirePlugin !== 'function') throw new Error('requirePlugin unavailable');
      const plugin = requirePlugin('WechatSI');
      const manager =
        plugin && typeof plugin.getRecordRecognitionManager === 'function'
          ? plugin.getRecordRecognitionManager()
          : null;
      if (!manager) throw new Error('record recognition manager unavailable');
      manager.onStart = () => {
        if (this.destroyed) return;
        if (!this.voiceActive && !this.voicePendingStop) {
          try {
            manager.stop();
          } catch (_error) {
            // 已超时放弃的录音，停止失败时忽略
          }
          return;
        }
        if (this.voicePendingStop) {
          this.voicePendingStop = false;
          if (this.voiceDiscard) {
            try {
              manager.stop();
            } catch (_error) {
              // 页面已隐藏，停止失败时忽略
            }
            return;
          }
          this.setVoiceState('stopping');
          this.startVoiceTimer(8000, () => this.handleVoiceStopTimeout());
          try {
            manager.stop();
          } catch (error) {
            this.handleVoiceFailure(error);
          }
          return;
        }
        this.setVoiceState('recording');
      };
      manager.onStop = (result) => {
        const discard = this.destroyed || this.voiceDiscard;
        this.clearVoiceTimer();
        this.voiceActive = false;
        this.voicePendingStop = false;
        this.voiceDiscard = false;
        if (this.destroyed) return;
        if (discard) {
          this.applyVoiceIdle();
          return;
        }
        const text = String((result && result.result) || '').trim();
        if (!text) {
          this.applyVoiceIdle();
          this.toast(this.voiceCopy('agentVoiceEmpty', ''), 'warning');
          return;
        }
        const current = String(this.data.messageInput || '');
        const separator = current && /[A-Za-z0-9]$/.test(current) ? ' ' : '';
        const merged = `${current}${separator}${text}`;
        this.applyVoiceIdle({ messageInput: merged.slice(0, MAX_MESSAGE_LENGTH) });
        if (merged.length > MAX_MESSAGE_LENGTH) {
          this.toast(this.voiceCopy('agentMessageTooLong', ''), 'warning');
        }
      };
      manager.onError = (failure) => {
        this.resetVoiceSession();
        if (this.destroyed) return;
        console.warn('[agent] voice recognition failed', failure);
        const message =
          failure && typeof failure.msg === 'string' && failure.msg
            ? failure.msg
            : this.voiceCopy('agentVoiceError', '');
        this.applyVoiceIdle();
        this.toast(message, 'error');
      };
      this.voiceManager = manager;
    } catch (error) {
      console.warn('[agent] voice plugin unavailable', error);
      this.voiceManager = null;
    }
    return this.voiceManager || null;
  },

  handleVoiceFailure(error) {
    if (this.destroyed) return;
    console.warn('[agent] voice recording failed', error);
    this.applyVoiceIdle();
    this.toast(this.voiceCopy('agentVoiceError', ''), 'error');
  },

  handleVoiceStopTimeout() {
    this.clearVoiceTimer();
    this.voiceDiscard = true;
    this.voiceActive = false;
    this.voicePendingStop = false;
    if (this.destroyed) return;
    this.setData({
      voiceState: 'idle',
      composerPlaceholder: this.voiceCopy('agentInputPlaceholder', ''),
    });
    this.refreshCanSend();
    this.toast(this.voiceCopy('agentVoiceError', ''), 'error');
  },

  getRecordPermissionStatus() {
    return new Promise((resolve) => {
      if (typeof wx.getSetting !== 'function') {
        resolve(null);
        return;
      }
      wx.getSetting({
        success: (result) => {
          const authSetting = result && result.authSetting;
          if (authSetting && Object.prototype.hasOwnProperty.call(authSetting, 'scope.record')) {
            resolve(Boolean(authSetting['scope.record']));
            return;
          }
          resolve(undefined);
        },
        fail: () => resolve(null),
      });
    });
  },

  async refreshRecordPermission() {
    const status = await this.getRecordPermissionStatus();
    if (this.destroyed) return;
    if (status === true && this.data.recordPermissionDenied) {
      this.setData({ recordPermissionDenied: false });
    }
  },

  onOpenSetting(event) {
    const authSetting = event && event.detail && event.detail.authSetting;
    if (!authSetting || !Object.prototype.hasOwnProperty.call(authSetting, 'scope.record')) {
      return;
    }
    this.setData({ recordPermissionDenied: !authSetting['scope.record'] });
  },

  async ensureRecordPermission() {
    const status = await this.getRecordPermissionStatus();
    if (status === true) {
      if (this.data.recordPermissionDenied) this.setData({ recordPermissionDenied: false });
      return true;
    }
    if (status === false) {
      this.setData({ recordPermissionDenied: true });
      return false;
    }
    if (typeof wx.authorize !== 'function') return true;
    return new Promise((resolve) => {
      wx.authorize({
        scope: 'scope.record',
        success: () => {
          if (!this.destroyed && this.data.recordPermissionDenied) {
            this.setData({ recordPermissionDenied: false });
          }
          resolve(true);
        },
        fail: () => {
          if (!this.destroyed) this.setData({ recordPermissionDenied: true });
          resolve(false);
        },
      });
    });
  },

  stopVoiceRecording() {
    if (!this.voiceManager || !this.voiceActive) return;
    const state = this.data.voiceState;
    if (state === 'stopping' || state === 'idle') return;
    if (state === 'starting') {
      this.voicePendingStop = true;
      this.setVoiceState('stopping');
      this.startVoiceTimer(3000, () => this.handleVoiceStopTimeout());
      return;
    }
    this.setVoiceState('stopping');
    this.startVoiceTimer(8000, () => this.handleVoiceStopTimeout());
    try {
      this.voiceManager.stop();
    } catch (error) {
      this.handleVoiceFailure(error);
    }
  },

  discardVoiceRecording() {
    this.clearVoiceTimer();
    const shouldStop = Boolean(this.voiceManager && this.voiceActive);
    if (shouldStop) {
      this.voiceDiscard = true;
      if (this.data.voiceState === 'starting') {
        // 插件尚未回调 onStart，等它真正开始后再立即停止，避免无效的 stop。
        this.voicePendingStop = true;
      } else {
        this.voicePendingStop = false;
        try {
          this.voiceManager.stop();
        } catch (_error) {
          // 插件已停止时忽略
        }
      }
    } else {
      this.voiceDiscard = false;
    }
    this.voiceActive = false;
    if (!this.destroyed && this.data.voiceState !== 'idle') {
      this.setData({
        voiceState: 'idle',
        composerPlaceholder: this.voiceCopy('agentInputPlaceholder', ''),
      });
      this.refreshCanSend();
    }
  },

  async onVoiceTap() {
    if (this.data.streaming || !this.data.agentAvailable || !this.data.llmConfigured) return;
    const state = this.data.voiceState;
    if (state === 'starting' || state === 'recording') {
      this.stopVoiceRecording();
      return;
    }
    if (state !== 'idle') return;
    const allowed = await this.ensureRecordPermission();
    if (!allowed || this.destroyed) return;
    if (this.data.streaming || this.data.voiceState !== 'idle') return;
    const manager = this.getVoiceManager();
    if (!manager) {
      this.toast(this.voiceCopy('agentVoiceUnavailable', ''), 'warning');
      return;
    }
    this.voiceActive = true;
    this.voicePendingStop = false;
    this.voiceDiscard = false;
    this.setVoiceState('starting');
    try {
      manager.start({ duration: 60000, lang: 'zh_CN' });
    } catch (error) {
      this.handleVoiceFailure(error);
    }
  },

  onStopTap() {
    if (!this.activeTurn || this.data.stopping) return;
    this.setData({ stopping: true });
    this.activeTurn.cancel();
  },

  updateMessageField(index, fields, scroll) {
    const updates = {};
    Object.keys(fields).forEach((key) => {
      updates[`messages[${index}].${key}`] = fields[key];
    });
    this.setData(updates, () => {
      if (scroll !== false) this.scrollToBottom();
    });
  },

  handleStreamEvent(index, event, state) {
    const current = this.data.messages[index];
    if (!current) return;
    if (event.type === 'delta') {
      const rawContent = (current.rawContent || '') + event.text;
      const parsed = splitThinkContent(rawContent, true);
      this.updateMessageField(index, {
        rawContent,
        content: resolveAgentImageUrls(parsed.visible, apiBaseUrl),
        thinkingText: parsed.thinking,
        hasThinking: parsed.hasThinking,
      });
      return;
    }
    if (event.type === 'tool') {
      const toolTrace = upsertToolTrace(current.tool_trace, event);
      this.updateMessageField(index, { tool_trace: toolTrace, hasTools: toolTrace.length > 0 });
      return;
    }
    if (event.type === 'error') {
      state.error = { code: event.code, message: event.message };
      this.updateMessageField(index, { error_message: event.message }, false);
      return;
    }
    if (event.type === 'done') {
      state.doneReceived = true;
      const status =
        event.status === 'COMPLETE'
          ? 'COMPLETE'
          : event.status === 'INTERRUPTED'
            ? 'INTERRUPTED'
            : 'FAILED';
      const rawContent = current.rawContent || '';
      const parsed = splitThinkContent(rawContent, false);
      const fields = {
        status,
        statusLabel: statusLabel(status),
        isStreaming: false,
        markdownStreaming: null,
        content: resolveAgentImageUrls(parsed.visible, apiBaseUrl),
        thinkingText: parsed.thinking,
        hasThinking: parsed.hasThinking,
        thinkingExpanded: false,
      };
      if (status === 'COMPLETE') fields.error_message = '';
      if (status === 'INTERRUPTED' && !(state.error && state.error.message)) {
        fields.error_message = t('agentStoppedMessage');
      }
      this.updateMessageField(index, fields);
    }
  },

  async reloadAfterTurn(conversationId) {
    try {
      await this.loadConversations();
      if (
        conversationId &&
        this.data.activeConversationId === conversationId &&
        !this.destroyed
      ) {
        this.detailRequestToken += 1;
        const detail = await request({ url: `/agent/conversations/${conversationId}` });
        if (this.destroyed || this.data.activeConversationId !== conversationId) return;
        this.setData({
          messages: (detail && Array.isArray(detail.messages) ? detail.messages : []).map(
            decorateMessage,
          ),
        });
        this.scrollToBottom();
      }
    } catch (_error) {
      // 刷新持久化详情失败时保留本地流式结果，不打断用户。
    }
  },

  async sendMessage(preset) {
    if (this.data.noPermission) return;
    if (!this.data.canSend || this.data.streaming) return;
    const content = String(preset !== undefined ? preset : this.data.messageInput).trim();
    if (!content) {
      if (preset === undefined) this.toast(t('agentMessageRequired'), 'warning');
      return;
    }
    if (content.length > MAX_MESSAGE_LENGTH) {
      this.toast(t('agentMessageTooLong'), 'warning');
      return;
    }
    const projectId = getCurrentProjectId() || 0;
    if (preset === undefined) {
      this.setData({ messageInput: '', sendDisabled: true });
    }

    const localKey = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    const userId = `local-user-${localKey}`;
    const assistantId = `local-assistant-${localKey}`;
    const now = new Date().toISOString();
    const userMessage = decorateMessage({
      id: userId,
      role: 'user',
      content,
      status: 'COMPLETE',
      created_at: now,
    });
    const assistantMessage = decorateMessage({
      id: assistantId,
      role: 'assistant',
      content: '',
      status: 'STREAMING',
      created_at: now,
    });
    // 未完成回答的回复默认展开思考过程，回答结束后再自动收起。
    assistantMessage.thinkingExpanded = true;
    const messages = this.data.messages.concat([userMessage, assistantMessage]);
    const assistantIndex = messages.length - 1;
    this.setData({
      messages,
      streaming: true,
      stopping: false,
      canSend: false,
      sendDisabled: true,
    });
    this.scrollToBottom();

    const turnId = makeTurnId();
    let conversationId = this.data.activeConversationId;
    const streamState = { error: null, doneReceived: false };
    try {
      if (!conversationId) {
        const createOptions = {
          url: '/agent/conversations',
          method: 'POST',
        };
        if (this.data.activeAgentId > 0) {
          createOptions.data = { agent_id: this.data.activeAgentId };
        }
        const created = await request(createOptions);
        conversationId = created.id;
        const conversation = decorateConversation(created);
        this.setData({
          activeConversationId: conversationId,
          conversations: [conversation].concat(
            this.data.conversations.filter((item) => item.id !== conversation.id),
          ),
        });
      }
      if (this.destroyed) return;
      const handle = this.agentSocket.streamTurn({
        projectId: projectId || undefined,
        conversationId,
        content,
        turnId,
        onEvent: (event) => this.handleStreamEvent(assistantIndex, event, streamState),
      });
      this.activeTurn = handle;
      await handle.promise;
      if (this.destroyed) return;
      const assistant = this.data.messages[assistantIndex];
      if (assistant && assistant.status === 'STREAMING') {
        if (streamState.error) {
          this.updateMessageField(
            assistantIndex,
            {
              status: 'FAILED',
              statusLabel: statusLabel('FAILED'),
              error_message: streamState.error.message,
              isStreaming: false,
              markdownStreaming: null,
              thinkingExpanded: false,
            },
            false,
          );
        } else {
          this.updateMessageField(
            assistantIndex,
            {
              status: 'COMPLETE',
              statusLabel: '',
              error_message: '',
              isStreaming: false,
              markdownStreaming: null,
              thinkingExpanded: false,
            },
            false,
          );
        }
      }
      await this.reloadAfterTurn(conversationId);
    } catch (error) {
      if (this.destroyed) return;
      if (isAbortError(error)) {
        const assistant = this.data.messages[assistantIndex];
        if (assistant && assistant.status === 'STREAMING') {
          this.updateMessageField(
            assistantIndex,
            {
              status: 'INTERRUPTED',
              statusLabel: statusLabel('INTERRUPTED'),
              error_message: t('agentStoppedMessage'),
              isStreaming: false,
              markdownStreaming: null,
              thinkingExpanded: false,
            },
            false,
          );
        }
      } else if (!conversationId) {
        this.setData({
          messages: this.data.messages.filter(
            (item) => item.id !== userId && item.id !== assistantId,
          ),
        });
        if (preset === undefined) this.setData({ messageInput: content });
        this.toast(errorMessage(error, t('agentCreateConversationFailed')), 'error');
      } else {
        const message = streamState.error
          ? streamState.error.message
          : errorMessage(error, t('agentSendFailed'));
        const assistant = this.data.messages[assistantIndex];
        if (assistant) {
          this.updateMessageField(
            assistantIndex,
            {
              status: 'FAILED',
              statusLabel: statusLabel('FAILED'),
              error_message: message,
              isStreaming: false,
              markdownStreaming: null,
              thinkingExpanded: false,
            },
            false,
          );
        }
        this.toast(
          error && (error.code === 'INVALID_TOKEN' || error.code === 'UNAUTHORIZED')
            ? t('agentAuthExpired')
            : message,
          'error',
        );
      }
    } finally {
      if (!this.destroyed) {
        this.activeTurn = null;
        this.setData({ streaming: false, stopping: false });
        this.refreshCanSend();
      }
    }
  },
});
