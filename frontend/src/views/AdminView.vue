<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { Plus } from 'lucide-vue-next'
import { apiGet, apiPost, getStoredToken } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import type { AuditLog, CETask, OAuthProvider, PermissionTemplate, SCMIntegration, User, UserGroup, UserToken, Webhook, WebhookDelivery } from '../types'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'
import Alert from '../components/ui/Alert.vue'

const adminTabs = [
  { id: 'tasks', label: 'Background Tasks' },
  { id: 'webhooks', label: 'Webhooks' },
  { id: 'scm', label: 'PR Decoration' },
  { id: 'oauth', label: 'OAuth2 / SSO' },
  { id: 'groups', label: 'Groups & Templates' },
  { id: 'tokens', label: 'API Tokens' },
  { id: 'users', label: 'Users' },
  { id: 'audit', label: 'Audit Log' },
] as const
type AdminTab = (typeof adminTabs)[number]['id']

const route = useRoute()
const router = useRouter()
const subtab = computed<AdminTab>({
  get() {
    const t = String(route.params.tab || 'tasks')
    return adminTabs.some((item) => item.id === t) ? (t as AdminTab) : 'tasks'
  },
  set(next) {
    if (next === subtab.value) return
    router.push(`/admin/${next}`)
  },
})
const tasks = ref<CETask[]>([])
const webhooks = ref<Webhook[]>([])
const deliveries = ref<WebhookDelivery[]>([])
const selectedWebhook = ref<Webhook | null>(null)
const scmList = ref<SCMIntegration[]>([])
const oauthProviders = ref<OAuthProvider[]>([])
const groups = ref<UserGroup[]>([])
const templates = ref<PermissionTemplate[]>([])
const memberForm = ref({ group: '', login: '' })
const entryForm = ref({ template: '', targetType: 'group', targetName: '', permission: 'browse' })
const tokens = ref<UserToken[]>([])
const users = ref<User[]>([])
const auditLogs = ref<AuditLog[]>([])

const notice = ref('')
const err = ref('')

let es: EventSource | null = null

async function loadTasks() {
  const res = await apiGet<{ tasks: CETask[] }>('/api/ce/activity')
  tasks.value = res.tasks || []
}

async function runHousekeeping() {
  notice.value = ''
  err.value = ''
  try {
    const res = await apiPost<{ result: { prunedBranches: number; expiredTokens: number; prunedDeliveries: number } }>('/api/system/housekeeping')
    notice.value = `Housekeeping complete: pruned ${res.result.prunedBranches} stale PR branches, ${res.result.expiredTokens} expired tokens, ${res.result.prunedDeliveries} old webhook deliveries.`
  } catch (e: any) {
    err.value = e.message
  }
}

async function loadWebhooks() {
  if (!authState.user) return
  const res = await apiGet<{ webhooks: Webhook[] }>('/api/webhooks/list')
  webhooks.value = res.webhooks || []
}

async function runAdminAction(fn: () => Promise<void>, successMsg?: string) {
  err.value = ''
  try {
    await fn()
    if (successMsg) notify(successMsg)
  } catch (e: any) {
    const msg = e.message || 'Action failed'
    err.value = msg
    notify(msg, 'destructive')
  }
}

async function deleteWebhook(id: string) {
  await runAdminAction(async () => {
    await apiPost('/api/webhooks/delete', { webhook: id })
    if (selectedWebhook.value?.id === id) {
      selectedWebhook.value = null
      deliveries.value = []
    }
    await loadWebhooks()
  }, 'Webhook deleted')
}

async function inspectDeliveries(wh: Webhook) {
  selectedWebhook.value = wh
  await runAdminAction(async () => {
    const res = await apiGet<{ deliveries: WebhookDelivery[] }>(`/api/webhooks/deliveries?webhook=${wh.id}`)
    deliveries.value = res.deliveries || []
  })
}

