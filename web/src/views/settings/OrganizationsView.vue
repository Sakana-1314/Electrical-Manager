<script setup lang="ts">
/**
 * 组织架构：全局组织树的维护页（一级组织 + 二级单位，至多 3 层）。
 *
 * - 横向树展示（与台账标签一致）：节点点击编辑，节点上的「+」新增下级（未到第 3 层时出现）；
 * - 默认组织唯一：设为默认会把其他节点的默认标记清掉；默认组织不能删除，也不能直接取消；
 * - 有下级或仍有用户归属的组织不能删除（后端 409，页面直接提示）。
 */
import { computed, reactive, ref } from 'vue'
import {
  NCard,
  NEmpty,
  NIcon,
  NInput,
  NInputNumber,
  NSpin,
  NSwitch,
  NTag,
  NTooltip,
  useDialog,
  useMessage,
} from 'naive-ui'
import { AddOutline } from '@vicons/ionicons5'
import { Vue3TreeOrg } from 'vue3-tree-org'
import 'vue3-tree-org/lib/vue3-tree-org.css'
import { organizationApi } from '@/api/organizations'
import type { Organization } from '@/api/generated'
import { submitConfig } from '@/api/idempotency'
import FormSurface from '@/components/FormSurface.vue'
import PinyinTreeSelect from '@/components/PinyinTreeSelect.vue'
import { useSubmitKey } from '@/composables/useSubmitKey'
import {
  ORGANIZATION_MAX_LEVEL,
  buildOrganizationOptions,
  buildOrganizationTree,
  type OrganizationNode,
} from '@/utils/organization'

const message = useMessage()
const dialog = useDialog()
const submitKey = useSubmitKey()

const loading = ref(false)
const saving = ref(false)
const items = ref<Organization[]>([])
const showModal = ref(false)
/** 编辑对象；为空表示新增（此时 `parentId` 决定挂在哪个节点下）。 */
const editing = ref<Organization | null>(null)
const parentId = ref<number | null>(null)

const form = reactive({
  name: '',
  parent_id: null as number | null,
  sort_order: 0,
  is_default: false,
  remark: '',
  version: 0,
})

/** 树数据每次由列表派生，避免组件往节点写的 `$` 字段污染接口数据。 */
const treeData = computed(() => buildOrganizationTree(items.value))

/** 层级：父链长度（父节点缺失按当前结果封顶）。 */
function levelOf(item: Organization): number {
  const byID = new Map(items.value.map((row) => [row.id, row]))
  let level = 1
  let cur: Organization | undefined = item
  const visited = new Set<number>()
  while (cur) {
    const parentId = cur.parent_id ?? null
    if (parentId === null || visited.has(cur.id)) break
    visited.add(cur.id)
    cur = byID.get(parentId)
    if (!cur) break
    level++
  }
  return level
}

/** 自身 + 全部子孙 id（改上级时不能挂到自己或自己的子孙下）。 */
function subtreeIDs(rootID: number): Set<number> {
  const children = new Map<number, number[]>()
  for (const item of items.value) {
    const parentId = item.parent_id ?? null
    if (parentId === null) continue
    const list = children.get(parentId) ?? []
    list.push(item.id)
    children.set(parentId, list)
  }
  const out = new Set<number>()
  const stack = [rootID]
  while (stack.length) {
    const id = stack.pop()!
    if (out.has(id)) continue
    out.add(id)
    stack.push(...(children.get(id) ?? []))
  }
  return out
}

/**
 * 上级组织候选：排除自己与子孙；新增下级时只允许父级 < 3 层的节点。
 * 编辑时允许把节点移到任意合法父级（不超过层级上限，后端再校验整棵子树）。
 */
const parentOptions = computed(() => {
  const blocked = editing.value ? subtreeIDs(editing.value.id) : new Set<number>()
  const allowed = items.value.filter(
    (item) => !blocked.has(item.id) && levelOf(item) < ORGANIZATION_MAX_LEVEL,
  )
  return buildOrganizationOptions(allowed)
})

async function load(): Promise<void> {
  loading.value = true
  try {
    items.value = await organizationApi.list()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '组织架构加载失败')
  } finally {
    loading.value = false
  }
}
void load()

