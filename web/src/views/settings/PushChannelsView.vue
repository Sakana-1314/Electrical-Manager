<script setup lang="ts">
import { computed, h, onMounted, reactive, ref } from 'vue'
import { NButton, NInput, NSelect, NSpace, NSwitch, NTag, useDialog, useMessage } from 'naive-ui'
import type { DataTableColumns, SelectOption } from 'naive-ui'
import { pushChannelApi } from '@/api/pushChannels'
import type { PushChannelRead, PushEventRead } from '@/api/generated'
import DataTable from '@/components/data/DataTable.vue'
import FormDialog from '@/components/data/FormDialog.vue'
import { formatShanghaiTime } from '@/utils/time'

/** 管理端自定义推送：钉钉 / 飞书 WebHook，按事件勾选订阅。 */
const message = useMessage()
const dialog = useDialog()

const items = ref<PushChannelRead[]>([])
const events = ref<PushEventRead[]>([])
const loading = ref(false)

const platformOptions: SelectOption[] = [
  { label: '钉钉群机器人', value: 'DINGTALK' },
  { label: '飞书群机器人', value: 'FEISHU' },
]
const platformLabel = (value: string) => (value === 'DINGTALK' ? '钉钉' : '飞书')

const eventGroups = computed(() => {
  const groups = new Map<string, PushEventRead[]>()
  for (const item of events.value) {
    const list = groups.get(item.module) ?? []
    list.push(item)
    groups.set(item.module, list)
  }
  return [...groups.entries()].map(([module, options]) => ({ module, options }))
})

const columns: DataTableColumns<PushChannelRead> = [
  { title: '渠道名称', key: 'name', minWidth: 160 },
  {
    title: '平台',
    key: 'platform',
    width: 100,
    render: (row) =>
      h(
        NTag,
        { size: 'small', type: row.platform === 'DINGTALK' ? 'info' : 'success', bordered: false },
        {
          default: () => platformLabel(row.platform),
        },
      ),
  },
  {
    title: '状态',
    key: 'enabled',
    width: 90,
    render: (row) =>
      h(
        NTag,
        { size: 'small', type: row.enabled ? 'success' : 'default', bordered: false },
        {
          default: () => (row.enabled ? '启用' : '停用'),
        },
      ),
  },
  {
    title: '订阅事件',
    key: 'events',
    minWidth: 180,
    render: (row) => (row.events.length ? `${row.events.length} 个事件` : '未订阅'),
  },
  {
    title: 'WebHook',
    key: 'webhook_url',
    minWidth: 220,
    ellipsis: { tooltip: true },
    render: (row) => row.webhook_url,
  },
  {
    title: '更新时间',
    key: 'updated_at',
    width: 160,
    render: (row) => formatShanghaiTime(row.updated_at),
  },
  {
    title: '操作',
    key: 'actions',
    width: 200,
    render: (row) =>
      h(
        NSpace,
        { size: 4 },
        {
          default: () => [
            h(NButton, { size: 'small', onClick: () => openEdit(row) }, { default: () => '编辑' }),
            h(
              NButton,
              { size: 'small', type: 'primary', quaternary: true, onClick: () => test(row) },
              { default: () => '测试' },
            ),
            h(
              NButton,
              { size: 'small', type: 'error', quaternary: true, onClick: () => remove(row) },
              { default: () => '删除' },
            ),
          ],
        },
      ),
  },
]

async function load() {
  loading.value = true
  try {
    items.value = await pushChannelApi.list()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '推送渠道加载失败')
  } finally {
    loading.value = false
  }
}

async function loadEvents() {
  try {
    events.value = (await pushChannelApi.events()).events
  } catch {
    // 目录加载失败不阻塞列表，编辑弹窗里会显示空事件
  }
}

const showForm = ref(false)
const saving = ref(false)
const editing = ref<PushChannelRead | null>(null)
type PushPlatform = 'DINGTALK' | 'FEISHU'

const form = reactive<{
  name: string
  platform: PushPlatform
  webhookURL: string
  secret: string
  enabled: boolean
  events: string[]
}>({
  name: '',
  platform: 'DINGTALK',
  webhookURL: '',
  secret: '',
  enabled: true,
  events: [] as string[],
})

function openCreate() {
  editing.value = null
  form.name = ''
  form.platform = 'DINGTALK'
  form.webhookURL = ''
  form.secret = ''
  form.enabled = true
  form.events = []
  showForm.value = true
}

