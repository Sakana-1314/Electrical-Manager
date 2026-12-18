const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { getMessages, t } = require('../../../../utils/i18n');
const { createAgentSocket } = require('../../../../utils/agentSocket');
const {
  ensureProject,
  getCurrentProject,
  getCurrentProjectId,
  getEnabledProjects,
  switchProject,
} = require('../../../../utils/project');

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
    error: entry.error || '',
    key: entry.id || `${entry.name || 'tool'}-${index}`,
  };
}

function decorateMessage(message) {
  const status = message.status || 'COMPLETE';
  const rawTrace = Array.isArray(message.tool_trace) ? message.tool_trace : [];
  const toolTrace = rawTrace.map(decorateTool);
  return {
    id: String(message.id),
    role: message.role === 'user' ? 'user' : 'assistant',
    content: message.content || '',
    status,
    statusLabel: statusLabel(status),
    error_message: message.error_message || '',
    tool_trace: toolTrace,
    hasTools: toolTrace.length > 0,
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
  if (event.error) entry.error = event.error;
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
    llmConfigured: true,
    agentName: '',
    agentDescription: '',
    suggestions: [],
    agentAvailable: false,
    unavailableReason: '',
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
    projectId: 0,
    projectName: '',
    projectOptions: [],
    projectPickerVisible: false,
    projectPickerValue: [],
    keyboardHeight: 0,
    recording: false,
    deletingId: 0,
  },

  onLoad(options) {
    this.agentSocket = createAgentSocket();
    this.activeTurn = null;
    this.detailRequestToken = 0;
    this.conversationsRequestToken = 0;
    this.destroyed = false;
    this.initialConversationId = options && options.conversation ? Number(options.conversation) : 0;
    void this.bootstrap();
  },

  onShow() {
    if (!this.data.loading && !this.data.loadFailed) {
      void this.refreshProjectState();
    }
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
    this.stopVoiceRecording();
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
    this.setData({ loading: true, loadFailed: false, loadError: '' });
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
      await this.refreshProjectState();
      const profile = await request({ url: '/agent/profile' });
      const agentAvailable = Boolean(profile && profile.available);
      const llmConfigured = Boolean(profile && profile.llm_configured);
      let unavailableReason = '';
      if (!llmConfigured) unavailableReason = t('agentLlmNotConfigured');
      else if (!agentAvailable) unavailableReason = (profile && profile.unavailable_reason) || t('agentNoTools');
      const suggestions = await this.loadSuggestions();
      this.setData({
        loading: false,
        agentName: (profile && profile.name) || t('agentTitle'),
        agentDescription: (profile && profile.description) || '',
        suggestions,
        agentAvailable,
        llmConfigured,
        unavailableReason,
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

  async refreshProjectState(force) {
    await ensureProject({ force: force === true });
    const projectId = getCurrentProjectId() || 0;
    const projects = getEnabledProjects();
    const options = projects.map((project) => ({ label: project.label, value: project.id }));
    const current = getCurrentProject();
    const matched = options.find((option) => option.value === projectId);
    this.setData({
      projectId,
      projectName: current
        ? current.label
        : matched
          ? matched.label
          : t('agentProjectNotSelected'),
      projectOptions: options,
      projectPickerValue: matched ? [matched.value] : options.length ? [options[0].value] : [],
    });
    this.refreshCanSend();
  },

  refreshCanSend() {
    const canSend = Boolean(
      this.data.agentAvailable &&
        this.data.llmConfigured &&
        this.data.projectId > 0 &&
        !this.data.streaming,
    );
    const sendDisabled = !canSend || !String(this.data.messageInput || '').trim();
    if (canSend !== this.data.canSend || sendDisabled !== this.data.sendDisabled) {
      this.setData({ canSend, sendDisabled });
    }
  },

  openProjectPicker() {
    if (this.data.streaming) {
      this.toast(t('agentProjectSwitchBlocked'), 'warning');
      return;
    }
    if (!this.data.projectOptions.length) {
      void this.refreshProjectState(true).then(() => {
        if (!this.data.projectOptions.length) this.toast(t('agentProjectRequired'), 'warning');
        else this.setData({ projectPickerVisible: true });
      });
      return;
    }
    this.setData({ projectPickerVisible: true });
  },

  closeProjectPicker() {
    this.setData({ projectPickerVisible: false });
  },

  onProjectPickerVisibleChange(event) {
    this.setData({ projectPickerVisible: Boolean(event.detail && event.detail.visible) });
  },

  onProjectPickerConfirm(event) {
    const values = (event.detail && event.detail.value) || [];
    const projectId = Number(values[0]);
    this.setData({ projectPickerVisible: false });
    if (!projectId || projectId === this.data.projectId) return;
    switchProject(projectId, { reLaunchUrl: AGENT_PAGE_URL });
  },

  scrollToBottom() {
    if (this.destroyed) return;
    try {
      wx.pageScrollTo({ scrollTop: 999999, duration: 0 });
    } catch (_error) {
      // 页面已销毁时忽略
    }
  },

  async loadSuggestions() {
    try {
      const result = await request({ url: '/agent/prompt-templates' });
      const items = result && Array.isArray(result.items) ? result.items : [];
      return items
        .filter((item) => {
          if (!item || item.allowed === false || item.enabled === false) return false;
          const args = Array.isArray(item.arguments) ? item.arguments : [];
          return !args.some((arg) => arg && arg.required);
        })
        .map((item) => ({
          name: item.name,
          title: item.title || item.name,
          description: item.description || item.content || '',
        }));
    } catch (_error) {
      return [];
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

  newConversation() {
    if (this.data.streaming) return;
    this.detailRequestToken += 1;
    this.setData({
      historyVisible: false,
      activeConversationId: 0,
      messages: [],
      detailLoading: false,
    });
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
      this.setData({
        detailLoading: false,
        activeConversationId: id,
        messages: (detail && Array.isArray(detail.messages) ? detail.messages : []).map(
          decorateMessage,
        ),
      });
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
    if (this.data.recording) {
      this.stopVoiceRecording();
      return;
    }
    void this.sendMessage();
  },

  getVoiceManager() {
    if (this.voiceManager || this.voiceInitFailed) return this.voiceManager || null;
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
        this.setData({ recording: true });
      };
      manager.onStop = (result) => {
        if (this.destroyed) return;
        const text = String((result && result.result) || '').trim();
        this.setData({ recording: false });
        if (!text) {
          this.toast(t('agentVoiceEmpty'), 'warning');
          return;
        }
        const current = String(this.data.messageInput || '');
        const separator = current && /[A-Za-z0-9]$/.test(current) ? ' ' : '';
        const merged = `${current}${separator}${text}`;
        this.setData({ messageInput: merged.slice(0, MAX_MESSAGE_LENGTH) });
        this.refreshCanSend();
        if (merged.length > MAX_MESSAGE_LENGTH) {
          this.toast(t('agentMessageTooLong'), 'warning');
        }
      };
      manager.onError = (failure) => {
        if (this.destroyed) return;
        this.setData({ recording: false });
        const message =
          failure && typeof failure.msg === 'string' && failure.msg
            ? failure.msg
            : t('agentVoiceError');
        this.toast(message, 'error');
      };
      this.voiceManager = manager;
    } catch (_error) {
      this.voiceInitFailed = true;
      this.voiceManager = null;
    }
    return this.voiceManager || null;
  },

  promptRecordSettings() {
    if (typeof wx.showModal !== 'function') return;
    wx.showModal({
      title: t('agentVoicePermissionTitle'),
      content: t('agentVoicePermissionContent'),
      confirmText: t('agentVoicePermissionConfirm'),
      cancelText: t('cancel'),
      success: (result) => {
        if (result && result.confirm && typeof wx.openSetting === 'function') {
          wx.openSetting({});
        }
      },
    });
  },

  ensureRecordPermission() {
    return new Promise((resolve) => {
      if (typeof wx.authorize !== 'function') {
        resolve(true);
        return;
      }
      wx.authorize({
        scope: 'scope.record',
        success: () => resolve(true),
        fail: () => {
          this.promptRecordSettings();
          resolve(false);
        },
      });
    });
  },

  stopVoiceRecording() {
    if (!this.voiceManager || !this.data.recording) return;
    try {
      this.voiceManager.stop();
    } catch (_error) {
      // 插件已停止时忽略
    }
  },

  async onVoiceTap() {
    if (this.data.streaming || !this.data.agentAvailable || !this.data.llmConfigured) return;
    if (this.data.recording) {
      this.stopVoiceRecording();
      return;
    }
    const allowed = await this.ensureRecordPermission();
    if (!allowed) return;
    const manager = this.getVoiceManager();
    if (!manager) {
      this.toast(t('agentVoiceUnavailable'), 'warning');
      return;
    }
    try {
      manager.start({ duration: 60000, lang: 'zh_CN' });
    } catch (_error) {
      this.toast(t('agentVoiceError'), 'error');
    }
  },

  async onSuggestionTap(event) {
    const name = event.currentTarget.dataset.name;
    if (!name || this.data.streaming || !this.data.agentAvailable || !this.data.llmConfigured) return;
    try {
      const rendered = await request({
        url: `/agent/prompt-templates/${encodeURIComponent(name)}/render`,
        method: 'POST',
        data: { arguments: {} },
      });
      const content = String((rendered && rendered.content) || '').trim();
      if (content) await this.sendMessage(content);
    } catch (error) {
      this.toast(errorMessage(error, t('agentSendFailed')), 'error');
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
      const content = current.content + event.text;
      this.updateMessageField(index, { content });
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
      const fields = {
        status,
        statusLabel: statusLabel(status),
        isStreaming: false,
        markdownStreaming: null,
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
    const projectId = this.data.projectId || getCurrentProjectId() || 0;
    if (!projectId) {
      this.toast(t('agentProjectRequired'), 'warning');
      return;
    }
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
        const created = await request({
          url: '/agent/conversations',
          method: 'POST',
        });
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
        projectId,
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
