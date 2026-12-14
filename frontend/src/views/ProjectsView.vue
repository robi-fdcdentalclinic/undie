<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Plus, Search, Upload, FolderGit2, X } from 'lucide-vue-next'
import { apiGet } from '../api/client'
import { useDebouncedWatch } from '../composables/useDebouncedWatch'
import type { Project } from '../types'
import QualityGateBadge from '../components/QualityGateBadge.vue'
import RatingBadge from '../components/RatingBadge.vue'
import QuickScanModal from '../components/QuickScanModal.vue'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Alert from '../components/ui/Alert.vue'

const router = useRouter()
const projects = ref<Project[]>([])
const loading = ref(false)
const query = ref('')
const qgFilter = ref('')
const error = ref('')

const showScan = ref(false)

const summary = ref({ total: 0, passing: 0, failing: 0, openIssues: 0 })

function computeSummary(list: Project[]) {
  let passing = 0
  let failing = 0
  let openIssues = 0
  for (const p of list) {
    if (p.qualityGateStatus === 'OK') passing++
    if (p.qualityGateStatus === 'ERROR') failing++
    openIssues += (p.metrics?.bugs ?? 0) + (p.metrics?.vulnerabilities ?? 0) + (p.metrics?.code_smells ?? 0)
  }
  return { total: list.length, passing, failing, openIssues }
}

