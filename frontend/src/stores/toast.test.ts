import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { notify, toastState } from './toast'

describe('toast store', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    toastState.items = []
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('queues notifications and auto-dismisses them after 3.2s', () => {
    notify('Saved rule', 'success')
    expect(toastState.items).toHaveLength(1)
    expect(toastState.items[0]).toMatchObject({ title: 'Saved rule', variant: 'success' })

    vi.advanceTimersByTime(3200)
    expect(toastState.items).toHaveLength(0)
  })
})