function openCreate(parent: Organization | null = null): void {
  editing.value = null
  parentId.value = parent?.id ?? null
  Object.assign(form, {
    name: '',
    parent_id: parent?.id ?? null,
    sort_order: 0,
    is_default: false,
    remark: '',
    version: 0,
  })
  showModal.value = true
  submitKey.reset()
}

function openEdit(item: Organization): void {
  editing.value = item
  parentId.value = null
  Object.assign(form, {
    name: item.name,
    parent_id: item.parent_id,
    sort_order: item.sort_order,
    is_default: item.is_default,
    remark: item.remark ?? '',
    version: item.version,
  })
  showModal.value = true
  submitKey.reset()
}

/** 节点点击：只忽略落在「+」按钮上的点击。 */
function clickedAddButton(event: MouseEvent): boolean {
  const target = event.target
  return target instanceof Element && target.closest('.organization-node__add') !== null
}

function organizationOf(node: unknown): Organization | null {
  if (!node || typeof node !== 'object') return null
  const record = node as Record<string, unknown>
  const inner = record.$$data
  const data = (inner && typeof inner === 'object' ? inner : record) as {
    organization?: Organization
  }
  return data.organization ?? null
}

function onNodeClick(event: MouseEvent, node: unknown): void {
  if (clickedAddButton(event)) return
  const item = organizationOf(node)
  if (item) openEdit(item)
}

function openCreateChild(node: OrganizationNode, event: MouseEvent): void {
  event.stopPropagation()
  openCreate(node.organization)
}

