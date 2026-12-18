<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useMessage } from 'naive-ui'
import type { AgentResourceCreate, AgentResourceRead, PermissionRead } from '@/api/generated'
import { agentApi } from '@/api/agent'
import { permissionApi } from '@/api/dictionaries'
import LoadingMask from '@/components/LoadingMask.vue'
import { useAuthStore } from '@/stores/auth'

const message = useMessage()
const auth = useAuthStore()
const isAdmin = computed(() => auth.can('system:admin'))

const resources = ref<AgentResourceRead[]>([])
const permissions = ref<PermissionRead[]>([])
const loading = ref(true)
const loadError = ref('')
const unsupported = ref(false)
const keyword = ref('')
const updating = ref<string | null>(null)

const modalOpen = ref(false)
const editing = ref<AgentResourceRead | null>(null)
const saving = ref(false)
const form = reactive({
  name: '',
  title: '',
  description: '',
  content: '',
  mime_type: 'text/markdown',
  permission: '',
  enabled: true,
})

const permissionOptions = computed(() => [
  { label: '登录即可', value: '' },
  ...permissions.value.map((item) => ({ label: item.label, value: item.key })),
])

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

async function loadResources(): Promise<void> {
  loading.value = true
  loadError.value = ''
  unsupported.value = false
  try {
    const data = await agentApi.listResources()
    resources.value = data.items
  } catch (error) {
    resources.value = []
    const code = (error as { code?: string })?.code
    const message = errorMessage(error, '')
    if (code === 'NOT_FOUND' || code === 'ROUTE_NOT_FOUND' || message.includes('HTTP 404')) {
      unsupported.value = true
    } else {
      loadError.value = errorMessage(error, '资源加载失败')
    }
  } finally {
    loading.value = false
  }
}

const filteredResources = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  if (!query) return resources.value
  return resources.value.filter((item) =>
    [item.name, item.title, item.description, item.permission_label]
      .join(' ')
      .toLowerCase()
      .includes(query),
  )
})

const enabledCount = computed(() => resources.value.filter((item) => item.enabled).length)

function permissionText(permission: string, label: string): string {
  return permission ? label || permission : '登录即可'
}

function resetForm(): void {
  form.name = ''
  form.title = ''
  form.description = ''
  form.content = ''
  form.mime_type = 'text/markdown'
  form.permission = ''
  form.enabled = true
}

function openCreate(): void {
  editing.value = null
  resetForm()
  modalOpen.value = true
}

function openEdit(item: AgentResourceRead): void {
  editing.value = item
  form.name = item.name
  form.title = item.title
  form.description = item.description
  form.content = item.content
  form.mime_type = item.mime_type
  form.permission = item.permission
  form.enabled = item.enabled
  modalOpen.value = true
}

async function saveResource(): Promise<void> {
  if (saving.value) return
  if (!form.title.trim()) {
    message.warning('请填写标题')
    return
  }
  saving.value = true
  try {
    if (editing.value) {
      const updated = await agentApi.updateResource(editing.value.name, {
        title: form.title,
        description: form.description,
        content: form.content,
        mime_type: form.mime_type,
        permission: form.permission,
        enabled: form.enabled,
        version: editing.value.version,
      })
      replaceRow(updated)
      message.success('资源已保存')
    } else {
      if (!form.name.trim() || !/^[a-z][a-z0-9_-]{0,63}$/.test(form.name.trim())) {
        message.warning('名称须以小写字母开头，仅含小写字母、数字、下划线和连字符')
        return
      }
      const payload: AgentResourceCreate = {
        name: form.name.trim(),
        title: form.title,
        description: form.description,
        content: form.content,
        mime_type: form.mime_type,
        permission: form.permission,
        enabled: form.enabled,
      }
      const created = await agentApi.createResource(payload)
      resources.value = [...resources.value, created].sort((a, b) => a.name.localeCompare(b.name))
      message.success('资源已创建')
    }
    modalOpen.value = false
  } catch (error) {
    message.error(errorMessage(error, '保存资源失败'))
  } finally {
    saving.value = false
  }
}

function replaceRow(row: AgentResourceRead): void {
  const index = resources.value.findIndex((item) => item.name === row.name)
  if (index >= 0) resources.value[index] = row
}

async function toggleResource(item: AgentResourceRead, enabled: boolean): Promise<void> {
  if (!isAdmin.value || updating.value || item.enabled === enabled) return
  const previous = item.enabled
  item.enabled = enabled
  updating.value = item.name
  try {
    const updated = await agentApi.updateResource(item.name, {
      enabled,
      version: item.version,
    })
    replaceRow(updated)
    message.success(updated.enabled ? '资源已启用' : '资源已停用')
  } catch (error) {
    item.enabled = previous
    message.error(errorMessage(error, '更新资源状态失败'))
  } finally {
    updating.value = null
  }
}