async function loadSCM() {
  if (!authState.user) return
  const scmRes = await apiGet<{ integrations: SCMIntegration[] }>('/api/scm/list')
  scmList.value = scmRes.integrations || []
}

async function deleteSCM(id: string) {
  await runAdminAction(async () => {
    await apiPost('/api/scm/delete', { id })
    await loadSCM()
  }, 'PR decoration deleted')
}

async function loadOAuth() {
  if (!authState.user || authState.user.role !== 'admin') return
  const res = await apiGet<{ providers: OAuthProvider[] }>('/api/oauth/list')
  oauthProviders.value = res.providers || []
}

async function deleteOAuth(name: string) {
  await runAdminAction(async () => {
    await apiPost('/api/oauth/delete', { name })
    await loadOAuth()
  }, `Deleted OAuth2 provider "${name}"`)
}

async function loadTokens() {
  if (!authState.user) return
  const res = await apiGet<{ userTokens: UserToken[] }>('/api/user_tokens/search')
  tokens.value = res.userTokens || []
}

async function revokeToken(name: string) {
  await runAdminAction(async () => {
    await apiPost('/api/user_tokens/revoke', { name })
    await loadTokens()
  }, `Revoked token "${name}"`)
}

async function loadUsers() {
  if (!authState.user) return
  const res = await apiGet<{ users: User[] }>('/api/users/search')
  users.value = res.users || []
}

async function loadAudit() {
  if (!authState.user || authState.user.role !== 'admin') return
  const res = await apiGet<{ logs: AuditLog[] }>('/api/audit/logs')
  auditLogs.value = res.logs || []
}

async function loadGroupsAndTemplates() {
  if (!authState.user) return
  const isAdmin = authState.user.role === 'admin'
  const [gRes, tRes] = await Promise.all([
    apiGet<{ groups: UserGroup[] }>('/api/groups/list'),
    isAdmin
      ? apiGet<{ templates: PermissionTemplate[] }>('/api/permission_templates/list')
      : Promise.resolve({ templates: [] as PermissionTemplate[] }),
  ])
  groups.value = gRes.groups || []
  templates.value = tRes.templates || []
  if (!memberForm.value.group && groups.value.length) memberForm.value.group = groups.value[0].name
  if (!entryForm.value.template && templates.value.length) entryForm.value.template = templates.value[0].name
}

async function deleteGroup(name: string) {
  await runAdminAction(async () => {
    await apiPost('/api/groups/delete', { name })
    await loadGroupsAndTemplates()
  }, `Deleted group "${name}"`)
}

async function addMember() {
  await runAdminAction(async () => {
    await apiPost('/api/groups/add_member', memberForm.value)
    memberForm.value.login = ''
    await loadGroupsAndTemplates()
  }, 'Added member to group')
}

async function removeMember(group: string, login: string) {
  await runAdminAction(async () => {
    await apiPost('/api/groups/remove_member', { group, login })
    await loadGroupsAndTemplates()
  }, `Removed ${login} from ${group}`)
}

async function addTemplateEntry() {
  await runAdminAction(async () => {
    await apiPost('/api/permission_templates/add_entry', entryForm.value)
    entryForm.value.targetName = ''
    await loadGroupsAndTemplates()
  }, 'Added permission template rule')
}

async function deleteTemplateEntry(id: string) {
  await runAdminAction(async () => {
    await apiPost('/api/permission_templates/delete_entry', { id })
    await loadGroupsAndTemplates()
  }, 'Removed permission template rule')
}

async function loadAdminTab(t: AdminTab) {
  err.value = ''
  notice.value = ''
  try {
    if (t === 'tasks') await loadTasks()
    if (t === 'webhooks') await loadWebhooks()
    if (t === 'scm') await loadSCM()
    if (t === 'oauth') await loadOAuth()
    if (t === 'groups') await loadGroupsAndTemplates()
    if (t === 'tokens') await loadTokens()
    if (t === 'users') await loadUsers()
    if (t === 'audit') await loadAudit()
  } catch (e: any) {
    err.value = e.message || 'Failed to load data'
  }
}

