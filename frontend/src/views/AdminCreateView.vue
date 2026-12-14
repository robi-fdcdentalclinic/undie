<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Copy } from 'lucide-vue-next'
import { apiGet, apiPost } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import type { Project } from '../types'
import CreateFormShell from '../components/CreateFormShell.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'
import Alert from '../components/ui/Alert.vue'
import Button from '../components/ui/Button.vue'

type AdminCreateKind = 'webhooks' | 'scm' | 'groups' | 'permission-templates' | 'tokens' | 'users'

const kindMeta: Record<AdminCreateKind, { title: string; description: string; backTo: string; backLabel: string }> = {
  webhooks: {
    title: 'Register Webhook',
    description: 'Send signed JSON notifications when Compute Engine analyses finish.',
    backTo: '/admin/webhooks',
    backLabel: 'Back to Webhooks',
  },
  scm: {
    title: 'Configure PR Decoration',
    description: 'Post quality gate summaries directly on GitHub, GitLab, Bitbucket, or Azure DevOps pull requests.',
    backTo: '/admin/scm',
    backLabel: 'Back to PR Decoration',
  },
  groups: {
    title: 'Create User Group',
    description: 'Create a group for managing shared project permissions and templates.',
    backTo: '/admin/groups',
    backLabel: 'Back to Groups & Templates',
  },
  'permission-templates': {
    title: 'Create Permission Template',
    description: 'Auto-apply permissions to newly created projects matching a key pattern.',
    backTo: '/admin/groups',
    backLabel: 'Back to Groups & Templates',
  },
  tokens: {
    title: 'Generate API Token',
    description: 'Create a bearer token for CI pipelines and the undie-scanner CLI.',
    backTo: '/admin/tokens',
    backLabel: 'Back to API Tokens',
  },
  users: {
    title: 'Create User',
    description: 'Provision a local user account with user or administrator access.',
    backTo: '/admin/users',
    backLabel: 'Back to Users',
  },
}

const route = useRoute()
const router = useRouter()
const kind = computed<AdminCreateKind>(() => (route.meta.kind as AdminCreateKind) || 'webhooks')
const meta = computed(() => kindMeta[kind.value])

const projects = ref<Project[]>([])
const saving = ref(false)
const err = ref('')

const webhookForm = ref({ name: '', url: '', secret: '', project: '' })
const scmForm = ref({ project: '', provider: 'github', repoSlug: '', apiUrl: '', token: '' })
const groupForm = ref({ name: '', description: '' })
const templateForm = ref({ name: '', projectKeyPattern: '.*', description: '' })
const tokenName = ref('')
const createdRawToken = ref('')
const userForm = ref({ login: '', name: '', email: '', password: '', role: 'user' })

function resetState() {
  err.value = ''
  createdRawToken.value = ''
  webhookForm.value = { name: '', url: '', secret: '', project: '' }
  scmForm.value = { project: projects.value[0]?.key || '', provider: 'github', repoSlug: '', apiUrl: '', token: '' }
  groupForm.value = { name: '', description: '' }
  templateForm.value = { name: '', projectKeyPattern: '.*', description: '' }
  tokenName.value = ''
  userForm.value = { login: '', name: '', email: '', password: '', role: 'user' }
}

async function loadProjectsForSCM() {
  if (kind.value !== 'scm' || !authState.user) return
  try {
    const res = await apiGet<{ projects: Project[] }>('/api/projects/search')
    projects.value = res.projects || []
    if (!scmForm.value.project && projects.value.length) {
      scmForm.value.project = projects.value[0].key
    }
  } catch {
    // ignore
  }
}

async function copyToken() {
  await navigator.clipboard.writeText(createdRawToken.value)
  notify('Copied API token to clipboard')
}

async function submit() {
  err.value = ''
  saving.value = true
  try {
    if (kind.value === 'webhooks') {
      await apiPost('/api/webhooks/create', webhookForm.value)
      notify(`Registered webhook "${webhookForm.value.name}"`)
      router.push('/admin/webhooks')
    } else if (kind.value === 'scm') {
      await apiPost('/api/scm/create', scmForm.value)
      notify(`Saved PR decoration for ${scmForm.value.repoSlug}`)
      router.push('/admin/scm')
    } else if (kind.value === 'groups') {
      await apiPost('/api/groups/create', groupForm.value)
      notify(`Created group "${groupForm.value.name}"`)
      router.push('/admin/groups')
    } else if (kind.value === 'permission-templates') {
      await apiPost('/api/permission_templates/create', templateForm.value)
      notify(`Created permission template "${templateForm.value.name}"`)
      router.push('/admin/groups')
    } else if (kind.value === 'tokens') {
      const res = await apiPost<{ token: string }>('/api/user_tokens/generate', { name: tokenName.value.trim() })
      createdRawToken.value = res.token
      notify(`Generated token "${tokenName.value.trim()}"`)
    } else if (kind.value === 'users') {
      await apiPost('/api/users/create', userForm.value)
      notify(`Created user "${userForm.value.login}"`)
      router.push('/admin/users')
    }
  } catch (e: any) {
    err.value = e.message || 'Save failed'
  } finally {
    saving.value = false
  }
}

watch(kind, () => {
  resetState()
  loadProjectsForSCM()
})
watch(() => authState.user, () => loadProjectsForSCM())
onMounted(() => loadProjectsForSCM())
</script>

