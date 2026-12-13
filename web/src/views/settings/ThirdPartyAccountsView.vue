<script setup lang="ts">
import { computed, h, onMounted, reactive, ref } from 'vue'
import { NButton, NInput, NSelect, NSpace, NTag, useDialog, useMessage } from 'naive-ui'
import type { DataTableColumns, SelectOption } from 'naive-ui'
import { thirdPartyAccountApi, type ThirdPartyAccountListQuery } from '@/api/thirdPartyAccounts'
import { dictionaryApi } from '@/api/dictionaries'
import type { ThirdPartyAccountRead, ThirdPartyAppRead } from '@/api/generated'
import DataTable from '@/components/data/DataTable.vue'
import FilterPanel from '@/components/data/FilterPanel.vue'
import FormDialog from '@/components/data/FormDialog.vue'
import { formatShanghaiTime } from '@/utils/time'

/** 管理端三方账号：一个用户可绑定多个微信小程序账号，支持绑定 / 解绑 / 转移。 */
const message = useMessage()
const dialog = useDialog()

const items = ref<ThirdPartyAccountRead[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const filterExpanded = ref(false)
const filters = reactive({ keyword: '', appID: '' })
const apps = ref<ThirdPartyAppRead[]>([])
const userOptions = ref<SelectOption[]>([])

const appOptions = computed<SelectOption[]>(() =>
  apps.value.map((app) => ({ label: app.label, value: app.app_id })),
)
const activeFilterCount = computed(
  () => [filters.keyword.trim(), filters.appID].filter(Boolean).length,
)

const columns: DataTableColumns<ThirdPartyAccountRead> = [
  {
    title: '所属用户',
    key: 'user',
    minWidth: 180,
    render: (row) =>
      h('div', { class: 'table-material-summary' }, [
        h('div', { class: 'table-material-summary__name' }, row.user_display_name || row.username),
        h('div', { class: 'table-material-summary__meta' }, `@${row.username}`),
      ]),
  },
  {
    title: '平台',
    key: 'provider',
    width: 140,
    render: (row) =>
      h(NTag, { size: 'small', type: 'info', bordered: false }, { default: () => row.provider }),
  },
  { title: '小程序 AppID', key: 'app_id', minWidth: 160, ellipsis: { tooltip: true } },
  { title: 'OpenID', key: 'openid', minWidth: 200, ellipsis: { tooltip: true } },
  {
    title: '备注名',
    key: 'display_name',
    minWidth: 140,
    render: (row) => row.display_name || '—',
  },
  {
    title: '最近使用',
    key: 'last_used_at',
    width: 160,
    render: (row) => (row.last_used_at ? formatShanghaiTime(row.last_used_at) : '—'),
  },
  {
    title: '操作',
    key: 'actions',
    width: 150,
    render: (row) =>
      h(
        NSpace,
        { size: 4 },
        {
          default: () => [
            h(
              NButton,
              { size: 'small', onClick: () => openTransfer(row) },
              { default: () => '转移' },
            ),
            h(
              NButton,
              { size: 'small', type: 'error', quaternary: true, onClick: () => unbind(row) },
              { default: () => '解绑' },
            ),
          ],
        },
      ),
  },
]

async function load() {
  loading.value = true
  try {
    const params: ThirdPartyAccountListQuery = {
      page: page.value,
      page_size: pageSize.value,
      keyword: filters.keyword.trim() || undefined,
      provider: 'wechat_miniprogram',
      app_id: filters.appID || undefined,
    }
    const data = await thirdPartyAccountApi.list(params)
    items.value = data.items
    total.value = data.total
  } catch (error) {
    message.error(error instanceof Error ? error.message : '三方账号加载失败')
  } finally {
    loading.value = false
  }
}

async function loadOptions() {
  try {
    const [appData, users] = await Promise.all([
      thirdPartyAccountApi.apps(),
      dictionaryApi.users({ page: 1, page_size: 200 }),
    ])
    apps.value = appData.apps
    userOptions.value = users.items.map((user) => ({
      label: `${user.display_name || user.username}（@${user.username}）`,
      value: user.id,
    }))
  } catch {
    // 选项失败不阻塞列表，绑定/转移弹窗里会显示空选项
  }
}

function query() {
  page.value = 1
  void load()
}

function resetFilters() {
  filters.keyword = ''
  filters.appID = ''
  query()
}

const showBind = ref(false)
const binding = ref(false)
const bindForm = reactive({
  userID: null as number | null,
  appID: '',
  openid: '',
  displayName: '',
})

function openBind() {
  bindForm.userID = null
  bindForm.appID = apps.value[0]?.app_id ?? ''
  bindForm.openid = ''
  bindForm.displayName = ''
  showBind.value = true
}

async function submitBind() {
  if (!bindForm.userID || !bindForm.openid.trim()) {
    message.error('请选择用户并填写 OpenID')
    return
  }
  binding.value = true
  try {
    await thirdPartyAccountApi.create({
      user_id: bindForm.userID,
      provider: 'wechat_miniprogram',
      app_id: bindForm.appID || null,
      openid: bindForm.openid.trim(),
      display_name: bindForm.displayName.trim() || null,
    })
    message.success('三方账号已绑定')
    showBind.value = false
    await load()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '绑定失败')
  } finally {
    binding.value = false
  }
}

