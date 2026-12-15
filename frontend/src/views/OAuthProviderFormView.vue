<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Copy } from 'lucide-vue-next'
import { apiGet, apiPost } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import type { OAuthProvider } from '../types'
import Button from '../components/ui/Button.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'
import Alert from '../components/ui/Alert.vue'

type OAuthFormState = OAuthProvider & { clientSecret: string }

function defaultForm(): OAuthFormState {
  return {
    name: '',
    displayName: '',
    providerType: 'custom_oauth2',
    authUrl: '',
    tokenUrl: '',
    userinfoUrl: '',
    clientId: '',
    clientSecret: '',
    scopes: 'openid profile email',
    loginField: 'preferred_username',
    nameField: 'name',
    emailField: 'email',
    roleField: '',
    adminRoleValue: 'admin',
    groupsField: '',
    usePkce: true,
    enabled: true,
  }
}

const route = useRoute()
const router = useRouter()
const editName = computed(() => String(route.params.name || ''))
const isEditing = computed(() => editName.value.length > 0)
const callbackUrl = computed(() => `${window.location.origin}/api/authentication/oauth/callback`)

const form = ref<OAuthFormState>(defaultForm())
const loading = ref(false)
const saving = ref(false)
const err = ref('')

function applyPreset(preset: 'custom_oauth2' | 'github' | 'gitlab') {
  if (preset === 'github') {
    Object.assign(form.value, {
      ...(isEditing.value ? {} : { name: 'github' }),
      displayName: 'GitHub',
      providerType: 'github',
      authUrl: 'https://github.com/login/oauth/authorize',
      tokenUrl: 'https://github.com/login/oauth/access_token',
      userinfoUrl: 'https://api.github.com/user',
      scopes: 'read:user user:email',
      loginField: 'login',
      nameField: 'name',
      emailField: 'email',
      usePkce: false,
    })
  } else if (preset === 'gitlab') {
    Object.assign(form.value, {
      ...(isEditing.value ? {} : { name: 'gitlab' }),
      displayName: 'GitLab',
      providerType: 'gitlab',
      authUrl: 'https://gitlab.com/oauth/authorize',
      tokenUrl: 'https://gitlab.com/oauth/token',
      userinfoUrl: 'https://gitlab.com/oauth/userinfo',
      scopes: 'openid profile email',
      loginField: 'preferred_username',
      nameField: 'name',
      emailField: 'email',
      usePkce: true,
    })
  } else {
    Object.assign(form.value, {
      ...(isEditing.value ? {} : { name: 'custom-sso' }),
      displayName: 'Company SSO',
      providerType: 'custom_oauth2',
      authUrl: '',
      tokenUrl: '',
      userinfoUrl: '',
      scopes: 'openid profile email',
      loginField: 'preferred_username',
      nameField: 'name',
      emailField: 'email',
      usePkce: true,
    })
  }
}

const samlTestInput = ref('')
const samlTestOutput = ref('')
const samlTesting = ref(false)

async function runSamlTest() {
  if (!samlTestInput.value.trim()) return
  samlTesting.value = true
  samlTestOutput.value = ''
  try {
    const res = await apiPost<{ valid: boolean; payload: string }>('/api/auth/saml/test', {
      samlResponse: samlTestInput.value.trim(),
    })
    samlTestOutput.value = res.payload || 'Valid UTF-8 SAMLResponse'
    notify('SAMLResponse decoded successfully')
  } catch (e: any) {
    samlTestOutput.value = `Error: ${e.message || 'Invalid SAMLResponse'}`
    notify(e.message || 'SAML test failed', 'destructive')
  } finally {
    samlTesting.value = false
  }
}

async function copyCallbackUrl() {
  await navigator.clipboard.writeText(callbackUrl.value)
  notify('Copied redirect URI to clipboard')
}

async function loadExistingProvider() {
  if (!isEditing.value) {
    form.value = defaultForm()
    return
  }
  if (!authState.user) return
  loading.value = true
  err.value = ''
  try {
    const res = await apiGet<{ providers: OAuthProvider[] }>('/api/oauth/list')
    const found = (res.providers || []).find((p) => p.name === editName.value)
    if (!found) {
      err.value = `Provider "${editName.value}" was not found.`
      return
    }
    form.value = { ...found, clientSecret: '' }
  } catch (e: any) {
    err.value = e.message || 'Failed to load provider'
  } finally {
    loading.value = false
  }
}

