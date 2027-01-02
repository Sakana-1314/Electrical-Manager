<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch, type Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import { NIcon, useMessage, type FormInst, type FormRules } from 'naive-ui'
import { CubeOutline, GitNetworkOutline, ShieldCheckmarkOutline } from '@vicons/ionicons5'
import { useAuthStore } from '@/stores/auth'
import { authApi } from '@/api/auth'
import { resolveLandingRouteName } from '@/utils/navigation'
import { LOGO_URL } from '@/constants/branding'
import LoginTerminal, { type TerminalScene } from '@/components/LoginTerminal.vue'
import TurnstileField from '@/components/TurnstileField.vue'
import { loadTurnstile, turnstileEnabled } from '@/utils/turnstile'
import {
  hasHandoffIntent,
  sessionHandoffRequest,
  type SessionHandoffRequest,
} from '@/utils/userscriptHandoff'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const message = useMessage()
const formRef = ref<FormInst | null>(null)
const loading = ref(false)
const model = reactive({ username: '', password: '' })
/** 账号密码表单里的 Turnstile 组件（只有密码页签会挂载，用函数 ref 同时覆盖两个模板分支）。 */
const turnstileFieldRef = ref<InstanceType<typeof TurnstileField> | null>(null)
/** Turnstile 配置开启后，未拿到有效令牌前不允许提交登录。 */
const turnstileReady = ref(false)
const turnstileRequired = computed(() => turnstileEnabled())
const loginDisabled = computed(
  () => loading.value || (turnstileRequired.value && !turnstileReady.value),
)
const loginLabel = computed(() =>
  turnstileRequired.value && !turnstileReady.value ? '请先完成人机验证' : '登录',
)

function onTurnstileTokenChange(ready: boolean) {
  turnstileReady.value = ready
}

/**
 * 油猴脚本的交接模式：`?userscript=1&origin=…&session=…`，且来源在白名单里。
 * 有值时登录成功不跳转，改为等待用户点「授权」。
 */
const sessionHandoff = ref<SessionHandoffRequest | null>(sessionHandoffRequest(route.query))
const handoff = computed(() => hasHandoffIntent(route.query))
const handoffDelivered = ref(false)
const handoffFailed = ref('')
const pendingSession = ref<{ accessToken: string } | null>(null)

/**
 * 交接模式下浏览器已有登录态（弹窗与本系统同源，共用 localStorage）：直接进授权面板，
 * 不必再登一次。判据是本地令牌而不是 `isAuthenticated`：本地只有令牌时先按 /auth/me
 * 刷新用户信息再进授权面板。
 */
if (handoff.value && auth.token) {
  if (auth.user) {
    pendingSession.value = { accessToken: auth.token }
  } else {
    auth
      .refresh()
      .then(() => {
        pendingSession.value = { accessToken: auth.token ?? '' }
      })
      .catch(() => {
        // 缓存的令牌已失效：清掉半截会话，正常走表单 / 扫码登录。
        auth.logout()
      })
  }
}

/** 交接模式下登录成功：记住令牌并停在授权面板（不跳转，否则弹窗会离开授权页）。 */
async function finishLogin(accessToken: string) {
  if (!handoff.value) {
    await afterLogin()
    return
  }
  pendingSession.value = { accessToken }
}
const rules: FormRules = {
  username: { required: true, message: '请输入用户名', trigger: 'blur' },
  password: { required: true, message: '请输入密码', trigger: 'blur' },
}

const points: Array<{ icon: Component; title: string; desc: string }> = [
  {
    icon: CubeOutline,
    title: '清晰',
    desc: '库存、申购、台账与隐患集中呈现，数字自己说话。',
  },
  {
    icon: GitNetworkOutline,
    title: '有序',
    desc: '申购按项目隔离，计划、编码与到货环环相扣。',
  },
  {
    icon: ShieldCheckmarkOutline,
    title: '守护',
    desc: '权限按岗收好，扫码即办，现场也能从容响应。',
  },
]

const terminalScenes: TerminalScene[] = [
  { ask: '交流接触器还剩多少库存？', answer: '二级库当前 18 个，高于安全库存 8 个。' },
  { ask: '帮我查下这周的申购计划。', answer: '本周有 4 条待处理计划，其中 2 条待补物料编码。' },
  { ask: '三号皮带机的隐患整改了吗？', answer: '已整改并验收，现场照片与记录都已归档。' },
  { ask: '汇总本月二级库出入库。', answer: '已按物资与班组汇总，共 86 笔流水。' },
]

