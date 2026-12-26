<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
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

const modalOpen = ref(false)
const editing = ref<AgentRead | null>(null)
const saving = ref(false)
const form = reactive({
  name: '',
  description: '',
  system_prompt: '',
  tools_enabled: true,
  enabled: true,
})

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
const usableCount = computed(() => agents.value.filter((item) => item.usable).length)

function openCreate(): void {
  editing.value = null
  form.name = ''
  form.description = ''
  form.system_prompt = ''
  form.tools_enabled = true
  form.enabled = true
  modalOpen.value = true
}

function openEdit(item: AgentRead): void {
  editing.value = item
  form.name = item.name
  form.description = item.description
  form.system_prompt = item.system_prompt
  form.tools_enabled = item.tools_enabled !== false
  form.enabled = item.enabled
  modalOpen.value = true
}

function replaceRow(row: AgentRead): void {
  const index = agents.value.findIndex((item) => item.id === row.id)
  if (index >= 0) agents.value[index] = row
}

async function saveAgent(): Promise<void> {
  if (saving.value) return
  if (!form.name.trim() || !form.system_prompt.trim()) {
    message.warning('请填写名称和提示词')
    return
  }
  saving.value = true
  try {
    if (editing.value) {
      const updated = await agentApi.updateAgent(editing.value.id, {
        name: form.name.trim(),
        description: form.description,
        system_prompt: form.system_prompt,
        ...(form.tools_enabled || editing.value.tools_enabled === false
          ? { tools_enabled: form.tools_enabled }
          : {}),
        enabled: form.enabled,
        version: editing.value.version,
      })
      replaceRow(updated)
      message.success('智能体已保存')
    } else {
      const created = await agentApi.createAgent({
        name: form.name.trim(),
        description: form.description,
        system_prompt: form.system_prompt,
        ...(form.tools_enabled ? {} : { tools_enabled: false }),
        enabled: form.enabled,
      })
      agents.value = [...agents.value, created]
      message.success('智能体已创建')
    }
    modalOpen.value = false
  } catch (error) {
    message.error(errorMessage(error, '保存智能体失败'))
  } finally {
    saving.value = false
  }
}

async function toggleAgent(item: AgentRead, enabled: boolean): Promise<void> {
  if (!isAdmin.value || updating.value !== null || item.enabled === enabled) return
  const previous = item.enabled
  item.enabled = enabled
  updating.value = item.id
  try {
    const updated = await agentApi.updateAgent(item.id, {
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

async function removeAgent(item: AgentRead): Promise<void> {
  if (!isAdmin.value || updating.value !== null) return
  updating.value = item.id
  try {
    await agentApi.deleteAgent(item.id, item.version)
    agents.value = agents.value.filter((row) => row.id !== item.id)
    message.success('智能体已删除')
  } catch (error) {
    message.error(errorMessage(error, '删除智能体失败'))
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
    <n-alert
      v-if="!loading && !loadError && !unsupported && !isAdmin"
      type="info"
      :bordered="false"
    >
      仅系统管理员可维护智能体及查看提示词，当前账号为只读查看。
    </n-alert>

    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <label class="filter-field capability-search-field">
          <span>搜索</span>
          <n-input v-model:value="keyword" clearable placeholder="智能体名称 / 说明 / 提示词" />
        </label>
        <div class="filter-actions">
          <span class="filter-count">
            共 {{ filteredAgents.length }} 项 · 已启用 {{ enabledCount }} 项 · 可用
            {{ usableCount }} 项
          </span>
          <div class="filter-action-buttons">
            <n-button :loading="loading" @click="loadAgents">刷新</n-button>
            <n-button v-if="isAdmin && !unsupported" type="primary" @click="openCreate">
              新建智能体
            </n-button>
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

        <n-card v-else class="capability-group-card" :title="`智能体（${filteredAgents.length}）`">
          <div class="capability-list">
            <article v-for="item in filteredAgents" :key="item.id" class="capability-item">
              <div class="capability-item-head">
                <div class="capability-item-title">
                  <span class="capability-title">{{ item.name }}</span>
                  <code class="capability-name">#{{ item.id }}</code>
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
              <p v-if="isAdmin && item.system_prompt" class="capability-template-content">
                {{ item.system_prompt }}
              </p>
              <p v-else-if="!isAdmin" class="capability-template-content">提示词仅系统管理员可见</p>

              <div class="capability-tags">
                <n-tag size="small" :bordered="false" :type="item.enabled ? 'success' : 'default'">
                  {{ item.enabled ? '已启用' : '已停用' }}
                </n-tag>
                <n-tag size="small" :bordered="false" :type="item.usable ? 'info' : 'warning'">
                  {{ item.usable ? '可用' : '不可用（未配置提示词或已停用）' }}
                </n-tag>
                <n-tag v-if="item.tools_enabled === false" size="small" :bordered="false">
                  无工具
                </n-tag>
              </div>

              <div v-if="isAdmin" class="capability-actions">
                <n-button size="small" @click="openEdit(item)">编辑</n-button>
                <n-popconfirm @positive-click="removeAgent(item)">
                  <template #trigger>
                    <n-button size="small" type="error" secondary>删除</n-button>
                  </template>
                  确认删除智能体「{{ item.name }}」？
                </n-popconfirm>
              </div>
            </article>
          </div>
        </n-card>
      </template>
    </div>

    <n-modal
      v-model:show="modalOpen"
      preset="card"
      :title="editing ? '编辑智能体' : '新建智能体'"
      class="capability-form-modal"
      :style="{ width: 'min(680px, calc(100vw - 32px))' }"
      :bordered="false"
    >
      <n-form label-placement="top" :show-feedback="false">
        <n-form-item label="名称">
          <n-input v-model:value="form.name" maxlength="120" placeholder="如 申购助手" />
        </n-form-item>
        <n-form-item label="说明">
          <n-input
            v-model:value="form.description"
            type="textarea"
            :autosize="{ minRows: 2, maxRows: 4 }"
            placeholder="展示给用户看的简短说明，可留空"
          />
        </n-form-item>
        <n-form-item label="提示词（不能为空）">
          <n-input
            v-model:value="form.system_prompt"
            type="textarea"
            :autosize="{ minRows: 6, maxRows: 14 }"
            placeholder="系统提示词，定义智能体的角色与工作规则"
          />
        </n-form-item>
        <n-form-item label="使用工具">
          <n-switch v-model:value="form.tools_enabled" />
        </n-form-item>
        <n-form-item label="启用">
          <n-switch v-model:value="form.enabled" />
        </n-form-item>
      </n-form>
      <template #footer>
        <div class="capability-modal-footer">
          <n-button @click="modalOpen = false">取消</n-button>
          <n-button type="primary" :loading="saving" @click="saveAgent">保存</n-button>
        </div>
      </template>
    </n-modal>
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
