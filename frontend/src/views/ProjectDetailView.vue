<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { Copy, Upload, X } from 'lucide-vue-next'
import { apiGet, apiPost, downloadWithAuth, getStoredToken } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import { useDebouncedWatch } from '../composables/useDebouncedWatch'
import { useIssueKeyNav } from '../composables/useIssueKeyNav'
import type {
  Analysis,
  ArchOrgModel,
  BranchComparison,
  CBOMReport,
  CETask,
  Component,
  CWETop25Report,
  Issue,
  IssueChangelogEntry,
  IssueComment,
  IssueFacets,
  MeasureHistoryPoint,
  Project,
  ProjectBranch,
  ProjectGroupPermission,
  ProjectPermission,
  ProjectQualityProfileAssignment,
  QualityGate,
  QualityProfile,
  ResolutionHistory,
  SCAAlert,
  SCATTRPoint,
  Rule,
} from '../types'
import QualityGateBadge from '../components/QualityGateBadge.vue'
import RatingBadge from '../components/RatingBadge.vue'
import SeverityBadge from '../components/SeverityBadge.vue'
import TypeBadge from '../components/TypeBadge.vue'
import CleanCodeBadges from '../components/CleanCodeBadges.vue'
import CodeViewer from '../components/CodeViewer.vue'
import FileTree from '../components/FileTree.vue'
import TrendChart from '../components/TrendChart.vue'
import QuickScanModal from '../components/QuickScanModal.vue'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'
import Alert from '../components/ui/Alert.vue'

const projectTabs = [
  { id: 'overview', label: 'Overview' },
  { id: 'issues', label: 'Issues' },
  { id: 'hotspots', label: 'Security Hotspots' },
  { id: 'code', label: 'Code & Measures' },
  { id: 'compliance', label: 'Security & Compliance' },
  { id: 'activity', label: 'Activity & Tasks' },
  { id: 'permissions', label: 'Permissions' },
] as const
type ProjectTab = (typeof projectTabs)[number]['id']

const route = useRoute()
const router = useRouter()
const projectKey = computed(() => String(route.params.key || ''))
const tab = computed<ProjectTab>({
  get() {
    const t = String(route.params.tab || 'overview')
    return projectTabs.some((item) => item.id === t) ? (t as ProjectTab) : 'overview'
  },
  set(next) {
    if (next === tab.value) return
    router.push(`/project/${encodeURIComponent(projectKey.value)}/${next}`)
  },
})
const selectedBranch = ref('')

const project = ref<Project | null>(null)
const branches = ref<ProjectBranch[]>([])
const measures = ref<Record<string, number>>({})
const latestAnalysis = ref<Analysis | null>(null)
const analyses = ref<Analysis[]>([])
const history = ref<MeasureHistoryPoint[]>([])
const compareTarget = ref('')
const comparison = ref<BranchComparison | null>(null)
const qualityGates = ref<QualityGate[]>([])
const allProfiles = ref<QualityProfile[]>([])
const projectProfiles = ref<ProjectQualityProfileAssignment[]>([])
const newCodeForm = ref({ type: 'PREVIOUS_VERSION', value: '' })
const sseConnected = ref(false)
const showScan = ref(false)
const error = ref('')
const windowOrigin = computed(() => window.location.origin)
const badgeMarkdown = computed(() => {
  if (!project.value) return ''
  return `[![Quality Gate](${windowOrigin.value}/api/project_badges/measure?project=${encodeURIComponent(project.value.key)}&metric=alert_status)](${windowOrigin.value}/project/${encodeURIComponent(project.value.key)})`
})

const issues = ref<Issue[]>([])
const issueFacets = ref<IssueFacets>({ types: {}, severities: {}, statuses: {} })
const issueFilter = ref({ type: '', severity: '', status: '', q: '' })
const selectedIssue = ref<Issue | null>(null)
const selectedIssueRule = ref<Rule | null>(null)
const issueChangelog = ref<IssueChangelogEntry[]>([])
const issueComments = ref<IssueComment[]>([])
const commentText = ref('')
const hotspots = ref<Issue[]>([])
const selectedHotspot = ref<Issue | null>(null)

const sourceComp = ref<Component | null>(null)
const sourceLines = ref<string[]>([])
const sourceIssues = ref<Issue[]>([])
const components = ref<Component[]>([])
const ceTasks = ref<CETask[]>([])
const permissions = ref<ProjectPermission[]>([])
const groupPermissions = ref<ProjectGroupPermission[]>([])
const permForm = ref({ login: '', permission: 'browse' })
const groupPermForm = ref({ group: '', permission: 'browse' })
const complianceWindowDays = ref(30)
const resolutionHistory = ref<ResolutionHistory | null>(null)
const cweTop25 = ref<CWETop25Report | null>(null)
const scaAlerts = ref<SCAAlert[]>([])
const cbomReports = ref<CBOMReport[]>([])
const scaTtrHistory = ref<SCATTRPoint[]>([])
const archModels = ref<ArchOrgModel[]>([])

let eventSource: EventSource | null = null

async function loadOverview() {
  error.value = ''
  try {
    const q = new URLSearchParams({ project: projectKey.value })
    if (selectedBranch.value) q.set('branch', selectedBranch.value)
    const [ov, qgRes, histRes] = await Promise.all([
      apiGet<{
        project: Project
        branch: ProjectBranch
        branches: ProjectBranch[]
        measures: Record<string, number>
        latestAnalysis: Analysis | null
        analyses: Analysis[]
      }>(`/api/projects/overview?${q.toString()}`),
      apiGet<{ qualitygates: QualityGate[] }>('/api/qualitygates/list'),
      apiGet<{ history: MeasureHistoryPoint[] }>(`/api/measures/history?${q.toString()}`),
    ])
    project.value = ov.project
    newCodeForm.value = {
      type: ov.project.newCodePeriodType || 'PREVIOUS_VERSION',
      value: ov.project.newCodePeriodValue || '',
    }
    branches.value = ov.branches || []
    if (!selectedBranch.value && ov.branch) selectedBranch.value = ov.branch.name
    if (branches.value.length > 1) {
      const other = branches.value.find((b) => b.name !== selectedBranch.value)
      if (!compareTarget.value || compareTarget.value === selectedBranch.value) {
        compareTarget.value = other?.name || ''
      }
    } else {
      compareTarget.value = ''
      comparison.value = null
    }
    measures.value = ov.measures || {}
    latestAnalysis.value = ov.latestAnalysis
    analyses.value = ov.analyses || []
    qualityGates.value = qgRes.qualitygates || []
    history.value = histRes.history || []
    if (compareTarget.value && selectedBranch.value && compareTarget.value !== selectedBranch.value) {
      await loadBranchComparison()
    } else {
      comparison.value = null
    }
  } catch (e: any) {
    error.value = e.message
  }
}

async function loadBranchComparison() {
  if (!selectedBranch.value || !compareTarget.value || selectedBranch.value === compareTarget.value) {
    comparison.value = null
    return
  }
  try {
    const res = await apiGet<{ comparison: BranchComparison }>(
      `/api/project_branches/compare?project=${encodeURIComponent(projectKey.value)}&source=${encodeURIComponent(selectedBranch.value)}&target=${encodeURIComponent(compareTarget.value)}`,
    )
    comparison.value = res.comparison
  } catch {
    comparison.value = null
  }
}

async function deleteSelectedBranch() {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  const active = branches.value.find((b) => b.name === selectedBranch.value)
  if (!active || active.isMain) return
  try {
    await apiPost('/api/project_branches/delete', {
      project: projectKey.value,
      branch: active.name,
    })
    notify(`Deleted branch ${active.name}`)
    selectedBranch.value = ''
    comparison.value = null
    await loadOverview()
  } catch (e: any) {
    notify(e.message || 'Delete branch failed', 'destructive')
  }
}

