<script setup lang="ts">
import DataTable from '@/components/data/DataTable.vue'
import { computed, h, onMounted, reactive, ref } from 'vue'
import { NButton, NTag, useDialog, useMessage } from 'naive-ui'
import type { ManagedUser, Organization, PermissionRead } from '@/api/generated'
import { dictionaryApi, permissionApi } from '@/api/dictionaries'
import { organizationApi } from '@/api/organizations'
import { systemSettingsApi } from '@/api/systemSettings'
import { preventTableColumnCompression } from '@/constants/table'
import { activeBackendUrl } from '@/api/backend'
import { resolveMcpJson, resolveMcpUrl } from '@/config/env'
import { usePagedTable } from '@/composables/usePagedTable'
import { formatShanghaiTime } from '@/utils/time'
import { buildOrganizationOptions } from '@/utils/organization'
import PinyinSelect from '@/components/PinyinSelect.vue'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import PermissionMatrix from '@/components/PermissionMatrix.vue'
import FormSurface from '@/components/FormSurface.vue'
import PasswordInput from '@/components/PasswordInput.vue'
import { useFormDiff } from '@/composables/useFormDiff'
import { useMaskCloseGuard } from '@/composables/useMaskCloseGuard'

// 权限位目录（GET /system/permissions）：系统管理 + 各功能读写，勾选后按位存进用户 permissions。
const permissionOptions = ref<PermissionRead[]>([])
// 新建用户时预填高级设置里的默认权限。
const defaultPermissions = ref<string[]>([])
const MODULE_LABELS: Record<string, string> = {
  system: '系统管理',
  warehouse: '二级库 Pro',
  lite: '二级库 Lite',
  purchase: '申购',
  huaxing: '华星总库存',
  codes: '物料编码库',
  ledger: '台账',
  hazard: '隐患',
  work: '工作管理',
  repair: '检修作业',
}
const permissionGroups = computed(() => {
  const groups = new Map<string, PermissionRead[]>()
  for (const item of permissionOptions.value) {
    const list = groups.get(item.module) ?? []
    list.push(item)
    groups.set(item.module, list)
  }
  return Array.from(groups, ([module, items]) => ({
    module,
    label: MODULE_LABELS[module] ?? module,
    items,
  }))
})
// 权限摘要标签：系统管理 / 各模块「读写」「只读」，一眼看出这个账号能做什么。
function permissionTags(perms: string[] | undefined) {
  const list = perms ?? []
  const tags: Array<{ label: string; type: 'info' | 'success' | 'default' }> = []
  if (list.includes('system:admin')) tags.push({ label: '系统管理', type: 'info' })
  for (const group of permissionGroups.value) {
    if (group.module === 'system') continue
    if (group.module === 'repair') {
      // 检修作业按范围汇总：全部维护 / 全部只读 / 只看自己 / 只编辑自己。
      if (list.includes('repair:write_all')) tags.push({ label: '检修全部维护', type: 'info' })
      else if (list.includes('repair:read_all'))
        tags.push({ label: '检修全部只读', type: 'default' })
      else if (list.includes('repair:write')) tags.push({ label: '检修自己维护', type: 'info' })
      else if (list.includes('repair:read')) tags.push({ label: '检修只看自己', type: 'default' })
      continue
    }
    const prefix = `${group.module}:`
    if (list.includes(`${prefix}write`))
      tags.push({
        label: group.module === 'huaxing' ? `${group.label}导入` : `${group.label}读写`,
        type: 'info',
      })
    else if (list.includes(`${prefix}read`))
      tags.push({ label: `${group.label}只读`, type: 'default' })
  }
  if (tags.length === 0) tags.push({ label: '未分配权限', type: 'default' })
  return tags
}

const message = useMessage()
const dialog = useDialog()
// 组织架构：用户编辑里选组织、列表按组织筛选；旧后端没有该接口时保持空列表（不影响其他功能）。
const organizations = ref<Organization[]>([])
const organizationOptions = computed(() => buildOrganizationOptions(organizations.value))
const { items, loading, load, filters, query } = usePagedTable<
  ManagedUser,
  { organization_id: number | null }