type QrStatus = 'idle' | 'loading' | 'ready' | 'expired' | 'error'
type QrSchemeStatus = 'idle' | 'loading' | 'ready' | 'error'
const activeTab = ref<'password' | 'qr'>('qr')
const qrStatus = ref<QrStatus>('idle')
const qrImageUrl = ref('')
const qrImageFailed = ref(false)
const qrSessionId = ref('')
const qrSchemeUrl = ref('')
const qrSchemeStatus = ref<QrSchemeStatus>('idle')
const narrowScreen = useMediaQuery('(max-width: 768px)')
const mobileUserAgent =
  typeof navigator !== 'undefined' &&
  /Android|iPhone|iPad|iPod|Mobile|HarmonyOS/i.test(navigator.userAgent || '')
/** 手机端扫码不方便，改为一键通过 URL Scheme 拉起小程序授权页。 */
const isMobile = computed(() => mobileUserAgent || narrowScreen.value)
const qrTabLabel = computed(() => (isMobile.value ? '小程序授权' : '小程序扫码'))
// 切出 / 切回密码页签时组件会卸载重建，按钮立即回到禁用态，等新挑战完成后再放开。
watch(activeTab, (tab) => {
  if (tab !== 'password') turnstileReady.value = false
})

/**
 * 扫码 / 小程序授权面板统一视图：所有状态只用 title + description + 一个主操作，
 * 不再按加载 / 过期 / 会话失败 / 链接失败各写一套分散文案。
 */
type QrViewStatus = 'loading' | 'ready' | 'expired' | 'error'
interface QrViewState {
  status: QrViewStatus
  title: string
  description: string
  actionLabel: string
  retryTarget: 'session' | 'scheme'
}
const qrView = computed<QrViewState>(() => {
  const mobile = isMobile.value
  const title = mobile ? '小程序授权登录' : '小程序扫码登录'
  const schemePending =
    mobile &&
    qrStatus.value === 'ready' &&
    (qrSchemeStatus.value === 'loading' || qrSchemeStatus.value === 'idle')
  if (qrStatus.value === 'loading' || qrStatus.value === 'idle' || schemePending) {
    return {
      status: 'loading',
      title,
      description: mobile ? '正在准备小程序授权链接…' : '正在生成小程序码…',
      actionLabel: '',
      retryTarget: 'session',
    }
  }
  if (qrStatus.value === 'expired') {
    return {
      status: 'expired',
      title: mobile ? '授权请求已过期' : '二维码已过期',
      description: mobile ? '请重新获取授权链接后再登录。' : '请刷新小程序码后重新扫码。',
      actionLabel: mobile ? '重新获取' : '刷新二维码',
      retryTarget: 'session',
    }
  }
  const schemeFailed = mobile && qrSchemeStatus.value === 'error'
  const imageFailed = !mobile && qrImageFailed.value
  if (qrStatus.value === 'error' || schemeFailed || imageFailed) {
    return {
      status: 'error',
      title: mobile ? '小程序授权暂时不可用' : '小程序码暂时不可用',
      description: '请稍后重试，或使用账号密码登录。',
      actionLabel: mobile ? '重试' : '重新生成',
      retryTarget: schemeFailed && !imageFailed ? 'scheme' : 'session',
    }
  }
  return {
    status: 'ready',
    title,
    description: mobile
      ? '点击下方按钮，在微信小程序中确认登录，授权请求 5 分钟内有效。'
      : '请使用微信扫一扫，在小程序中确认登录，二维码 5 分钟内有效。',
    actionLabel: '',
    retryTarget: 'session',
  }
})

let qrStreamAbort: AbortController | undefined
let qrReconnectTimer: number | undefined
let disposed = false
/** 每次重建 / 停止扫码会话都递增，用来丢弃旧会话迟到的响应与 SSE 事件。 */
let qrGeneration = 0

/** 登录成功后的落地页：有回跳目标就回跳，否则落到当前权限下第一个可见主 tab。 */
async function afterLogin() {
  await router.replace(
    route.query.redirect
      ? String(route.query.redirect)
      : {
          name: resolveLandingRouteName((permission) => auth.can(permission)),
        },
  )
}

