<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useMessage } from 'naive-ui'
import type { AgentRead } from '@/api/generated'
import { agentApi } from '@/api/agent'
import LoadingMask from '@/components/LoadingMask.vue'
import { useAuthStore } from '@/stores/auth'

const message = useMessage()
const auth = useAuthStore()
const isAdmin = computed(() => auth.can('system:admin'))

const agents = ref<AgentRead[]>([])
const loading = ref(true)
const loadError = ref('')
const unsupported = ref(false)
const keyword = ref('')
const updating = ref<number | null>(null)
const expandedIds = ref<Set<number>>(new Set())

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

async function loadAgents(): Promise<void> {
  loading.value = true
  loadError.value = ''
  unsupported.value = false
  try {
    const data = await agentApi.listAgents()
    if (data.legacy) {
      unsupported.value = true
      agents.value = []
      return
    }
    agents.value = data.items
  } catch (error) {
    agents.value = []
    const code = (error as { code?: string })?.code
    const text = errorMessage(error, '')
    if (code === 'NOT_FOUND' || code === 'ROUTE_NOT_FOUND' || text.includes('HTTP 404')) {
      unsupported.value = true
    } else {
      loadError.value = errorMessage(error, '智能体加载失败')
    }
  } finally {
    loading.value = false
  }
}

const filteredAgents = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  if (!query) return agents.value
  return agents.value.filter((item) =>
    [item.name, item.description, item.system_prompt].join(' ').toLowerCase().includes(query),
  )
})

const enabledCount = computed(() => agents.value.filter((item) => item.enabled).length)

function toolScopeText(item: AgentRead): string {
  if (item.tools_enabled === false) return '无工具'
  return `绑定工具 ${item.tool_count ?? 0} 个`
}

function toggleExpanded(id: number): void {
  const next = new Set(expandedIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expandedIds.value = next
}

function replaceRow(row: AgentRead): void {
  const index = agents.value.findIndex((item) => item.id === row.id)
  if (index >= 0) agents.value[index] = row
}

async function toggleAgent(item: AgentRead, enabled: boolean): Promise<void> {
  if (!isAdmin.value || updating.value !== null || item.enabled === enabled) return
  const previous = item.enabled
  item.enabled = enabled
  updating.value = item.id
  try {
    const updated = await agentApi.toggleAgent(item.id, {
      enabled,
      version: item.version,
    })
    replaceRow(updated)
    message.success(updated.enabled ? '智能体已启用' : '智能体已停用')
  } catch (error) {
    item.enabled = previous
    message.error(errorMessage(error, '更新智能体状态失败'))
  } finally {
    updating.value = null
  }
}

onMounted(() => {
  void loadAgents()
})
</script>

<template>
  <div class="capability-panel">
    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <label class="filter-field capability-search-field">
          <span>搜索</span>
          <n-input v-model:value="keyword" clearable placeholder="智能体名称 / 说明 / 提示词" />
        </label>
        <div class="filter-actions">
          <span class="filter-count">
            共 {{ filteredAgents.length }} 项 · 已启用 {{ enabledCount }} 项
          </span>
          <div class="filter-action-buttons">
            <n-button :loading="loading" @click="loadAgents">刷新</n-button>
          </div>
        </div>
      </div>
    </n-card>

    <div class="capability-body">
      <LoadingMask :show="loading" text="加载智能体…" />

      <n-card v-if="unsupported && !loading" class="capability-unavailable-card">
        <n-empty description="当前后端暂不支持智能体配置">
          <template #extra>
            <n-button @click="loadAgents">重试</n-button>
          </template>
        </n-empty>
      </n-card>

      <n-card v-else-if="loadError && !loading" class="capability-unavailable-card">
        <n-empty description="智能体配置暂不可用">
          <template #extra>
            <div class="capability-unavailable-extra">
              <p class="capability-unavailable-reason">{{ loadError }}</p>
              <n-button type="primary" @click="loadAgents">重试</n-button>
            </div>
          </template>
        </n-empty>
      </n-card>

      <template v-else-if="!loading">
        <n-card v-if="filteredAgents.length === 0" class="capability-empty-card">
          <n-empty :description="keyword.trim() ? '没有匹配的智能体' : '暂无智能体配置'" />
        </n-card>

        <n-card v-else class="capability-group-card">
          <div class="capability-list">
            <article v-for="item in filteredAgents" :key="item.id" class="capability-item">
              <div class="capability-item-head">
                <div class="capability-item-title">
                  <span class="capability-title">{{ item.name }}</span>
                  <code class="capability-name">#{{ item.id }}</code>
                  <n-tag v-if="!item.usable" size="small" :bordered="false" type="warning">
                    不可用
                  </n-tag>
                  <n-tag v-if="item.tools_enabled === false" size="small" :bordered="false">
                    无工具
                  </n-tag>
                </div>
                <div v-if="isAdmin" class="capability-switch">
                  <span class="capability-switch-label">启用</span>
                  <n-switch
                    :value="item.enabled"
                    :loading="updating === item.id"
                    :disabled="updating !== null"
                    :aria-label="`${item.name} 启用开关`"
                    @update:value="(value: boolean) => toggleAgent(item, value)"
                  />
                </div>
              </div>

              <p class="capability-description">{{ item.description }}</p>

              <div class="capability-tags">
                <n-tag size="small" :bordered="false">
                  {{ toolScopeText(item) }}
                </n-tag>
                <n-button
                  v-if="isAdmin && item.system_prompt"
                  size="tiny"
                  quaternary
                  @click="toggleExpanded(item.id)"
                >
                  {{ expandedIds.has(item.id) ? '收起提示词' : '查看提示词' }}
                </n-button>
              </div>

              <p
                v-if="isAdmin && item.system_prompt && expandedIds.has(item.id)"
                class="capability-template-content"
              >
                {{ item.system_prompt }}
              </p>
            </article>
          </div>
        </n-card>
      </template>
    </div>
  </div>
</template>

<style scoped>
.capability-search-field {
  max-width: 420px;
}

@media (max-width: 768px) {
  .capability-search-field {
    max-width: none;
  }
}
</style>
