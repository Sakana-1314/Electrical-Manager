<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { authApi } from '@/api/auth'
import { useAuthStore } from '@/stores/auth'
import { useProjectStore } from '@/stores/project'
import { markMiniProgramWebview } from '@/utils/miniProgramWebview'

/**
 * 小程序「进入网页版」的入口页（公开路由）。
 *
 * 小程序先创建一次性登录交接码，再用半屏 web-view 打开 `/web-open?code=…&path=…`；
 * 本页用交接码兑换与密码登录一致的 access + refresh 会话并记录当前项目，然后跳到目标路由。
 *
 * 只放在公开路由里，不参与登录态判断，也不做权限拦截（兑换后的落地页由路由守卫按权限推导）。
 */
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const project = useProjectStore()

const loading = ref(true)
const failed = ref('')

function queryValue(raw: unknown): string {
  return String(raw ?? '').trim()
}

/** 只接受站内相对路径，避免交接码被用来把用户推到外站。 */
function targetPath(raw: unknown, fallback: string): string {
  const path = queryValue(raw) || fallback
  return path.startsWith('/') && !path.startsWith('//') ? path : '/'
}

/**
 * 一次性登录交接码只用于本次兑换：地址栏里的 code 越快清掉越好，
 * 避免被浏览器历史、Referer 或截图带出去。
 */
function stripCodeFromAddressBar() {
  const url = new URL(window.location.href)
  if (!url.searchParams.has('code')) return
  url.searchParams.delete('code')
  window.history.replaceState({}, '', url.toString())
}

/** 当前项目跟着小程序会话走：守卫随后拉取项目列表时以它为准。 */
function applyProject(raw: unknown) {
  const id = Number(raw)
  if (!Number.isInteger(id) || id <= 0) return
  localStorage.setItem('current_project_id', String(id))
  project.currentProjectId = id
}

onMounted(async () => {
  const code = queryValue(route.query.code)

  if (code) {
    // 标记本次会话来自小程序 web-view：后续业务页左下角用户菜单显示「退出网页版」。
    markMiniProgramWebview()
    // 先丢掉浏览器里可能残留的旧会话，避免旧用户的权限快照混进来。
    auth.logout()
    project.clear()
    stripCodeFromAddressBar()
    try {
      const session = await authApi.exchangeHandoffCode(code)
      auth.adoptSession(session)
      applyProject(route.query.project_id)
      // 小程序未带 project_id（或项目已被停用）时在跳落地页前按项目列表解析并写回本地，
      // 避免进入业务页后申购写操作因 localStorage 缺少 current_project_id 报 PROJECT_REQUIRED。
      await project.ensureLoaded()
      loading.value = false
      await router.replace(targetPath(route.query.path, '/'))
    } catch (error) {
      failed.value =
        error instanceof Error ? error.message : '登录交接码无效或已过期，请回到小程序重新进入'
      loading.value = false
    }
    return
  }

  failed.value = '缺少登录交接码，请从小程序重新进入'
  loading.value = false
})

function goLogin() {
  void router.replace({ name: 'login' })
}
</script>

<template>
  <div class="web-open-page">
    <div class="web-open-card">
      <n-spin :show="loading">
        <div v-if="failed" class="web-open-failed">
          <n-result status="error" title="无法进入网页版" :description="failed">
            <template #footer>
              <n-button type="primary" @click="goLogin">用账号密码登录</n-button>
            </template>
          </n-result>
        </div>
        <div v-else class="web-open-loading">
          <p>正在用小程序身份登录…</p>
        </div>
      </n-spin>
    </div>
  </div>
</template>

<style scoped>
.web-open-page {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 100vh;
  padding: 24px;
  background: var(--color-surface-muted);
}

.web-open-card {
  width: min(420px, 100%);
  padding: 28px 24px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-surface);
}

.web-open-loading {
  color: var(--color-text-muted);
  font-size: var(--list-body-size);
  text-align: center;
}
</style>