async function submit() {
  await formRef.value?.validate()
  loading.value = true
  const turnstile = turnstileFieldRef.value
  try {
    let turnstileToken = ''
    if (turnstile?.enabled) {
      turnstileToken = await turnstile.token()
      if (!turnstileToken) {
        message.warning('请先完成人机验证')
        return
      }
    }
    await auth.login(model, turnstileToken)
    await finishLogin(auth.token ?? '')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '登录失败')
  } finally {
    // Turnstile 令牌单次有效：无论成功失败都换新，避免用户重试时复用已消费的 token。
    turnstile?.reset()
    loading.value = false
  }
}

function stopQrStream() {
  qrGeneration += 1
  qrStreamAbort?.abort()
  qrStreamAbort = undefined
  if (qrReconnectTimer !== undefined) {
    window.clearTimeout(qrReconnectTimer)
    qrReconnectTimer = undefined
  }
  qrSchemeUrl.value = ''
  qrSchemeStatus.value = 'idle'
}

/** 获取当前会话的小程序 URL Scheme（weixin:// 链接，点击直接打开小程序授权页）。 */
async function loadQrScheme(
  sessionId: string = qrSessionId.value,
  generation: number = qrGeneration,
) {
  if (!sessionId) return
  qrSchemeUrl.value = ''
  qrSchemeStatus.value = 'loading'
  try {
    const data = await authApi.qrScheme(sessionId)
    if (disposed || generation !== qrGeneration || qrSessionId.value !== sessionId) return
    qrSchemeUrl.value = data.url_scheme
    qrSchemeStatus.value = data.url_scheme ? 'ready' : 'error'
  } catch {
    if (disposed || generation !== qrGeneration || qrSessionId.value !== sessionId) return
    qrSchemeStatus.value = 'error'
  }
}

/** 创建扫码会话并建立 SSE 长连接；同一时间只保留一个会话。 */
async function startQrLogin() {
  stopQrStream()
  const generation = qrGeneration
  qrSessionId.value = ''
  qrImageUrl.value = ''
  qrImageFailed.value = false
  qrStatus.value = 'loading'
  try {
    const session = await authApi.createQrSession()
    if (disposed || generation !== qrGeneration || activeTab.value !== 'qr') return
    qrSessionId.value = session.session_id
    qrImageUrl.value = authApi.qrCodeUrl(session.session_id)
    qrStatus.value = 'ready'
    void watchQrSession(session.session_id, generation)
    if (isMobile.value) void loadQrScheme(session.session_id, generation)
  } catch {
    if (disposed || generation !== qrGeneration) return
    qrStatus.value = 'error'
  }
}

/** 统一主操作：链接获取失败只重取 Scheme，其余（过期 / 会话失败 / 二维码失败）重建会话。 */
function retryQr() {
  if (qrView.value.retryTarget === 'scheme') {
    void loadQrScheme()
  } else {
    void startQrLogin()
  }
}

/**
 * 通过 SSE 接收扫码结果（服务端带心跳，客户端不再轮询）。
 * confirmed 写入登录态并跳转；expired 提示刷新；长连接意外断开时自动重连（会话状态仍在 Redis）。
 */
async function watchQrSession(sessionId: string, generation: number) {
  const controller = new AbortController()
  qrStreamAbort = controller
  const active = () =>
    !disposed &&
    generation === qrGeneration &&
    qrSessionId.value === sessionId &&
    activeTab.value === 'qr'

  let terminal = false
  const scheduleReconnect = () => {
    if (!active() || terminal || controller.signal.aborted) return
    if (qrReconnectTimer !== undefined) return
    qrReconnectTimer = window.setTimeout(() => {
      qrReconnectTimer = undefined
      if (active() && !terminal) void watchQrSession(sessionId, generation)
    }, 1500)
  }

  try {
    await authApi.streamQrSession(sessionId, {
      signal: controller.signal,
      onEvent: (event) => {
        if (!active()) return
        if (event.type === 'confirmed') {
          terminal = true
          stopQrStream()
          auth.adoptSession({
            access_token: event.access_token,
            refresh_token: event.refresh_token,
            user: event.user,
          })
          void finishLogin(event.access_token)
        } else if (event.type === 'expired') {
          terminal = true
          stopQrStream()
          qrStatus.value = 'expired'
        }
      },
    })
  } catch {
    // 连接失败 / 被中止：由下方统一决定是否重连，不在这里改页签状态。
  }
  if (terminal || controller.signal.aborted) return
  scheduleReconnect()
}

