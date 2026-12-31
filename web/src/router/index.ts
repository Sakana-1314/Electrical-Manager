import { createRouter, createWebHistory } from 'vue-router'
import type { Permission } from '@/types/navigation'
import { useAuthStore } from '@/stores/auth'
import { useProjectStore } from '@/stores/project'
import { resolveLandingRouteName } from '@/utils/navigation'
import { hasHandoffIntent } from '@/utils/userscriptHandoff'

declare module 'vue-router' {
  interface RouteMeta {
    /** 浏览器标题与页面标题使用的页面名（详情页同样用这个短名） */
    title?: string
    /**
     * 上一级标题：只用于浏览器标题的「上级 / 当前」展示（如「申购管理 / 申购记录 - 电气无忧」）。
     * 二级条目用所属菜单分组名（二级库 / 申购管理 / 系统管理），详情页与操作页用所属列表页标题；
     * 顶级条目（工作台、备忘录、二级库、华星总库存）不设本字段，浏览器标题只展示当前页名。
     */
    parent?: string
    permission?: Permission
    public?: boolean
    keepAlive?: boolean
    /** 不进顶部标签页（登录、分享等公共页；表单页由 keepAlive: false 之外的方式排除） */
    noTab?: boolean
    /** 侧栏高亮的菜单路由名（详情页等不在菜单里的子页面指向所属菜单项） */
    menuKey?: string
  }
}

/**
 * 落地页：当前权限下可见的第一个主 tab。
 * 没有模块读权限的用户落到工作台（工作台不设门禁）；权限只影响渲染，不做路由拦截。
 */
function landingRoute() {
  const auth = useAuthStore()
  return {
    name: resolveLandingRouteName((permission) => auth.can(permission)),
  }
}

/** 管理端「智能体能力」旧入口（?tab=）统一落到对应的独立页面。 */
export function agentCapabilityRouteName(tab: unknown): string {
  if (tab === 'resources') return 'agent-resources'
  if (tab === 'prompts') return 'agent-prompts'
  if (tab === 'agents') return 'agent-agents'
  return 'agent-tools'
}

