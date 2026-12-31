import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { NButton, NResult, NSpin } from 'naive-ui'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { Project, User } from '@/api/generated'

vi.mock('@/api/auth', () => ({
  authApi: {
    exchangeHandoffCode: vi.fn(),
  },
}))

vi.mock('@/api/projects', () => ({
  projectApi: {
    list: vi.fn(),
  },
}))

import { authApi } from '@/api/auth'
import { projectApi } from '@/api/projects'
import { MINI_PROGRAM_WEBVIEW_STORAGE_KEY } from '@/utils/miniProgramWebview'
import WebOpenView from './WebOpenView.vue'

const api = vi.mocked(authApi)
const projectsApi = vi.mocked(projectApi)

const savedUser = {
  id: 7,
  username: 'tester',
  display_name: '测试员',
  permissions: ['purchase:read'],
} as unknown as User

const projects = [
  { id: 1, name: '默认项目', enabled: true, is_default: true },
  { id: 2, name: '二期项目', enabled: true, is_default: false },
] as unknown as Project[]

async function mountView(query: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/web-open',
        name: 'web-open',
        component: WebOpenView,
        meta: { public: true },
      },
      { path: '/dashboard', name: 'dashboard', component: { render: () => null } },
    ],
  })
  await router.push(`/web-open?${query}`)
  await router.isReady()
  const wrapper = mount(WebOpenView, {
    global: {
      plugins: [router],
      components: { NButton, NResult, NSpin },
    },
  })
  await flushPromises()
  return { router, wrapper }
}

beforeEach(() => {
  setActivePinia(createPinia())
  localStorage.clear()
  sessionStorage.clear()
  vi.clearAllMocks()
  projectsApi.list.mockResolvedValue(projects)
  api.exchangeHandoffCode.mockResolvedValue({
    access_token: 'new-access',
    refresh_token: 'new-refresh',
    token_type: 'Bearer',
    user: savedUser,
  } as never)
})

describe('WebOpenView 小程序进入网页版', () => {
  it('未带 project_id 时在跳转前拉取项目列表并写回默认项目', async () => {
    const { router, wrapper } = await mountView('code=handoff-code&path=/dashboard')
    expect(api.exchangeHandoffCode).toHaveBeenCalledWith('handoff-code')
    expect(projectsApi.list).toHaveBeenCalled()
    expect(localStorage.getItem('current_project_id')).toBe('1')
    expect(sessionStorage.getItem(MINI_PROGRAM_WEBVIEW_STORAGE_KEY)).toBe('1')
    expect(router.currentRoute.value.name).toBe('dashboard')
    wrapper.unmount()
  })

  it('带 project_id 时保留小程序传入的项目', async () => {
    const { router, wrapper } = await mountView('code=handoff-code&path=/dashboard&project_id=2')
    expect(localStorage.getItem('current_project_id')).toBe('2')
    expect(router.currentRoute.value.name).toBe('dashboard')
    wrapper.unmount()
  })

  it('没有交接码时不标记为小程序 web-view', async () => {
    const { wrapper } = await mountView('')
    expect(api.exchangeHandoffCode).not.toHaveBeenCalled()
    expect(sessionStorage.getItem(MINI_PROGRAM_WEBVIEW_STORAGE_KEY)).toBeNull()
    wrapper.unmount()
  })
})
