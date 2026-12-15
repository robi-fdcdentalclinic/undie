<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Download, Plus } from 'lucide-vue-next'
import { apiGet, apiPost } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import type { Portfolio, PortfolioHistoryPoint, Project } from '../types'
import QualityGateBadge from '../components/QualityGateBadge.vue'
import RatingBadge from '../components/RatingBadge.vue'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Select from '../components/ui/Select.vue'

const router = useRouter()
const portfolios = ref<Portfolio[]>([])
const allProjects = ref<Project[]>([])
const addProjMap = ref<Record<string, string>>({})
const historyMap = ref<Record<string, PortfolioHistoryPoint[]>>({})

async function load() {
  const [pfRes, prRes] = await Promise.all([
    apiGet<{ portfolios: Portfolio[] }>('/api/portfolios/list'),
    apiGet<{ projects: Project[] }>('/api/projects/search'),
  ])
  portfolios.value = pfRes.portfolios || []
  allProjects.value = prRes.projects || []
  const histEntries = await Promise.all(
    portfolios.value.map(async (pf) => {
      try {
        const res = await apiGet<{ history: PortfolioHistoryPoint[] }>(`/api/portfolios/history?portfolio=${encodeURIComponent(pf.key)}`)
        return [pf.key, res.history || []] as const
      } catch {
        return [pf.key, []] as const
      }
    }),
  )
  historyMap.value = Object.fromEntries(histEntries)
}

async function addProject(portfolioKey: string) {
  const projectKey = addProjMap.value[portfolioKey]
  if (!projectKey) return
  try {
    await apiPost('/api/portfolios/add_project', { portfolio: portfolioKey, project: projectKey })
    addProjMap.value[portfolioKey] = ''
    notify(`Added ${projectKey} to ${portfolioKey}`)
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to add project', 'destructive')
  }
}

async function removeProject(portfolioKey: string, projectKey: string) {
  try {
    await apiPost('/api/portfolios/remove_project', { portfolio: portfolioKey, project: projectKey })
    notify(`Removed ${projectKey}`, 'default')
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to remove project', 'destructive')
  }
}

async function deletePortfolio(key: string) {
  try {
    await apiPost('/api/portfolios/delete', { key })
    notify(`Deleted portfolio "${key}"`, 'default')
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to delete portfolio', 'destructive')
  }
}

function exportExecutiveReport(pf: Portfolio) {
  const blob = new Blob([JSON.stringify(pf, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${pf.key}-executive-report.json`
  a.click()
  URL.revokeObjectURL(url)
}

onMounted(load)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">Portfolios</h1>
        <p class="text-sm text-muted-foreground">Executive rollup across grouped repositories and applications.</p>
      </div>
      <Button @click="router.push('/portfolios/new')">
        <Plus class="h-4 w-4" />
        Create Portfolio
      </Button>
    </div>

    <Card v-if="portfolios.length === 0" class="border-dashed p-12 text-center text-sm text-muted-foreground shadow-none">
      No portfolios created yet. Group projects into portfolios for cross-repo Quality Gate releasability and ratings.
    </Card>

    <Card v-for="pf in portfolios" :key="pf.id" class="space-y-4 p-5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div class="flex items-center gap-2.5">
            <h2 class="text-lg font-bold">{{ pf.name }}</h2>
            <QualityGateBadge :status="pf.status" />
            <Badge v-if="pf.kind === 'application'" variant="outline" class="text-[11px]">Application</Badge>
            <Badge variant="secondary" class="font-mono font-normal">{{ pf.key }}</Badge>
          </div>
          <p v-if="pf.description" class="mt-1 text-xs text-muted-foreground">{{ pf.description }}</p>
        </div>
        <div class="flex items-center gap-2">
          <Button variant="outline" size="xs" @click="exportExecutiveReport(pf)">
            <Download class="h-3.5 w-3.5" />
            Export JSON
          </Button>
          <Button v-if="authState.user?.role === 'admin'" variant="ghost" size="xs" class="text-destructive" @click="deletePortfolio(pf.key)">
            Delete
          </Button>
        </div>
      </div>

      <div class="grid grid-cols-2 gap-3 border-y border-border py-3 sm:grid-cols-6">
        <div>
          <div class="text-base font-bold">{{ pf.metrics.passing_projects ?? 0 }} / {{ pf.metrics.projects ?? 0 }}</div>
          <div class="text-[11px] text-muted-foreground">Projects Passing</div>
        </div>
        <div>
          <div class="text-base font-bold">{{ Math.round(pf.metrics.ncloc ?? 0).toLocaleString() }}</div>
          <div class="text-[11px] text-muted-foreground">Total LOC</div>
        </div>
        <div class="flex items-center gap-2">
          <RatingBadge :value="pf.metrics.reliability_rating" size="sm" />
          <div>
            <div class="text-sm font-semibold">{{ pf.metrics.bugs ?? 0 }}</div>
            <div class="text-[11px] text-muted-foreground">Bugs</div>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <RatingBadge :value="pf.metrics.security_rating" size="sm" />
          <div>
            <div class="text-sm font-semibold">{{ pf.metrics.vulnerabilities ?? 0 }}</div>
            <div class="text-[11px] text-muted-foreground">Vulnerabilities</div>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <RatingBadge :value="pf.metrics.sqale_rating" size="sm" />
          <div>
            <div class="text-sm font-semibold">{{ pf.metrics.code_smells ?? 0 }}</div>
            <div class="text-[11px] text-muted-foreground">Code Smells</div>
          </div>
        </div>
        <div>
          <div class="text-sm font-semibold">{{ (pf.metrics.coverage ?? 0).toFixed(1) }}%</div>
          <div class="text-[11px] text-muted-foreground">Weighted Coverage</div>
        </div>
      </div>

      <div v-if="(historyMap[pf.key] || []).length > 0" class="rounded border border-border bg-muted/20 p-3 text-xs">
        <div class="mb-1.5 font-semibold text-muted-foreground">Issue-Count History Rollup ({{ historyMap[pf.key].length }} snapshots)</div>
        <div class="flex flex-wrap gap-3">
          <span v-for="pt in historyMap[pf.key].slice(-4)" :key="pt.id" class="rounded bg-background px-2 py-1 font-mono">
            {{ new Date(pt.recordedAt).toLocaleDateString() }}: {{ pt.openCount }} open · {{ pt.resolvedCount }} resolved · {{ pt.deferredCount }} deferred
          </span>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div
          v-for="pr in pf.projects"
          :key="pr.id"
          class="inline-flex items-center gap-2 rounded-lg border border-border bg-muted/50 px-2.5 py-1 text-xs"
        >
          <button class="font-medium hover:underline" @click="router.push(`/project/${encodeURIComponent(pr.key)}`)">
            {{ pr.name }}
          </button>
          <QualityGateBadge :status="pr.qualityGateStatus" />
          <button v-if="authState.user?.role === 'admin'" class="text-muted-foreground hover:text-destructive" @click="removeProject(pf.key, pr.key)">×</button>
        </div>

        <div v-if="authState.user?.role === 'admin'" class="flex items-center gap-1.5">
          <Select v-model="addProjMap[pf.key]" class="h-8 text-xs">
            <option value="">+ Add project...</option>
            <option v-for="p in allProjects" :key="p.id" :value="p.key">{{ p.key }}</option>
          </Select>
          <Button size="xs" @click="addProject(pf.key)">Add</Button>
        </div>
      </div>
    </Card>

  </div>
</template>
