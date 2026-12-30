import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AgentPromptsView from './AgentPromptsView.vue'
import AgentProfilesView from './AgentProfilesView.vue'
import AgentResourcesView from './AgentResourcesView.vue'
import AgentToolsView from './AgentToolsView.vue'

vi.mock('./ToolCapabilitiesPanel.vue', () => ({
  default: { template: '<div>tools-panel</div>' },
}))
vi.mock('./ResourceCapabilitiesPanel.vue', () => ({
  default: { template: '<div>resources-panel</div>' },
}))
vi.mock('./PromptTemplatesPanel.vue', () => ({
  default: { template: '<div>prompts-panel</div>' },
}))
vi.mock('./AgentsPanel.vue', () => ({
  default: { template: '<div>agents-panel</div>' },
}))

describe('智能体能力独立页面', () => {
  it.each([
    [AgentToolsView, 'tools-panel'],
    [AgentResourcesView, 'resources-panel'],
    [AgentPromptsView, 'prompts-panel'],
    [AgentProfilesView, 'agents-panel'],
  ])('每个页面只渲染自己的面板', (component, panel) => {
    const wrapper = mount(component)
    expect(wrapper.find('.agent-capabilities-page').exists()).toBe(true)
    expect(wrapper.text()).toContain(panel)
  })
})
