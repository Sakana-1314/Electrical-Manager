const toastModule = require('tdesign-miniprogram/toast/index');
const { request } = require('../../../../utils/request');
const { createClientRequestId } = require('../../../../utils/material');
const { buildRedirectQuery } = require('../../../../utils/navigation');
const { getMessages, t } = require('../../../../utils/i18n');
const { cleanStringFields, present } = require('../../../../utils/display');
const { hasPermission } = require('../../../../utils/features');
const { formatDateTime } = require('../../../../utils/time');
const { prepareShareCard, shareCardPayload } = require('../../../../utils/shareCard');
const Toast = toastModule.default || toastModule;

const SOURCE_KEYS = {
  MANUAL: 'operationSourceManual',
  MINI_PROGRAM: 'operationSourceMiniProgram',
  REVERSAL: 'operationSourceReversal',
  INITIALIZATION: 'operationSourceInitialization',
};

function sourceLabel(sourceType) {
  return t(SOURCE_KEYS[sourceType] || 'operationSourceManual');
}

function decorateLine(line, index) {
  const remaining = Number(line.remaining_qty);
  const hasRemaining = Number.isFinite(remaining) && remaining > 0;
  return {
    ...line,
    row_key: `${line.id || index}`,
    quantity_label: `${line.quantity} ${line.unit_name}`,
    remaining_label: hasRemaining ? `${line.remaining_qty} ${line.unit_name}` : t('operationReversed'),
    remaining_reversed: !hasRemaining,
    change_label: `${line.before_qty} → ${line.after_qty} ${line.unit_name}`,
    remaining_number: hasRemaining ? remaining : 0,
  };
}

function decorateOperation(raw, canWrite) {
  const lines = (raw.lines || []).map(decorateLine);
  const canReverse = canWrite && !raw.is_reversed && lines.some((line) => line.remaining_number > 0);
  return cleanStringFields({
    ...raw,
    lines,
    operation_type_label: raw.operation_type === 'INBOUND' ? t('operationInbound') : t('operationOutbound'),
    operation_type_theme: raw.operation_type === 'INBOUND' ? 'success' : 'warning',
    occurred_at_label: formatDateTime(raw.occurred_at),
    source_type_label: sourceLabel(raw.source_type),
    operator_label: present(raw.mini_program_user_name) || present(raw.receiver_name),
    business_reason_label: present(raw.business_reason),
    receiver_unit_label: present(raw.receiver_unit),
    receiver_name_label: present(raw.receiver_name),
    subitem_no_label: present(raw.subitem_no),
    line_count_label: t('operationLineCount', { count: lines.length }),
    is_reversed: raw.is_reversed === true,
    is_reversal: Boolean(raw.reversal_of_id),
    can_reverse: canReverse,
  });
}

function buildReverseLines(operation) {
  return (operation.lines || [])
    .filter((line) => line.remaining_number > 0)
    .map((line) => ({
      stock_material_id: line.stock_material_id,
      material_name: line.material_name,
      model_spec: line.model_spec || '',
      unit_name: line.unit_name,
      max: line.remaining_number,
      max_label: line.remaining_label,
      quantity: line.remaining_qty,
    }));
}

/** 冲销数量：正数且最多一位小数，不能超过剩余可冲数量。 */
function validReverseQty(value, max) {
  const text = String(value === undefined || value === null ? '' : value).trim();
  if (!/^\d+(\.\d)?$/.test(text)) return false;
  const number = Number(text);
  return Number.isFinite(number) && number > 0 && number <= max;
}

