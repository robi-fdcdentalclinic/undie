import { reactive } from 'vue'
import { apiGet, apiPost, getStoredToken, setStoredToken } from '../api/client'
import type { User } from '../types'

export interface PublicOAuthProvider {
  name: string
  displayName: string
  providerType: string
}

interface AuthState {
  user: User | null
  checked: boolean
  loginModalOpen: boolean
  defaultPasswordWarning: boolean
  oauthProviders: PublicOAuthProvider[]
}

export const authState = reactive<AuthState>({
  user: null,
  checked: false,
  loginModalOpen: false,
  defaultPasswordWarning: false,
  oauthProviders: [],
})

export async function initAuth() {
  if (window.location.hash.startsWith('#oauth_token=')) {
    const rawTok = decodeURIComponent(window.location.hash.slice('#oauth_token='.length))
    if (rawTok) {
      setStoredToken(rawTok)
      history.replaceState(null, '', window.location.pathname + window.location.search)
    }
  }

  apiGet<{ providers: PublicOAuthProvider[] }>('/api/authentication/oauth/providers')
    .then((res) => {
      authState.oauthProviders = res.providers || []
    })
    .catch(() => {})

  const tok = getStoredToken()
  if (!tok) {
    authState.user = null
    authState.checked = true
    return
  }
  try {
    const res = await apiGet<{ valid: boolean; user: User; defaultPasswordWarning?: boolean }>('/api/authentication/validate')
    authState.user = res.valid ? res.user : null
    authState.defaultPasswordWarning = Boolean(res.defaultPasswordWarning)
  } catch {
    setStoredToken('')
    authState.user = null
    authState.defaultPasswordWarning = false
  } finally {
    authState.checked = true
  }
}

export async function login(loginName: string, password: string): Promise<User> {
  const res = await apiPost<{ token: string; user: User; defaultPasswordWarning?: boolean }>('/api/authentication/login', {
    login: loginName,
    password,
  })
  setStoredToken(res.token)
  authState.user = res.user
  authState.defaultPasswordWarning = Boolean(res.defaultPasswordWarning)
  authState.loginModalOpen = false
  return res.user
}

export function logout() {
  setStoredToken('')
  authState.user = null
  authState.defaultPasswordWarning = false
}