async function save(): Promise<void> {
  const name = form.name.trim()
  if (!name) {
    message.error('请填写组织名称')
    return
  }
  saving.value = true
  try {
    const payload = {
      name,
      parent_id: form.parent_id,
      sort_order: form.sort_order ?? 0,
      is_default: form.is_default,
      remark: form.remark.trim() || null,
    }
    if (editing.value) {
      await organizationApi.update(
        editing.value.id,
        { ...payload, version: form.version },
        submitConfig(submitKey.current()),
      )
      message.success('保存成功')
    } else {
      await organizationApi.create(payload, submitConfig(submitKey.current()))
      message.success('组织已创建')
    }
    submitKey.reset()
    showModal.value = false
    await load()
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally {
    saving.value = false
  }
}

function remove(): void {
  const item = editing.value
  if (!item) return
  dialog.warning({
    draggable: true,
    title: '删除组织',
    content: `确认删除组织“${item.name}”吗？有下级、有用户归属或为默认组织时不能删除。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      try {
        await organizationApi.remove(item.id, item.version)
        message.success('组织已删除')
        showModal.value = false
        await load()
      } catch (error) {
        message.error(error instanceof Error ? error.message : '删除失败')
        return false
      }
    },
  })
}
</script>

<template>
  <div class="page">
    <div class="page-header">
      <div>
        <div class="title-row">
          <n-tag round size="small" type="info">{{ items.length }} 个节点</n-tag>
          <span class="organization-hint"
            >一级组织 + 二级单位，至多 {{ ORGANIZATION_MAX_LEVEL }} 层；默认组织用于新用户归口</span
          >
        </div>
      </div>
      <div class="page-actions">
        <n-button type="primary" @click="openCreate(null)">新增一级组织</n-button>
      </div>
    </div>

    <n-card class="data-card" :bordered="false">
      <n-spin :show="loading">
        <div v-if="treeData.length" class="org-tree-horizontal organization-tree">
          <!-- 组件要求传入单个根节点对象：这里用一层无标签的虚拟根把多棵子树挂上去，
               该根在样式里被隐藏，页面上只看到真正的层级。 -->
          <Vue3TreeOrg
            :data="{ id: 'root', label: '', expand: true, children: treeData }"
            horizontal
            collapsable
            :draggable="false"
            :scalable="false"
            :node-draggable="false"
            :tool-bar="false"
            :define-menus="[]"
            @on-node-click="(event: MouseEvent, node: unknown) => onNodeClick(event, node)"
          >
            <template #default="{ node }">
              <div
                v-if="organizationOf(node)"
                class="organization-node"
                :title="organizationOf(node)?.remark || undefined"
              >
                <span class="organization-node__label">{{ node.label }}</span>
                <n-tag
                  v-if="organizationOf(node)?.is_default"
                  size="tiny"
                  type="success"
                  :bordered="false"
                  round
                >
                  默认
                </n-tag>
                <n-tooltip
                  v-if="levelOf(organizationOf(node)!) < ORGANIZATION_MAX_LEVEL"
                  trigger="hover"
                >
                  <template #trigger>
                    <n-button
                      text
                      size="tiny"
                      type="primary"
                      class="organization-node__add"
                      aria-label="添加下级组织"
                      @click="openCreateChild(node as OrganizationNode, $event)"
                    >
                      <template #icon>
                        <n-icon><AddOutline /></n-icon>
                      </template>
                    </n-button>
                  </template>
                  添加下级组织
                </n-tooltip>
              </div>
            </template>
          </Vue3TreeOrg>
        </div>
        <n-empty
          v-else-if="!loading"
          class="organization-empty"
          description="还没有组织节点，点右上角「新增一级组织」建档"
        />
      </n-spin>
    </n-card>

    <FormSurface
      :show="showModal"
      :title="editing ? '编辑组织' : '新增组织'"
      modal-width="min(560px, calc(100vw - 32px))"
      @update:show="showModal = $event"
      @close="showModal = false"
      @mask-click="showModal = false"
      @esc="showModal = false"
    >
      <n-form label-placement="top" size="small" :show-feedback="false">
        <n-form-item label="名称" required>
          <n-input v-model:value="form.name" placeholder="如 检修维护部" />
        </n-form-item>
        <n-form-item label="上级组织">
          <pinyin-tree-select
            v-model:value="form.parent_id"
            filterable
            clearable
            placeholder="留空表示一级组织"
            :options="parentOptions"
          />
        </n-form-item>
        <div class="form-grid">
          <n-form-item label="排序">
            <n-input-number v-model:value="form.sort_order" :step="10" style="width: 100%" />
          </n-form-item>
          <n-form-item label="设为默认组织">
            <div class="form-switch-row">
              <n-switch v-model:value="form.is_default" />
              <span class="dialog-hint">新用户未指定组织时归到这里</span>
            </div>
          </n-form-item>
        </div>
        <n-form-item label="备注">
          <n-input v-model:value="form.remark" type="textarea" :rows="3" placeholder="可留空" />
        </n-form-item>
      </n-form>
      <template #footer>
        <div class="modal-footer">
          <div class="modal-footer-left">
            <n-button v-if="editing" type="error" ghost @click="remove">删除</n-button>
          </div>
          <div class="modal-footer-right">
            <n-button @click="showModal = false">取消</n-button>
            <n-button type="primary" :loading="saving" @click="save">{{
              editing ? '保存修改' : '保存'
            }}</n-button>
          </div>
        </div>
      </template>
    </FormSurface>
  </div>
</template>

<style scoped>
.title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--list-inline-gap);
}
.organization-hint {
  color: var(--color-text-muted);
  font-size: var(--list-caption-size);
  line-height: var(--list-caption-line-height);
}
/* 横向树容器：树比卡片宽时容器内横向滚动，页面整体不出现横向滚动条。 */
.organization-tree {
  width: 100%;
  overflow: auto;
  padding: var(--list-tree-padding);
}
/* 节点内容：名称 + 默认标记 + 可选「+」入口（层级只由连线表达）。 */
.organization-node {
  display: flex;
  align-items: center;
  gap: var(--list-tree-node-gap);
  min-width: var(--list-tree-node-min-width);
  padding: var(--list-tree-node-padding);
  cursor: pointer;
  white-space: nowrap;
}
.organization-node__label {
  font-size: var(--list-body-size);
  font-weight: 500;
  line-height: var(--list-cell-title-line-height);
}
.organization-node__add {
  opacity: 0;
  transition: opacity 0.15s ease;
}
.organization-node:hover .organization-node__add,
.organization-node:focus-within .organization-node__add {
  opacity: 1;
}
.organization-empty {
  padding: var(--list-empty-padding);
}
</style>
