<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AgentsPanel from './AgentsPanel.vue'
import PromptTemplatesPanel from './PromptTemplatesPanel.vue'
import ResourceCapabilitiesPanel from './ResourceCapabilitiesPanel.vue'
import ToolCapabilitiesPanel from './ToolCapabilitiesPanel.vue'

type CapabilityTab = 'tools' | 'resources' | 'prompts' | 'agents'

const tabs: Array<{ id: CapabilityTab; title: string }> = [
  { id: 'tools', title: '工具' },
  { id: 'resources', title: '资源' },
  { id: 'prompts', title: '提示词模板' },
  { id: 'agents', title: '智能体' },
]

const route = useRoute()
const router = useRouter()

function normalizeTab(value: unknown): CapabilityTab {
  return value === 'resources' || value === 'prompts' || value === 'agents' ? value : 'tools'
}

const activeTab = computed<CapabilityTab>({
  get: () => normalizeTab(route.query.tab),
  set: (value) => {
    void router.replace({
      query: { ...route.query, tab: value === 'tools' ? undefined : value },
    })
  },
})
</script>

<template>
  <div class="page agent-capabilities-page">
    <n-tabs v-model:value="activeTab" type="line" animated class="capability-tabs">
      <n-tab-pane v-for="tab in tabs" :key="tab.id" :name="tab.id" :tab="tab.title">
        <ToolCapabilitiesPanel v-if="tab.id === 'tools'" />
        <ResourceCapabilitiesPanel v-else-if="tab.id === 'resources'" />
        <PromptTemplatesPanel v-else-if="tab.id === 'prompts'" />
        <AgentsPanel v-else />
      </n-tab-pane>
    </n-tabs>
  </div>
</template>

<style>
.agent-capabilities-page {
  max-width: 1120px;
  width: 100%;
}

.agent-capabilities-page .capability-tabs .n-tabs-nav {
  margin-bottom: 8px;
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
