import { beforeEach, describe, expect, it, vi } from 'vitest'
import { getStoredToken, setStoredToken } from '../api/client'
import { authState, initAuth, login, logout } from './auth'
import type { User } from '../types'

const adminUser: User = {
  id: 'u-1',
  login: 'admin',
  name: 'Administrator',
  email: 'admin@localhost',
  role: 'admin',
  active: true,
  createdAt: '2026-12-14T00:00:00Z',
}

describe('auth store', () => {
  beforeEach(() => {
    authState.user = null
    authState.checked = false
    authState.loginModalOpen = false
    authState.oauthProviders = []
  })

  it('extracts #oauth_token from URL hash and validates current user', async () => {
    window.history.replaceState(null, '', '/projects#oauth_token=oauth_tok_1')
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input)
      if (url.includes('/oauth/providers')) {
        return new Response(
          JSON.stringify({ providers: [{ name: 'corp', displayName: 'Corp SSO', providerType: 'oidc' }] }),
          { status: 200 },
        )
      }
      if (url.includes('/authentication/validate')) {
        return new Response(JSON.stringify({ valid: true, user: adminUser }), { status: 200 })
      }
      return new Response('{}', { status: 404 })
    })

    await initAuth()
    expect(getStoredToken()).toBe('oauth_tok_1')
    expect(window.location.hash).toBe('')
    expect(authState.checked).toBe(true)
    expect(authState.user?.login).toBe('admin')
  })

  it('clears invalid stored token and allows login/logout transitions', async () => {
    setStoredToken('expired_tok')
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input)
      if (url.includes('/oauth/providers')) {
        return new Response(JSON.stringify({ providers: [] }), { status: 200 })
      }
      if (url.includes('/authentication/validate')) {
        return new Response(JSON.stringify({ error: 'invalid token' }), { status: 401 })
      }
      if (url.includes('/authentication/login')) {
        return new Response(JSON.stringify({ token: 'fresh_tok', user: adminUser, defaultPasswordWarning: true }), { status: 200 })
      }
      return new Response('{}', { status: 404 })
    })

    await initAuth()
    expect(getStoredToken()).toBe('')
    expect(authState.user).toBeNull()

    authState.loginModalOpen = true
    await login('admin', 'secret')
    expect(getStoredToken()).toBe('fresh_tok')
    expect(authState.user?.login).toBe('admin')
    expect(authState.defaultPasswordWarning).toBe(true)
    expect(authState.loginModalOpen).toBe(false)

    logout()
    expect(getStoredToken()).toBe('')
    expect(authState.user).toBeNull()
    expect(authState.defaultPasswordWarning).toBe(false)
  })
})