const router = createRouter({
  // import.meta.env.BASE_URL 即 vite 的 base（默认 '/'，子路径部署时为该前缀），
  // 路由随之生成正确前缀，代码里无需硬编码部署路径。
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true, title: '登录' },
    },
    {
      // 小程序「进入网页版」：接收小程序直传的登录令牌，公开路由（不参与登录态与权限拦截）。
      path: '/web-open',
      name: 'web-open',
      component: () => import('@/views/WebOpenView.vue'),
      meta: { public: true, title: '正在进入' },
    },
    {
      path: '/',
      component: () => import('@/layouts/AppLayout.vue'),
      redirect: () => landingRoute(),
      children: [
        {
          path: 'dashboard',
          name: 'dashboard',
          component: () => import('@/views/dashboard/DashboardView.vue'),
          meta: { title: '工作台' },
        },
        {
          path: 'memos',
          name: 'memos',
          component: () => import('@/views/MemosView.vue'),
          meta: { title: '备忘录' },
        },
        {
          path: 'agents',
          name: 'agents',
          component: () => import('@/views/agent/AgentsView.vue'),
          meta: { title: '智能体', permission: 'ai:use', keepAlive: true },
        },
        {
          path: 'warehouse/materials',
          name: 'stock-materials',
          component: () => import('@/views/warehouse/StockMaterialsView.vue'),
          meta: { title: '物资档案', parent: '二级库 Pro', permission: 'warehouse:read' },
        },
        {
          path: 'warehouse/inbound',
          name: 'inbound',
          component: () => import('@/views/warehouse/OperationEditorView.vue'),
          props: { operationType: 'INBOUND' },
          // 单据页有离开确认：不进标签页，避免切标签触发「放弃未提交的单据」弹窗
          meta: { title: '入库', parent: '二级库 Pro', permission: 'warehouse:write', noTab: true },
        },
        {
          path: 'warehouse/outbound',
          name: 'outbound',
          component: () => import('@/views/warehouse/OperationEditorView.vue'),
          props: { operationType: 'OUTBOUND' },
          meta: { title: '出库', parent: '二级库 Pro', permission: 'warehouse:write', noTab: true },
        },
        {
          path: 'warehouse/stock',
          name: 'stock',
          component: () => import('@/views/warehouse/StockView.vue'),
          meta: { title: '库存查询', parent: '二级库 Pro', permission: 'warehouse:read' },
        },
        {
          path: 'warehouse/hua-xing-stock',
          name: 'hua-xing-stock',
          component: () => import('@/views/warehouse/HuaXingStockView.vue'),
          meta: { title: '华星总库存' },
        },
        {
          // 二级库 Lite（lite_inventory）：独立权限位，Excel 导入 + 只读查询
          path: 'warehouse/lite',
          name: 'warehouse-lite',
          component: () => import('@/views/warehouse/SecondaryWarehouseLiteView.vue'),
          meta: { title: '二级库 Lite', permission: 'lite:read' },
        },
        {
          path: 'warehouse/operations',
          name: 'operations',
          component: () => import('@/views/warehouse/OperationsView.vue'),
          meta: { title: '操作记录', parent: '二级库 Pro', permission: 'warehouse:read' },
        },
        {
          path: 'procurement/materials',
          name: 'purchase-materials',
          component: () => import('@/views/procurement/PurchaseMaterialsView.vue'),
          meta: { title: '申购计划', parent: '申购管理', keepAlive: true },
        },
        {
          path: 'procurement/purchase-plan-templates',
          name: 'purchase-plan-templates',
          component: () => import('@/views/procurement/PurchasePlanTemplatesView.vue'),
          meta: { title: '周期性计划', parent: '申购管理', keepAlive: true },
        },
        {
          path: 'procurement/uncoded-materials',
          name: 'uncoded-materials',
          component: () => import('@/views/procurement/UncodedMaterialsView.vue'),
          meta: { title: '未编码物资', parent: '申购管理' },
        },
        {
          path: 'procurement/material-code-library',
          name: 'material-code-library',
          component: () => import('@/views/procurement/MaterialCodeLibraryView.vue'),
          meta: { title: '物料编码库', parent: '申购管理' },
        },
        {
          path: 'procurement/records',
          name: 'purchase-records',
          component: () => import('@/views/procurement/PurchaseRequestsView.vue'),
          meta: { title: '申购记录', parent: '申购管理', keepAlive: true },
        },
        {
          path: 'my-shares',
          name: 'my-shares',
          component: () => import('@/views/settings/ShareLinksView.vue'),
          props: { mineOnly: true },
          meta: { title: '我的分享', keepAlive: true },
        },
        {
          path: 'hazards',
          name: 'hazard-records',
          component: () => import('@/views/hazard/HazardRecordsView.vue'),
          meta: { title: '隐患管理', parent: '隐患管理', keepAlive: true },
        },
        {
          path: 'hazard-types',
          name: 'hazard-types',
          component: () => import('@/views/hazard/HazardTypesView.vue'),
          meta: { title: '隐患类型', parent: '隐患管理' },
        },
        {
          path: 'hazard-units',
          name: 'hazard-units',
          component: () => import('@/views/hazard/HazardUnitsView.vue'),
          meta: { title: '责任单位', parent: '隐患管理' },
        },
        {
          path: 'ledger/browse',
          name: 'ledger-browse',
          component: () => import('@/views/ledger/LedgerBrowseView.vue'),
          meta: { title: '台账浏览', parent: '台账管理', keepAlive: true },
        },
        {
          path: 'ledger/browse/:itemId',
          name: 'ledger-item-detail',
          component: () => import('@/views/ledger/LedgerItemDetail.vue'),
          meta: { title: '台账详情', parent: '台账浏览', menuKey: 'ledger-browse' },
        },
        {
          path: 'ledger/table',
          name: 'ledger-table',
          component: () => import('@/views/ledger/LedgerItemsView.vue'),
          meta: { title: '台账表', parent: '台账管理', keepAlive: true },
        },
        {
          // 旧台账总览入口保留兼容，统一回到台账表并保留筛选 / 分页参数。
          path: 'ledger/items',
          redirect: (to) => ({ name: 'ledger-table', query: to.query }),
        },
        {
          path: 'ledger/tags',
          name: 'ledger-tags',
          component: () => import('@/views/ledger/LedgerTagsView.vue'),
          meta: { title: '标签管理', parent: '台账管理' },
        },
        {
          path: 'work/tasks',
          name: 'work-tasks',
          component: () => import('@/views/work/WorkTasksView.vue'),
          meta: { title: '工作管理', keepAlive: true },
        },
        {
          // 检修作业：报修 / 接单 / 统计三个页面（侧栏一组三个顶部标签，与隐患管理一致）。
          path: 'repairs',
          name: 'repair-report',
          component: () => import('@/views/repair/RepairReportView.vue'),
          meta: { title: '报修', parent: '检修作业', permission: 'repair:read', keepAlive: true },
        },
        {
          path: 'repairs/accept',
          name: 'repair-accept',
          component: () => import('@/views/repair/RepairAcceptView.vue'),
          meta: { title: '接单', parent: '检修作业', permission: 'repair:read_all' },
        },
        {
          path: 'repairs/stats',
          name: 'repair-stats',
          component: () => import('@/views/repair/RepairStatsView.vue'),
          meta: { title: '统计', parent: '检修作业', permission: 'repair:read_all' },
        },
      ],
    },
    {
      // 管理端独立外壳：用户 / 三方账号 / 项目 / 高级设置 / 附件 / 分享链接 / 关于。
      // 业务侧栏不再出现「系统管理」，管理端只在 /admin 下提供。
      path: '/admin',
      component: () => import('@/layouts/AppLayout.vue'),
      props: { admin: true },
      redirect: { name: 'users' },
      meta: { permission: 'system:admin', title: '管理控制台' },
      children: [
        {
          path: '/admin/users',
          name: 'users',
          component: () => import('@/views/settings/UsersView.vue'),
          meta: { title: '用户管理', parent: '管理控制台' },
        },
        {
          path: '/admin/organizations',
          name: 'organizations',
          component: () => import('@/views/settings/OrganizationsView.vue'),
          meta: { title: '组织架构', parent: '管理控制台' },
        },
        {
          path: '/admin/third-party-accounts',
          name: 'third-party-accounts',
          component: () => import('@/views/settings/ThirdPartyAccountsView.vue'),
          meta: { title: '三方账号', parent: '管理控制台' },
        },
        {
          path: '/admin/push-channels',
          name: 'push-channels',
          component: () => import('@/views/settings/PushChannelsView.vue'),
          meta: { title: '自定义推送', parent: '管理控制台' },
        },
        {
          path: '/admin/projects',
          name: 'projects',
          component: () => import('@/views/settings/ProjectsView.vue'),
          meta: { title: '项目管理', parent: '管理控制台' },
        },
        {
          path: '/admin/agent-capabilities',
          redirect: (to) => ({ name: agentCapabilityRouteName(to.query.tab) }),
        },
        {
          path: '/admin/agent-tools',
          name: 'agent-tools',
          component: () => import('@/views/agent/AgentToolsView.vue'),
          meta: { title: '智能体工具', parent: '管理控制台' },
        },
        {
          path: '/admin/agent-resources',
          name: 'agent-resources',
          component: () => import('@/views/agent/AgentResourcesView.vue'),
          meta: { title: '智能体资源', parent: '管理控制台' },
        },
        {
          path: '/admin/agent-prompts',
          name: 'agent-prompts',
          component: () => import('@/views/agent/AgentPromptsView.vue'),
          meta: { title: '提示词模板', parent: '管理控制台' },
        },
        {
          path: '/admin/agent-agents',
          name: 'agent-agents',
          component: () => import('@/views/agent/AgentProfilesView.vue'),
          meta: { title: '智能体配置', parent: '管理控制台' },
        },
        {
          path: '/admin/advanced',
          name: 'advanced-settings',
          component: () => import('@/views/settings/AdvancedSettingsView.vue'),
          meta: { title: '高级设置', parent: '管理控制台' },
        },
        {
          path: '/admin/attachments',
          name: 'attachments',
          component: () => import('@/views/settings/AttachmentsView.vue'),
          meta: { title: '附件管理', parent: '管理控制台' },
        },
        {
          path: '/admin/share-links',
          name: 'share-links',
          component: () => import('@/views/settings/ShareLinksView.vue'),
          meta: { title: '分享链接', parent: '管理控制台' },
        },
        {
          path: '/admin/about',
          name: 'about',
          component: () => import('@/views/settings/AboutView.vue'),
          meta: { title: '关于', parent: '管理控制台' },
        },
      ],
    },
    {
      // 智能体能力管理已迁入管理端并拆分为独立页面，保留旧入口地址按原 tab 跳转。
      path: '/agent-capabilities',
      redirect: (to) => ({ name: agentCapabilityRouteName(to.query.tab) }),
    },
    {
      path: '/agent-tools',
      redirect: { name: 'agent-tools' },
    },
    {
      path: '/share/:token',
      name: 'share',
      component: () => import('@/views/public/ShareView.vue'),
      meta: { public: true, title: '分享预览' },
    },
    {
      path: '/:pathMatch(.*)*',
      component: () => import('@/views/NotFoundView.vue'),
      meta: { public: true, title: '页面不存在' },
    },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  // 浏览器标题带上级路径（如「申购管理 / 申购记录 - 电气无忧」），与页面标题同一套元信息
  const pageTitle = to.meta.parent
    ? `${to.meta.parent} / ${to.meta.title || '系统'}`
    : to.meta.title
  document.title = `${pageTitle || '系统'} - 电气无忧`
  if (!to.meta.public && !auth.isAuthenticated)
    return { name: 'login', query: { redirect: to.fullPath } }
  // 油猴脚本的授权弹窗必须停在登录页（登录页会直接进授权面板）；浏览器已登录时不能按
  // 「已登录就没必要看登录页」跳走，否则脚本等不到回传。
  if (to.name === 'login' && auth.isAuthenticated && !hasHandoffIntent(to.query))
    return landingRoute()
  // 申购请求都要带 ?project_id=：进入受保护页面前先确保当前项目已解析出来
  // （拉取失败保持未加载，不拦导航，本次由后端按 PROJECT_REQUIRED / PROJECT_NOT_FOUND 提示）。
  // 管理端不依赖申购项目，跳过项目加载。
  if (!to.meta.public && !to.path.startsWith('/admin')) await useProjectStore().ensureLoaded()
  const required = to.matched.map((record) => record.meta.permission).find(Boolean)
  if (required && !auth.can(required)) return landingRoute()
})

export default router