<template>
  <CreateFormShell
    :title="meta.title"
    :description="meta.description"
    :back-to="meta.backTo"
    :back-label="meta.backLabel"
    :error="err"
  >
    <Card class="p-6">
      <form class="space-y-4" @submit.prevent="submit">
        <template v-if="kind === 'webhooks'">
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="text-xs font-medium">Webhook Name</label>
              <Input v-model="webhookForm.name" required placeholder="e.g. slack-notifier" class="mt-1.5" />
            </div>
            <div>
              <label class="text-xs font-medium">HMAC Secret (optional)</label>
              <Input v-model="webhookForm.secret" type="password" placeholder="Signing secret" class="mt-1.5 font-mono" />
            </div>
          </div>
          <div>
            <label class="text-xs font-medium">Payload URL</label>
            <Input v-model="webhookForm.url" required placeholder="https://ci.example.com/hook" class="mt-1.5 font-mono" />
          </div>
        </template>

        <template v-else-if="kind === 'scm'">
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="text-xs font-medium">Project</label>
              <Select v-model="scmForm.project" required class="mt-1.5 w-full">
                <option value="" disabled>Select project...</option>
                <option v-for="p in projects" :key="p.id" :value="p.key">{{ p.name }} ({{ p.key }})</option>
              </Select>
            </div>
            <div>
              <label class="text-xs font-medium">SCM Provider</label>
              <Select v-model="scmForm.provider" class="mt-1.5 w-full">
                <option value="github">GitHub</option>
                <option value="gitlab">GitLab</option>
                <option value="bitbucket">Bitbucket</option>
                <option value="azure_devops">Azure DevOps</option>
              </Select>
            </div>
            <div>
              <label class="text-xs font-medium">Repository Slug</label>
              <Input v-model="scmForm.repoSlug" required placeholder="owner/repo" class="mt-1.5 font-mono" />
            </div>
            <div>
              <label class="text-xs font-medium">Personal Access Token (PAT)</label>
              <Input v-model="scmForm.token" type="password" required placeholder="PAT token" class="mt-1.5 font-mono" />
            </div>
          </div>
          <div>
            <label class="text-xs font-medium">Custom API URL (optional)</label>
            <Input v-model="scmForm.apiUrl" placeholder="Leave blank for default cloud API" class="mt-1.5 font-mono" />
          </div>
        </template>

        <template v-else-if="kind === 'groups'">
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="text-xs font-medium">Group Name</label>
              <Input v-model="groupForm.name" required placeholder="e.g. backend-devs" class="mt-1.5 font-mono" />
            </div>
            <div>
              <label class="text-xs font-medium">Description</label>
              <Input v-model="groupForm.description" placeholder="Optional description" class="mt-1.5" />
            </div>
          </div>
        </template>

        <template v-else-if="kind === 'permission-templates'">
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="text-xs font-medium">Template Name</label>
              <Input v-model="templateForm.name" required placeholder="e.g. Core Services" class="mt-1.5" />
            </div>
            <div>
              <label class="text-xs font-medium">Project Key Regex</label>
              <Input v-model="templateForm.projectKeyPattern" required placeholder="e.g. ^core-.*" class="mt-1.5 font-mono" />
            </div>
          </div>
          <div>
            <label class="text-xs font-medium">Description</label>
            <Input v-model="templateForm.description" placeholder="Optional notes" class="mt-1.5" />
          </div>
        </template>

        <template v-else-if="kind === 'tokens'">
          <div>
            <label class="text-xs font-medium">Token Name</label>
            <Input v-model="tokenName" required placeholder="e.g. github-actions" class="mt-1.5" />
          </div>
          <Alert v-if="createdRawToken" variant="success">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <div class="font-semibold">Copy this token now — it will not be shown again:</div>
                <code class="mt-1.5 block select-all rounded bg-background px-2.5 py-1.5 font-mono text-xs text-foreground">{{ createdRawToken }}</code>
              </div>
              <Button type="button" variant="outline" size="xs" @click="copyToken">
                <Copy class="h-3.5 w-3.5" />
                Copy Token
              </Button>
            </div>
          </Alert>
        </template>

        <template v-else-if="kind === 'users'">
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="text-xs font-medium">Login</label>
              <Input v-model="userForm.login" required placeholder="jdoe" class="mt-1.5 font-mono" />
            </div>
            <div>
              <label class="text-xs font-medium">Full Name</label>
              <Input v-model="userForm.name" required placeholder="Jane Doe" class="mt-1.5" />
            </div>
            <div>
              <label class="text-xs font-medium">Email</label>
              <Input v-model="userForm.email" type="email" placeholder="jane@example.com" class="mt-1.5" />
            </div>
            <div>
              <label class="text-xs font-medium">Role</label>
              <Select v-model="userForm.role" class="mt-1.5 w-full">
                <option value="user">User</option>
                <option value="admin">Admin</option>
              </Select>
            </div>
          </div>
          <div>
            <label class="text-xs font-medium">Password</label>
            <Input v-model="userForm.password" type="password" required placeholder="Initial password" class="mt-1.5" />
          </div>
        </template>

        <div class="flex justify-end gap-2 border-t border-border pt-4">
          <Button type="button" variant="outline" @click="router.push(meta.backTo)">
            {{ createdRawToken ? 'Done' : 'Cancel' }}
          </Button>
          <Button v-if="!createdRawToken" type="submit" :disabled="saving">
            {{ saving ? 'Saving...' : meta.title }}
          </Button>
        </div>
      </form>
    </Card>
  </CreateFormShell>
</template>