Page({
  data: {
    operation: null,
    loading: true,
    failed: false,
    canWrite: false,
    reverseVisible: false,
    reverseLines: [],
    reverseSubmitting: false,
    i18n: getMessages(),
  },

  async onLoad(options = {}) {
    this.operationId = Number(options.id || 0);
    try {
      const app = getApp();
      const session = await app.globalData.authPromise;
      if (session.registration_disabled) {
        wx.reLaunch({ url: '/pages/registration-closed/registration-closed' });
        return;
      }
      if (session.requires_profile) {
        const redirect = buildRedirectQuery(this.detailPath());
        wx.reLaunch({ url: `/pages/bind/bind?redirect=${redirect}` });
        return;
      }
      const canWrite = hasPermission('warehouse:write', session.user);
      this.setData({ canWrite });
      await this.loadOperation(this.operationId, canWrite);
    } catch (error) {
      this.setData({ loading: false, failed: true });
      this.showError(error);
    }
  },

  detailPath() {
    return `/packages/warehouse/pages/operation-detail/operation-detail?id=${this.operationId}`;
  },

  async loadOperation(id, canWrite = this.data.canWrite) {
    if (!Number.isInteger(id) || id <= 0) {
      this.setData({ loading: false, failed: true });
      this.showError(new Error(t('invalidOperation')));
      return;
    }
    this.setData({ loading: true, failed: false });
    try {
      const result = await request({ url: `/warehouse/inventory/operations/${id}` });
      this.setData({ operation: decorateOperation(result, canWrite) });
      prepareShareCard(this, `/warehouse/inventory/operations/${id}/share-image`);
      wx.pageScrollTo({ scrollTop: 0, duration: 0 });
    } catch (error) {
      this.setData({ failed: true });
      this.showError(error);
    } finally {
      this.setData({ loading: false });
    }
  },

  retry() {
    void this.loadOperation(this.operationId);
  },

  openReverse() {
    const operation = this.data.operation;
    if (!operation || !operation.can_reverse || this.data.reverseSubmitting) return;
    this.reverseFingerprint = '';
    this.reverseRequestId = '';
    this.setData({
      reverseVisible: true,
      reverseLines: buildReverseLines(operation),
    });
  },

  closeReverse() {
    if (this.data.reverseSubmitting) return;
    this.setData({ reverseVisible: false });
  },

  onReverseVisibleChange(event) {
    if (!this.data.reverseSubmitting) {
      this.setData({ reverseVisible: !!(event.detail && event.detail.visible) });
    }
  },

  onReverseInput(event) {
    const index = Number(event.currentTarget.dataset.index);
    const value = (event.detail && event.detail.value) || '';
    if (!Number.isInteger(index) || index < 0 || index >= this.data.reverseLines.length) return;
    this.setData({ [`reverseLines[${index}].quantity`]: value });
  },

  async submitReverse() {
    if (this.data.reverseSubmitting) return;
    const operation = this.data.operation;
    if (!operation) return;
    const lines = this.data.reverseLines || [];
    if (!lines.length || lines.some((line) => !validReverseQty(line.quantity, line.max))) {
      this.showError(new Error(t('reverseQtyInvalid')));
      return;
    }
    const payloadLines = lines.map((line) => ({
      stock_material_id: line.stock_material_id,
      quantity: String(line.quantity).trim(),
    }));
    // 幂等键跟随这一份冲销内容：同内容重试复用，数量改动后换新键。
    const fingerprint = payloadLines
      .map((line) => `${line.stock_material_id}:${line.quantity}`)
      .join('|');
    if (!this.reverseRequestId || this.reverseFingerprint !== fingerprint) {
      this.reverseFingerprint = fingerprint;
      this.reverseRequestId = createClientRequestId();
    }
    this.setData({ reverseSubmitting: true });
    try {
      const result = await request({
        url: `/warehouse/inventory/operations/${this.operationId}/reverse`,
        method: 'POST',
        retry: true,
        data: {
          client_request_id: this.reverseRequestId,
          reason: t('reverseReason', { no: operation.operation_no }),
          lines: payloadLines,
        },
      });
      this.reverseRequestId = '';
      this.reverseFingerprint = '';
      this.setData({ reverseVisible: false });
      wx.redirectTo({
        url: `/packages/warehouse/pages/operation-detail/operation-detail?id=${result.id}`,
      });
    } catch (error) {
      this.showError(new Error((error && error.message) || t('reverseFailed')));
    } finally {
      this.setData({ reverseSubmitting: false });
    }
  },

  onShareAppMessage() {
    return shareCardPayload(
      {
        title: t('operationDetailTitle'),
        path: this.detailPath(),
      },
      this,
    );
  },

  showError(error) {
    Toast({
      context: this,
      selector: '#operation-detail-toast',
      message: (error && error.message) || t('operationDetailFailed'),
      theme: 'error',
      direction: 'column',
    });
  },
});