function openEdit(row: PushChannelRead) {
  editing.value = row
  form.name = row.name
  form.platform = row.platform as PushPlatform
  form.webhookURL = row.webhook_url
  form.secret = row.secret
  form.enabled = row.enabled
  form.events = [...row.events]
  showForm.value = true
}

async function submit() {
  if (!form.name.trim() || !form.webhookURL.trim()) {
    message.error('请填写渠道名称与 WebHook URL')
    return
  }
  saving.value = true
  try {
    if (editing.value) {
      await pushChannelApi.update(editing.value.id, {
        name: form.name.trim(),
        platform: form.platform,
        webhook_url: form.webhookURL.trim(),
        secret: form.secret,
        enabled: form.enabled,
        events: form.events,
        version: editing.value.version,
      })
      message.success('推送渠道已保存')
    } else {
      await pushChannelApi.create({
        name: form.name.trim(),
        platform: form.platform,
        webhook_url: form.webhookURL.trim(),
        secret: form.secret || null,
        enabled: form.enabled,
        events: form.events,
      })
      message.success('推送渠道已创建')
    }
    showForm.value = false
    await load()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally {
    saving.value = false
  }
}

async function test(row: PushChannelRead) {
  try {
    const result = await pushChannelApi.test(row.id)
    message.success(`测试推送成功（HTTP ${result.status_code}）：${result.response_excerpt}`)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '测试推送失败')
  }
}

function remove(row: PushChannelRead) {
  dialog.warning({
    title: '删除推送渠道',
    content: `确定删除「${row.name}」？该渠道未发送完的投递记录会一并删除。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await pushChannelApi.remove(row.id)
        message.success('已删除')
        await load()
      } catch (error) {
        message.error(error instanceof Error ? error.message : '删除失败')
      }
    },
  })
}

onMounted(() => {
  void loadEvents()
  void load()
})
</script>

<template>
  <div class="page">
    <n-card class="toolbar-card" :bordered="false">
      <div class="toolbar-row">
        <span class="toolbar-title">自定义推送</span>
        <n-button type="primary" @click="openCreate">新建渠道</n-button>
      </div>
    </n-card>

    <DataTable
      storage-key="admin/push-channels"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(row) => row.id"
      :pagination="false"
    />

    <FormDialog
      v-model:show="showForm"
      :title="editing ? '编辑推送渠道' : '新建推送渠道'"
      :loading="saving"
      submit-text="保存"
      @submit="submit"
      @cancel="showForm = false"
    >
      <n-form label-placement="top" size="small" :show-feedback="false">
        <n-form-item label="渠道名称" required>
          <n-input v-model:value="form.name" maxlength="128" placeholder="如：电气车间钉钉群" />
        </n-form-item>
        <n-form-item label="平台" required>
          <n-select v-model:value="form.platform" :options="platformOptions" />
        </n-form-item>
        <n-form-item label="WebHook URL" required>
          <n-input
            v-model:value="form.webhookURL"
            maxlength="2048"
            placeholder="https://oapi.dingtalk.com/robot/send?access_token=..."
          />
        </n-form-item>
        <n-form-item label="加签密钥（可选）">
          <n-input
            v-model:value="form.secret"
            type="password"
            show-password-on="click"
            maxlength="512"
            placeholder="钉钉机器人安全设置里的 SEC 开头密钥"
          />
        </n-form-item>
        <n-form-item label="启用">
          <n-switch v-model:value="form.enabled" />
        </n-form-item>
        <n-form-item label="订阅事件">
          <div class="event-groups">
            <div v-for="group in eventGroups" :key="group.module" class="event-group">
              <div class="event-group__title">{{ group.module }}</div>
              <n-checkbox-group v-model:value="form.events">
                <n-space vertical size="small">
                  <n-checkbox
                    v-for="item in group.options"
                    :key="item.key"
                    :value="item.key"
                    :label="item.label"
                  />
                </n-space>
              </n-checkbox-group>
            </div>
          </div>
        </n-form-item>
      </n-form>
    </FormDialog>
  </div>
</template>

<style scoped>
.toolbar-card {
  margin-bottom: 12px;
}
.toolbar-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.toolbar-title {
  font-weight: 600;
}
.event-groups {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 12px;
  width: 100%;
}
.event-group {
  border: 1px solid var(--color-border-subtle);
  border-radius: 8px;
  padding: 10px 12px;
}
.event-group__title {
  margin-bottom: 6px;
  color: var(--color-text-muted);
  font-size: 12px;
}
</style>