async function saveNewCodePeriod() {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  try {
    await apiPost('/api/projects/set_new_code_period', {
      project: projectKey.value,
      type: newCodeForm.value.type,
      value: newCodeForm.value.value,
    })
    notify('New Code period updated')
    await loadOverview()
  } catch (e: any) {
    notify(e.message || 'Update failed', 'destructive')
  }
}

async function loadIssues() {
  const q = new URLSearchParams({ project: projectKey.value, ps: '100' })
  if (selectedBranch.value) q.set('branch', selectedBranch.value)
  if (issueFilter.value.type) q.set('types', issueFilter.value.type)
  if (issueFilter.value.severity) q.set('severities', issueFilter.value.severity)
  if (issueFilter.value.status) q.set('statuses', issueFilter.value.status)
  if (issueFilter.value.q) q.set('q', issueFilter.value.q)
  const res = await apiGet<{ issues: Issue[]; facets?: IssueFacets }>(`/api/issues/search?${q.toString()}`)
  issues.value = res.issues || []
  if (res.facets) issueFacets.value = res.facets

  const queryIssueId = String(route.query.issue || '')
  const matched =
    (queryIssueId ? issues.value.find((i) => i.id === queryIssueId) : undefined) ||
    (selectedIssue.value ? issues.value.find((i) => i.id === selectedIssue.value?.id) : undefined) ||
    issues.value[0]

  if (matched) {
    await selectIssue(matched)
  } else if (queryIssueId) {
    await selectIssueById(queryIssueId)
  } else {
    selectedIssue.value = null
    if (route.query.issue !== undefined) {
      const nextQuery = { ...route.query }
      delete nextQuery.issue
      router.replace({ query: nextQuery })
    }
  }
}

function openFilteredIssues(issueType: string) {
  issueFilter.value = { type: issueType, severity: '', status: 'OPEN', q: '' }
  tab.value = 'issues'
}

async function copyBadgeMarkdown() {
  if (!badgeMarkdown.value) return
  await navigator.clipboard.writeText(badgeMarkdown.value)
  notify('Copied README badge markdown')
}

useDebouncedWatch(() => issueFilter.value.q, loadIssues, 250)
useIssueKeyNav(issues, selectedIssue, selectIssue)

async function selectIssueById(id: string) {
  try {
    const detail = await apiGet<{ issue: Issue; comments: IssueComment[]; changelog: IssueChangelogEntry[]; rule: Rule | null }>(`/api/issues/show?issue=${encodeURIComponent(id)}`)
    await selectIssue(detail.issue, false)
  } catch {
    selectedIssue.value = null
  }
}

async function selectIssue(iss: Issue, syncQuery = true) {
  selectedIssue.value = iss
  if (syncQuery && tab.value === 'issues' && String(route.query.issue || '') !== iss.id) {
    router.replace({ query: { ...route.query, issue: iss.id } })
  }
  const [detail, src] = await Promise.all([
    apiGet<{ issue: Issue; comments: IssueComment[]; changelog: IssueChangelogEntry[]; rule: Rule | null }>(`/api/issues/show?issue=${iss.id}`),
    iss.filePath
      ? apiGet<{ component: Component; lines: string[]; issues: Issue[] }>(
          `/api/sources/show?project=${encodeURIComponent(projectKey.value)}&branch=${encodeURIComponent(selectedBranch.value)}&file=${encodeURIComponent(iss.filePath)}`,
        ).catch(() => null)
      : Promise.resolve(null),
  ])
  selectedIssue.value = detail.issue
  issueComments.value = detail.comments || []
  issueChangelog.value = detail.changelog || []
  selectedIssueRule.value = detail.rule || null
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
    if (!id || id === selectedIssue.value?.id || tab.value !== 'issues') return
    const hit = issues.value.find((i) => i.id === id)
    if (hit) {
      selectIssue(hit, false)
    } else {
      selectIssueById(id)
    }
  },
)

async function exportProjectIssues(format: 'csv' | 'sarif') {
  if (!project.value) return
  try {
    await downloadWithAuth(
      `/api/issues/export?project=${encodeURIComponent(project.value.key)}&format=${format}`,
      `${project.value.key}-issues.${format === 'sarif' ? 'sarif.json' : 'csv'}`,
    )
  } catch (e: any) {
    notify(e.message || 'Export failed', 'destructive')
  }
}

async function doTransition(transition: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  if (!selectedIssue.value) return
  try {
    const res = await apiPost<{ issue: Issue }>('/api/issues/do_transition', {
      issue: selectedIssue.value.id,
      transition,
    })
    notify(`Issue marked ${res.issue.status}`)
    await selectIssue(res.issue)
    await Promise.all([loadIssues(), loadOverview()])
  } catch (e: any) {
    notify(e.message || 'Transition failed', 'destructive')
  }
}

async function addComment() {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  if (!selectedIssue.value || !commentText.value.trim()) return
  try {
    await apiPost('/api/issues/add_comment', {
      issue: selectedIssue.value.id,
      text: commentText.value.trim(),
    })
    commentText.value = ''
    await selectIssue(selectedIssue.value)
  } catch (e: any) {
    notify(e.message || 'Comment failed', 'destructive')
  }
}

async function loadHotspots() {
  const q = new URLSearchParams({ project: projectKey.value, ps: '100' })
  if (selectedBranch.value) q.set('branch', selectedBranch.value)
  const res = await apiGet<{ hotspots: Issue[] }>(`/api/hotspots/search?${q.toString()}`)
  hotspots.value = res.hotspots || []
}

async function selectHotspot(hs: Issue) {
  selectedHotspot.value = hs
  if (hs.filePath) {
    const src = await apiGet<{ component: Component; lines: string[]; issues: Issue[] }>(
      `/api/sources/show?project=${encodeURIComponent(projectKey.value)}&branch=${encodeURIComponent(selectedBranch.value)}&file=${encodeURIComponent(hs.filePath)}`,
    ).catch(() => null)
    if (src) {
      sourceComp.value = src.component
      sourceLines.value = src.lines || []
      sourceIssues.value = src.issues || []
    }
  }
}

async function runProjectAction(fn: () => Promise<void>, successMsg?: string) {
  try {
    await fn()
    if (successMsg) notify(successMsg)
  } catch (e: any) {
    notify(e.message || 'Action failed', 'destructive')
  }
}

async function changeHotspotStatus(status: 'TO_REVIEW' | 'REVIEWED', resolution: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  if (!selectedHotspot.value) return
  await runProjectAction(async () => {
    const res = await apiPost<{ hotspot: Issue }>('/api/hotspots/change_status', {
      hotspot: selectedHotspot.value!.id,
      status,
      resolution,
    })
    selectedHotspot.value = res.hotspot
    await Promise.all([loadHotspots(), loadOverview()])
  }, `Hotspot updated (${status})`)
}

async function loadCodeTree() {
  const q = new URLSearchParams({ project: projectKey.value })
  if (selectedBranch.value) q.set('branch', selectedBranch.value)
  const res = await apiGet<{ components: Component[] }>(`/api/components/tree?${q.toString()}`)
  components.value = res.components || []
}

async function openFile(comp: Component) {
  if (comp.qualifier !== 'FIL') return
  const src = await apiGet<{ component: Component; lines: string[]; issues: Issue[] }>(
    `/api/sources/show?project=${encodeURIComponent(projectKey.value)}&branch=${encodeURIComponent(selectedBranch.value)}&file=${encodeURIComponent(comp.path)}`,
  )
  sourceComp.value = src.component
  sourceLines.value = src.lines || []
  sourceIssues.value = src.issues || []
}

