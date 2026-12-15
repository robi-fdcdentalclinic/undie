<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { X } from 'lucide-vue-next'
import { apiGet, apiPost, downloadWithAuth } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import { useDebouncedWatch } from '../composables/useDebouncedWatch'
import { useIssueKeyNav } from '../composables/useIssueKeyNav'
import type { Component, Issue, IssueChangelogEntry, IssueFacets, Rule } from '../types'
import SeverityBadge from '../components/SeverityBadge.vue'
import TypeBadge from '../components/TypeBadge.vue'
import CleanCodeBadges from '../components/CleanCodeBadges.vue'
import CodeViewer from '../components/CodeViewer.vue'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'

const route = useRoute()
const router = useRouter()
const issues = ref<Issue[]>([])
const facets = ref<IssueFacets>({ types: {}, severities: {}, statuses: {} })
const total = ref(0)
const filter = ref({ q: '', type: '', severity: '', status: 'OPEN' })
const selected = ref<Issue | null>(null)
const selectedRule = ref<Rule | null>(null)
const changelog = ref<IssueChangelogEntry[]>([])
const selectedIds = ref<Set<string>>(new Set())
const bulkSeverity = ref('')
const bulkAssignee = ref('')
const sourceComp = ref<Component | null>(null)
const sourceLines = ref<string[]>([])
const sourceIssues = ref<Issue[]>([])

const selectedCount = computed(() => selectedIds.value.size)

async function load() {
  const q = new URLSearchParams({ ps: '100' })
  if (filter.value.q) q.set('q', filter.value.q)
  if (filter.value.type) q.set('types', filter.value.type)
  if (filter.value.severity) q.set('severities', filter.value.severity)
  if (filter.value.status) q.set('statuses', filter.value.status)
  const res = await apiGet<{ issues: Issue[]; total: number; facets?: IssueFacets }>(`/api/issues/search?${q.toString()}`)
  issues.value = res.issues || []
  total.value = res.total || 0
  if (res.facets) facets.value = res.facets
  selectedIds.value = new Set()

  const queryIssueId = String(route.query.issue || '')
  const matched =
    (queryIssueId ? issues.value.find((i) => i.id === queryIssueId) : undefined) ||
    (selected.value ? issues.value.find((i) => i.id === selected.value?.id) : undefined) ||
    issues.value[0]

  if (matched) {
    await selectIssue(matched)
  } else if (queryIssueId) {
    await selectIssueById(queryIssueId)
  } else {
    selected.value = null
    if (route.query.issue !== undefined) {
      const nextQuery = { ...route.query }
      delete nextQuery.issue
      router.replace({ query: nextQuery })
    }
  }
}

function clearFilters() {
  filter.value = { q: '', type: '', severity: '', status: 'OPEN' }
  load()
}

useDebouncedWatch(() => filter.value.q, load, 250)
useIssueKeyNav(issues, selected, selectIssue)

function setTypeFilter(val: string) {
  filter.value.type = val
  load()
}

function setStatusFilter(val: string) {
  filter.value.status = val
  load()
}

function toggleHighSeverity() {
  filter.value.severity = filter.value.severity === 'BLOCKER,CRITICAL' ? '' : 'BLOCKER,CRITICAL'
  load()
}

function toggleChecked(id: string) {
  const next = new Set(selectedIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selectedIds.value = next
}

function toggleAll() {
  if (selectedIds.value.size === issues.value.length) {
    selectedIds.value = new Set()
  } else {
    selectedIds.value = new Set(issues.value.map((i) => i.id))
  }
}

async function runBulk(payload: { transition?: string; severity?: string; assignee?: string; setAssignee?: boolean }) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  if (selectedIds.value.size === 0) return
  try {
    await apiPost('/api/issues/bulk_change', {
      issues: Array.from(selectedIds.value),
      ...payload,
    })
    notify(`Updated ${selectedIds.value.size} issue(s)`)
    bulkSeverity.value = ''
    bulkAssignee.value = ''
    await load()
  } catch (e: any) {
    notify(e.message || 'Bulk update failed', 'destructive')
  }
}

