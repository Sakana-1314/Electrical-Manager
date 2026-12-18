<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useMessage } from 'naive-ui'
import type {
  AgentPromptArgument,
  AgentPromptTemplateCreate,
  AgentPromptTemplateRead,
  PermissionRead,
} from '@/api/generated'
import { agentApi } from '@/api/agent'
import { permissionApi } from '@/api/dictionaries'
import LoadingMask from '@/components/LoadingMask.vue'
import { useAuthStore } from '@/stores/auth'

const message = useMessage()
const auth = useAuthStore()
const isAdmin = computed(() => auth.can('system:admin'))

const templates = ref<AgentPromptTemplateRead[]>([])
const permissions = ref<PermissionRead[]>([])
const loading = ref(true)
const loadError = ref('')
const unsupported = ref(false)
const keyword = ref('')
const updating = ref<string | null>(null)

const modalOpen = ref(false)
const editing = ref<AgentPromptTemplateRead | null>(null)
const saving = ref(false)
const form = reactive({
  name: '',
  title: '',
  description: '',
  content: '',
  permission: '',
  enabled: true,
  arguments: [] as AgentPromptArgument[],
})

const permissionOptions = computed(() => [
  { label: '登录即可', value: '' },
  ...permissions.value.map((item) => ({ label: item.label, value: item.key })),
])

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
    const message = errorMessage(error, '')
    if (code === 'NOT_FOUND' || code === 'ROUTE_NOT_FOUND' || message.includes('HTTP 404')) {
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

function openCreate(): void {
  editing.value = null
  form.name = ''
  form.title = ''
  form.description = ''
  form.content = ''
  form.permission = ''
  form.enabled = true
  form.arguments = []
  modalOpen.value = true
}

function openEdit(item: AgentPromptTemplateRead): void {
  editing.value = item
  form.name = item.name
  form.title = item.title
  form.description = item.description
  form.content = item.content
  form.permission = item.permission
  form.enabled = item.enabled
  form.arguments = item.arguments.map((arg) => ({ ...arg }))
  modalOpen.value = true
}

function addArgument(): void {
  form.arguments.push({ name: '', description: '', required: false })
}

function removeArgument(index: number): void {
  form.arguments.splice(index, 1)
}

function replaceRow(row: AgentPromptTemplateRead): void {
  const index = templates.value.findIndex((item) => item.name === row.name)
  if (index >= 0) templates.value[index] = row
}

async function saveTemplate(): Promise<void> {
  if (saving.value) return
  if (!form.title.trim() || !form.content.trim()) {
    message.warning('请填写标题和模板正文')
    return
  }
  saving.value = true
  try {
    const args = form.arguments.map((arg) => ({
      name: arg.name.trim(),
      description: arg.description.trim(),
      required: arg.required,
    }))
    if (editing.value) {
      const updated = await agentApi.updatePromptTemplate(editing.value.name, {
        title: form.title,
        description: form.description,
        content: form.content,
        arguments: args,
        permission: form.permission,
        enabled: form.enabled,
        version: editing.value.version,
      })
      replaceRow(updated)
      message.success('提示词模板已保存')
    } else {
      if (!form.name.trim() || !/^[a-z][a-z0-9_-]{0,63}$/.test(form.name.trim())) {
        message.warning('名称须以小写字母开头，仅含小写字母、数字、下划线和连字符')
        return
      }
      const payload: AgentPromptTemplateCreate = {
        name: form.name.trim(),
        title: form.title,
        description: form.description,
        content: form.content,
        arguments: args,
        permission: form.permission,
        enabled: form.enabled,
      }
      const created = await agentApi.createPromptTemplate(payload)
      templates.value = [...templates.value, created].sort((a, b) => a.name.localeCompare(b.name))
      message.success('提示词模板已创建')
    }
    modalOpen.value = false
  } catch (error) {
    message.error(errorMessage(error, '保存提示词模板失败'))
  } finally {
    saving.value = false
  }
}

async function toggleTemplate(item: AgentPromptTemplateRead, enabled: boolean): Promise<void> {
  if (!isAdmin.value || updating.value || item.enabled === enabled) return
  const previous = item.enabled
  item.enabled = enabled
  updating.value = item.name
  try {
    const updated = await agentApi.updatePromptTemplate(item.name, {
      enabled,
      version: item.version,
    })
    replaceRow(updated)
    message.success(updated.enabled ? '提示词模板已启用' : '提示词模板已停用')
  } catch (error) {
    item.enabled = previous
    message.error(errorMessage(error, '更新提示词模板状态失败'))
  } finally {
    updating.value = null
  }
}

async function removeTemplate(item: AgentPromptTemplateRead): Promise<void> {
  if (!isAdmin.value || updating.value) return
  updating.value = item.name
  try {
    await agentApi.deletePromptTemplate(item.name, item.version)
    templates.value = templates.value.filter((row) => row.name !== item.name)
    message.success('提示词模板已删除')
  } catch (error) {
    message.error(errorMessage(error, '删除提示词模板失败'))
  } finally {
    updating.value = null
  }
}

onMounted(() => {
  void loadTemplates()
  if (isAdmin.value) {
    permissionApi
      .list()
      .then((items) => (permissions.value = items))
      .catch(() => undefined)
  }
})
</script>

<template>
  <div class="capability-panel">
    <n-alert
      v-if="!loading && !loadError && !unsupported && !isAdmin"
      type="info"
      :bordered="false"
    >
      仅系统管理员可维护和启停提示词模板，当前账号为只读查看。
    </n-alert>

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
            <n-button v-if="isAdmin && !unsupported" type="primary" @click="openCreate">
              新建模板
            </n-button>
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

        <n-card
          v-else
          class="capability-group-card"
          :title="`提示词模板（${filteredTemplates.length}）`"
        >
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
              <p v-if="item.content" class="capability-template-content">{{ item.content }}</p>

              <div class="capability-tags">
                <n-tag size="small" :bordered="false" :type="item.enabled ? 'success' : 'default'">
                  {{ item.enabled ? '已启用' : '已停用' }}
                </n-tag>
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
              </div>

              <div v-if="isAdmin" class="capability-actions">
                <n-button size="small" @click="openEdit(item)">编辑</n-button>
                <n-popconfirm @positive-click="removeTemplate(item)">
                  <template #trigger>
                    <n-button size="small" type="error" secondary>删除</n-button>
                  </template>
                  确认删除提示词模板「{{ item.title }}」？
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
      :title="editing ? '编辑提示词模板' : '新建提示词模板'"
      class="capability-form-modal"
      :style="{ width: 'min(680px, calc(100vw - 32px))' }"
      :bordered="false"
    >
      <n-form label-placement="top" :show-feedback="false">
        <n-form-item label="名称（创建后不可修改）">
          <n-input
            v-model:value="form.name"
            :disabled="!!editing"
            placeholder="如 purchase_by_material"
          />
        </n-form-item>
        <n-form-item label="标题">
          <n-input v-model:value="form.title" />
        </n-form-item>
        <n-form-item label="说明">
          <n-input
            v-model:value="form.description"
            type="textarea"
            :autosize="{ minRows: 2, maxRows: 4 }"
          />
        </n-form-item>
        <n-form-item label="权限">
          <n-select v-model:value="form.permission" :options="permissionOptions" />
        </n-form-item>
        <n-form-item label="模板正文（用 {{参数名}} 插入参数）">
          <n-input
            v-model:value="form.content"
            type="textarea"
            :autosize="{ minRows: 6, maxRows: 14 }"
          />
        </n-form-item>
        <n-form-item label="参数">
          <div class="prompt-arguments-editor">
            <div v-for="(arg, index) in form.arguments" :key="index" class="prompt-argument-row">
              <n-input v-model:value="arg.name" placeholder="参数名，如 material_name" />
              <n-input v-model:value="arg.description" placeholder="参数说明" />
              <label class="prompt-argument-required">
                <n-checkbox v-model:checked="arg.required" />
                <span>必填</span>
              </label>
              <n-button size="small" type="error" secondary @click="removeArgument(index)"
                >移除</n-button
              >
            </div>
            <n-button size="small" dashed @click="addArgument">添加参数</n-button>
          </div>
        </n-form-item>
        <n-form-item label="启用">
          <n-switch v-model:value="form.enabled" />
        </n-form-item>
      </n-form>
      <template #footer>
        <div class="capability-modal-footer">
          <n-button @click="modalOpen = false">取消</n-button>
          <n-button type="primary" :loading="saving" @click="saveTemplate">保存</n-button>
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
