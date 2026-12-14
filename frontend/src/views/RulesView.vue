<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Copy, Plus, X } from 'lucide-vue-next'
import { apiGet } from '../api/client'
import { notify } from '../stores/toast'
import { useDebouncedWatch } from '../composables/useDebouncedWatch'
import type { Rule } from '../types'
import SeverityBadge from '../components/SeverityBadge.vue'
import TypeBadge from '../components/TypeBadge.vue'
import CleanCodeBadges from '../components/CleanCodeBadges.vue'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'

const router = useRouter()
const rules = ref<Rule[]>([])
const expandedKey = ref('')
const filter = ref({ q: '', language: '', type: '', severity: '' })

async function load() {
  const q = new URLSearchParams()
  if (filter.value.q) q.set('q', filter.value.q)
  if (filter.value.language) q.set('language', filter.value.language)
  if (filter.value.type) q.set('type', filter.value.type)
  if (filter.value.severity) q.set('severity', filter.value.severity)
  const res = await apiGet<{ rules: Rule[] }>(`/api/rules/search?${q.toString()}`)
  rules.value = res.rules || []
}

async function copyRuleKey(key: string) {
  await navigator.clipboard.writeText(key)
  notify(`Copied rule key "${key}"`)
}

useDebouncedWatch(() => filter.value.q, load, 250)
onMounted(load)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">Coding Rules ({{ rules.length }})</h1>
        <p class="text-sm text-muted-foreground">Clean Code taxonomy, Software Quality Impacts, CWE/OWASP references, and remediation guides.</p>
      </div>
      <Button @click="router.push('/rules/new')">
        <Plus class="h-4 w-4" />
        Create Custom Rule
      </Button>
    </div>

    <Card class="flex flex-wrap items-center gap-2 p-3">
      <div class="relative min-w-[220px] flex-1">
        <Input v-model="filter.q" placeholder="Search rule key or title (live)..." class="pr-8" />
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
      <Select v-model="filter.language" @change="load">
        <option value="">All Languages</option>
        <option value="go">Go</option>
        <option value="ts">TypeScript</option>
        <option value="js">JavaScript</option>
        <option value="py">Python</option>
        <option value="generic">Generic</option>
      </Select>
      <Select v-model="filter.type" @change="load">
        <option value="">All Types</option>
        <option value="BUG">Bug</option>
        <option value="VULNERABILITY">Vulnerability</option>
        <option value="CODE_SMELL">Code Smell</option>
        <option value="SECURITY_HOTSPOT">Security Hotspot</option>
      </Select>
      <Select v-model="filter.severity" @change="load">
        <option value="">All Severities</option>
        <option value="BLOCKER">Blocker</option>
        <option value="CRITICAL">Critical</option>
        <option value="MAJOR">Major</option>
        <option value="MINOR">Minor</option>
        <option value="INFO">Info</option>
      </Select>
      <Button variant="secondary" @click="load">Search</Button>
    </Card>

    <Card class="divide-y divide-border overflow-hidden">
      <div v-if="rules.length === 0" class="p-8 text-center text-sm text-muted-foreground">
        No rules found yet. Rules are created automatically when SARIF reports are processed, or you can register one above.
      </div>
      <div v-for="r in rules" :key="r.key" class="p-4">
        <div
          class="flex cursor-pointer flex-wrap items-center justify-between gap-2"
          @click="expandedKey = expandedKey === r.key ? '' : r.key"
        >
          <div class="flex flex-wrap items-center gap-2">
            <TypeBadge :type="r.issueType" />
            <SeverityBadge :severity="r.severity" />
            <span class="font-semibold">{{ r.name }}</span>
            <CleanCodeBadges :attribute="r.cleanCodeAttribute" :impacts="r.impacts" />
          </div>
          <div class="flex items-center gap-2 text-xs text-muted-foreground">
            <Badge v-for="cwe in r.cweIds || []" :key="cwe" variant="outline" class="font-mono text-[10px]">{{ cwe }}</Badge>
            <Badge variant="secondary" class="uppercase">{{ r.language }}</Badge>
            <button
              type="button"
              class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-mono hover:bg-accent hover:text-foreground cursor-pointer"
              title="Copy rule key"
              @click.stop="copyRuleKey(r.key)"
            >
              {{ r.key }}
              <Copy class="h-3 w-3" />
            </button>
          </div>
        </div>
        <p v-if="r.description" class="mt-1.5 text-xs text-muted-foreground">{{ r.description }}</p>

        <div v-if="expandedKey === r.key" class="mt-3 space-y-3 rounded-lg border border-border bg-muted/30 p-3 text-xs">
          <div v-if="r.whyIssue">
            <div class="font-semibold text-foreground">Why is this an issue?</div>
            <p class="mt-0.5 text-muted-foreground">{{ r.whyIssue }}</p>
          </div>
          <div v-if="r.howToFix">
            <div class="font-semibold text-foreground">How can I fix it?</div>
            <p class="mt-0.5 text-muted-foreground">{{ r.howToFix }}</p>
          </div>
          <div v-if="r.noncompliantExample || r.compliantExample" class="grid gap-3 md:grid-cols-2">
            <div v-if="r.noncompliantExample">
              <div class="font-semibold text-rose-700">Noncompliant Code</div>
              <pre class="mt-1 overflow-auto rounded border border-rose-200 bg-rose-50/50 p-2 text-[11px]">{{ r.noncompliantExample }}</pre>
            </div>
            <div v-if="r.compliantExample">
              <div class="font-semibold text-emerald-700">Compliant Solution</div>
              <pre class="mt-1 overflow-auto rounded border border-emerald-200 bg-emerald-50/50 p-2 text-[11px]">{{ r.compliantExample }}</pre>
            </div>
          </div>
        </div>
      </div>
    </Card>
  </div>
</template>