watch(activeTab, (tab) => {
  if (tab === 'qr') {
    void startQrLogin()
  } else {
    stopQrStream()
    qrStatus.value = 'idle'
  }
})

// 桌面窄窗切换为移动端布局（或反过来）时补取 / 清理 URL Scheme。
watch(isMobile, (mobile) => {
  if (activeTab.value !== 'qr' || qrStatus.value !== 'ready' || !qrSessionId.value) return
  if (mobile) {
    if (qrSchemeStatus.value === 'idle' || qrSchemeStatus.value === 'error') void loadQrScheme()
  } else {
    qrSchemeUrl.value = ''
    qrSchemeStatus.value = 'idle'
  }
})

// 默认页签就是扫码登录，mount 时 watch 不会触发，这里主动创建一次会话。
void startQrLogin()
// Turnstile 脚本体积不小且要经过边缘节点：进入登录页就提前下载，切到密码页签时少等一次网络往返。
if (turnstileEnabled()) void loadTurnstile().catch(() => undefined)

const authorizing = ref(false)

/**
 * 把登录态交给发起授权的油猴脚本。
 *
 * 通过服务端会话（`/auth/userscript-sessions/{id}/confirm`）登记当前用户，
 * 由脚本轮询取令牌，不依赖窗口关系。
 */
async function authorizeUserscript() {
  if (!handoff.value || !pendingSession.value || !auth.user) return
  authorizing.value = true
  handoffFailed.value = ''
  try {
    if (!sessionHandoff.value) throw new Error('缺少授权会话，请回到脚本重新打开授权窗口')
    await authApi.confirmUserScriptSession(sessionHandoff.value.sessionId)
    handoffDelivered.value = true
  } catch (error) {
    handoffFailed.value =
      error instanceof Error ? error.message : '授权失败，请回到脚本重新打开授权窗口'
  } finally {
    authorizing.value = false
  }
}

/** 授权后关闭弹窗（脚本轮询到确认结果后也会关窗，两处都做以防浏览器限制）。 */
function closeHandoffWindow() {
  window.close()
}

onBeforeUnmount(() => {
  disposed = true
  stopQrStream()
})
</script>