async function loadActivity() {
  const res = await apiGet<{ tasks: CETask[] }>(`/api/ce/activity?project=${encodeURIComponent(projectKey.value)}`)
  ceTasks.value = res.tasks || []
}

async function loadPermissions() {
  try {
    const [pRes, aRes] = await Promise.all([
      apiGet<{ profiles: QualityProfile[] }>('/api/qualityprofiles/search'),
      apiGet<{ assignments: ProjectQualityProfileAssignment[] }>(`/api/qualityprofiles/project?project=${encodeURIComponent(projectKey.value)}`),
    ])
    allProfiles.value = pRes.profiles || []
    projectProfiles.value = aRes.assignments || []
  } catch {
    // ignore
  }
  if (!authState.user) return
  try {
    const [uRes, gRes] = await Promise.all([
      apiGet<{ permissions: ProjectPermission[] }>(`/api/permissions/users?project=${encodeURIComponent(projectKey.value)}`),
      apiGet<{ groupPermissions: ProjectGroupPermission[] }>(`/api/permissions/groups?project=${encodeURIComponent(projectKey.value)}`),
    ])
    permissions.value = uRes.permissions || []
    groupPermissions.value = gRes.groupPermissions || []
  } catch {
    permissions.value = []
    groupPermissions.value = []
  }
}

async function assignProjectProfile(language: string, profileId: string) {
  await runProjectAction(async () => {
    await apiPost('/api/qualityprofiles/select', {
      project: projectKey.value,
      language,
      profileId,
    })
    await loadPermissions()
  }, `Updated ${language.toUpperCase()} Quality Profile`)
}

async function addGroupPermission() {
  if (!groupPermForm.value.group.trim()) return
  await runProjectAction(async () => {
    await apiPost('/api/permissions/add_group', {
      project: projectKey.value,
      group: groupPermForm.value.group.trim(),
      permission: groupPermForm.value.permission,
    })
    groupPermForm.value.group = ''
    await loadPermissions()
  }, 'Granted group permission')
}

async function removeGroupPermission(group: string, permission: string) {
  await runProjectAction(async () => {
    await apiPost('/api/permissions/remove_group', { project: projectKey.value, group, permission })
    await loadPermissions()
  }, 'Removed group permission')
}

async function updateVisibility(visibility: string) {
  await runProjectAction(async () => {
    await apiPost('/api/projects/update_visibility', { project: projectKey.value, visibility })
    await loadOverview()
  }, `Project visibility set to ${visibility}`)
}

async function addPermission() {
  if (!permForm.value.login.trim()) return
  await runProjectAction(async () => {
    await apiPost('/api/permissions/add_user', {
      project: projectKey.value,
      login: permForm.value.login.trim(),
      permission: permForm.value.permission,
    })
    permForm.value.login = ''
    await loadPermissions()
  }, 'Granted user permission')
}

async function removePermission(login: string, permission: string) {
  await runProjectAction(async () => {
    await apiPost('/api/permissions/remove_user', { project: projectKey.value, login, permission })
    await loadPermissions()
  }, 'Removed user permission')
}

async function assignQualityGate(gateId: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  await runProjectAction(async () => {
    await apiPost('/api/qualitygates/select', {
      project: projectKey.value,
      gateId: gateId || null,
    })
    await loadOverview()
  }, 'Updated project Quality Gate')
}

function connectSSE() {
  if (eventSource) eventSource.close()
  const token = getStoredToken()
  const tok = token ? `&token=${encodeURIComponent(token)}` : ''
  eventSource = new EventSource(`/api/ce/events?project=${encodeURIComponent(projectKey.value)}${tok}`)
  eventSource.addEventListener('connected', () => {
    sseConnected.value = true
  })
  eventSource.addEventListener('task_update', async () => {
    await loadOverview()
    if (tab.value === 'activity') await loadActivity()
    if (tab.value === 'issues') await loadIssues()
    if (tab.value === 'hotspots') await loadHotspots()
    if (tab.value === 'code') await loadCodeTree()
  })
  eventSource.onerror = () => {
    sseConnected.value = false
  }
}

async function loadCompliance() {
  const q = new URLSearchParams({ project: projectKey.value })
  if (selectedBranch.value) q.set('branch', selectedBranch.value)
  const rq = new URLSearchParams(q)
  rq.set('windowDays', String(complianceWindowDays.value))
  const [resHist, cweRes, scaRes, cbomRes, ttrRes, archRes] = await Promise.all([
    apiGet<{ resolutionHistory: ResolutionHistory }>(`/api/issues/resolution_history?${rq.toString()}`),
    apiGet<{ report: CWETop25Report }>(`/api/reports/cwe_top25?${q.toString()}`),
    apiGet<{ alerts: SCAAlert[] }>(`/api/sca/alerts?${q.toString()}`),
    apiGet<{ reports: CBOMReport[] }>(`/api/cbom/reports?${q.toString()}`),
    apiGet<{ history: SCATTRPoint[] }>(`/api/sca/ttr_history?${rq.toString()}`),
    apiGet<{ models: ArchOrgModel[] }>(`/api/architecture/models?${q.toString()}`),
  ])
  resolutionHistory.value = resHist.resolutionHistory
  cweTop25.value = cweRes.report
  scaAlerts.value = scaRes.alerts
  cbomReports.value = cbomRes.reports
  scaTtrHistory.value = ttrRes.history || []
  archModels.value = archRes.models || []
}

async function downloadCWETop25PDF() {
  const q = new URLSearchParams({ project: projectKey.value, format: 'pdf' })
  if (selectedBranch.value) q.set('branch', selectedBranch.value)
  await downloadWithAuth(`/api/reports/cwe_top25?${q.toString()}`, `cwe-top25-2025-${projectKey.value}.pdf`)
}

async function loadProjectTab(t: ProjectTab) {
  if (t === 'issues') await loadIssues()
  if (t === 'hotspots') await loadHotspots()
  if (t === 'code') await loadCodeTree()
  if (t === 'compliance') await loadCompliance()
  if (t === 'activity') await loadActivity()
  if (t === 'permissions') await loadPermissions()
}

watch(tab, (t) => loadProjectTab(t), { immediate: true })

watch(() => authState.user, (user) => {
  if (user && tab.value === 'permissions') loadPermissions()
})

watch(projectKey, (key, oldKey) => {
  if (!key || key === oldKey) return
  selectedBranch.value = ''
  loadOverview()
  loadProjectTab(tab.value)
  connectSSE()
})

watch(selectedBranch, async () => {
  await loadOverview()
  if (tab.value === 'issues') await loadIssues()
  if (tab.value === 'hotspots') await loadHotspots()
  if (tab.value === 'code') await loadCodeTree()
})

onMounted(() => {
  loadOverview()
  connectSSE()
})

onBeforeUnmount(() => {
  if (eventSource) eventSource.close()
})
</script>

