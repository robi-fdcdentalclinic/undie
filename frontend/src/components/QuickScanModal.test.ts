import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { authState } from '../stores/auth'
import QuickScanModal from './QuickScanModal.vue'

describe('QuickScanModal', () => {
  beforeEach(() => {
    authState.user = {
      id: 'u-1',
      login: 'admin',
      name: 'Admin',
      email: 'admin@localhost',
      role: 'admin',
      active: true,
      createdAt: '2026-12-14T00:00:00Z',
    }
    authState.loginModalOpen = false
  })

  function mountModal(defaultProject = 'payments-api') {
    return mount(QuickScanModal, {
      props: { open: true, defaultProject },
      global: {
        stubs: {
          Dialog: {
            props: ['open', 'title', 'description'],
            template: '<div v-if="open"><h2>{{ title }}</h2><slot /></div>',
          },
        },
      },
    })
  }

  it('switches between CLI Scanner and GitHub Actions snippets and copies workflow', async () => {
    const wrapper = mountModal('orders-svc')

    const ghaBtn = wrapper.findAll('button').find((b) => b.text().includes('GitHub Actions'))
    expect(ghaBtn).toBeDefined()
    await ghaBtn!.trigger('click')

    const pre = wrapper.find('pre').text()
    expect(pre).toContain('name: Undie Scan')
    expect(pre).toContain('project: orders-svc')
    expect(pre).toContain('${{ secrets.UNDIE_TOKEN }}')

    const copyBtn = wrapper.findAll('button').find((b) => b.text().includes('Copy Workflow'))
    await copyBtn!.trigger('click')
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith(expect.stringContaining('project: orders-svc'))
  })

  it('generates a token and updates CLI command snippet', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ token: 'sqt_live_12345' }), { status: 200 }),
    )
    const wrapper = mountModal('billing')

    await wrapper.findAll('button').find((b) => b.text().includes('CLI Scanner'))!.trigger('click')
    await wrapper.findAll('button').find((b) => b.text().includes('Generate Token'))!.trigger('click')
    await flushPromises()

    expect(wrapper.find('pre').text()).toContain('-token sqt_live_12345')
    expect(wrapper.find('pre').text()).toContain('-project billing')
  })
})