>({
  // 管理端用户无分页，全量拉取
  fetch: (f, pager) =>
    dictionaryApi.users({
      page_size: pager.page_size,
      ...(f.organization_id ? { organization_id: f.organization_id } : {}),
    }),
  initialFilters: () => ({ organization_id: null }),
  paginated: false,
  defaultPageSize: 200,
})
const show = ref(false)
const editing = ref<ManagedUser | null>(null)
// 详情弹窗按业务域分 3 个 tab：基本信息 / 权限 / 安全与接入。
type UserDetailTab = 'basic' | 'permissions' | 'security'
const detailTab = ref<UserDetailTab>('basic')
// 合并账号：从某一行打开「把其他账号并入该账号」的对话框；目标保留资料，权限位取并集。
const showMerge = ref(false)
const mergeSourceId = ref<number | null>(null)
const merging = ref(false)
const mergeSource = computed(
  () => items.value.find((item) => item.id === mergeSourceId.value) ?? null,
)
// 概览：已绑定三方账号的人数（列表顶部一眼看出整体绑定情况）。
const boundCount = computed(
  () => items.value.filter((item) => (item.third_party_account_count ?? 0) > 0).length,
)
// MCP 地址只带接口令牌，不带 project 参数（申购工具固定使用系统默认项目）
const mcpUrl = computed(() =>
  editing.value?.api_token ? resolveMcpUrl(activeBackendUrl(), editing.value.api_token) : '',
)
const mcpJson = computed(() =>
  editing.value?.api_token ? resolveMcpJson(activeBackendUrl(), editing.value.api_token) : '',
)
const form = reactive({
  username: '',
  display_name: '',
  organization_id: null as number | null,
  permissions: [] as string[],
  password: '',
  version: 0,
})

const {
  changedCount: changedFieldCount,
  isDirty: formDirty,
  markClean: markFormClean,
} = useFormDiff(() => ({
  username: form.username,
  display_name: form.display_name,
  organization_id: form.organization_id,
  permissions: [...form.permissions],
  password: form.password,
}))

const { requestClose } = useMaskCloseGuard({
  isDirty: () => formDirty.value,
  close: () => {
    show.value = false
  },
})
onMounted(() => {
  permissionApi
    .list()
    .then((options) => (permissionOptions.value = options))
    .catch((e) => message.error(e instanceof Error ? e.message : '权限目录加载失败'))
  systemSettingsApi
    .advancedSettings()
    .then((settings) => (defaultPermissions.value = [...settings.default_permissions]))
    .catch(() => undefined)
  // 组织架构读取失败时保持空列表：旧后端没有该接口，不影响用户管理其他功能。
  organizationApi
    .list()
    .then((rows) => (organizations.value = rows))
    .catch(() => undefined)
})