<template>
  <main class="auth">
    <!-- 左侧品牌区：网格 / 极光光晕 / 终端卡片的纯 CSS 科技风，窄屏隐藏并由右侧移动端品牌头替代 -->
    <aside class="brand" aria-label="电气无忧">
      <div class="brand__grid" aria-hidden="true"></div>
      <div class="brand__aurora brand__aurora--a" aria-hidden="true"></div>
      <div class="brand__aurora brand__aurora--b" aria-hidden="true"></div>

      <div class="brand__inner">
        <div class="brand__top">
          <img class="brand__logo" :src="LOGO_URL" alt="系统 Logo" />
          <div class="brand__name">
            <strong>电气无忧</strong>
            <span>ELECTRICAL WORKSHOP</span>
          </div>
        </div>

        <div class="brand__copy">
          <p class="brand__eyebrow">ELECTRICAL · SMART WORKSHOP</p>
          <h1>备件有数，<br /><em>台账有据。</em></h1>
          <p class="brand__lead">
            二级库、申购、台账、隐患与智能体在同一处协同，让检修与备件管理的每一步都清晰可循。
          </p>

          <ul class="brand__points">
            <li v-for="point in points" :key="point.title">
              <span class="brand__point-icon">
                <n-icon :size="18"><component :is="point.icon" /></n-icon>
              </span>
              <div>
                <strong>{{ point.title }}</strong>
                <p>{{ point.desc }}</p>
              </div>
            </li>
          </ul>
        </div>

        <LoginTerminal :scenes="terminalScenes" />

        <p class="brand__foot">© 2026 电气无忧 · 检修维护部电气自动化车间</p>
      </div>
    </aside>

    <section class="panel">
      <div class="panel__inner">
        <div class="mobile-brand">
          <img class="mobile-brand__logo" :src="LOGO_URL" alt="系统 Logo" />
          <div>
            <strong>电气无忧</strong>
            <span>ELECTRICAL WORKSHOP</span>
          </div>
        </div>

        <n-card class="login-card" :bordered="false">
          <div class="card__head">
            <span class="card__badge">ELECTRICAL</span>
            <h2 v-if="handoff">{{ handoffDelivered ? '已授权' : '授权登录' }}</h2>
            <h2 v-else>欢迎登录</h2>
          </div>
          <!-- 油猴脚本的授权模式：登录后停在本页，等用户点一次授权把登录态交回脚本窗口。 -->
          <template v-if="handoff">
            <p class="handoff-hint">
              油猴脚本正在请求使用你的登录态来同步采购数据。登录成功后点「授权」即可，登录态只交给这次授权会话。
            </p>
            <div v-if="handoffDelivered" class="handoff-result">
              <n-alert type="success" :show-icon="true">已授权，可以关闭本窗口。</n-alert>
              <n-button block size="large" type="primary" @click="closeHandoffWindow"
                >关闭窗口</n-button
              >
            </div>
            <div v-else-if="pendingSession" class="handoff-result">
              <n-alert v-if="handoffFailed" type="error" :show-icon="true">{{
                handoffFailed
              }}</n-alert>
              <n-button
                block
                size="large"
                type="primary"
                :loading="authorizing"
                @click="authorizeUserscript"
              >
                授权脚本使用我的登录态
              </n-button>
            </div>
            <template v-else>
              <n-tabs v-model:value="activeTab" type="segment" animated>
                <n-tab-pane name="qr" :tab="qrTabLabel">
                  <div class="qr-login">
                    <div class="qr-state">
                      <n-spin v-if="qrView.status === 'loading'" size="small" />
                      <p class="qr-state__title">{{ qrView.title }}</p>
                      <p class="qr-state__desc">{{ qrView.description }}</p>
                      <template v-if="qrView.status === 'ready'">
                        <img
                          v-if="!isMobile"
                          class="qr-image"
                          :src="qrImageUrl"
                          alt="小程序扫码登录二维码"
                          @error="qrImageFailed = true"
                        />
                        <n-button
                          v-else
                          tag="a"
                          class="qr-scheme-button"
                          type="primary"
                          block
                          size="large"
                          :href="qrSchemeUrl"
                          >打开小程序授权登录</n-button
                        >
                      </template>
                      <n-button
                        v-else-if="qrView.status === 'expired'"
                        size="small"
                        type="primary"
                        secondary
                        @click="retryQr"
                        >{{ qrView.actionLabel }}</n-button
                      >
                      <n-button
                        v-else-if="qrView.status === 'error'"
                        size="small"
                        @click="retryQr"
                        >{{ qrView.actionLabel }}</n-button
                      >
                    </div>
                  </div>
                </n-tab-pane>
                <n-tab-pane name="password" tab="账号密码">
                  <n-form
                    ref="formRef"
                    :model="model"
                    :rules="rules"
                    size="large"
                    @submit.prevent="submit"
                  >
                    <n-form-item label="用户名" path="username"
                      ><n-input v-model:value="model.username" placeholder="用户名"
                    /></n-form-item>
                    <n-form-item label="密码" path="password"
                      ><n-input
                        v-model:value="model.password"
                        type="password"
                        show-password-on="click"
                        placeholder="密码"
                        @keyup.enter="submit"
                    /></n-form-item>
                    <TurnstileField
                      v-if="activeTab === 'password'"
                      ref="turnstileFieldRef"
                      @token-change="onTurnstileTokenChange"
                    />
                    <n-button
                      type="primary"
                      block
                      size="large"
                      :loading="loading"
                      :disabled="loginDisabled"
                      @click="submit"
                    >
                      {{ loginLabel }}
                    </n-button>
                  </n-form>
                </n-tab-pane>
              </n-tabs>
            </template>
          </template>
          <template v-else>
            <n-tabs v-model:value="activeTab" type="segment" animated>
              <n-tab-pane name="password" tab="账号密码">
                <n-form
                  ref="formRef"
                  :model="model"
                  :rules="rules"
                  size="large"
                  @submit.prevent="submit"
                >
                  <n-form-item label="用户名" path="username"
                    ><n-input v-model:value="model.username" placeholder="用户名"
                  /></n-form-item>
                  <n-form-item label="密码" path="password"
                    ><n-input
                      v-model:value="model.password"
                      type="password"
                      show-password-on="click"
                      placeholder="密码"
                      @keyup.enter="submit"
                  /></n-form-item>
                  <TurnstileField
                    v-if="activeTab === 'password'"
                    ref="turnstileFieldRef"
                    @token-change="onTurnstileTokenChange"
                  />
                  <n-button
                    type="primary"
                    block
                    size="large"
                    :loading="loading"
                    :disabled="loginDisabled"
                    @click="submit"
                  >
                    {{ loginLabel }}
                  </n-button>
                </n-form>
              </n-tab-pane>
              <n-tab-pane name="qr" :tab="qrTabLabel">
                <div class="qr-login">
                  <div class="qr-state">
                    <n-spin v-if="qrView.status === 'loading'" size="small" />
                    <p class="qr-state__title">{{ qrView.title }}</p>
                    <p class="qr-state__desc">{{ qrView.description }}</p>
                    <template v-if="qrView.status === 'ready'">
                      <img
                        v-if="!isMobile"
                        class="qr-image"
                        :src="qrImageUrl"
                        alt="小程序扫码登录二维码"
                        @error="qrImageFailed = true"
                      />
                      <n-button
                        v-else
                        tag="a"
                        class="qr-scheme-button"
                        type="primary"
                        block
                        size="large"
                        :href="qrSchemeUrl"
                        >打开小程序授权登录</n-button
                      >
                    </template>
                    <n-button
                      v-else-if="qrView.status === 'expired'"
                      size="small"
                      type="primary"
                      secondary
                      @click="retryQr"
                      >{{ qrView.actionLabel }}</n-button
                    >
                    <n-button v-else-if="qrView.status === 'error'" size="small" @click="retryQr">{{
                      qrView.actionLabel
                    }}</n-button>
                  </div>
                </div>
              </n-tab-pane>
            </n-tabs>
          </template>
        </n-card>

        <p class="panel__foot">电气无忧 · 检修维护部电气自动化车间</p>
      </div>
    </section>
  </main>
