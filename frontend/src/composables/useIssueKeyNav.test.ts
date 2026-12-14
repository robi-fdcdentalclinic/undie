import { defineComponent, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { useIssueKeyNav } from './useIssueKeyNav'

describe('useIssueKeyNav', () => {
  function mountNav() {
    const TestHost = defineComponent({
      template: '<div><input data-testid="search" /><span data-testid="sel">{{ selected?.id }}</span></div>',
      setup() {
        const items = ref([{ id: 'i1' }, { id: 'i2' }, { id: 'i3' }])
        const selected = ref<{ id: string } | null>(items.value[0])
        useIssueKeyNav(items, selected, (item) => {
          selected.value = item
        })
        return { selected }
      },
    })
    return mount(TestHost, { attachTo: document.body })
  }

  it('moves selection with j/k and ArrowDown/ArrowUp keys', async () => {
    const wrapper = mountNav()
    expect(wrapper.get('[data-testid="sel"]').text()).toBe('i1')

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="sel"]').text()).toBe('i2')

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="sel"]').text()).toBe('i3')

    // Clamps at last item
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="sel"]').text()).toBe('i3')

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="sel"]').text()).toBe('i2')

    wrapper.unmount()
  })

  it('ignores keystrokes inside input elements', async () => {
    const wrapper = mountNav()
    const input = wrapper.get('[data-testid="search"]').element as HTMLInputElement
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true }))
    await wrapper.vm.$nextTick()

    expect(wrapper.get('[data-testid="sel"]').text()).toBe('i1')
    wrapper.unmount()
  })
})
