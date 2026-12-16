<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useMessage } from 'naive-ui'
import type { AgentToolRead } from '@/api/generated'
import { agentApi } from '@/api/agent'
import LoadingMask from '@/components/LoadingMask.vue'
import { useAuthStore } from '@/stores/auth'

interface ToolGroup {
  key: string
  module: string
  tools: AgentToolRead[]
}

const message = useMessage()
const auth = useAuthStore()
const isAdmin = computed(() => auth.can('system:admin'))

const tools = ref<AgentToolRead[]>([])
const version = ref(0)
const loading = ref(true)
const loadError = ref('')
const keyword = ref('')
const updatingName = ref<string | null>(null)

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

async function loadTools(): Promise<void> {
  loading.value = true
  loadError.value = ''
  try {
    const data = await agentApi.listTools()
    tools.value = data.items
    version.value = data.version
  } catch (error) {
    tools.value = []
    loadError.value = errorMessage(error, '工具能力加载失败')
  } finally {
    loading.value = false
  }
}

const filteredTools = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  if (!query) return tools.value
  return tools.value.filter((tool) =>
    [tool.name, tool.title, tool.description, tool.module, tool.module_key]
      .join(' ')
      .toLowerCase()
      .includes(query),
  )
})

const groups = computed<ToolGroup[]>(() => {
  const map = new Map<string, ToolGroup>()
  for (const tool of filteredTools.value) {
    const key = tool.module_key || tool.module || 'other'
    const group = map.get(key)
    if (group) {
      group.tools.push(tool)
    } else {
      map.set(key, {
        key,
        module: tool.module || tool.module_key || '其他',
        tools: [tool],
      })
    }
  }
  return [...map.values()]
})

const enabledCount = computed(() => tools.value.filter((tool) => tool.enabled).length)

function permissionText(tool: AgentToolRead): string {
  return tool.permission_label || tool.permission || '登录即可'
}

function formatSchema(value: unknown): string {
  try {
    return JSON.stringify(value ?? {}, null, 2)
  } catch {
    return String(value)
  }
}

async function toggleTool(tool: AgentToolRead, enabled: boolean): Promise<void> {
  if (!isAdmin.value || updatingName.value) return
  if (tool.enabled === enabled) return
  const previous = tool.enabled
  tool.enabled = enabled
  updatingName.value = tool.name
  try {
    const result = await agentApi.updateTool(tool.name, { enabled, version: version.value })
    tool.enabled = result.enabled
    version.value = result.version
    message.success(result.enabled ? '工具已启用' : '工具已停用')
  } catch (error) {
    tool.enabled = previous
    message.error(errorMessage(error, '更新工具状态失败'))
  } finally {
    updatingName.value = null
  }
}

onMounted(loadTools)
</script>

