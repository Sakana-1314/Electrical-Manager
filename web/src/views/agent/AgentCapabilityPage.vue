<script setup lang="ts">
// 管理端智能体能力各独立页面共用的页面宽度与列表样式。
</script>

<template>
  <div class="page agent-capabilities-page">
    <slot />
  </div>
</template>

<style>
.agent-capabilities-page {
  max-width: 1120px;
  width: 100%;
}

.agent-capabilities-page .capability-panel {
  display: flex;
  flex-direction: column;
  gap: var(--page-gap);
}

.agent-capabilities-page .capability-body {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: var(--page-gap);
  min-height: 220px;
}

.agent-capabilities-page .capability-group-card .n-card-header__main {
  font-size: 15px;
}

.agent-capabilities-page .capability-list {
  display: flex;
  flex-direction: column;
}

.agent-capabilities-page .capability-item {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.agent-capabilities-page .capability-item:first-child {
  padding-top: 2px;
}

.agent-capabilities-page .capability-item:last-child {
  padding-bottom: 2px;
  border-bottom: none;
}

.agent-capabilities-page .capability-item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.agent-capabilities-page .capability-item-title {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 10px;
  min-width: 0;
}

.agent-capabilities-page .capability-title {
  color: var(--color-text-strong);
  font-size: 14px;
  font-weight: 600;
}

.agent-capabilities-page .capability-name {
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--color-panel);
  color: var(--color-text-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}

.agent-capabilities-page .capability-switch {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 8px;
}

.agent-capabilities-page .capability-switch-label {
  color: var(--color-text-muted);
  font-size: 12px;
}

.agent-capabilities-page .capability-description {
  margin: 0;
  color: var(--color-text);
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
}

.agent-capabilities-page .capability-template-content {
  margin: 0;
  padding: 8px 10px;
  border-radius: 6px;
  background: var(--color-panel);
  color: var(--color-text);
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.agent-capabilities-page .capability-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.agent-capabilities-page .capability-actions {
  display: flex;
  gap: 8px;
}

.agent-capabilities-page .capability-unavailable-extra {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.agent-capabilities-page .capability-unavailable-reason {
  max-width: 520px;
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
  text-align: center;
}

.agent-capabilities-page .capability-form-modal {
  width: min(680px, calc(100vw - 32px));
}

.agent-capabilities-page .capability-modal-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.prompt-arguments-editor {
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 100%;
}

.prompt-argument-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.prompt-argument-row > :first-child {
  width: 150px;
  flex: none;
}

.prompt-argument-required {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 4px;
  color: var(--color-text-muted);
  font-size: 12px;
}

@media (max-width: 768px) {
  .agent-capabilities-page .capability-item-head {
    align-items: flex-start;
  }

  .prompt-argument-row {
    flex-wrap: wrap;
  }
}
</style>