async function removeResource(item: AgentResourceRead): Promise<void> {
  if (!isAdmin.value || updating.value) return
  updating.value = item.name
  try {
    await agentApi.deleteResource(item.name, item.version)
    resources.value = resources.value.filter((row) => row.name !== item.name)
    message.success('资源已删除')
  } catch (error) {
    message.error(errorMessage(error, '删除资源失败'))
  } finally {
    updating.value = null
  }
}

onMounted(() => {
  void loadResources()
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
      仅系统管理员可维护和启停资源，当前账号为只读查看。
    </n-alert>

    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <label class="filter-field capability-search-field">
          <span>搜索</span>
          <n-input v-model:value="keyword" clearable placeholder="资源名称 / 标题 / 说明" />
        </label>
        <div class="filter-actions">
          <span class="filter-count">
            共 {{ filteredResources.length }} 项 · 已启用 {{ enabledCount }} 项
          </span>
          <div class="filter-action-buttons">
            <n-button :loading="loading" @click="loadResources">刷新</n-button>
            <n-button v-if="isAdmin && !unsupported" type="primary" @click="openCreate">
              新建资源
            </n-button>
          </div>
        </div>
      </div>
    </n-card>

    <div class="capability-body">
      <LoadingMask :show="loading" text="加载资源…" />

      <n-card v-if="unsupported && !loading" class="capability-unavailable-card">
        <n-empty description="当前后端暂不支持资源能力">
          <template #extra>
            <n-button @click="loadResources">重试</n-button>
          </template>
        </n-empty>
      </n-card>

      <n-card v-else-if="loadError && !loading" class="capability-unavailable-card">
        <n-empty description="资源暂不可用">
          <template #extra>
            <div class="capability-unavailable-extra">
              <p class="capability-unavailable-reason">{{ loadError }}</p>
              <n-button type="primary" @click="loadResources">重试</n-button>
            </div>
          </template>
        </n-empty>
      </n-card>

      <template v-else-if="!loading">
        <n-card v-if="filteredResources.length === 0" class="capability-empty-card">
          <n-empty :description="keyword.trim() ? '没有匹配的资源' : '暂无资源'" />
        </n-card>

        <n-card v-else class="capability-group-card" :title="`资源（${filteredResources.length}）`">
          <div class="capability-list">
            <article v-for="item in filteredResources" :key="item.name" class="capability-item">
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
                    @update:value="(value: boolean) => toggleResource(item, value)"
                  />
                </div>
              </div>

              <p class="capability-description">{{ item.description }}</p>

              <div class="capability-tags">
                <n-tag size="small" :bordered="false" :type="item.enabled ? 'success' : 'default'">
                  {{ item.enabled ? '已启用' : '已停用' }}
                </n-tag>
                <n-tag size="small" :bordered="false">
                  权限：{{ permissionText(item.permission, item.permission_label) }}
                </n-tag>
                <n-tag size="small" :bordered="false" type="info">{{ item.mime_type }}</n-tag>
                <n-tag v-if="!item.allowed" size="small" :bordered="false" type="error">
                  当前账号无权限
                </n-tag>
              </div>

              <div v-if="isAdmin" class="capability-actions">
                <n-button size="small" @click="openEdit(item)">编辑</n-button>
                <n-popconfirm @positive-click="removeResource(item)">
                  <template #trigger>
                    <n-button size="small" type="error" secondary>删除</n-button>
                  </template>
                  确认删除资源「{{ item.title }}」？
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
      :title="editing ? '编辑资源' : '新建资源'"
      class="capability-form-modal"
      :style="{ width: 'min(680px, calc(100vw - 32px))' }"
      :bordered="false"
    >
      <n-form label-placement="top" :show-feedback="false">
        <n-form-item label="名称（创建后不可修改）">
          <n-input
            v-model:value="form.name"
            :disabled="!!editing"
            placeholder="如 purchase_workflow"
          />
        </n-form-item>
        <n-form-item label="标题">
          <n-input v-model:value="form.title" placeholder="展示给用户的标题" />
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
        <n-form-item label="内容类型">
          <n-select
            v-model:value="form.mime_type"
            :options="[
              { label: 'Markdown', value: 'text/markdown' },
              { label: '纯文本', value: 'text/plain' },
            ]"
          />
        </n-form-item>
        <n-form-item label="正文">
          <n-input
            v-model:value="form.content"
            type="textarea"
            :autosize="{ minRows: 8, maxRows: 18 }"
          />
        </n-form-item>
        <n-form-item label="启用">
          <n-switch v-model:value="form.enabled" />
        </n-form-item>
      </n-form>
      <template #footer>
        <div class="capability-modal-footer">
          <n-button @click="modalOpen = false">取消</n-button>
          <n-button type="primary" :loading="saving" @click="saveResource">保存</n-button>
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