<template>
  <div class="page tool-capabilities-page">
    <n-alert v-if="!loading && !loadError && !isAdmin" type="info" :bordered="false">
      仅系统管理员可启用或停用工具能力，当前账号为只读查看。
    </n-alert>

    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <label class="filter-field tool-search-field">
          <span>搜索</span>
          <n-input v-model:value="keyword" clearable placeholder="工具名称 / 标题 / 描述 / 模块" />
        </label>
        <div class="filter-actions">
          <span class="filter-count">
            共 {{ filteredTools.length }} 项 · 已启用 {{ enabledCount }} 项
          </span>
          <div class="filter-action-buttons">
            <n-button :loading="loading" @click="loadTools">刷新</n-button>
          </div>
        </div>
      </div>
    </n-card>

    <div class="tool-capabilities-body">
      <LoadingMask :show="loading" text="加载工具能力…" />

      <n-card v-if="loadError && !loading" class="tool-unavailable-card">
        <n-empty description="工具能力暂不可用">
          <template #extra>
            <div class="tool-unavailable-extra">
              <p class="tool-unavailable-reason">{{ loadError }}</p>
              <n-button type="primary" @click="loadTools">重试</n-button>
            </div>
          </template>
        </n-empty>
      </n-card>

      <template v-else-if="!loading">
        <n-card v-if="groups.length === 0" class="tool-empty-card">
          <n-empty :description="keyword.trim() ? '没有匹配的工具' : '暂无工具能力'" />
        </n-card>

        <n-card
          v-for="group in groups"
          :key="group.key"
          class="tool-group-card"
          :title="`${group.module}（${group.tools.length}）`"
        >
          <div class="tool-list">
            <article v-for="tool in group.tools" :key="tool.name" class="tool-item">
              <div class="tool-item-head">
                <div class="tool-item-title">
                  <span class="tool-title">{{ tool.title }}</span>
                  <code class="tool-name">{{ tool.name }}</code>
                </div>
                <div v-if="isAdmin" class="tool-switch">
                  <span class="tool-switch-label">启用</span>
                  <n-switch
                    :value="tool.enabled"
                    :loading="updatingName === tool.name"
                    :disabled="updatingName !== null"
                    :aria-label="`${tool.title} 启用开关`"
                    @update:value="(value: boolean) => toggleTool(tool, value)"
                  />
                </div>
              </div>

              <p class="tool-description">{{ tool.description }}</p>

              <div class="tool-tags">
                <n-tag size="small" :bordered="false" :type="tool.read_only ? 'info' : 'warning'">
                  {{ tool.read_only ? '只读' : '可写' }}
                </n-tag>
                <n-tag v-if="tool.destructive" size="small" :bordered="false" type="error">
                  破坏性
                </n-tag>
                <n-tag size="small" :bordered="false" :type="tool.enabled ? 'success' : 'default'">
                  {{ tool.enabled ? '已启用' : '已停用' }}
                </n-tag>
                <n-tag size="small" :bordered="false">权限：{{ permissionText(tool) }}</n-tag>
                <n-tag v-if="!tool.allowed" size="small" :bordered="false" type="error">
                  当前账号无权限
                </n-tag>
                <n-tag v-if="tool.requires_project" size="small" :bordered="false" type="info">
                  需申购项目
                </n-tag>
              </div>

              <n-collapse class="tool-schemas" :default-expanded-names="[]">
                <n-collapse-item title="入参 Schema" name="input">
                  <pre class="schema-json">{{ formatSchema(tool.input_schema) }}</pre>
                </n-collapse-item>
                <n-collapse-item title="出参 Schema" name="output">
                  <pre class="schema-json">{{ formatSchema(tool.output_schema) }}</pre>
                </n-collapse-item>
              </n-collapse>
            </article>
          </div>
        </n-card>
      </template>
    </div>
  </div>
</template>

<style scoped>
.tool-capabilities-page {
  max-width: 1120px;
  width: 100%;
}

.tool-search-field {
  max-width: 420px;
}

.tool-capabilities-body {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: var(--page-gap);
  min-height: 220px;
}

.tool-group-card :deep(.n-card-header__main) {
  font-size: 15px;
}

.tool-list {
  display: flex;
  flex-direction: column;
}

.tool-item {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}

.tool-item:first-child {
  padding-top: 2px;
}

.tool-item:last-child {
  padding-bottom: 2px;
  border-bottom: none;
}

.tool-item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.tool-item-title {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 10px;
  min-width: 0;
}

.tool-title {
  color: var(--color-text-strong);
  font-size: 14px;
  font-weight: 600;
}

.tool-name {
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--color-panel);
  color: var(--color-text-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}

.tool-switch {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 8px;
}

.tool-switch-label {
  color: var(--color-text-muted);
  font-size: 12px;
}

.tool-description {
  margin: 0;
  color: var(--color-text);
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
}

.tool-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.tool-schemas {
  margin-top: 2px;
  padding: 0 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 9px;
  background: var(--color-surface-soft);
}

.tool-schemas :deep(.n-collapse-item__header) {
  padding: 9px 0;
  font-size: 13px;
}

.tool-schemas :deep(.n-collapse-item__content-inner) {
  padding-top: 2px;
}

.schema-json {
  max-height: 320px;
  margin: 0 0 10px;
  padding: 10px 12px;
  overflow: auto;
  border-radius: 7px;
  background: var(--color-panel);
  color: var(--color-text);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre;
}

.tool-unavailable-extra {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.tool-unavailable-reason {
  max-width: 520px;
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
  text-align: center;
}

@media (max-width: 768px) {
  .tool-item-head {
    align-items: flex-start;
  }

  .tool-search-field {
    max-width: none;
  }
}
</style>
