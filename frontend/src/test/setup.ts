import { beforeEach, vi } from 'vitest'

beforeEach(() => {
  localStorage.clear()
  window.history.replaceState(null, '', '/')
  Object.defineProperty(navigator, 'clipboard', {
    value: {
      writeText: vi.fn().mockResolvedValue(undefined),
    },
    configurable: true,
  })
})