</template>

<style scoped>
.auth {
  display: flex;
  min-height: 100vh;
  min-height: 100dvh;
  background: var(--color-bg);
}

/* ===== 左侧品牌区（固定深色科技风） ===== */
.brand {
  position: relative;
  flex: 1 1 56%;
  max-width: 860px;
  min-height: 100%;
  overflow: hidden;
  background: var(--login-brand-bg);
  color: var(--login-brand-text);
}
.brand__grid {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(var(--login-brand-grid) 1px, transparent 1px),
    linear-gradient(90deg, var(--login-brand-grid) 1px, transparent 1px);
  background-size: 46px 46px;
  mask-image: radial-gradient(ellipse at 40% 30%, #000 20%, transparent 72%);
  pointer-events: none;
}
.brand__aurora {
  position: absolute;
  border-radius: 50%;
  filter: blur(80px);
  pointer-events: none;
}
.brand__aurora--a {
  top: -140px;
  left: -80px;
  width: 480px;
  height: 480px;
  background: var(--login-brand-aurora-a);
  animation: aurora-float 14s ease-in-out infinite alternate;
}
.brand__aurora--b {
  right: -160px;
  bottom: 6%;
  width: 420px;
  height: 420px;
  background: var(--login-brand-aurora-b);
  animation: aurora-float 18s ease-in-out infinite alternate-reverse;
}
.brand__inner {
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  height: 100%;
  min-height: 100dvh;
  padding: 42px 64px 34px;
}
.brand__top {
  display: flex;
  align-items: center;
  gap: 14px;
}
.brand__logo {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  object-fit: contain;
  box-shadow: 0 10px 30px rgb(10 132 255 / 25%);
}
.brand__name {
  display: flex;
  flex-direction: column;
  gap: 2px;
  line-height: 1.35;
}
.brand__name strong {
  font-size: 17px;
  font-weight: 600;
  letter-spacing: 0.03em;
}
.brand__name span {
  color: var(--login-brand-faint);
  font-family: var(--login-brand-mono);
  font-size: 10px;
  letter-spacing: 0.16em;
}
.brand__copy {
  margin-top: 62px;
  max-width: 520px;
  animation: rise 0.7s cubic-bezier(0.22, 1, 0.36, 1) both;
}
.brand__eyebrow {
  margin: 0;
  color: var(--login-brand-accent);
  font-family: var(--login-brand-mono);
  font-size: 12px;
  letter-spacing: 0.22em;
}
.brand__copy h1 {
  margin: 28px 0 22px;
  font-size: clamp(34px, 3.4vw, 46px);
  font-weight: 650;
  line-height: 1.25;
  letter-spacing: -0.01em;
}
.brand__copy h1 em {
  font-style: normal;
  color: var(--login-brand-accent);
}
.brand__lead {
  margin: 0;
  max-width: 440px;
  color: var(--login-brand-muted);
  font-size: 16px;
  line-height: 1.85;
}
.brand__points {
  display: grid;
  gap: 28px;
  margin: 34px 0 0;
  padding: 0;
  list-style: none;
}
.brand__points li {
  display: flex;
  align-items: flex-start;
  gap: 14px;
}
.brand__point-icon {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border: 1px solid var(--login-brand-border);
  border-radius: 10px;
  background: var(--login-brand-surface);
  color: var(--login-brand-accent);
}
.brand__points strong {
  display: block;
  margin-bottom: 3px;
  font-size: 15px;
  font-weight: 600;
}
.brand__points p {
  margin: 0;
  color: var(--login-brand-faint);
  font-size: 13px;
  line-height: 1.65;
}
.brand__foot {
  margin: 22px 0 0;
  color: var(--login-brand-faint);
  font-size: 12px;
  letter-spacing: 0.04em;
}

/* ===== 右侧表单区 ===== */
.panel {
  display: flex;
  flex: 1 1 44%;
  align-items: center;
  justify-content: center;
  padding: 64px;
  background: var(--page-glow), var(--color-bg);
}
.panel__inner {
  width: 100%;
  max-width: 420px;
}
.mobile-brand {
  display: none;
}
.login-card {
  width: 100%;
  border: 1px solid var(--color-border-subtle);
  box-shadow: var(--shadow-card-strong);
  animation: rise 0.6s cubic-bezier(0.22, 1, 0.36, 1) both;
}
.card__head {
  margin-bottom: 22px;
}
.card__badge {
  display: inline-block;
  margin-bottom: 12px;
  padding: 3px 10px;
  border-radius: 999px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-family: var(--login-brand-mono);
  font-size: 11px;
  letter-spacing: 0.14em;
}
h2 {
  margin: 0;
  font-size: 28px;
  font-weight: 650;
}
.panel__foot {
  margin: 18px 0 0;
  color: var(--color-text-muted);
  font-size: 12px;
  text-align: center;
}

.qr-login {
  display: flex;
  min-height: 292px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 8px 0 4px;
}
.qr-image {
  width: 220px;
  height: 220px;
  padding: 6px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 12px;
  /* 小程序码是白底图片，深色模式下也保持白底以保证可扫描 */
  background: var(--color-scan-surface);
}
.qr-state {
  display: flex;
  min-height: 220px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  text-align: center;
}
.qr-state__title {
  margin: 0;
  color: var(--color-text-strong);
  font-size: 16px;
  font-weight: 600;
  line-height: 1.4;
}
.qr-state__desc {
  max-width: 320px;
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
  line-height: 1.6;
}
.qr-scheme-button {
  margin-top: 4px;
  text-decoration: none;
}
.handoff-hint {
  margin: 0 0 16px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--color-surface-muted);
  color: var(--color-text);
  font-size: 13px;
  line-height: 1.6;
}
.handoff-result {
  display: grid;
  gap: 14px;
}

@keyframes rise {
  from {
    opacity: 0;
    transform: translateY(12px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes aurora-float {
  from {
    transform: translate3d(0, 0, 0) scale(1);
  }
  to {
    transform: translate3d(24px, 18px, 0) scale(1.08);
  }
}

@media (prefers-reduced-motion: reduce) {
  .brand__copy,
  .login-card,
  .brand__aurora {
    animation: none;
  }
}

@media (max-width: 980px) {
  .brand {
    display: none;
  }
  .panel {
    padding: 56px 20px 40px;
  }
  .mobile-brand {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-bottom: 22px;
    color: var(--color-text-strong);
  }
  .mobile-brand__logo {
    width: 40px;
    height: 40px;
    border-radius: 12px;
    object-fit: contain;
  }
  .mobile-brand strong {
    display: block;
    font-size: 16px;
  }
  .mobile-brand span {
    color: var(--color-text-muted);
    font-family: var(--login-brand-mono);
    font-size: 10px;
    letter-spacing: 0.14em;
  }
}

@media (max-width: 480px) {
  .panel {
    padding: 36px 16px 32px;
  }
  h2 {
    font-size: 24px;
  }
}
</style>