async function exportIssues(format: 'csv' | 'sarif') {
  try {
    const qs = `format=${format}&statuses=${encodeURIComponent(filter.value.status)}&types=${encodeURIComponent(filter.value.type)}&severities=${encodeURIComponent(filter.value.severity)}&q=${encodeURIComponent(filter.value.q)}`
    await downloadWithAuth(`/api/issues/export?${qs}`, format === 'sarif' ? 'undie-issues.sarif.json' : 'undie-issues.csv')
  } catch (e: any) {
    notify(e.message || 'Export failed', 'destructive')
  }
}

async function selectIssueById(id: string) {
  try {
    const detail = await apiGet<{ issue: Issue; changelog: IssueChangelogEntry[]; rule: Rule | null }>(`/api/issues/show?issue=${encodeURIComponent(id)}`)
    await selectIssue(detail.issue, false)
  } catch {
    selected.value = null
  }
}

async function selectIssue(iss: Issue, syncQuery = true) {
  selected.value = iss
  if (syncQuery && String(route.query.issue || '') !== iss.id) {
    router.replace({ query: { ...route.query, issue: iss.id } })
  }
  const [detail, src] = await Promise.all([
    apiGet<{ issue: Issue; changelog: IssueChangelogEntry[]; rule: Rule | null }>(`/api/issues/show?issue=${iss.id}`),
    iss.projectKey && iss.filePath
      ? apiGet<{ component: Component; lines: string[]; issues: Issue[] }>(
          `/api/sources/show?project=${encodeURIComponent(iss.projectKey)}&file=${encodeURIComponent(iss.filePath)}`,
        ).catch(() => null)
      : Promise.resolve(null),
  ])
  selected.value = detail.issue
  changelog.value = detail.changelog || []
  selectedRule.value = detail.rule || null
  if (src) {
    sourceComp.value = src.component
    sourceLines.value = src.lines || []
    sourceIssues.value = src.issues || []
  } else {
    sourceComp.value = null
    sourceLines.value = []
    sourceIssues.value = []
  }
}

watch(
  () => route.query.issue,
  (qId) => {
    const id = String(qId || '')
    if (!id || id === selected.value?.id) return
    const hit = issues.value.find((i) => i.id === id)
    if (hit) {
      selectIssue(hit, false)
    } else {
      selectIssueById(id)
    }
  },
)

