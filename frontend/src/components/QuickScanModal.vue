<script setup lang="ts">
import { computed, ref } from 'vue'
import { Copy, Upload, Terminal, GitBranch } from 'lucide-vue-next'
import { apiPost } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import Dialog from './ui/Dialog.vue'
import Button from './ui/Button.vue'
import Input from './ui/Input.vue'
import Textarea from './ui/Textarea.vue'
import Alert from './ui/Alert.vue'

const props = defineProps<{
  open: boolean
  defaultProject?: string
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  submitted: [projectKey: string]
}>()

const mode = ref<'upload' | 'cli' | 'gha'>('upload')
const projectKey = ref(props.defaultProject || 'my-service')
const branch = ref('main')
const sarifText = ref('')
const isDragging = ref(false)
const generatedToken = ref('sqt_YOUR_TOKEN')
const err = ref('')

const cliSnippet = computed(() => {
  const key = projectKey.value.trim() || 'my-service'
  const br = branch.value.trim() || 'main'
  return `./bin/undie-scanner \\
  -server ${window.location.origin.replace(':5173', ':9000')} \\
  -token ${generatedToken.value} \\
  -project ${key} \\
  -branch ${br} \\
  -sources . \\
  -sarif report.sarif`
})

const ghaSnippet = computed(() => {
  const key = projectKey.value.trim() || 'my-service'
  const br = branch.value.trim() || 'main'
  const server = window.location.origin.replace(':5173', ':9000')
  return `name: Undie Scan
on:
  push:
    branches: [${br}]
  pull_request:

jobs:
  undie:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - uses: your-org/undie@main
        with:
          server: \${{ vars.UNDIE_HOST_URL }} # e.g. ${server}
          token: \${{ secrets.UNDIE_TOKEN }}  # e.g. ${generatedToken.value}
          project: ${key}
          sarif: report.sarif`
})

function loadFile(file?: File) {
  if (!file) return
  if (!projectKey.value || projectKey.value === 'my-service') {
    projectKey.value = file.name.replace(/\.(sarif|json)$/i, '') || 'my-service'
  }
  file.text().then((txt) => {
    sarifText.value = txt
  })
}

function onDrop(ev: DragEvent) {
  isDragging.value = false
  loadFile(ev.dataTransfer?.files?.[0])
}

async function submitSarif() {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  err.value = ''
  try {
    const parsed = JSON.parse(sarifText.value)
    await apiPost('/api/ce/submit_sarif', {
      projectKey: projectKey.value.trim(),
      branch: branch.value.trim() || 'main',
      sarif: parsed,
    })
    notify(`Report queued for ${projectKey.value.trim()}`)
    emit('submitted', projectKey.value.trim())
    emit('update:open', false)
    sarifText.value = ''
  } catch (e: any) {
    err.value = e.message || 'Invalid SARIF JSON'
  }
}

async function createQuickToken() {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  err.value = ''
  try {
    const name = `cli-${Date.now().toString(36)}`
    const res = await apiPost<{ token: string }>('/api/user_tokens/generate', { name })
    generatedToken.value = res.token
    notify('Generated scanner token and updated CLI command')
  } catch (e: any) {
    err.value = e.message
  }
}

async function copySnippet() {
  const text = mode.value === 'gha' ? ghaSnippet.value : cliSnippet.value
  await navigator.clipboard.writeText(text)
  notify(mode.value === 'gha' ? 'Copied GitHub Actions workflow to clipboard' : 'Copied CLI command to clipboard')
}
</script>

