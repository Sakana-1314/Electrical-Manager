import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import AgentCapabilitiesView from './AgentCapabilitiesView.vue'

vi.mock('./ToolCapabilitiesPanel.vue', () => ({ default: { template: '<div>tools-panel</div>' } }))
vi.mock('./ResourceCapabilitiesPanel.vue', () => ({
  default: { template: '<div>resources-panel</div>' },
}))
vi.mock('./PromptTemplatesPanel.vue', () => ({
  default: { template: '<div>prompts-panel</div>' },
}))
vi.mock('./AgentsPanel.vue', () => ({
  default: { template: '<div>agents-panel</div>' },
}))

describe('AgentCapabilitiesView', () => {
  it.each([
    ['/agent-capabilities', 'tools-panel'],
    ['/agent-capabilities?tab=resources', 'resources-panel'],
    ['/agent-capabilities?tab=prompts', 'prompts-panel'],
    ['/agent-capabilities?tab=agents', 'agents-panel'],
  ])('按查询参数 %s 展示对应子标签', async (path, panel) => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        {
          path: '/agent-capabilities',
          name: 'agent-capabilities',
          component: AgentCapabilitiesView,
        },
      ],
    })
    await router.push(path)
    await router.isReady()
    const pinia = createPinia()
    setActivePinia(pinia)
    const wrapper = mount(AgentCapabilitiesView, { global: { plugins: [pinia, router] } })
    await flushPromises()
    expect(wrapper.text()).toContain(panel)
  })
})
