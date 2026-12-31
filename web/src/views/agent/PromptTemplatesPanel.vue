<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useMessage } from 'naive-ui'
import type { AgentPromptTemplateRead } from '@/api/generated'
import { agentApi } from '@/api/agent'
import LoadingMask from '@/components/LoadingMask.vue'
import { useAuthStore } from '@/stores/auth'

const message = useMessage()
const auth = useAuthStore()
const isAdmin = computed(() => auth.can('system:admin'))

const templates = ref<AgentPromptTemplateRead[]>([])
const loading = ref(true)
const loadError = ref('')
const unsupported = ref(false)
const keyword = ref('')
const updating = ref<string | null>(null)
const expandedNames = ref<Set<string>>(new Set())

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

async function loadTemplates(): Promise<void> {
  loading.value = true
  loadError.value = ''
  unsupported.value = false
  try {
    const data = await agentApi.listPromptTemplates()
    templates.value = data.items
  } catch (error) {
    templates.value = []
    const code = (error as { code?: string })?.code
    const text = errorMessage(error, '')
    if (code === 'NOT_FOUND' || code === 'ROUTE_NOT_FOUND' || text.includes('HTTP 404')) {
      unsupported.value = true
    } else {
      loadError.value = errorMessage(error, '提示词模板加载失败')
    }
  } finally {
    loading.value = false
  }
}

const filteredTemplates = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  if (!query) return templates.value
  return templates.value.filter((item) =>
    [item.name, item.title, item.description, item.content].join(' ').toLowerCase().includes(query),
  )
})

const enabledCount = computed(() => templates.value.filter((item) => item.enabled).length)

function permissionText(permission: string, label: string): string {
  return permission ? label || permission : '登录即可'
}

function toggleExpanded(name: string): void {
  const next = new Set(expandedNames.value)
  if (next.has(name)) next.delete(name)
  else next.add(name)
  expandedNames.value = next
}

async function toggleTemplate(item: AgentPromptTemplateRead, enabled: boolean): Promise<void> {
  if (!isAdmin.value || updating.value || item.enabled === enabled) return
  const previous = item.enabled
  item.enabled = enabled
  updating.value = item.name
  try {
    await agentApi.togglePromptTemplate(item.name, {
      enabled,
      version: item.version,
    })
    const next = await agentApi.listPromptTemplates()
    templates.value = next.items
    message.success(enabled ? '提示词模板已启用' : '提示词模板已停用')
  } catch (error) {
    item.enabled = previous
    message.error(errorMessage(error, '更新提示词模板状态失败'))
  } finally {
    updating.value = null
  }
}

onMounted(() => {
  void loadTemplates()
})
</script>

<template>
  <div class="capability-panel">
    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <label class="filter-field capability-search-field">
          <span>搜索</span>
          <n-input v-model:value="keyword" clearable placeholder="模板名称 / 标题 / 正文" />
        </label>
        <div class="filter-actions">
          <span class="filter-count">
            共 {{ filteredTemplates.length }} 项 · 已启用 {{ enabledCount }} 项
          </span>
          <div class="filter-action-buttons">
            <n-button :loading="loading" @click="loadTemplates">刷新</n-button>
          </div>
        </div>
      </div>
    </n-card>

    <div class="capability-body">
      <LoadingMask :show="loading" text="加载提示词模板…" />

      <n-card v-if="unsupported && !loading" class="capability-unavailable-card">
        <n-empty description="当前后端暂不支持提示词模板">
          <template #extra>
            <n-button @click="loadTemplates">重试</n-button>
          </template>
        </n-empty>
      </n-card>

      <n-card v-else-if="loadError && !loading" class="capability-unavailable-card">
        <n-empty description="提示词模板暂不可用">
          <template #extra>
            <div class="capability-unavailable-extra">
              <p class="capability-unavailable-reason">{{ loadError }}</p>
              <n-button type="primary" @click="loadTemplates">重试</n-button>
            </div>
          </template>
        </n-empty>
      </n-card>

      <template v-else-if="!loading">
        <n-card v-if="filteredTemplates.length === 0" class="capability-empty-card">
          <n-empty :description="keyword.trim() ? '没有匹配的提示词模板' : '暂无提示词模板'" />
        </n-card>

        <n-card v-else class="capability-group-card">
          <div class="capability-list">
            <article v-for="item in filteredTemplates" :key="item.name" class="capability-item">
              <div class="capability-item-head">
                <div class="capability-item-title">
                  <span class="capability-title">{{ item.title }}</span>
                  <code class="capability-name">{{ item.name }}</code>
                </div>
                <div v-if="isAdmin" class="capability-switch">
                  <span class="capability-switch-label">启用</span>
                  <n-switch
                    :value="item.enabled"
                    :loading="updating === item.name"
                    :disabled="updating !== null"
                    :aria-label="`${item.title} 启用开关`"
                    @update:value="(value: boolean) => toggleTemplate(item, value)"
                  />
                </div>
              </div>

              <p class="capability-description">{{ item.description }}</p>

              <div class="capability-tags">
                <n-tag size="small" :bordered="false">
                  权限：{{ permissionText(item.permission, item.permission_label) }}
                </n-tag>
                <n-tag
                  v-for="arg in item.arguments"
                  :key="arg.name"
                  size="small"
                  :bordered="false"
                  type="info"
                >
                  {{ arg.name }}{{ arg.required ? '（必填）' : '' }}
                </n-tag>
                <n-tag v-if="!item.allowed" size="small" :bordered="false" type="error">
                  当前账号无权限
                </n-tag>
                <n-button
                  v-if="item.content"
                  size="tiny"
                  quaternary
                  @click="toggleExpanded(item.name)"
                >
                  {{ expandedNames.has(item.name) ? '收起正文' : '查看正文' }}
                </n-button>
              </div>

              <p
                v-if="item.content && expandedNames.has(item.name)"
                class="capability-template-content"
              >
                {{ item.content }}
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