async function transition(tr: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  if (!selected.value) return
  try {
    const res = await apiPost<{ issue: Issue }>('/api/issues/do_transition', {
      issue: selected.value.id,
      transition: tr,
    })
    notify(`Issue updated (${res.issue.status})`)
    await selectIssue(res.issue)
    await load()
  } catch (e: any) {
    notify(e.message || 'Transition failed', 'destructive')
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">All Issues ({{ total }})</h1>
        <p class="text-sm text-muted-foreground">Filter with one click, review source lines, or bulk-triage across projects.</p>
      </div>
      <div class="flex items-center gap-2">
        <Button variant="outline" size="sm" @click="exportIssues('csv')">Export CSV</Button>
        <Button variant="outline" size="sm" @click="exportIssues('sarif')">Export SARIF</Button>
      </div>
    </div>

    <!-- 1-Click Filter Bar -->
    <Card class="space-y-2.5 p-3">
      <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-[220px] flex-1">
          <Input v-model="filter.q" placeholder="Search by message, file path, or rule (live)..." class="pr-8" />
          <button
            v-if="filter.q"
            type="button"
            class="absolute right-2.5 top-2.5 text-muted-foreground hover:text-foreground cursor-pointer"
            title="Clear search"
            @click="filter.q = ''"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
        <Button
          v-if="filter.q || filter.type || filter.severity || filter.status !== 'OPEN'"
          variant="ghost"
          size="sm"
          @click="clearFilters"
        >
          Reset Filters
        </Button>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div class="flex flex-wrap items-center gap-1.5">
          <Button :variant="filter.type === '' ? 'default' : 'outline'" size="xs" @click="setTypeFilter('')">All Types</Button>
          <Button :variant="filter.type === 'BUG' ? 'default' : 'outline'" size="xs" @click="setTypeFilter('BUG')">
            Bugs ({{ facets.types.BUG ?? 0 }})
          </Button>
          <Button :variant="filter.type === 'VULNERABILITY' ? 'default' : 'outline'" size="xs" @click="setTypeFilter('VULNERABILITY')">
            Vulnerabilities ({{ facets.types.VULNERABILITY ?? 0 }})
          </Button>
          <Button :variant="filter.type === 'CODE_SMELL' ? 'default' : 'outline'" size="xs" @click="setTypeFilter('CODE_SMELL')">
            Code Smells ({{ facets.types.CODE_SMELL ?? 0 }})
          </Button>
          <Button
            :variant="filter.severity === 'BLOCKER,CRITICAL' ? 'destructive' : 'outline'"
            size="xs"
            @click="toggleHighSeverity"
          >
            Blocker & Critical ({{ (facets.severities.BLOCKER ?? 0) + (facets.severities.CRITICAL ?? 0) }})
          </Button>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          <Button :variant="filter.status === 'OPEN' ? 'default' : 'outline'" size="xs" @click="setStatusFilter('OPEN')">
            Open ({{ facets.statuses.OPEN ?? 0 }})
          </Button>
          <Button :variant="filter.status === 'CONFIRMED' ? 'default' : 'outline'" size="xs" @click="setStatusFilter('CONFIRMED')">
            Confirmed ({{ facets.statuses.CONFIRMED ?? 0 }})
          </Button>
          <Button :variant="filter.status === 'RESOLVED' ? 'default' : 'outline'" size="xs" @click="setStatusFilter('RESOLVED')">
            Resolved ({{ facets.statuses.RESOLVED ?? 0 }})
          </Button>
          <Button :variant="filter.status === 'DEFERRED' ? 'default' : 'outline'" size="xs" @click="setStatusFilter('DEFERRED')">
            Deferred ({{ facets.statuses.DEFERRED ?? 0 }})
          </Button>
          <Button :variant="filter.status === '' ? 'default' : 'outline'" size="xs" @click="setStatusFilter('')">All</Button>
        </div>
      </div>
    </Card>

    <Card v-if="selectedCount > 0" class="flex flex-wrap items-center gap-2 border-primary/20 bg-accent/60 px-3 py-2 text-xs">
      <span class="font-semibold">{{ selectedCount }} selected:</span>
      <Button variant="outline" size="xs" @click="runBulk({ transition: 'confirm' })">Confirm</Button>
      <Button variant="outline" size="xs" @click="runBulk({ transition: 'defer' })">Defer</Button>
      <Button size="xs" @click="runBulk({ transition: 'resolve' })">Resolve</Button>
      <Button variant="secondary" size="xs" @click="runBulk({ transition: 'falsepositive' })">False Positive</Button>
      <Select v-model="bulkSeverity" class="h-7 text-xs" @change="bulkSeverity && runBulk({ severity: bulkSeverity })">
        <option value="">Set Severity...</option>
        <option value="BLOCKER">BLOCKER</option>
        <option value="CRITICAL">CRITICAL</option>
        <option value="MAJOR">MAJOR</option>
        <option value="MINOR">MINOR</option>
        <option value="INFO">INFO</option>
      </Select>
      <Input v-model="bulkAssignee" placeholder="Assignee login" class="h-7 w-32 text-xs" />
      <Button size="xs" @click="runBulk({ assignee: bulkAssignee, setAssignee: true })">Assign</Button>
    </Card>

    <div class="grid gap-4 lg:grid-cols-12">
      <div class="space-y-2 lg:col-span-5">
        <div v-if="issues.length" class="flex items-center justify-between px-1 text-xs text-muted-foreground">
          <label class="flex cursor-pointer items-center gap-2">
            <input type="checkbox" :checked="selectedCount > 0 && selectedCount === issues.length" @change="toggleAll" />
            <span>Select all visible ({{ issues.length }})</span>
          </label>
          <span class="hidden text-[11px] sm:inline">Navigate: <kbd class="rounded border border-border px-1">j</kbd>/<kbd class="rounded border border-border px-1">k</kbd></span>
        </div>
        <Card v-if="issues.length === 0" class="p-8 text-center text-sm text-muted-foreground">
          No matching issues — try clearing filters above.
        </Card>
        <Card
          v-for="iss in issues"
          :key="iss.id"
          class="cursor-pointer p-3.5 transition-colors"
          :class="selected?.id === iss.id ? 'border-primary bg-accent/50' : 'hover:border-foreground/30'"
          @click="selectIssue(iss)"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-1.5">
              <input type="checkbox" :checked="selectedIds.has(iss.id)" @click.stop="toggleChecked(iss.id)" />
              <TypeBadge :type="iss.issueType" />
              <SeverityBadge :severity="iss.severity" />
            </div>
            <Button
              v-if="iss.projectKey"
              variant="link"
              size="xs"
              class="h-auto p-0"
              @click.stop="router.push(`/project/${encodeURIComponent(iss.projectKey)}`)"
            >
              {{ iss.projectKey }}
            </Button>
          </div>
          <div class="mt-1.5 text-sm font-medium">{{ iss.message }}</div>
          <div class="mt-1 flex flex-wrap items-center justify-between gap-2 font-mono text-[11px] text-muted-foreground">
            <span class="truncate">{{ iss.filePath }}<span v-if="iss.line">:{{ iss.line }}</span> · {{ iss.ruleKey }}</span>
            <span v-if="iss.assigneeLogin || iss.author" class="font-sans text-[10px]">
              {{ iss.assigneeLogin ? `@${iss.assigneeLogin}` : iss.author }}
            </span>
          </div>
        </Card>
      </div>

      <div class="space-y-4 lg:col-span-7">
        <Card v-if="!selected" class="border-dashed p-12 text-center text-sm text-muted-foreground shadow-none">
          Click any issue on the left to inspect its source line, remediation guide, and quick actions.
        </Card>
        <template v-else>
          <Card class="space-y-3 p-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-2">
                <TypeBadge :type="selected.issueType" />
                <SeverityBadge :severity="selected.severity" />
                <Badge variant="secondary">{{ selected.status }}</Badge>
                <CleanCodeBadges :attribute="selected.cleanCodeAttribute" :impacts="selected.impacts" />
              </div>
              <div class="flex flex-wrap gap-1.5">
                <Button size="xs" @click="transition('resolve')">Mark Fixed</Button>
                <Button variant="outline" size="xs" @click="transition('confirm')">Confirm</Button>
                <Button variant="secondary" size="xs" @click="transition('falsepositive')">Ignore (FP)</Button>
                <Button variant="outline" size="xs" @click="transition('defer')">Defer</Button>
                <Button variant="ghost" size="xs" @click="transition('wontfix')">Won't Fix</Button>
              </div>
            </div>
            <h3 class="text-base font-semibold">{{ selected.message }}</h3>
            <div v-if="selected.author || selected.assigneeLogin" class="flex gap-3 text-xs text-muted-foreground">
              <span v-if="selected.author">Author: {{ selected.author }}</span>
              <span v-if="selected.assigneeLogin">Assignee: @{{ selected.assigneeLogin }}</span>
            </div>
          </Card>

          <CodeViewer
            v-if="selected.filePath"
            :file-path="selected.filePath"
            :language="sourceComp?.language"
            :lines="sourceLines"
            :issues="sourceIssues"
            :covered-lines="sourceComp?.coveredLines"
            :uncovered-lines="sourceComp?.uncoveredLines"
            :duplicated-lines="sourceComp?.duplicatedLines"
            :duplicated-blocks="sourceComp?.duplicatedBlocks"
            :complexity="sourceComp?.measures?.complexity"
            :highlight-line="selected.line"
          />

          <Card v-if="selectedRule && (selectedRule.whyIssue || selectedRule.howToFix || selectedRule.description)" class="space-y-2 p-4 text-xs">
            <div class="font-semibold">Rule Reference — {{ selectedRule.name }} ({{ selectedRule.key }})</div>
            <p v-if="selectedRule.description" class="text-muted-foreground">{{ selectedRule.description }}</p>
            <div v-if="selectedRule.whyIssue"><span class="font-semibold">Why is this an issue?</span> {{ selectedRule.whyIssue }}</div>
            <div v-if="selectedRule.howToFix"><span class="font-semibold">How to fix:</span> {{ selectedRule.howToFix }}</div>
          </Card>

          <Card v-if="changelog.length > 0" class="space-y-2 p-4 text-xs">
            <div class="font-semibold">Activity Changelog</div>
            <div v-for="ch in changelog" :key="ch.id" class="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-1.5 last:border-none">
              <span>
                <strong class="font-mono">{{ ch.actorLogin }}</strong> changed <code>{{ ch.field }}</code>
                <span v-if="ch.oldValue"> from <code>{{ ch.oldValue }}</code></span>
                to <code>{{ ch.newValue || '(empty)' }}</code>
              </span>
              <span class="text-muted-foreground">{{ new Date(ch.createdAt).toLocaleString() }}</span>
            </div>
          </Card>
        </template>
      </div>
    </div>
  </div>
</template>