<template>
  <Dialog
    :open="open"
    title="Scan a Project"
    description="Upload a SARIF 2.1.0 report directly or copy a ready-to-run CLI scanner command."
    max-width-class="max-w-xl"
    @update:open="emit('update:open', $event)"
  >
    <div class="space-y-4">
      <div class="grid grid-cols-3 gap-1 rounded-lg bg-muted p-1">
        <button
          class="flex items-center justify-center gap-1.5 rounded-md py-1.5 text-xs font-medium transition-colors cursor-pointer"
          :class="mode === 'upload' ? 'bg-card text-foreground shadow-2xs' : 'text-muted-foreground'"
          @click="mode = 'upload'"
        >
          <Upload class="h-3.5 w-3.5" />
          Upload SARIF
        </button>
        <button
          class="flex items-center justify-center gap-1.5 rounded-md py-1.5 text-xs font-medium transition-colors cursor-pointer"
          :class="mode === 'cli' ? 'bg-card text-foreground shadow-2xs' : 'text-muted-foreground'"
          @click="mode = 'cli'"
        >
          <Terminal class="h-3.5 w-3.5" />
          CLI Scanner
        </button>
        <button
          class="flex items-center justify-center gap-1.5 rounded-md py-1.5 text-xs font-medium transition-colors cursor-pointer"
          :class="mode === 'gha' ? 'bg-card text-foreground shadow-2xs' : 'text-muted-foreground'"
          @click="mode = 'gha'"
        >
          <GitBranch class="h-3.5 w-3.5" />
          GitHub Actions
        </button>
      </div>

      <Alert v-if="err" variant="destructive">{{ err }}</Alert>

      <div class="grid grid-cols-2 gap-3">
        <div>
          <label class="text-xs font-medium">Project Key</label>
          <Input v-model="projectKey" placeholder="my-service" class="mt-1" />
        </div>
        <div>
          <label class="text-xs font-medium">Branch</label>
          <Input v-model="branch" placeholder="main" class="mt-1" />
        </div>
      </div>

      <template v-if="mode === 'upload'">
        <div
          class="flex flex-col items-center justify-center rounded-lg border-2 border-dashed p-5 text-center transition-colors"
          :class="isDragging ? 'border-primary bg-accent/50' : 'border-border'"
          @dragover.prevent="isDragging = true"
          @dragleave="isDragging = false"
          @drop.prevent="onDrop"
        >
          <Upload class="h-6 w-6 text-muted-foreground" />
          <p class="mt-2 text-xs text-muted-foreground">
            Drag & drop a <code>.sarif</code> or <code>.json</code> file here, or
          </p>
          <input
            type="file"
            accept=".sarif,.json"
            class="mt-2 text-xs text-muted-foreground"
            @change="loadFile(($event.target as HTMLInputElement).files?.[0])"
          />
        </div>
        <Textarea
          v-model="sarifText"
          :rows="5"
          class="font-mono text-xs"
          placeholder='Or paste SARIF 2.1.0 JSON here... {"version":"2.1.0","runs":[...]}'
        />
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="emit('update:open', false)">Cancel</Button>
          <Button @click="submitSarif">Analyze Now</Button>
        </div>
      </template>

      <template v-else-if="mode === 'cli'">
        <div class="flex items-center justify-between text-xs">
          <span class="text-muted-foreground">Run from your repo root (add <code>-coverprofile cover.out</code> or <code>-lcov lcov.info</code> for line coverage):</span>
          <Button variant="outline" size="xs" @click="createQuickToken">Generate Token</Button>
        </div>
        <pre class="overflow-auto rounded-lg border border-border bg-muted p-3 text-xs">{{ cliSnippet }}</pre>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="emit('update:open', false)">Close</Button>
          <Button @click="copySnippet">
            <Copy class="h-3.5 w-3.5" />
            Copy Command
          </Button>
        </div>
      </template>

      <template v-else>
        <div class="flex items-center justify-between text-xs">
          <span class="text-muted-foreground">Save as <code>.github/workflows/undie.yml</code> and add <code>UNDIE_TOKEN</code> secret in GitHub:</span>
          <Button variant="outline" size="xs" @click="createQuickToken">Generate Token</Button>
        </div>
        <pre class="overflow-auto rounded-lg border border-border bg-muted p-3 text-xs">{{ ghaSnippet }}</pre>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="emit('update:open', false)">Close</Button>
          <Button @click="copySnippet">
            <Copy class="h-3.5 w-3.5" />
            Copy Workflow
          </Button>
        </div>
      </template>
    </div>
  </Dialog>
</template>