<template>
  <div class="space-y-6">
    <Alert v-if="error" variant="destructive">{{ error }}</Alert>

    <Card v-if="project" class="p-5">
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div>
          <div class="flex flex-wrap items-center gap-3">
            <h1 class="text-2xl font-bold tracking-tight">{{ project.name }}</h1>
            <QualityGateBadge :status="project.qualityGateStatus" />
            <Badge variant="secondary" class="font-mono font-normal">{{ project.key }}</Badge>
            <Badge :variant="sseConnected ? 'success' : 'secondary'" class="rounded-full text-[10px]">
              <span class="h-1.5 w-1.5 rounded-full" :class="sseConnected ? 'bg-emerald-500' : 'bg-slate-400'" />
              {{ sseConnected ? 'Live' : 'Offline' }}
            </Badge>
          </div>
          <p v-if="project.description" class="mt-1 text-sm text-muted-foreground">{{ project.description }}</p>
        </div>

        <div class="flex flex-wrap items-center gap-3">
          <Button variant="outline" size="xs" @click="showScan = true">
            <Upload class="h-3.5 w-3.5" />
            Scan Project
          </Button>
          <div class="flex items-center gap-1.5 text-xs">
            <span class="text-muted-foreground">Branch:</span>
            <Select v-model="selectedBranch" class="h-8 text-xs">
              <option v-for="b in branches" :key="b.id" :value="b.name">
                {{ b.name }}{{ b.prNumber ? ` (PR #${b.prNumber})` : '' }}
              </option>
            </Select>
            <Button
              v-if="branches.find((b) => b.name === selectedBranch && !b.isMain)"
              variant="outline"
              size="xs"
              class="text-destructive"
              title="Delete non-main branch"
              @click="deleteSelectedBranch"
            >
              Delete
            </Button>
          </div>
          <div class="flex items-center gap-1.5 text-xs">
            <span class="text-muted-foreground">Quality Gate:</span>
            <select
              :value="project.qualityGateId || ''"
              class="h-8 rounded-md border border-input bg-card px-2.5 text-xs font-medium shadow-2xs"
              @change="assignQualityGate(($event.target as HTMLSelectElement).value)"
            >
              <option value="">Default (Undie way)</option>
              <option v-for="g in qualityGates" :key="g.id" :value="g.id">{{ g.name }}</option>
            </select>
          </div>
        </div>
      </div>

      <TabsRoot v-model="tab" class="mt-5">
        <TabsList class="inline-flex h-9 flex-wrap items-center gap-1 rounded-lg bg-muted p-1 text-muted-foreground">
          <TabsTrigger
            v-for="item in projectTabs"
            :key="item.id"
            :value="item.id"
            class="inline-flex cursor-pointer items-center justify-center whitespace-nowrap rounded-md px-3 py-1 text-xs font-medium transition-all data-[state=active]:bg-card data-[state=active]:text-foreground data-[state=active]:shadow-2xs"
          >
            {{ item.label }}
          </TabsTrigger>
        </TabsList>
      </TabsRoot>
    </Card>

    <!-- OVERVIEW TAB -->
    <div v-if="tab === 'overview'" class="space-y-6">
      <Card
        class="p-5"
        :class="
          latestAnalysis?.qualityGateStatus === 'OK'
            ? 'border-emerald-200 bg-emerald-50/70 dark:border-emerald-800 dark:bg-emerald-950/30'
            : latestAnalysis?.qualityGateStatus === 'ERROR'
              ? 'border-rose-200 bg-rose-50/70 dark:border-rose-800 dark:bg-rose-950/30'
              : ''
        "
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div class="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Quality Gate Status</div>
            <div class="mt-1 flex items-center gap-3">
              <span class="text-2xl font-bold">
                {{
                  latestAnalysis?.qualityGateStatus === 'OK'
                    ? 'Passed'
                    : latestAnalysis?.qualityGateStatus === 'ERROR'
                      ? 'Failed'
                      : 'Not Yet Analyzed'
                }}
              </span>
              <span v-if="latestAnalysis" class="text-xs text-muted-foreground">
                Analyzed {{ new Date(latestAnalysis.createdAt).toLocaleString() }}
                <span v-if="latestAnalysis.revision"> · Rev {{ latestAnalysis.revision.slice(0, 8) }}</span>
              </span>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-card px-3 py-1.5 text-xs">
            <span class="font-medium text-muted-foreground">New Code Period:</span>
            <Select v-model="newCodeForm.type" class="h-7 text-xs">
              <option value="PREVIOUS_VERSION">Previous Scan</option>
              <option value="NUMBER_OF_DAYS">Last N Days</option>
              <option value="REFERENCE_BRANCH">Reference Branch</option>
            </Select>
            <Input
              v-if="newCodeForm.type !== 'PREVIOUS_VERSION'"
              v-model="newCodeForm.value"
              :placeholder="newCodeForm.type === 'NUMBER_OF_DAYS' ? '30' : 'main'"
              class="h-7 w-24 text-xs"
            />
            <Button size="xs" @click="saveNewCodePeriod">Save</Button>
          </div>
        </div>

        <div v-if="latestAnalysis?.qualityGateDetails?.length" class="mt-4 overflow-hidden rounded-lg border border-border bg-card">
          <table class="w-full text-left text-xs">
            <thead class="bg-muted/50 text-muted-foreground">
              <tr>
                <th class="px-3 py-2 font-medium">Metric</th>
                <th class="px-3 py-2 font-medium">Condition</th>
                <th class="px-3 py-2 font-medium">Actual</th>
                <th class="px-3 py-2 font-medium">Status</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              <tr v-for="cond in latestAnalysis.qualityGateDetails" :key="cond.metricKey">
                <td class="px-3 py-2 font-mono font-medium">{{ cond.metricKey }}</td>
                <td class="px-3 py-2 text-muted-foreground">{{ cond.operator === 'GT' ? '>' : '<' }} {{ cond.errorThreshold }}</td>
                <td class="px-3 py-2 font-semibold">{{ cond.actualValue }}</td>
                <td class="px-3 py-2"><QualityGateBadge :status="cond.status" /></td>
              </tr>
            </tbody>
          </table>
        </div>
      </Card>

      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card class="cursor-pointer p-5 transition-colors hover:border-foreground/30" @click="openFilteredIssues('BUG')">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold uppercase text-muted-foreground">Reliability (Bugs) →</span>
            <RatingBadge :value="measures.reliability_rating" />
          </div>
          <div class="mt-3 flex items-baseline gap-2">
            <span class="text-3xl font-bold">{{ measures.bugs ?? 0 }}</span>
            <Badge variant="warning">+{{ measures.new_bugs ?? 0 }} new</Badge>
          </div>
        </Card>
        <Card class="cursor-pointer p-5 transition-colors hover:border-foreground/30" @click="openFilteredIssues('VULNERABILITY')">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold uppercase text-muted-foreground">Security (Vulns) →</span>
            <RatingBadge :value="measures.security_rating" />
          </div>
          <div class="mt-3 flex items-baseline gap-2">
            <span class="text-3xl font-bold">{{ measures.vulnerabilities ?? 0 }}</span>
            <Badge variant="warning">+{{ measures.new_vulnerabilities ?? 0 }} new</Badge>
          </div>
        </Card>
        <Card class="cursor-pointer p-5 transition-colors hover:border-foreground/30" @click="openFilteredIssues('CODE_SMELL')">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold uppercase text-muted-foreground">Maintainability →</span>
            <RatingBadge :value="measures.sqale_rating" />
          </div>
          <div class="mt-3 flex items-baseline gap-2">
            <span class="text-3xl font-bold">{{ measures.code_smells ?? 0 }}</span>
            <Badge variant="warning">+{{ measures.new_code_smells ?? 0 }} new</Badge>
          </div>
          <div class="mt-1 text-xs text-muted-foreground">Debt: {{ measures.sqale_index ?? 0 }} min</div>
        </Card>
        <Card class="cursor-pointer p-5 transition-colors hover:border-foreground/30" @click="tab = 'code'">
          <div class="text-xs font-semibold uppercase text-muted-foreground">Coverage & Duplication →</div>
          <div class="mt-3 flex items-baseline gap-4">
            <div>
              <div class="text-2xl font-bold">{{ (measures.coverage ?? 0).toFixed(1) }}%</div>
              <div class="text-xs text-muted-foreground">Coverage</div>
            </div>
            <div>
              <div class="text-2xl font-bold">{{ (measures.duplicated_lines_density ?? 0).toFixed(1) }}%</div>
              <div class="text-xs text-muted-foreground">Duplicated</div>
            </div>
            <div>
              <div class="text-2xl font-bold">{{ measures.complexity ?? 0 }}</div>
              <div class="text-xs text-muted-foreground">Complexity</div>
            </div>
          </div>
        </Card>
      </div>

      <Card v-if="branches.length > 1" class="space-y-3 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="text-xs font-semibold uppercase text-muted-foreground">
            Branch Comparison ({{ selectedBranch }} vs {{ compareTarget || '—' }})
          </div>
          <div class="flex items-center gap-2 text-xs">
            <span class="text-muted-foreground">Compare with:</span>
            <Select v-model="compareTarget" class="h-7 text-xs" @change="loadBranchComparison">
              <option v-for="b in branches.filter((item) => item.name !== selectedBranch)" :key="b.id" :value="b.name">
                {{ b.name }}
              </option>
            </Select>
          </div>
        </div>
        <div v-if="comparison" class="grid gap-2 sm:grid-cols-3 lg:grid-cols-6 text-xs">
          <div
            v-for="m in [
              { key: 'bugs', label: 'Bugs', inv: true },
              { key: 'vulnerabilities', label: 'Vulns', inv: true },
              { key: 'code_smells', label: 'Smells', inv: true },
              { key: 'coverage', label: 'Coverage %', inv: false },
              { key: 'duplicated_lines_density', label: 'Dup %', inv: true },
              { key: 'complexity', label: 'Complexity', inv: true },
            ]"
            :key="m.key"
            class="rounded-md border border-border bg-muted/30 px-3 py-2"
          >
            <div class="text-muted-foreground">{{ m.label }}</div>
            <div class="mt-0.5 flex items-baseline gap-2 font-semibold">
              <span>{{ (comparison.source[m.key] ?? 0).toFixed(m.key.includes('coverage') || m.key.includes('dup') ? 1 : 0) }}</span>
              <span
                class="text-[11px]"
                :class="
                  (comparison.delta[m.key] ?? 0) === 0
                    ? 'text-muted-foreground'
                    : ((comparison.delta[m.key] ?? 0) > 0) !== m.inv
                      ? 'text-emerald-600'
                      : 'text-rose-600'
                "
              >
                {{ (comparison.delta[m.key] ?? 0) > 0 ? '+' : '' }}{{ (comparison.delta[m.key] ?? 0).toFixed(m.key.includes('coverage') || m.key.includes('dup') ? 1 : 0) }}
              </span>
            </div>
          </div>
        </div>
      </Card>

      <TrendChart :history="history" />

      <Card v-if="project" class="space-y-2 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="text-xs font-semibold uppercase text-muted-foreground">README Quality Gate Badge & Exports</div>
          <div class="flex items-center gap-2">
            <Button variant="outline" size="xs" @click="exportProjectIssues('csv')">Export CSV</Button>
            <Button variant="outline" size="xs" @click="exportProjectIssues('sarif')">Export SARIF</Button>
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-3">
          <img :src="`/api/project_badges/measure?project=${encodeURIComponent(project.key)}&metric=alert_status`" alt="Quality Gate Badge" class="h-5" />
          <img :src="`/api/project_badges/measure?project=${encodeURIComponent(project.key)}&metric=coverage`" alt="Coverage Badge" class="h-5" />
          <code class="flex-1 truncate rounded bg-muted px-2 py-1 font-mono text-[11px] text-muted-foreground">
            {{ badgeMarkdown }}
          </code>
          <Button variant="outline" size="xs" @click="copyBadgeMarkdown">
            <Copy class="h-3.5 w-3.5" />
            Copy Markdown
          </Button>
        </div>
      </Card>
    </div>

    <!-- ISSUES TAB -->
    <div v-if="tab === 'issues'" class="space-y-4">
      <Card class="space-y-2.5 p-3">
        <div class="flex flex-wrap items-center gap-2">
          <div class="relative min-w-[220px] flex-1">
            <Input v-model="issueFilter.q" placeholder="Filter message, file, or rule (live)..." class="pr-8" />
            <button
              v-if="issueFilter.q"
              type="button"
              class="absolute right-2.5 top-2.5 text-muted-foreground hover:text-foreground cursor-pointer"
              title="Clear search"
              @click="issueFilter.q = ''"
            >
              <X class="h-4 w-4" />
            </button>
          </div>
          <Button
            v-if="issueFilter.q || issueFilter.type || issueFilter.severity || issueFilter.status"
            variant="ghost"
            size="sm"
            @click="issueFilter = { type: '', severity: '', status: '', q: '' }; loadIssues()"
          >
            Reset Filters
          </Button>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div class="flex flex-wrap items-center gap-1.5">
            <Button :variant="issueFilter.type === '' ? 'default' : 'outline'" size="xs" @click="issueFilter.type = ''; loadIssues()">
              All Types
            </Button>
            <Button :variant="issueFilter.type === 'BUG' ? 'default' : 'outline'" size="xs" @click="issueFilter.type = 'BUG'; loadIssues()">
              Bugs ({{ issueFacets.types.BUG ?? 0 }})
            </Button>
            <Button :variant="issueFilter.type === 'VULNERABILITY' ? 'default' : 'outline'" size="xs" @click="issueFilter.type = 'VULNERABILITY'; loadIssues()">
              Vulnerabilities ({{ issueFacets.types.VULNERABILITY ?? 0 }})
            </Button>
            <Button :variant="issueFilter.type === 'CODE_SMELL' ? 'default' : 'outline'" size="xs" @click="issueFilter.type = 'CODE_SMELL'; loadIssues()">
              Code Smells ({{ issueFacets.types.CODE_SMELL ?? 0 }})
            </Button>
            <Button
              :variant="issueFilter.severity === 'BLOCKER,CRITICAL' ? 'destructive' : 'outline'"
              size="xs"
              @click="issueFilter.severity = issueFilter.severity === 'BLOCKER,CRITICAL' ? '' : 'BLOCKER,CRITICAL'; loadIssues()"
            >
              Blocker & Critical ({{ (issueFacets.severities.BLOCKER ?? 0) + (issueFacets.severities.CRITICAL ?? 0) }})
            </Button>
          </div>

          <div class="flex flex-wrap items-center gap-1.5">
            <Button :variant="issueFilter.status === '' ? 'default' : 'outline'" size="xs" @click="issueFilter.status = ''; loadIssues()">
              All
            </Button>
            <Button :variant="issueFilter.status === 'OPEN' ? 'default' : 'outline'" size="xs" @click="issueFilter.status = 'OPEN'; loadIssues()">
              Open ({{ issueFacets.statuses.OPEN ?? 0 }})
            </Button>
            <Button :variant="issueFilter.status === 'CONFIRMED' ? 'default' : 'outline'" size="xs" @click="issueFilter.status = 'CONFIRMED'; loadIssues()">
              Confirmed ({{ issueFacets.statuses.CONFIRMED ?? 0 }})
            </Button>
            <Button :variant="issueFilter.status === 'RESOLVED' ? 'default' : 'outline'" size="xs" @click="issueFilter.status = 'RESOLVED'; loadIssues()">
              Resolved ({{ issueFacets.statuses.RESOLVED ?? 0 }})
            </Button>
            <Button :variant="issueFilter.status === 'DEFERRED' ? 'default' : 'outline'" size="xs" @click="issueFilter.status = 'DEFERRED'; loadIssues()">
              Deferred ({{ issueFacets.statuses.DEFERRED ?? 0 }})
            </Button>
          </div>
        </div>
      </Card>

      <div class="grid gap-4 lg:grid-cols-12">
        <div class="space-y-2 lg:col-span-5">
          <div v-if="issues.length" class="flex items-center justify-between px-1 text-xs text-muted-foreground">
            <span>Showing {{ issues.length }} issue(s)</span>
            <span class="hidden text-[11px] sm:inline">Navigate: <kbd class="rounded border border-border px-1">j</kbd>/<kbd class="rounded border border-border px-1">k</kbd></span>
          </div>
          <Card v-if="issues.length === 0" class="p-8 text-center text-sm text-muted-foreground">
            No matching issues found.
          </Card>
          <Card
            v-for="iss in issues"
            :key="iss.id"
            class="cursor-pointer p-3.5 transition-colors"
            :class="selectedIssue?.id === iss.id ? 'border-primary bg-accent/50' : 'hover:border-foreground/30'"
            @click="selectIssue(iss)"
          >
            <div class="flex flex-wrap items-center gap-1.5">
              <TypeBadge :type="iss.issueType" />
              <SeverityBadge :severity="iss.severity" />
              <Badge variant="secondary" class="text-[10px]">{{ iss.status }}</Badge>
            </div>
            <div class="mt-1.5 text-sm font-medium">{{ iss.message }}</div>
            <div class="mt-1 truncate font-mono text-[11px] text-muted-foreground">
              {{ iss.filePath || '(project)' }}<span v-if="iss.line">:{{ iss.line }}</span> · {{ iss.ruleKey }}
            </div>
          </Card>
        </div>

        <div class="space-y-4 lg:col-span-7">
          <Card v-if="!selectedIssue" class="border-dashed p-12 text-center text-sm text-muted-foreground shadow-none">
            Select an issue on the left to inspect source code, change workflow status, or add comments.
          </Card>
          <template v-else>
            <Card class="space-y-3 p-4">
              <div class="flex flex-wrap items-center gap-2">
                <TypeBadge :type="selectedIssue.issueType" />
                <SeverityBadge :severity="selectedIssue.severity" />
                <Badge variant="secondary">{{ selectedIssue.status }}</Badge>
                <Badge v-if="selectedIssue.resolution" variant="success">{{ selectedIssue.resolution }}</Badge>
                <CleanCodeBadges :attribute="selectedIssue.cleanCodeAttribute" :impacts="selectedIssue.impacts" />
              </div>
              <h3 class="text-base font-semibold">{{ selectedIssue.message }}</h3>
              <p class="font-mono text-xs text-muted-foreground">{{ selectedIssue.ruleKey }} · {{ selectedIssue.effortMinutes }}m effort</p>

              <div class="flex flex-wrap gap-2 border-t border-border pt-3">
                <Button variant="outline" size="xs" @click="doTransition('confirm')">Confirm</Button>
                <Button size="xs" @click="doTransition('resolve')">Resolve Fixed</Button>
                <Button variant="secondary" size="xs" @click="doTransition('falsepositive')">False Positive</Button>
                <Button variant="outline" size="xs" @click="doTransition('wontfix')">Won't Fix</Button>
                <Button variant="outline" size="xs" @click="doTransition('defer')">Defer</Button>
                <Button variant="ghost" size="xs" @click="doTransition('reopen')">Reopen</Button>
              </div>
            </Card>

            <CodeViewer
              v-if="selectedIssue.filePath"
              :file-path="selectedIssue.filePath"
              :language="sourceComp?.language"
              :lines="sourceLines"
              :issues="sourceIssues"
              :covered-lines="sourceComp?.coveredLines"
              :uncovered-lines="sourceComp?.uncoveredLines"
              :duplicated-lines="sourceComp?.duplicatedLines"
              :duplicated-blocks="sourceComp?.duplicatedBlocks"
              :complexity="sourceComp?.measures?.complexity"
              :highlight-line="selectedIssue.line"
            />

            <Card v-if="selectedIssueRule && (selectedIssueRule.whyIssue || selectedIssueRule.howToFix || selectedIssueRule.description)" class="space-y-2 p-4 text-xs">
              <div class="font-semibold">Rule Reference — {{ selectedIssueRule.name }}</div>
              <p v-if="selectedIssueRule.description" class="text-muted-foreground">{{ selectedIssueRule.description }}</p>
              <div v-if="selectedIssueRule.whyIssue"><span class="font-semibold">Why:</span> {{ selectedIssueRule.whyIssue }}</div>
              <div v-if="selectedIssueRule.howToFix"><span class="font-semibold">How to fix:</span> {{ selectedIssueRule.howToFix }}</div>
            </Card>

            <Card v-if="issueChangelog.length > 0" class="space-y-2 p-4 text-xs">
              <h4 class="font-semibold">Activity Changelog</h4>
              <div v-for="ch in issueChangelog" :key="ch.id" class="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-1 last:border-none">
                <span>
                  <strong class="font-mono">{{ ch.actorLogin }}</strong> changed <code>{{ ch.field }}</code>
                  <span v-if="ch.oldValue"> from <code>{{ ch.oldValue }}</code></span>
                  to <code>{{ ch.newValue || '(empty)' }}</code>
                </span>
                <span class="text-muted-foreground">{{ new Date(ch.createdAt).toLocaleString() }}</span>
              </div>
            </Card>

            <Card class="space-y-3 p-4">
              <h4 class="text-sm font-semibold">Comments</h4>
              <div v-for="c in issueComments" :key="c.id" class="rounded-md bg-muted/60 p-2.5 text-xs">
                <div class="font-semibold">{{ c.authorLogin }} · {{ new Date(c.createdAt).toLocaleString() }}</div>
                <p class="mt-1">{{ c.body }}</p>
              </div>
              <div class="flex gap-2">
                <Input v-model="commentText" placeholder="Add a comment..." class="h-8 flex-1 text-xs" />
                <Button size="xs" @click="addComment">Comment</Button>
              </div>
            </Card>
          </template>
        </div>
      </div>
    </div>

    <!-- SECURITY HOTSPOTS TAB -->
    <div v-if="tab === 'hotspots'" class="grid gap-4 lg:grid-cols-12">
      <div class="space-y-2 lg:col-span-5">
        <Card v-if="hotspots.length === 0" class="p-8 text-center text-sm text-muted-foreground">
          No Security Hotspots reported for this branch.
        </Card>
        <Card
          v-for="hs in hotspots"
          :key="hs.id"
          class="cursor-pointer p-3.5 transition-colors"
          :class="selectedHotspot?.id === hs.id ? 'border-primary bg-accent/50' : ''"
          @click="selectHotspot(hs)"
        >
          <div class="flex items-center gap-2">
            <TypeBadge :type="hs.issueType" />
            <SeverityBadge :severity="hs.severity" />
            <Badge variant="secondary" class="text-[10px]">{{ hs.hotspotStatus || 'TO_REVIEW' }}</Badge>
          </div>
          <div class="mt-1.5 text-sm font-medium">{{ hs.message }}</div>
          <div class="mt-1 font-mono text-[11px] text-muted-foreground">{{ hs.filePath }}:{{ hs.line }}</div>
        </Card>
      </div>

      <div class="space-y-4 lg:col-span-7">
        <Card v-if="!selectedHotspot" class="border-dashed p-12 text-center text-sm text-muted-foreground shadow-none">
          Select a Security Hotspot to review its risk and source code.
        </Card>
        <template v-else>
          <Card class="space-y-3 p-4">
            <div class="flex flex-wrap items-center gap-2">
              <TypeBadge :type="selectedHotspot.issueType" />
              <SeverityBadge :severity="selectedHotspot.severity" />
              <Badge variant="warning">{{ selectedHotspot.hotspotStatus }}</Badge>
            </div>
            <h3 class="text-base font-semibold">{{ selectedHotspot.message }}</h3>
            <div class="flex flex-wrap gap-2">
              <Button size="xs" @click="changeHotspotStatus('REVIEWED', 'SAFE')">Mark as Safe</Button>
              <Button variant="secondary" size="xs" @click="changeHotspotStatus('REVIEWED', 'FIXED')">Mark as Fixed</Button>
              <Button variant="outline" size="xs" @click="changeHotspotStatus('TO_REVIEW', '')">Reopen for Review</Button>
            </div>
          </Card>
          <CodeViewer
            v-if="selectedHotspot.filePath"
            :file-path="selectedHotspot.filePath"
            :language="sourceComp?.language"
            :lines="sourceLines"
            :issues="sourceIssues"
            :covered-lines="sourceComp?.coveredLines"
            :uncovered-lines="sourceComp?.uncoveredLines"
            :duplicated-lines="sourceComp?.duplicatedLines"
            :highlight-line="selectedHotspot.line"
          />
        </template>
      </div>
    </div>

    <!-- CODE & MEASURES TAB -->
    <div v-if="tab === 'code'" class="grid gap-4 lg:grid-cols-12">
      <Card class="overflow-hidden lg:col-span-5">
        <div class="border-b border-border bg-muted/50 px-4 py-2.5 text-xs font-semibold uppercase text-muted-foreground">
          Directory & File Tree ({{ components.filter((c) => c.qualifier === 'FIL').length }} files)
        </div>
        <FileTree :components="components" :selected-id="sourceComp?.id" @select="openFile" />
      </Card>

      <div class="lg:col-span-7">
        <CodeViewer
          v-if="sourceComp"
          :file-path="sourceComp.path"
          :language="sourceComp.language"
          :lines="sourceLines"
          :issues="sourceIssues"
          :covered-lines="sourceComp.coveredLines"
          :uncovered-lines="sourceComp.uncoveredLines"
          :duplicated-lines="sourceComp.duplicatedLines"
          :duplicated-blocks="sourceComp.duplicatedBlocks"
          :complexity="sourceComp.measures?.complexity"
        />
        <Card v-else class="border-dashed p-12 text-center text-sm text-muted-foreground shadow-none">
          Select a file from the left tree to inspect source lines, coverage gutters, duplication highlights, and inline issues.
        </Card>
      </div>
    </div>

    <!-- COMPLIANCE TAB -->
    <div v-if="tab === 'compliance'" class="space-y-4">
      <Card v-if="resolutionHistory" class="p-4">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="text-sm font-semibold">Resolution History &amp; MTTR</h3>
            <p class="text-xs text-muted-foreground">Mean Time To Resolution across {{ resolutionHistory.windowDays }}d window</p>
          </div>
          <div class="flex items-center gap-1.5">
            <Button
              v-for="d in [7, 30, 90]"
              :key="d"
              size="xs"
              :variant="complianceWindowDays === d ? 'default' : 'outline'"
              @click="complianceWindowDays = d; loadCompliance()"
            >
              {{ d }}d
            </Button>
          </div>
        </div>
        <div class="grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
          <div class="rounded border border-border p-2.5">
            <div class="text-muted-foreground">Window MTTR</div>
            <div class="mt-1 text-base font-semibold">{{ resolutionHistory.windowAvgMttrHours.toFixed(1) }}h</div>
          </div>
          <div class="rounded border border-border p-2.5">
            <div class="text-muted-foreground">Overall Median MTTR</div>
            <div class="mt-1 text-base font-semibold">{{ resolutionHistory.medianMttrHours.toFixed(1) }}h</div>
          </div>
          <div class="rounded border border-border p-2.5">
            <div class="text-muted-foreground">Resolved ({{ resolutionHistory.windowDays }}d)</div>
            <div class="mt-1 text-base font-semibold">{{ resolutionHistory.windowResolved }}</div>
          </div>
          <div class="rounded border border-border p-2.5">
            <div class="text-muted-foreground">Open / Deferred</div>
            <div class="mt-1 text-base font-semibold">{{ resolutionHistory.openCount }} / {{ resolutionHistory.deferredCount }}</div>
          </div>
        </div>
      </Card>

      <Card class="overflow-hidden">
        <div class="flex items-center justify-between border-b border-border bg-muted/50 px-4 py-3">
          <div>
            <div class="text-sm font-semibold">CWE Top 25 (2025)</div>
            <div v-if="cweTop25" class="text-xs text-muted-foreground">Total matched findings: {{ cweTop25.totalMatched }}</div>
          </div>
          <Button size="xs" variant="outline" @click="downloadCWETop25PDF">Download PDF</Button>
        </div>
        <div v-if="cweTop25" class="max-h-72 overflow-y-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-muted/30 text-muted-foreground">
              <tr>
                <th class="px-4 py-2 font-medium">Rank</th>
                <th class="px-4 py-2 font-medium">CWE</th>
                <th class="px-4 py-2 font-medium">Weakness</th>
                <th class="px-4 py-2 font-medium">Issues</th>
                <th class="px-4 py-2 font-medium">SCA</th>
                <th class="px-4 py-2 font-medium">Total</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              <tr v-for="e in cweTop25.entries" :key="e.cweId">
                <td class="px-4 py-1.5 font-mono">#{{ e.rank }}</td>
                <td class="px-4 py-1.5 font-mono">{{ e.cweId }}</td>
                <td class="px-4 py-1.5">{{ e.name }}</td>
                <td class="px-4 py-1.5">{{ e.issueCount }}</td>
                <td class="px-4 py-1.5">{{ e.scaCount }}</td>
                <td class="px-4 py-1.5 font-semibold">{{ e.totalCount }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </Card>

      <div class="grid gap-4 md:grid-cols-2">
        <Card class="p-4">
          <h3 class="mb-2 text-sm font-semibold">SCA Security Alerts ({{ scaAlerts.length }})</h3>
          <div v-if="scaAlerts.length === 0" class="text-xs text-muted-foreground">No CycloneDX vulnerability alerts recorded.</div>
          <ul v-else class="space-y-2 text-xs">
            <li v-for="a in scaAlerts" :key="a.id" class="rounded border border-border p-2">
              <div class="flex items-center justify-between gap-2">
                <span class="font-semibold">{{ a.packageName }} {{ a.packageVersion }}</span>
                <Badge variant="outline">{{ a.severity }}</Badge>
              </div>
              <div class="mt-1 text-muted-foreground">
                {{ a.cveId }} <span v-if="a.casaCategory">· {{ a.casaCategory }}</span>
                <span v-if="a.prNumber">· PR #{{ a.prNumber }}</span>
              </div>
            </li>
          </ul>
        </Card>

        <Card class="p-4">
          <h3 class="mb-2 text-sm font-semibold">CycloneDX / CBOM Reports ({{ cbomReports.length }})</h3>
          <div v-if="cbomReports.length === 0" class="text-xs text-muted-foreground">No CycloneDX SBOM/CBOM reports submitted yet.</div>
          <ul v-else class="space-y-2 text-xs">
            <li v-for="r in cbomReports" :key="r.id" class="rounded border border-border p-2">
              <div class="flex items-center justify-between">
                <span class="font-semibold">{{ r.bomFormat }} {{ r.specVersion }}</span>
                <span class="text-muted-foreground">{{ r.componentCount }} components · {{ r.cryptoAssetCount }} crypto</span>
              </div>
            </li>
          </ul>
        </Card>

        <Card class="p-4">
          <h3 class="mb-2 text-sm font-semibold">SCA Time-To-Resolution ({{ scaTtrHistory.length }})</h3>
          <div v-if="scaTtrHistory.length === 0" class="text-xs text-muted-foreground">No SCA resolution history recorded yet.</div>
          <ul v-else class="space-y-2 text-xs">
            <li v-for="pt in scaTtrHistory.slice(0, 5)" :key="pt.id" class="flex items-center justify-between rounded border border-border p-2">
              <span>{{ new Date(pt.recordedAt).toLocaleDateString() }} ({{ pt.windowDays }}d)</span>
              <span class="font-mono">{{ pt.avgTtrHours.toFixed(1) }}h avg · {{ pt.recentResolvedCount }} recent</span>
            </li>
          </ul>
        </Card>

        <Card class="p-4">
          <h3 class="mb-2 text-sm font-semibold">Architecture Organization Models ({{ archModels.length }})</h3>
          <div v-if="archModels.length === 0" class="text-xs text-muted-foreground">No architecture models submitted yet.</div>
          <ul v-else class="space-y-2 text-xs">
            <li v-for="m in archModels.slice(0, 5)" :key="m.id" class="flex items-center justify-between rounded border border-border p-2">
              <span class="font-semibold">v{{ m.modelVersion }}</span>
              <span class="text-muted-foreground">{{ m.moduleCount }} modules · {{ m.dependencyCount }} deps · {{ m.cycleCount }} cycles</span>
            </li>
          </ul>
        </Card>
      </div>
    </div>

    <!-- ACTIVITY TAB -->
    <div v-if="tab === 'activity'" class="space-y-4">
      <Card class="overflow-hidden">
        <div class="border-b border-border bg-muted/50 px-4 py-3 text-sm font-semibold">
          Compute Engine Tasks (Live SSE)
        </div>
        <table class="w-full text-left text-xs">
          <thead class="bg-muted/30 text-muted-foreground">
            <tr>
              <th class="px-4 py-2.5 font-medium">Task ID</th>
              <th class="px-4 py-2.5 font-medium">Branch</th>
              <th class="px-4 py-2.5 font-medium">Status</th>
              <th class="px-4 py-2.5 font-medium">Attribution</th>
              <th class="px-4 py-2.5 font-medium">Submitted</th>
              <th class="px-4 py-2.5 font-medium">Finished</th>
              <th class="px-4 py-2.5 font-medium">Error</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-for="t in ceTasks" :key="t.id">
              <td class="px-4 py-2.5 font-mono">{{ t.id.slice(0, 8) }}</td>
              <td class="px-4 py-2.5">{{ t.branchName }}</td>
              <td class="px-4 py-2.5 font-semibold">{{ t.status }}</td>
              <td class="px-4 py-2.5 text-muted-foreground">{{ t.scanAttribution?.agent || t.scanAttribution?.hunterId || t.scanAttribution?.trigger || '—' }}</td>
              <td class="px-4 py-2.5 text-muted-foreground">{{ new Date(t.submittedAt).toLocaleString() }}</td>
              <td class="px-4 py-2.5 text-muted-foreground">{{ t.finishedAt ? new Date(t.finishedAt).toLocaleString() : '—' }}</td>
              <td class="px-4 py-2.5 text-destructive">{{ t.errorMessage || '' }}</td>
            </tr>
          </tbody>
        </table>
      </Card>
    </div>

    <!-- PERMISSIONS TAB -->
    <div v-if="tab === 'permissions'" class="space-y-4">
      <Card class="space-y-4 p-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 class="text-sm font-semibold">Project Visibility</h3>
            <p class="text-xs text-muted-foreground">Private projects require explicit user permissions to browse, scan, or triage issues.</p>
          </div>
          <select
            :value="project?.visibility || 'public'"
            class="h-8 rounded-md border border-input bg-card px-3 text-xs font-medium shadow-2xs"
            @change="updateVisibility(($event.target as HTMLSelectElement).value)"
          >
            <option value="public">Public</option>
            <option value="private">Private</option>
          </select>
        </div>

        <div class="flex flex-wrap gap-2 border-t border-border pt-4">
          <Input v-model="permForm.login" placeholder="User login" class="h-8 w-44 text-xs" />
          <Select v-model="permForm.permission" class="h-8 text-xs">
            <option value="browse">Browse</option>
            <option value="scan">Execute Analysis</option>
            <option value="issueadmin">Administer Issues</option>
            <option value="admin">Administer Project</option>
          </Select>
          <Button size="xs" @click="addPermission">Grant Permission</Button>
        </div>

        <div class="overflow-hidden rounded-lg border border-border">
          <table class="w-full text-left text-xs">
            <thead class="bg-muted/50 text-muted-foreground">
              <tr>
                <th class="px-3 py-2 font-medium">User</th>
                <th class="px-3 py-2 font-medium">Permission</th>
                <th class="px-3 py-2 text-right font-medium">Action</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              <tr v-for="perm in permissions" :key="perm.userId + perm.permission">
                <td class="px-3 py-2 font-mono">{{ perm.userLogin }} ({{ perm.userName }})</td>
                <td class="px-3 py-2 font-semibold uppercase">{{ perm.permission }}</td>
                <td class="px-3 py-2 text-right">
                  <Button variant="link" size="xs" class="text-destructive" @click="removePermission(perm.userLogin, perm.permission)">Revoke</Button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="flex flex-wrap gap-2 border-t border-border pt-4">
          <Input v-model="groupPermForm.group" placeholder="Group name" class="h-8 w-44 text-xs" />
          <Select v-model="groupPermForm.permission" class="h-8 text-xs">
            <option value="browse">Browse</option>
            <option value="scan">Execute Analysis</option>
            <option value="issueadmin">Administer Issues</option>
            <option value="admin">Administer Project</option>
          </Select>
          <Button size="xs" @click="addGroupPermission">Grant Group</Button>
        </div>

        <div class="overflow-hidden rounded-lg border border-border">
          <table class="w-full text-left text-xs">
            <thead class="bg-muted/50 text-muted-foreground">
              <tr>
                <th class="px-3 py-2 font-medium">Group</th>
                <th class="px-3 py-2 font-medium">Permission</th>
                <th class="px-3 py-2 text-right font-medium">Action</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              <tr v-for="gp in groupPermissions" :key="gp.groupId + gp.permission">
                <td class="px-3 py-2 font-mono">{{ gp.groupName }}</td>
                <td class="px-3 py-2 font-semibold uppercase">{{ gp.permission }}</td>
                <td class="px-3 py-2 text-right">
                  <Button variant="link" size="xs" class="text-destructive" @click="removeGroupPermission(gp.groupName, gp.permission)">Revoke</Button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="border-t border-border pt-4 space-y-2">
          <div class="text-xs font-semibold">Language Quality Profiles</div>
          <p class="text-xs text-muted-foreground">Override which Quality Profile applies to each language on this project.</p>
          <div class="grid gap-2 sm:grid-cols-3 lg:grid-cols-5">
            <div v-for="lang in ['go', 'ts', 'js', 'py', 'generic']" :key="lang" class="space-y-1">
              <label class="font-mono text-[11px] font-semibold uppercase text-muted-foreground">{{ lang }}</label>
              <select
                :value="projectProfiles.find((a) => a.language === lang)?.profileId || ''"
                class="h-8 w-full rounded-md border border-input bg-card px-2 text-xs shadow-2xs"
                @change="assignProjectProfile(lang, ($event.target as HTMLSelectElement).value)"
              >
                <option value="">Default (Undie way)</option>
                <option v-for="p in allProfiles.filter((item) => item.language === lang)" :key="p.id" :value="p.id">
                  {{ p.name }}
                </option>
              </select>
            </div>
          </div>
        </div>

        <div class="border-t border-border pt-3 text-xs text-muted-foreground">
          <strong>IDE Connected Mode Sync Endpoint:</strong>
          <code class="ml-1 rounded bg-muted px-2 py-0.5 font-mono">/api/ide/sync?project={{ projectKey }}</code>
        </div>
      </Card>
    </div>

    <QuickScanModal :open="showScan" :default-project="projectKey" @update:open="showScan = $event" @submitted="loadOverview" />
  </div>
</template>