async function submitForm() {
  err.value = ''
  saving.value = true
  try {
    await apiPost('/api/oauth/save', form.value)
    notify(`Saved OAuth2 provider "${form.value.displayName || form.value.name}"`)
    router.push('/admin/oauth')
  } catch (e: any) {
    err.value = e.message || 'Failed to save provider'
  } finally {
    saving.value = false
  }
}

watch(() => authState.user, () => loadExistingProvider())
watch(editName, () => loadExistingProvider())
onMounted(() => loadExistingProvider())
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div class="space-y-1">
        <Button variant="ghost" size="xs" class="-ml-2 text-muted-foreground" @click="router.push('/admin/oauth')">
          <ArrowLeft class="h-3.5 w-3.5" />
          Back to OAuth2 / SSO
        </Button>
        <h1 class="text-2xl font-bold tracking-tight">
          {{ isEditing ? `Edit Provider: ${form.displayName || editName}` : 'Add OAuth2 / OIDC Provider' }}
        </h1>
        <p class="text-sm text-muted-foreground">
          Configure external Single Sign-On using OAuth2 Authorization Code flow or OpenID Connect.
        </p>
      </div>

      <div v-if="authState.user" class="flex flex-wrap items-center gap-2">
        <span class="text-xs text-muted-foreground">Presets:</span>
        <Button type="button" variant="outline" size="xs" @click="applyPreset('custom_oauth2')">Custom OAuth2</Button>
        <Button type="button" variant="outline" size="xs" @click="applyPreset('github')">GitHub</Button>
        <Button type="button" variant="outline" size="xs" @click="applyPreset('gitlab')">GitLab</Button>
      </div>
    </div>

    <Alert v-if="err" variant="destructive">{{ err }}</Alert>

    <Card v-if="!authState.user" class="p-8 text-center text-sm text-muted-foreground">
      Please <button class="font-semibold text-foreground underline cursor-pointer" @click="authState.loginModalOpen = true">sign in</button> as an administrator to configure SSO providers.
    </Card>

    <Card v-else-if="loading" class="p-8 text-center text-sm text-muted-foreground">
      Loading provider configuration...
    </Card>

    <form v-else class="space-y-6" @submit.prevent="submitForm">
      <Card class="flex flex-wrap items-center justify-between gap-3 bg-muted/30 px-5 py-3.5 text-xs">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-semibold text-muted-foreground">Callback / Redirect URI:</span>
          <code class="rounded border border-border bg-card px-2.5 py-1 font-mono text-foreground">{{ callbackUrl }}</code>
        </div>
        <Button type="button" variant="outline" size="xs" @click="copyCallbackUrl">
          <Copy class="h-3.5 w-3.5" />
          Copy URI
        </Button>
      </Card>

      <Card class="space-y-4 p-6">
        <div>
          <h2 class="text-sm font-semibold">1. Identity & Client Credentials</h2>
          <p class="text-xs text-muted-foreground">Basic display settings and OAuth client credentials from your identity provider.</p>
        </div>
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <div>
            <label class="text-xs font-medium">Provider Slug</label>
            <Input
              v-model="form.name"
              required
              :disabled="isEditing"
              placeholder="e.g. corp-sso"
              class="mt-1.5 font-mono"
            />
            <p class="mt-1 text-[11px] text-muted-foreground">URL-safe identifier used in SSO login links.</p>
          </div>
          <div>
            <label class="text-xs font-medium">Display Name</label>
            <Input v-model="form.displayName" required placeholder="e.g. Company SSO" class="mt-1.5" />
            <p class="mt-1 text-[11px] text-muted-foreground">Label shown on the sign-in button.</p>
          </div>
          <div>
            <label class="text-xs font-medium">Provider Type</label>
            <Select v-model="form.providerType" class="mt-1.5 w-full">
              <option value="custom_oauth2">Custom OAuth2</option>
              <option value="oidc">OIDC</option>
              <option value="github">GitHub</option>
              <option value="gitlab">GitLab</option>
              <option value="saml">SAML 2.0</option>
            </Select>
          </div>
          <div>
            <label class="text-xs font-medium">Client ID</label>
            <Input v-model="form.clientId" required placeholder="OAuth2 client ID" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Client Secret</label>
            <Input
              v-model="form.clientSecret"
              type="password"
              :placeholder="isEditing ? 'Leave blank to keep existing secret' : 'Client secret'"
              class="mt-1.5 font-mono"
            />
          </div>
          <div>
            <label class="text-xs font-medium">Scopes</label>
            <Input v-model="form.scopes" placeholder="openid profile email" class="mt-1.5 font-mono" />
          </div>
        </div>
      </Card>

      <Card class="space-y-4 p-6">
        <div>
          <h2 class="text-sm font-semibold">2. OAuth2 Endpoints</h2>
          <p class="text-xs text-muted-foreground">Authorization, token exchange, and user profile endpoints exposed by your IdP.</p>
        </div>
        <div class="grid gap-4 lg:grid-cols-3">
          <div>
            <label class="text-xs font-medium">Authorize URL</label>
            <Input v-model="form.authUrl" required placeholder="https://idp.example.com/oauth/authorize" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Token URL</label>
            <Input v-model="form.tokenUrl" required placeholder="https://idp.example.com/oauth/token" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Userinfo JSON URL</label>
            <Input v-model="form.userinfoUrl" required placeholder="https://idp.example.com/oauth/userinfo" class="mt-1.5 font-mono" />
          </div>
        </div>
      </Card>

      <Card class="space-y-5 p-6">
        <div>
          <h2 class="text-sm font-semibold">3. Claims Mapping & Security</h2>
          <p class="text-xs text-muted-foreground">Map JSON fields from the userinfo response to Undie user attributes and roles.</p>
        </div>
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <div>
            <label class="text-xs font-medium">Login Claim</label>
            <Input v-model="form.loginField" placeholder="preferred_username" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Name Claim</label>
            <Input v-model="form.nameField" placeholder="name" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Email Claim</label>
            <Input v-model="form.emailField" placeholder="email" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Admin Role Claim</label>
            <Input v-model="form.roleField" placeholder="Optional (e.g. roles)" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Admin Role Value</label>
            <Input v-model="form.adminRoleValue" placeholder="admin" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Groups Sync Claim</label>
            <Input v-model="form.groupsField" placeholder="Optional (e.g. groups)" class="mt-1.5 font-mono" />
          </div>
        </div>

        <Card v-if="form.providerType === 'saml'" class="space-y-3 p-6">
          <div>
            <h2 class="text-sm font-semibold">SAML 2.0 Assertion Test Tool</h2>
            <p class="text-xs text-muted-foreground">Paste a base64-encoded SAMLResponse to verify UTF-8 decoding before enabling SSO.</p>
          </div>
          <textarea
            v-model="samlTestInput"
            rows="3"
            placeholder="Base64 SAMLResponse..."
            class="w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-xs"
          />
          <div class="flex items-center gap-3">
            <Button type="button" variant="outline" size="sm" :disabled="samlTesting" @click="runSamlTest">
              {{ samlTesting ? 'Testing...' : 'Test SAMLResponse' }}
            </Button>
          </div>
          <pre v-if="samlTestOutput" class="max-h-40 overflow-auto rounded bg-muted p-3 font-mono text-xs">{{ samlTestOutput }}</pre>
        </Card>

        <div class="flex flex-wrap items-center justify-between gap-4 border-t border-border pt-4">
          <div class="flex flex-wrap items-center gap-6">
            <label class="flex cursor-pointer items-center gap-2 text-sm">
              <input v-model="form.usePkce" type="checkbox" class="h-4 w-4 accent-primary" />
              <span>Use PKCE (S256)</span>
            </label>
            <label class="flex cursor-pointer items-center gap-2 text-sm">
              <input v-model="form.enabled" type="checkbox" class="h-4 w-4 accent-primary" />
              <span>Enabled on login screen</span>
            </label>
          </div>

          <div class="flex items-center gap-2">
            <Button type="button" variant="outline" @click="router.push('/admin/oauth')">Cancel</Button>
            <Button type="submit" :disabled="saving">
              {{ saving ? 'Saving...' : isEditing ? 'Update Provider' : 'Save Provider' }}
            </Button>
          </div>
        </div>
      </Card>
    </form>
  </div>
</template>