watch(subtab, (t) => loadAdminTab(t), { immediate: true })

watch(() => authState.user, (user) => {
  if (user) loadAdminTab(subtab.value)
})

onMounted(() => {
  const token = getStoredToken()
  const tok = token ? `?token=${encodeURIComponent(token)}` : ''
  es = new EventSource(`/api/ce/events${tok}`)
  es.addEventListener('task_update', () => {
    if (subtab.value === 'tasks') loadTasks()
  })
})

onBeforeUnmount(() => {
  if (es) es.close()
})
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-2xl font-bold tracking-tight">Administration & Security</h1>
      <p class="text-sm text-muted-foreground">Compute Engine queue, Webhooks, PR decoration, Custom OAuth2/OIDC SSO, API tokens, Users, and Audit logs.</p>
    </div>

    <TabsRoot v-model="subtab">
      <TabsList class="inline-flex h-9 flex-wrap items-center gap-1 rounded-lg bg-muted p-1 text-muted-foreground">
        <TabsTrigger
          v-for="t in adminTabs"
          :key="t.id"
          :value="t.id"
          class="inline-flex cursor-pointer items-center justify-center whitespace-nowrap rounded-md px-3 py-1 text-xs font-medium transition-all data-[state=active]:bg-card data-[state=active]:text-foreground data-[state=active]:shadow-2xs"
        >
          {{ t.label }}
        </TabsTrigger>
      </TabsList>
    </TabsRoot>

    <Alert v-if="err" variant="destructive">{{ err }}</Alert>
    <Alert v-if="notice" variant="success">{{ notice }}</Alert>

    <!-- BACKGROUND TASKS -->
    <Card v-if="subtab === 'tasks'" class="overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/50 px-4 py-3">
        <span class="text-sm font-semibold">Compute Engine Activity (Live SSE)</span>
        <div class="flex items-center gap-2">
          <Button v-if="authState.user?.role === 'admin'" variant="outline" size="xs" @click="runHousekeeping">
            Run Housekeeping
          </Button>
          <Button variant="outline" size="xs" @click="loadTasks">Refresh</Button>
        </div>
      </div>
      <table class="w-full text-left text-xs">
        <thead class="bg-muted/30 text-muted-foreground">
          <tr>
            <th class="px-4 py-2.5 font-medium">Project</th>
            <th class="px-4 py-2.5 font-medium">Branch</th>
            <th class="px-4 py-2.5 font-medium">Status</th>
            <th class="px-4 py-2.5 font-medium">Submitted</th>
            <th class="px-4 py-2.5 font-medium">Finished</th>
            <th class="px-4 py-2.5 font-medium">Error</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          <tr v-for="t in tasks" :key="t.id">
            <td class="px-4 py-2.5 font-medium">{{ t.projectName || t.projectKey }}</td>
            <td class="px-4 py-2.5 font-mono">{{ t.branchName }}</td>
            <td class="px-4 py-2.5 font-semibold">{{ t.status }}</td>
            <td class="px-4 py-2.5 text-muted-foreground">{{ new Date(t.submittedAt).toLocaleString() }}</td>
            <td class="px-4 py-2.5 text-muted-foreground">{{ t.finishedAt ? new Date(t.finishedAt).toLocaleString() : '—' }}</td>
            <td class="px-4 py-2.5 text-destructive">{{ t.errorMessage }}</td>
          </tr>
        </tbody>
      </table>
    </Card>

    <!-- AUTH GUARDED SECTIONS -->
    <Card v-else-if="!authState.user" class="p-8 text-center text-sm text-muted-foreground">
      Please <button class="font-semibold text-foreground underline" @click="authState.loginModalOpen = true">sign in</button> to manage administration settings.
    </Card>

    <!-- WEBHOOKS -->
    <div v-else-if="subtab === 'webhooks'" class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-xs text-muted-foreground">Deliveries sign payloads with your HMAC secret when Compute Engine tasks complete.</p>
        <Button size="sm" @click="router.push('/admin/webhooks/new')">
          <Plus class="h-4 w-4" />
          Register Webhook
        </Button>
      </div>

      <div class="grid gap-4 lg:grid-cols-12">
        <Card class="divide-y divide-border overflow-hidden lg:col-span-5">
          <div v-for="w in webhooks" :key="w.id" class="flex items-center justify-between p-3.5 text-xs">
            <div class="cursor-pointer" @click="inspectDeliveries(w)">
              <div class="font-semibold">{{ w.name }}</div>
              <div class="font-mono text-muted-foreground">{{ w.url }}</div>
            </div>
            <Button variant="link" size="xs" class="text-destructive" @click="deleteWebhook(w.id)">Delete</Button>
          </div>
        </Card>
        <Card class="p-4 lg:col-span-7">
          <div class="text-xs font-semibold uppercase text-muted-foreground">
            Recent Deliveries {{ selectedWebhook ? `— ${selectedWebhook.name}` : '' }}
          </div>
          <div v-if="!selectedWebhook" class="py-8 text-center text-xs text-muted-foreground">Click a webhook to inspect delivery attempts.</div>
          <div v-else class="mt-3 space-y-2">
            <div v-for="d in deliveries" :key="d.id" class="rounded-lg border border-border p-2.5 text-xs">
              <div class="flex items-center justify-between">
                <span :class="d.success ? 'font-semibold text-emerald-700' : 'font-semibold text-rose-700'">
                  HTTP {{ d.statusCode }} ({{ d.success ? 'Success' : 'Failed' }})
                </span>
                <span class="text-muted-foreground">{{ new Date(d.deliveredAt).toLocaleString() }}</span>
              </div>
              <pre class="mt-1.5 max-h-32 overflow-auto rounded bg-muted p-2 text-[11px]">{{ JSON.stringify(d.payload, null, 2) }}</pre>
            </div>
          </div>
        </Card>
      </div>
    </div>

    <!-- PR DECORATION -->
    <div v-else-if="subtab === 'scm'" class="space-y-4">
      <Card class="overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/40 px-5 py-3.5">
          <div>
            <h2 class="text-sm font-semibold">PR Decoration Integrations</h2>
            <p class="text-xs text-muted-foreground">Automatically post Quality Gate summaries to pull requests.</p>
          </div>
          <Button size="sm" @click="router.push('/admin/scm/new')">
            <Plus class="h-4 w-4" />
            Configure PR Decoration
          </Button>
        </div>
        <table class="w-full text-left text-xs">
          <thead class="bg-muted/50 text-muted-foreground">
            <tr>
              <th class="px-4 py-2.5 font-medium">Provider</th>
              <th class="px-4 py-2.5 font-medium">Repository</th>
              <th class="px-4 py-2.5 font-medium">API URL</th>
              <th class="px-4 py-2.5 font-medium">Token</th>
              <th class="px-4 py-2.5 text-right font-medium">Action</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-for="item in scmList" :key="item.id">
              <td class="px-4 py-2.5 font-semibold uppercase">{{ item.provider }}</td>
              <td class="px-4 py-2.5 font-mono">{{ item.repoSlug }}</td>
              <td class="px-4 py-2.5 text-muted-foreground">{{ item.apiUrl || 'Default cloud API' }}</td>
              <td class="px-4 py-2.5">{{ item.hasToken ? 'Encrypted' : 'None' }}</td>
              <td class="px-4 py-2.5 text-right">
                <Button variant="link" size="xs" class="text-destructive" @click="deleteSCM(item.id)">Delete</Button>
              </td>
            </tr>
          </tbody>
        </table>
      </Card>
    </div>

    <!-- CUSTOM OAUTH2 / SSO -->
    <div v-else-if="subtab === 'oauth'" class="space-y-4">
      <Card class="overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/40 px-5 py-3.5">
          <div>
            <h2 class="text-sm font-semibold">Single Sign-On Providers</h2>
            <p class="text-xs text-muted-foreground">Allow users to sign in via GitHub, GitLab, OIDC, or custom OAuth2.</p>
          </div>
          <Button size="sm" @click="router.push('/admin/oauth/new')">
            <Plus class="h-4 w-4" />
            Add Provider
          </Button>
        </div>

        <table class="w-full text-left text-xs">
          <thead class="bg-muted/30 text-muted-foreground">
            <tr>
              <th class="px-5 py-2.5 font-medium">Provider</th>
              <th class="px-4 py-2.5 font-medium">Type</th>
              <th class="px-4 py-2.5 font-medium">Authorize Endpoint</th>
              <th class="px-4 py-2.5 font-medium">Claims Mapping</th>
              <th class="px-4 py-2.5 font-medium">Status</th>
              <th class="px-5 py-2.5 text-right font-medium">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-if="oauthProviders.length === 0">
              <td colspan="6" class="px-5 py-10 text-center text-muted-foreground">
                <div>No OAuth2 or OIDC providers configured yet.</div>
                <Button size="xs" variant="outline" class="mt-3" @click="router.push('/admin/oauth/new')">
                  <Plus class="h-3.5 w-3.5" />
                  Add Provider
                </Button>
              </td>
            </tr>
            <tr v-for="p in oauthProviders" :key="p.name" class="hover:bg-muted/20">
              <td class="px-5 py-3">
                <div class="font-semibold">{{ p.displayName }}</div>
                <div class="font-mono text-[11px] text-muted-foreground">{{ p.name }}</div>
              </td>
              <td class="px-4 py-3">
                <Badge variant="outline" class="text-[10px] uppercase">{{ p.providerType }}</Badge>
              </td>
              <td class="max-w-xs truncate px-4 py-3 font-mono text-muted-foreground" :title="p.authUrl">{{ p.authUrl }}</td>
              <td class="px-4 py-3 font-mono text-[11px] text-muted-foreground">
                login: {{ p.loginField }} · email: {{ p.emailField }}
              </td>
              <td class="px-4 py-3">
                <div class="flex items-center gap-1.5">
                  <Badge :variant="p.enabled ? 'success' : 'secondary'">{{ p.enabled ? 'Enabled' : 'Disabled' }}</Badge>
                  <Badge v-if="p.usePkce" variant="outline" class="text-[10px]">PKCE</Badge>
                </div>
              </td>
              <td class="space-x-2 px-5 py-3 text-right">
                <Button variant="outline" size="xs" @click="router.push(`/admin/oauth/${encodeURIComponent(p.name)}/edit`)">Edit</Button>
                <Button variant="link" size="xs" class="text-destructive" @click="deleteOAuth(p.name)">Delete</Button>
              </td>
            </tr>
          </tbody>
        </table>
      </Card>
    </div>

    <!-- GROUPS & PERMISSION TEMPLATES -->
    <div v-else-if="subtab === 'groups'" class="grid gap-6 lg:grid-cols-2">
      <div class="space-y-4">
        <Card class="space-y-3 p-4">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold uppercase text-muted-foreground">User Groups</span>
            <Button size="xs" @click="router.push('/admin/groups/new')">
              <Plus class="h-3.5 w-3.5" />
              New Group
            </Button>
          </div>
          <div class="flex gap-2">
            <Select v-model="memberForm.group" class="h-8 text-xs">
              <option v-for="g in groups" :key="g.id" :value="g.name">{{ g.name }}</option>
            </Select>
            <Input v-model="memberForm.login" placeholder="User login to add" class="h-8 text-xs" />
            <Button size="xs" variant="secondary" class="h-8" @click="addMember">Add Member</Button>
          </div>
        </Card>

        <Card class="divide-y divide-border overflow-hidden">
          <div v-for="g in groups" :key="g.id" class="p-3.5 text-xs">
            <div class="flex items-center justify-between">
              <span class="font-semibold">{{ g.name }}</span>
              <Button variant="link" size="xs" class="text-destructive" @click="deleteGroup(g.name)">Delete</Button>
            </div>
            <div class="mt-1.5 flex flex-wrap gap-1.5">
              <span v-for="m in g.members" :key="m" class="inline-flex items-center gap-1 rounded bg-muted px-2 py-0.5 font-mono">
                {{ m }}
                <button class="text-muted-foreground hover:text-destructive" @click="removeMember(g.name, m)">×</button>
              </span>
            </div>
          </div>
        </Card>
      </div>

      <div class="space-y-4">
        <Card class="space-y-3 p-4">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold uppercase text-muted-foreground">Permission Templates</span>
            <Button size="xs" @click="router.push('/admin/permission-templates/new')">
              <Plus class="h-3.5 w-3.5" />
              New Template
            </Button>
          </div>
          <div class="grid grid-cols-4 gap-2">
            <Select v-model="entryForm.template" class="h-8 text-xs">
              <option v-for="t in templates" :key="t.id" :value="t.name">{{ t.name }}</option>
            </Select>
            <Select v-model="entryForm.targetType" class="h-8 text-xs">
              <option value="group">Group</option>
              <option value="user">User</option>
            </Select>
            <Input v-model="entryForm.targetName" placeholder="Login or group name" class="h-8 text-xs" />
            <div class="flex gap-1">
              <Select v-model="entryForm.permission" class="h-8 flex-1 text-xs">
                <option value="browse">browse</option>
                <option value="scan">scan</option>
                <option value="issueadmin">issueadmin</option>
                <option value="admin">admin</option>
              </Select>
              <Button size="xs" variant="secondary" class="h-8" @click="addTemplateEntry">Add</Button>
            </div>
          </div>
        </Card>

        <Card class="divide-y divide-border overflow-hidden">
          <div v-for="t in templates" :key="t.id" class="p-3.5 text-xs">
            <div class="flex items-center justify-between">
              <span class="font-semibold">{{ t.name }}</span>
              <code class="rounded bg-muted px-1.5 py-0.5 text-[11px]">{{ t.projectKeyPattern }}</code>
            </div>
            <div class="mt-2 space-y-1">
              <div v-for="e in t.entries" :key="e.id" class="flex items-center justify-between rounded bg-muted/40 px-2 py-1">
                <span><strong>{{ e.targetType }}</strong> <code>{{ e.targetName }}</code> → <strong>{{ e.permission }}</strong></span>
                <button class="text-destructive hover:underline" @click="deleteTemplateEntry(e.id)">Remove</button>
              </div>
            </div>
          </div>
        </Card>
      </div>
    </div>

    <!-- API TOKENS -->
    <div v-else-if="subtab === 'tokens'" class="space-y-4">
      <Card class="overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/40 px-5 py-3.5">
          <div>
            <h2 class="text-sm font-semibold">API & Scanner Tokens</h2>
            <p class="text-xs text-muted-foreground">Bearer tokens used by CI workflows and undie-scanner.</p>
          </div>
          <Button size="sm" @click="router.push('/admin/tokens/new')">
            <Plus class="h-4 w-4" />
            Generate Token
          </Button>
        </div>
        <table class="w-full text-left text-xs">
          <thead class="bg-muted/50 text-muted-foreground">
            <tr>
              <th class="px-4 py-2.5 font-medium">Name</th>
              <th class="px-4 py-2.5 font-medium">Prefix</th>
              <th class="px-4 py-2.5 font-medium">Last Used</th>
              <th class="px-4 py-2.5 text-right font-medium">Action</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-for="t in tokens" :key="t.id">
              <td class="px-4 py-2.5 font-medium">{{ t.name }}</td>
              <td class="px-4 py-2.5 font-mono text-muted-foreground">{{ t.tokenPrefix }}...</td>
              <td class="px-4 py-2.5 text-muted-foreground">{{ t.lastUsedAt ? new Date(t.lastUsedAt).toLocaleString() : 'Never' }}</td>
              <td class="px-4 py-2.5 text-right">
                <Button variant="link" size="xs" class="text-destructive" @click="revokeToken(t.name)">Revoke</Button>
              </td>
            </tr>
          </tbody>
        </table>
      </Card>
    </div>

    <!-- USERS -->
    <div v-else-if="subtab === 'users'" class="space-y-4">
      <Card class="overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/40 px-5 py-3.5">
          <div>
            <h2 class="text-sm font-semibold">Users</h2>
            <p class="text-xs text-muted-foreground">Local accounts and SSO-provisioned identities.</p>
          </div>
          <Button size="sm" @click="router.push('/admin/users/new')">
            <Plus class="h-4 w-4" />
            Create User
          </Button>
        </div>
        <table class="w-full text-left text-xs">
          <thead class="bg-muted/50 text-muted-foreground">
            <tr>
              <th class="px-4 py-2.5 font-medium">Login</th>
              <th class="px-4 py-2.5 font-medium">Name</th>
              <th class="px-4 py-2.5 font-medium">Email</th>
              <th class="px-4 py-2.5 font-medium">Provider</th>
              <th class="px-4 py-2.5 font-medium">Role</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-for="u in users" :key="u.id">
              <td class="px-4 py-2.5 font-mono font-medium">{{ u.login }}</td>
              <td class="px-4 py-2.5">{{ u.name }}</td>
              <td class="px-4 py-2.5 text-muted-foreground">{{ u.email }}</td>
              <td class="px-4 py-2.5 font-mono text-muted-foreground">{{ u.authProvider || 'local' }}</td>
              <td class="px-4 py-2.5 font-semibold uppercase">{{ u.role }}</td>
            </tr>
          </tbody>
        </table>
      </Card>
    </div>

    <!-- AUDIT LOG -->
    <Card v-else-if="subtab === 'audit'" class="overflow-hidden">
      <div class="flex items-center justify-between border-b border-border bg-muted/50 px-4 py-3">
        <span class="text-sm font-semibold">Security & Admin Audit Log</span>
        <Button variant="outline" size="xs" @click="loadAudit">Refresh</Button>
      </div>
      <table class="w-full text-left text-xs">
        <thead class="bg-muted/30 text-muted-foreground">
          <tr>
            <th class="px-4 py-2.5 font-medium">Timestamp</th>
            <th class="px-4 py-2.5 font-medium">Actor</th>
            <th class="px-4 py-2.5 font-medium">Action</th>
            <th class="px-4 py-2.5 font-medium">Target</th>
            <th class="px-4 py-2.5 font-medium">Details</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          <tr v-for="log in auditLogs" :key="log.id">
            <td class="px-4 py-2.5 text-muted-foreground">{{ new Date(log.createdAt).toLocaleString() }}</td>
            <td class="px-4 py-2.5 font-mono font-medium">{{ log.actorLogin }}</td>
            <td class="px-4 py-2.5 font-semibold">{{ log.action }}</td>
            <td class="px-4 py-2.5 font-mono">{{ log.targetType }}{{ log.targetId ? `: ${log.targetId}` : '' }}</td>
            <td class="px-4 py-2.5 font-mono text-[11px] text-muted-foreground">{{ JSON.stringify(log.details) }}</td>
          </tr>
        </tbody>
      </table>
    </Card>
  </div>
</template>