const showTransfer = ref(false)
const transferring = ref(false)
const transferTarget = ref<ThirdPartyAccountRead | null>(null)
const transferUserID = ref<number | null>(null)

function openTransfer(row: ThirdPartyAccountRead) {
  transferTarget.value = row
  transferUserID.value = row.user_id
  showTransfer.value = true
}

async function submitTransfer() {
  const row = transferTarget.value
  if (!row || !transferUserID.value) return
  transferring.value = true
  try {
    await thirdPartyAccountApi.update(row.id, {
      user_id: transferUserID.value,
      version: row.version,
    })
    message.success('三方账号已转移')
    showTransfer.value = false
    await load()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '转移失败')
  } finally {
    transferring.value = false
  }
}

function unbind(row: ThirdPartyAccountRead) {
  dialog.warning({
    title: '解绑三方账号',
    content: `确定解绑「${row.user_display_name || row.username}」的 ${row.provider} 账号？解绑后该微信登录将创建新用户，除非重新绑定。`,
    positiveText: '解绑',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await thirdPartyAccountApi.remove(row.id)
        message.success('已解绑')
        await load()
      } catch (error) {
        message.error(error instanceof Error ? error.message : '解绑失败')
      }
    },
  })
}

onMounted(() => {
  void loadOptions()
  void load()
})
</script>

<template>
  <div class="page">
    <FilterPanel v-model:expanded="filterExpanded" :active-count="activeFilterCount">
      <label class="filter-field">
        <span>关键词</span>
        <n-input
          v-model:value="filters.keyword"
          placeholder="OpenID / 备注名 / 用户名 / 姓名"
          clearable
          @keyup.enter="query"
        />
      </label>
      <label class="filter-field">
        <span>小程序 AppID</span>
        <n-select
          v-model:value="filters.appID"
          :options="appOptions"
          placeholder="全部"
          clearable
        />
      </label>
      <template #buttons>
        <n-button type="primary" @click="openBind">绑定账号</n-button>
        <n-button @click="resetFilters">重置</n-button>
        <n-button type="primary" @click="query">查询</n-button>
      </template>
    </FilterPanel>

    <DataTable
      storage-key="admin/third-party-accounts"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(row) => row.id"
      :pagination="{ page, pageSize, total, pageSizes: [20, 50, 100, 200] }"
      @update:page="
        (value) => {
          page = value
          void load()
        }
      "
      @update:page-size="
        (value) => {
          pageSize = value
          page = 1
          void load()
        }
      "
    />

    <FormDialog
      v-model:show="showBind"
      title="绑定三方账号"
      :loading="binding"
      submit-text="绑定"
      @submit="submitBind"
      @cancel="showBind = false"
    >
      <n-form label-placement="top" size="small" :show-feedback="false">
        <n-form-item label="所属用户" required>
          <n-select
            v-model:value="bindForm.userID"
            :options="userOptions"
            filterable
            placeholder="选择用户"
          />
        </n-form-item>
        <n-form-item label="小程序 AppID">
          <n-select v-model:value="bindForm.appID" :options="appOptions" placeholder="选择小程序" />
        </n-form-item>
        <n-form-item label="OpenID" required>
          <n-input v-model:value="bindForm.openid" maxlength="128" placeholder="微信 openid" />
        </n-form-item>
        <n-form-item label="备注名">
          <n-input v-model:value="bindForm.displayName" maxlength="128" placeholder="选填" />
        </n-form-item>
      </n-form>
    </FormDialog>

    <FormDialog
      v-model:show="showTransfer"
      title="转移三方账号"
      :loading="transferring"
      submit-text="转移"
      @submit="submitTransfer"
      @cancel="showTransfer = false"
    >
      <n-alert type="warning" :show-icon="true" style="margin-bottom: 12px">
        转移后该三方账号将归属新用户，原用户不再能用它登录；权限位仍属于用户本身。
      </n-alert>
      <n-form label-placement="top" size="small" :show-feedback="false">
        <n-form-item label="目标用户" required>
          <n-select
            v-model:value="transferUserID"
            :options="userOptions"
            filterable
            placeholder="选择用户"
          />
        </n-form-item>
      </n-form>
    </FormDialog>
  </div>
</template>
