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
    loadError.value = errorMessage(error, '工具加载失败')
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
  <div class="capability-panel">
    <n-alert v-if="!loading && !loadError && !isAdmin" type="info" :bordered="false">
      仅系统管理员可启用或停用工具，当前账号为只读查看。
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

    <div class="capability-body">
      <LoadingMask :show="loading" text="加载工具…" />

      <n-card v-if="loadError && !loading" class="capability-unavailable-card">
        <n-empty description="工具暂不可用">
          <template #extra>
            <div class="capability-unavailable-extra">
              <p class="capability-unavailable-reason">{{ loadError }}</p>
              <n-button type="primary" @click="loadTools">重试</n-button>
            </div>
          </template>
        </n-empty>
      </n-card>

      <template v-else-if="!loading">
        <n-card v-if="groups.length === 0" class="capability-empty-card">
          <n-empty :description="keyword.trim() ? '没有匹配的工具' : '暂无工具'" />
        </n-card>

        <n-card
          v-for="group in groups"
          :key="group.key"
          class="capability-group-card"
          :title="`${group.module}（${group.tools.length}）`"
        >
          <div class="capability-list">
            <article v-for="tool in group.tools" :key="tool.name" class="capability-item">
              <div class="capability-item-head">
                <div class="capability-item-title">
                  <span class="capability-title">{{ tool.title }}</span>
                  <code class="capability-name">{{ tool.name }}</code>
                </div>
                <div v-if="isAdmin" class="capability-switch">
                  <span class="capability-switch-label">启用</span>
                  <n-switch
                    :value="tool.enabled"
                    :loading="updatingName === tool.name"
                    :disabled="updatingName !== null"
                    :aria-label="`${tool.title} 启用开关`"
                    @update:value="(value: boolean) => toggleTool(tool, value)"
                  />
                </div>
              </div>

              <p class="capability-description">{{ tool.description }}</p>

              <div class="capability-tags">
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
            </article>
          </div>
        </n-card>
      </template>
    </div>
  </div>
</template>

<style scoped>
.tool-search-field {
  max-width: 420px;
}

@media (max-width: 768px) {
  .tool-search-field {
    max-width: none;
  }
}
</style>