const columns = preventTableColumnCompression<ManagedUser>([
  {
    title: '用户',
    key: 'user',
    width: 240,
    render: (r) =>
      h('div', { class: 'user-cell' }, [
        h('div', { class: 'user-name-row' }, [
          h('span', { class: 'user-name' }, r.display_name || r.username),
        ]),
        h('div', { class: 'user-username' }, `@${r.username}`),
      ]),
  },
  {
    title: '组织',
    key: 'organization_name',
    width: 170,
    ellipsis: { tooltip: true },
    render: (r) => r.organization_name || '—',
  },
  {
    title: '最近登录',
    key: 'last_used_at',
    width: 156,
    render: (r) => formatShanghaiTime(r.last_used_at ?? undefined),
  },
  {
    title: '首次登录',
    key: 'created_at',
    width: 156,
    render: (r) => formatShanghaiTime(r.created_at),
  },
  {
    title: '三方账号',
    key: 'third_party_account_count',
    width: 116,
    render: (r) =>
      (r.third_party_account_count ?? 0) > 0
        ? h(
            NTag,
            { size: 'small', type: 'success', round: true },
            { default: () => `${r.third_party_account_count} 个` },
          )
        : h(NTag, { size: 'small', round: true, bordered: false }, { default: () => '未绑定' }),
  },
  {
    title: '权限',
    key: 'permissions',
    width: 100,
    render: (r) => {
      const count = r.permissions?.length ?? 0
      return h(
        NTag,
        { size: 'small', round: true, bordered: false, type: count > 0 ? 'info' : 'default' },
        { default: () => `${count} 项权限` },
      )
    },
  },
])
// 表格不再有操作列：整行可点，点开即编辑弹窗（删除 / 合并也在这个弹窗里）。
function rowProps(row: ManagedUser) {
  return {
    style: 'cursor:pointer',
    onClick: () => open(row),
  }
}
function open(row?: ManagedUser): void {
  editing.value = row || null
  // 新建时预填默认组织（组织架构里 is_default 的节点）；读不到组织时留空，由后端兜底。
  const defaultOrganizationId = organizations.value.find((item) => item.is_default)?.id ?? null
  Object.assign(
    form,
    row
      ? {
          username: row.username,
          display_name: row.display_name,
          organization_id: row.organization_id ?? null,
          permissions: [...(row.permissions ?? [])],
          password: '',
          version: row.version,
        }
      : {
          username: '',
          display_name: '',
          organization_id: defaultOrganizationId,
          permissions: [...defaultPermissions.value],
          password: '',
          version: 0,
        },
  )
  // 每次打开都回到第一个 tab：上次停在「安全与接入」不该让这次也先看到它
  detailTab.value = 'basic'
  show.value = true
  markFormClean()
}
/** 缺必填项时返回所在 tab（含提示文案）：保存前先切过去，避免报错藏在别的 tab 里看不见。 */
function firstIncompleteTab(): { tab: UserDetailTab; message: string } | null {
  if (!form.username.trim() || !form.display_name.trim()) {
    return { tab: 'basic', message: '请完整填写用户名和显示名称' }
  }
  if (!editing.value && !form.password) {
    return { tab: 'security', message: '请设置初始密码' }
  }
  return null
}
async function save() {
  const incomplete = firstIncompleteTab()
  if (incomplete) {
    detailTab.value = incomplete.tab
    message.error(incomplete.message)
    return
  }
  try {
    const payload = {
      username: form.username,
      display_name: form.display_name,
      ...(form.organization_id !== null ? { organization_id: form.organization_id } : {}),
      permissions: form.permissions,
      ...(form.password ? { password: form.password } : {}),
    }
    if (editing.value) {
      await dictionaryApi.updateUser(editing.value.id, { ...payload, version: form.version })
    } else {
      await dictionaryApi.createUser({ ...payload, password: form.password })
    }
    message.success('保存成功')
    markFormClean()
    show.value = false
    await load()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '保存失败')
  }
}
async function copyApiToken() {
  if (!editing.value?.api_token) return
  try {
    await navigator.clipboard.writeText(editing.value.api_token)
    message.success('接口令牌已复制')
  } catch {
    message.error('复制失败，请手动选择令牌')
  }
}
async function copyMcpUrl() {
  if (!mcpUrl.value) return
  try {
    await navigator.clipboard.writeText(mcpUrl.value)
    message.success('MCP 地址已复制')
  } catch {
    message.error('复制失败，请手动选择地址')
  }
}
async function copyMcpJson() {
  if (!mcpJson.value) return
  try {
    await navigator.clipboard.writeText(mcpJson.value)
    message.success('MCP JSON 配置已复制')
  } catch {
    message.error('复制失败，请手动选择 JSON 配置')
  }
}
function regenerateApiToken() {
  if (!editing.value) return
  dialog.warning({
    draggable: true,
    title: '重新生成接口令牌',
    content: `重新生成后，“${editing.value.username}”的旧令牌将立即失效。`,
    positiveText: '重新生成',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        const updated = await dictionaryApi.regenerateUserApiToken(
          editing.value!.id,
          editing.value!.version,
        )
        editing.value = updated
        form.version = updated.version
        const index = items.value.findIndex((item) => item.id === updated.id)
        if (index >= 0) items.value[index] = updated
        message.success('接口令牌已重新生成')
      } catch (e) {
        message.error(e instanceof Error ? e.message : '重新生成失败')
        return false
      }
    },
  })
}
function openMerge(row: ManagedUser) {
  editing.value = row
  mergeSourceId.value = null
  showMerge.value = true
}