async function loadProjects() {
  loading.value = true
  error.value = ''
  try {
    const params = new URLSearchParams()
    if (query.value.trim()) params.set('q', query.value.trim())
    if (qgFilter.value) params.set('qualityGateStatus', qgFilter.value)
    const res = await apiGet<{ projects: Project[] }>(`/api/projects/search?${params.toString()}`)
    projects.value = res.projects || []
    if (!query.value.trim() && !qgFilter.value) {
      summary.value = computeSummary(projects.value)
    }
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

useDebouncedWatch(query, loadProjects, 250)
watch([qgFilter], loadProjects)
onMounted(loadProjects)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">Projects</h1>
        <p class="text-sm text-muted-foreground">Pick a repository to review findings, browse code, or upload a new scan.</p>
      </div>
      <div class="flex items-center gap-2">
        <Button variant="outline" @click="showScan = true">
          <Upload class="h-4 w-4" />
          Scan / Upload SARIF
        </Button>
        <Button @click="router.push('/projects/new')">
          <Plus class="h-4 w-4" />
          New Project
        </Button>
      </div>
    </div>

    <!-- Clickable Summary Strip -->
    <div class="grid gap-3 sm:grid-cols-4">
      <Card
        class="cursor-pointer p-4 transition-colors hover:border-foreground/30"
        :class="qgFilter === '' ? 'ring-1 ring-primary/30' : ''"
        @click="qgFilter = ''"
      >
        <div class="text-xs text-muted-foreground">Total Projects</div>
        <div class="mt-1 text-2xl font-bold">{{ summary.total }}</div>
      </Card>
      <Card
        class="cursor-pointer p-4 transition-colors hover:border-emerald-500/50"
        :class="qgFilter === 'OK' ? 'border-emerald-500 ring-1 ring-emerald-500/30' : ''"
        @click="qgFilter = qgFilter === 'OK' ? '' : 'OK'"
      >
        <div class="text-xs text-muted-foreground">Passing Quality Gate</div>
        <div class="mt-1 text-2xl font-bold text-emerald-600 dark:text-emerald-400">{{ summary.passing }}</div>
      </Card>
      <Card
        class="cursor-pointer p-4 transition-colors hover:border-rose-500/50"
        :class="qgFilter === 'ERROR' ? 'border-rose-500 ring-1 ring-rose-500/30' : ''"
        @click="qgFilter = qgFilter === 'ERROR' ? '' : 'ERROR'"
      >
        <div class="text-xs text-muted-foreground">Needs Attention</div>
        <div class="mt-1 text-2xl font-bold text-rose-600 dark:text-rose-400">{{ summary.failing }}</div>
      </Card>
      <Card class="cursor-pointer p-4 transition-colors hover:border-foreground/30" @click="router.push('/issues')">
        <div class="text-xs text-muted-foreground">Active Findings →</div>
        <div class="mt-1 text-2xl font-bold">{{ summary.openIssues }}</div>
      </Card>
    </div>

    <!-- Instant Search + 1-click Status Pills -->
    <Card class="flex flex-wrap items-center justify-between gap-3 p-3">
      <div class="relative min-w-[220px] flex-1">
        <Search class="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
        <Input
          v-model="query"
          placeholder="Search projects by name or key (live)..."
          class="pl-9 pr-8"
        />
        <button
          v-if="query"
          type="button"
          class="absolute right-2.5 top-2.5 text-muted-foreground hover:text-foreground cursor-pointer"
          title="Clear search"
          @click="query = ''"
        >
          <X class="h-4 w-4" />
        </button>
      </div>
      <div class="flex flex-wrap items-center gap-1.5">
        <Button
          v-for="pill in [
            { val: '', label: 'All' },
            { val: 'OK', label: 'Passing' },
            { val: 'ERROR', label: 'Failing' },
            { val: 'NONE', label: 'Unscanned' },
          ]"
          :key="pill.val"
          :variant="qgFilter === pill.val ? 'default' : 'outline'"
          size="xs"
          @click="qgFilter = pill.val"
        >
          {{ pill.label }}
        </Button>
      </div>
    </Card>

    <Alert v-if="error" variant="destructive">{{ error }}</Alert>

    <div v-if="loading" class="py-12 text-center text-sm text-muted-foreground">Loading projects...</div>

    <Card v-else-if="projects.length === 0" class="border-dashed p-8 shadow-none sm:p-10">
      <div class="mx-auto max-w-2xl text-center">
        <FolderGit2 class="mx-auto h-10 w-10 text-muted-foreground" />
        <h3 class="mt-3 text-lg font-semibold">Connect your first repository</h3>
        <p class="mt-1 text-sm text-muted-foreground">
          Choose how you want to feed SARIF findings, coverage, and source metrics into Undie.
        </p>
      </div>
      <div class="mx-auto mt-6 grid max-w-3xl gap-3 sm:grid-cols-3 text-left text-xs">
        <div class="rounded-lg border border-border bg-muted/30 p-4 space-y-2">
          <div class="font-semibold text-sm">1. GitHub Actions</div>
          <p class="text-muted-foreground">Run <code>undie-scanner</code> automatically on pushes and PRs with Quality Gate summaries.</p>
          <Button size="xs" @click="showScan = true">Get Workflow YAML</Button>
        </div>
        <div class="rounded-lg border border-border bg-muted/30 p-4 space-y-2">
          <div class="font-semibold text-sm">2. CLI or SARIF Upload</div>
          <p class="text-muted-foreground">Run locally with <code>.undie.yaml</code> or drag-and-drop a SARIF 2.1.0 report directly.</p>
          <Button size="xs" variant="outline" @click="showScan = true">Open Scan Wizard</Button>
        </div>
        <div class="rounded-lg border border-border bg-muted/30 p-4 space-y-2">
          <div class="font-semibold text-sm">3. Manual Project</div>
          <p class="text-muted-foreground">Pre-configure visibility, permissions, and Quality Gate before the first CI run.</p>
          <Button size="xs" variant="outline" @click="router.push('/projects/new')">Create Project</Button>
        </div>
      </div>
    </Card>

    <div v-else class="grid gap-4">
      <Card
        v-for="proj in projects"
        :key="proj.id"
        class="cursor-pointer p-5 transition-colors hover:border-foreground/30"
        @click="router.push(`/project/${encodeURIComponent(proj.key)}`)"
      >
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div class="flex flex-wrap items-center gap-2.5">
              <h2 class="text-lg font-semibold hover:underline">{{ proj.name }}</h2>
              <QualityGateBadge :status="proj.qualityGateStatus" />
              <Badge variant="secondary" class="font-mono font-normal">{{ proj.key }}</Badge>
              <Badge v-if="proj.visibility === 'private'" variant="outline">Private</Badge>
            </div>
            <p class="mt-1 text-xs text-muted-foreground">
              Branch <span class="font-medium text-foreground">{{ proj.defaultBranch }}</span>
              · Gate <span class="font-medium text-foreground">{{ proj.qualityGateName || 'Undie way' }}</span>
              <span v-if="proj.lastAnalysisAt"> · Updated {{ new Date(proj.lastAnalysisAt).toLocaleString() }}</span>
            </p>
          </div>
          <div class="text-right text-xs text-muted-foreground">
            <span class="text-base font-semibold text-foreground">{{ Math.round(proj.metrics?.ncloc ?? 0).toLocaleString() }}</span>
            LOC
          </div>
        </div>

        <div class="mt-4 grid grid-cols-2 gap-3 border-t border-border pt-4 sm:grid-cols-6">
          <div class="flex items-center gap-2">
            <RatingBadge :value="proj.metrics?.reliability_rating" size="sm" />
            <div>
              <div class="text-sm font-semibold">{{ proj.metrics?.bugs ?? 0 }}</div>
              <div class="text-[11px] text-muted-foreground">Bugs</div>
            </div>
          </div>
          <div class="flex items-center gap-2">
            <RatingBadge :value="proj.metrics?.security_rating" size="sm" />
            <div>
              <div class="text-sm font-semibold">{{ proj.metrics?.vulnerabilities ?? 0 }}</div>
              <div class="text-[11px] text-muted-foreground">Vulnerabilities</div>
            </div>
          </div>
          <div class="flex items-center gap-2">
            <RatingBadge :value="proj.metrics?.sqale_rating" size="sm" />
            <div>
              <div class="text-sm font-semibold">{{ proj.metrics?.code_smells ?? 0 }}</div>
              <div class="text-[11px] text-muted-foreground">Code Smells</div>
            </div>
          </div>
          <div>
            <div class="text-sm font-semibold">{{ proj.metrics?.security_hotspots_to_review ?? 0 }}</div>
            <div class="text-[11px] text-muted-foreground">Hotspots</div>
          </div>
          <div>
            <div class="text-sm font-semibold">{{ (proj.metrics?.coverage ?? 0).toFixed(1) }}%</div>
            <div class="text-[11px] text-muted-foreground">Coverage</div>
          </div>
          <div>
            <div class="text-sm font-semibold">{{ (proj.metrics?.duplicated_lines_density ?? 0).toFixed(1) }}%</div>
            <div class="text-[11px] text-muted-foreground">Duplications</div>
          </div>
        </div>
      </Card>
    </div>

    <QuickScanModal :open="showScan" @update:open="showScan = $event" @submitted="loadProjects" />
  </div>
</template>
