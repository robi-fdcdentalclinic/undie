import { createMemoryHistory, createRouter } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import ProjectsView from './ProjectsView.vue'

describe('ProjectsView', () => {
  it('shows guided onboarding options when no projects exist', async () => {
    const testRouter = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/projects', component: ProjectsView },
        { path: '/projects/new', component: { template: '<div />' } },
      ],
    })
    await testRouter.push('/projects')
    await testRouter.isReady()

    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ projects: [] }), { status: 200 }),
    )

    const wrapper = mount(ProjectsView, {
      global: { plugins: [testRouter] },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('Connect your first repository')
    expect(wrapper.text()).toContain('GitHub Actions')
    expect(wrapper.text()).toContain('Get Workflow YAML')
  })
})