/** 合并对话框关闭：回到该用户的编辑弹窗（从编辑弹窗进入的场景），删掉后则整体关闭。 */
function closeMerge() {
  showMerge.value = false
  mergeSourceId.value = null
}

async function saveMerge() {
  const target = editing.value
  const source = mergeSource.value
  if (!target || !source) {
    message.error('请选择要并入的来源账号')
    return
  }
  merging.value = true
  try {
    await dictionaryApi.mergeUser(target.id, {
      source_user_id: source.id,
      source_version: source.version,
      target_version: target.version,
    })
    message.success(`已将「${source.display_name}」合并到「${target.display_name}」`)
    showMerge.value = false
    show.value = false
    editing.value = null
    await load()
  } catch (e) {
    message.error(e instanceof Error ? e.message : '账号合并失败')
  } finally {
    merging.value = false
  }
}

function remove(row: ManagedUser) {
  dialog.warning({
    draggable: true,
    title: '删除用户',
    content: `确认删除用户“${row.username}”吗？已有操作记录或业务数据关联的用户不能删除。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await dictionaryApi.deleteUser(row.id)
        message.success('用户已删除')
        show.value = false
        editing.value = null
        await load()
      } catch (e) {
        message.error(e instanceof Error ? e.message : '删除失败')
        return false
      }
    },
  })
}
</script>

<template>
  <div class="page">
    <n-card class="filter-card" :bordered="false">
      <div class="filter-panel">
        <div class="filter-grid">
          <label class="filter-field">
            <span>组织</span>
            <pinyin-tree-select
              v-model:value="filters.organization_id"
              filterable
              clearable
              placeholder="全部组织"
              :options="organizationOptions"
              @update:value="query"
            />
          </label>
        </div>
        <div class="filter-actions">
          <div class="title-row">
            <n-tag round size="small" type="info">{{ items.length }} 位</n-tag>
            <n-tag
              round
              size="small"
              :type="items.length > 0 && boundCount === items.length ? 'success' : 'default'"
            >
              已绑定小程序 {{ boundCount }} 位
            </n-tag>
          </div>
          <div class="filter-action-buttons">
            <n-button type="primary" @click="open()">新建用户</n-button>
          </div>
        </div>
      </div>
    </n-card>
    <DataTable
      storage-key="settings/users"
      :columns="columns"
      :data="items"
      :loading="loading"
      :row-key="(r: ManagedUser) => r.id"
      :row-props="rowProps"
    />
    <FormSurface
      :show="show"
      :title="editing ? '用户详情' : '新建用户'"
      modal-width="min(660px, calc(100vw - 32px))"
      @update:show="show = $event"
      @close="requestClose"
      @mask-click="requestClose"
      @esc="requestClose"
      ><n-form size="small" :show-feedback="false"
        ><!-- 字段按业务域分 tab：权限矩阵与安全区各占一屏，避免整弹窗纵向堆叠；
              display-directive="show" 让未激活的 tab 也保持挂载，切回来时输入内容不会丢 -->
        <n-tabs
          v-model:value="detailTab"
          type="line"
          size="small"
          class="detail-form-tabs equal-height-tabs"
        >
          <n-tab-pane
            name="basic"
            tab="基本信息"
            display-directive="show"
            :class="{ 'equal-height-tabs__pane--inactive': detailTab !== 'basic' }"
          >
            <div class="form-grid">
              <n-form-item label="用户名" required
                ><n-input v-model:value="form.username" /></n-form-item
              ><n-form-item label="显示名称" required
                ><n-input v-model:value="form.display_name"
              /></n-form-item>
            </div>
            <n-form-item label="所属组织"
              ><pinyin-tree-select
                v-model:value="form.organization_id"
                filterable
                clearable
                placeholder="留空时落默认组织"
                :options="organizationOptions"
            /></n-form-item>
            <div v-if="editing" class="login-strip">
              <div class="login-item login-item--openid">
                <span class="login-label">三方账号</span>
                <span class="login-value">
                  {{
                    (editing.third_party_account_count ?? 0) > 0
                      ? `${editing.third_party_account_count} 个`
                      : '—'
                  }}
                </span>
              </div>
              <div class="login-item">
                <span class="login-label">首次登录</span>
                <span class="login-value">{{ formatShanghaiTime(editing.created_at) }}</span>
              </div>
              <div class="login-item">
                <span class="login-label">最近登录</span>
                <span class="login-value">{{
                  formatShanghaiTime(editing.last_used_at ?? undefined)
                }}</span>
              </div>
            </div>
          </n-tab-pane>
          <n-tab-pane
            name="permissions"
            tab="权限"
            display-directive="show"
            :class="{ 'equal-height-tabs__pane--inactive': detailTab !== 'permissions' }"
          >
            <PermissionMatrix v-model="form.permissions" :options="permissionOptions" />
          </n-tab-pane>
          <n-tab-pane
            name="security"
            tab="安全与接入"
            display-directive="show"
            :class="{ 'equal-height-tabs__pane--inactive': detailTab !== 'security' }"
          >
            <n-form-item :label="editing ? '重置密码' : '初始密码'" :required="!editing"
              ><PasswordInput
                v-model:value="form.password"
                autocomplete="new-password"
                name-prefix="reset-password"
                :placeholder="editing ? '留空表示不修改' : '输入初始密码'" /></n-form-item
            ><template v-if="editing"
              ><n-form-item label="接口令牌"
                ><n-input-group>
                  <n-input :value="editing.api_token ?? '（暂无接口令牌）'" readonly />
                  <n-button size="small" :disabled="!editing.api_token" @click="copyApiToken"
                    >复制</n-button
                  ><n-button size="small" @click="regenerateApiToken"
                    >重新生成</n-button
                  ></n-input-group
                ></n-form-item
              ><n-form-item label="MCP 地址"
                ><n-input-group>
                  <n-input :value="mcpUrl || '（接口令牌回显后可复制 MCP 地址）'" readonly />
                  <n-button
                    size="small"
                    type="primary"
                    secondary
                    :disabled="!mcpUrl"
                    @click="copyMcpUrl"
                    >复制地址</n-button
                  ><n-button
                    size="small"
                    type="primary"
                    secondary
                    :disabled="!mcpJson"
                    @click="copyMcpJson"
                    >复制 JSON</n-button
                  ></n-input-group
                ></n-form-item
              ></template
            >
          </n-tab-pane>
        </n-tabs></n-form
      ><template #header-extra>
        <n-tag
          v-if="editing"
          :type="(editing.third_party_account_count ?? 0) > 0 ? 'success' : 'default'"
          size="small"
          round
        >
          {{
            (editing.third_party_account_count ?? 0) > 0
              ? `已绑定 ${editing.third_party_account_count} 个三方账号`
              : '未绑定三方账号'
          }}
        </n-tag> </template
      ><template #footer
        ><n-space justify="space-between" style="width: 100%"
          ><n-space v-if="editing"
            ><n-button size="small" type="error" secondary @click="remove(editing)">删除</n-button
            ><n-button size="small" secondary @click="openMerge(editing)"
              >合并账号</n-button
            ></n-space
          ><n-space justify="end"
            ><n-button size="small" @click="requestClose">取消</n-button
            ><n-button size="small" type="primary" @click="save">{{
              editing ? `保存修改（${changedFieldCount} 项）` : '保存'
            }}</n-button></n-space
          ></n-space
        ></template
      ></FormSurface
    ><n-modal
      v-model:show="showMerge"
      preset="card"
      draggable
      title="合并账号"
      style="width: min(560px, calc(100vw - 32px))"
      ><n-form label-placement="top" size="small" :show-feedback="false"
        ><n-form-item label="目标账号（保留姓名与组织）">
          <div class="merge-target">
            <div class="merge-target-name">
              {{ editing?.display_name }}（{{ editing?.username }}）
            </div>
            <div class="merge-target-roles">
              <n-tag
                v-for="tag in permissionTags(editing?.permissions)"
                :key="tag.label"
                size="small"
                :type="tag.type"
                bordered
                round
                >{{ tag.label }}</n-tag
              >
            </div>
          </div></n-form-item
        ><n-form-item label="要并入的来源账号" required
          ><pinyin-select
            v-model:value="mergeSourceId"
            filterable
            placeholder="选择要被合并的账号（合并后删除）"
            :options="
              items
                .filter((item) => item.id !== editing?.id)
                .map((item) => ({
                  value: item.id,
                  label: `${item.display_name}（${item.username}）`,
                }))
            " /></n-form-item
        ><n-alert v-if="mergeSource" type="warning" :show-icon="true"
          >将把「{{
            mergeSource.display_name
          }}」的全部三方账号转移到目标账号，权限位取两个账号的并集；来源账号随后删除。</n-alert
        ></n-form
      ><template #footer
        ><n-space justify="end"
          ><n-button @click="closeMerge">取消</n-button
          ><n-button type="primary" :loading="merging" @click="saveMerge"
            >确认合并</n-button
          ></n-space
        ></template
      ></n-modal
    >
  </div>
</template>

<style scoped>
/* 紧凑版式：用户格两行（姓名 + 用户名），表格密度走全局列表令牌。 */
.title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--list-inline-gap);
}
.user-cell {
  display: flex;
  flex-direction: column;
  gap: var(--list-cell-gap);
  min-width: 0;
}
.user-name-row {
  display: flex;
  align-items: center;
  gap: var(--list-inline-gap);
  min-width: 0;
}
.user-name {
  overflow: hidden;
  color: var(--color-text-strong);
  font-size: var(--list-body-size);
  font-weight: var(--heading-weight);
  line-height: var(--list-cell-title-line-height);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.user-username {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: var(--list-caption-size);
  line-height: var(--list-caption-line-height);
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* ===== 用户详情弹窗：左标签 + 双列 + 小控件，整体高度压到一屏内 =====
 * 双列直接用全局 .form-grid（20px 列间距、768px 以下单列），不再维护第二套网格。 */
/* 登录信息：浅底三列，避免一行小字挤在输入框下面 */
.login-strip {
  display: grid;
  grid-template-columns: 1.5fr 1fr 1fr;
  gap: var(--dialog-label-gap) var(--dialog-block-gap);
  margin: 2px 0 0;
  padding: var(--dialog-section-title-gap) var(--dialog-block-gap);
  border-radius: var(--dialog-block-radius);
  background: var(--color-panel);
}
.login-item {
  display: flex;
  flex-direction: column;
  gap: var(--dialog-label-gap);
  min-width: 0;
}
.login-label {
  color: var(--color-text-muted);
  font-size: var(--dialog-caption-size);
  line-height: var(--dialog-caption-line-height);
}
.login-value {
  color: var(--color-text);
  font-size: var(--dialog-body-size);
  line-height: var(--dialog-body-line-height);
}
.login-item--openid .login-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.login-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: var(--dialog-caption-size);
}
.merge-target {
  display: flex;
  flex-direction: column;
  gap: var(--dialog-label-gap);
}
.merge-target-name {
  font-weight: var(--dialog-title-weight);
}
.merge-target-roles {
  display: flex;
  flex-wrap: wrap;
  gap: var(--dialog-label-gap);
}
</style>
