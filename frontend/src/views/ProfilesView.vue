<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Plus } from 'lucide-vue-next'
import { apiGet, apiPost } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import type { ProfileRule, QualityProfile, Rule } from '../types'
import SeverityBadge from '../components/SeverityBadge.vue'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'

const router = useRouter()
const profiles = ref<QualityProfile[]>([])
const selected = ref<QualityProfile | null>(null)
const profileRules = ref<ProfileRule[]>([])
const allRules = ref<Rule[]>([])
const ruleFilter = ref('')
const activateKey = ref('')
const activateSeverity = ref('')

const filteredRules = computed(() => {
  const q = ruleFilter.value.trim().toLowerCase()
  if (!q) return allRules.value
  return allRules.value.filter(
    (r) => r.key.toLowerCase().includes(q) || r.name.toLowerCase().includes(q),
  )
})

async function load() {
  const [pRes, rRes] = await Promise.all([
    apiGet<{ profiles: QualityProfile[] }>('/api/qualityprofiles/search'),
    apiGet<{ rules: Rule[] }>('/api/rules/search'),
  ])
  profiles.value = pRes.profiles || []
  allRules.value = rRes.rules || []
  if (!selected.value && profiles.value.length) {
    await selectProfile(profiles.value[0])
  }
}

async function selectProfile(p: QualityProfile) {
  selected.value = p
  const res = await apiGet<{ rules: ProfileRule[] }>(`/api/qualityprofiles/rules?profileId=${p.id}`)
  profileRules.value = res.rules || []
}

async function setDefault(id: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  try {
    await apiPost('/api/qualityprofiles/set_default', { profileId: id })
    notify('Updated default quality profile')
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to set default profile', 'destructive')
  }
}

async function activateRule() {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  if (!selected.value || !activateKey.value) return
  try {
    await apiPost('/api/qualityprofiles/activate_rule', {
      profileId: selected.value.id,
      ruleKey: activateKey.value,
      severity: activateSeverity.value || null,
    })
    notify(`Applied rule ${activateKey.value}`)
    activateKey.value = ''
    await selectProfile(selected.value)
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to activate rule', 'destructive')
  }
}

async function toggleRule(pr: ProfileRule) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  if (!selected.value) return
  try {
    if (pr.active) {
      await apiPost('/api/qualityprofiles/deactivate_rule', { profileId: selected.value.id, ruleKey: pr.ruleKey })
      notify(`Deactivated rule ${pr.ruleKey}`, 'default')
    } else {
      await apiPost('/api/qualityprofiles/activate_rule', { profileId: selected.value.id, ruleKey: pr.ruleKey, severity: pr.severityOverride || null })
      notify(`Activated rule ${pr.ruleKey}`)
    }
    await selectProfile(selected.value)
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to update rule', 'destructive')
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">Quality Profiles</h1>
        <p class="text-sm text-muted-foreground">Configure active rules and severity overrides applied by the Compute Engine per language.</p>
      </div>
      <Button @click="router.push('/profiles/new')">
        <Plus class="h-4 w-4" />
        New Profile
      </Button>
    </div>

    <div class="grid gap-6 lg:grid-cols-12">
      <div class="space-y-4 lg:col-span-4">
        <Card class="divide-y divide-border overflow-hidden">
          <div
            v-for="p in profiles"
            :key="p.id"
            class="flex cursor-pointer items-center justify-between p-3.5 text-sm transition-colors hover:bg-muted/50"
            :class="selected?.id === p.id ? 'bg-accent font-semibold' : ''"
            @click="selectProfile(p)"
          >
            <div>
              <div class="flex items-center gap-2">
                <span>{{ p.name }}</span>
                <Badge variant="secondary" class="font-mono text-[10px] uppercase">{{ p.language }}</Badge>
                <Badge v-if="p.isDefault" variant="success" class="text-[10px]">Default</Badge>
              </div>
              <div class="text-xs font-normal text-muted-foreground">{{ p.activeRules }} explicit rules</div>
            </div>
            <Button v-if="!p.isDefault" variant="outline" size="xs" @click.stop="setDefault(p.id)">
              Set Default
            </Button>
          </div>
        </Card>
      </div>

      <div class="space-y-4 lg:col-span-8">
        <Card v-if="selected" class="space-y-4 p-5">
          <h2 class="text-lg font-semibold">{{ selected.name }} ({{ selected.language }})</h2>

          <div class="space-y-2 rounded-lg border border-border bg-muted/40 p-3">
            <Input v-model="ruleFilter" placeholder="Filter rules by key or title..." class="h-8 text-xs" />
            <div class="flex flex-wrap gap-2">
              <Select v-model="activateKey" class="h-8 flex-1 text-xs">
                <option value="">Select rule to activate / override ({{ filteredRules.length }})...</option>
                <option v-for="r in filteredRules" :key="r.key" :value="r.key">{{ r.key }} — {{ r.name }}</option>
              </Select>
              <Select v-model="activateSeverity" class="h-8 text-xs">
                <option value="">Default Severity</option>
                <option value="BLOCKER">BLOCKER</option>
                <option value="CRITICAL">CRITICAL</option>
                <option value="MAJOR">MAJOR</option>
                <option value="MINOR">MINOR</option>
                <option value="INFO">INFO</option>
              </Select>
              <Button size="xs" @click="activateRule">Apply Rule</Button>
            </div>
          </div>

          <div class="divide-y divide-border">
            <div v-if="profileRules.length === 0" class="py-6 text-center text-xs text-muted-foreground">
              No explicit overrides yet. External SARIF rules are active by default until deactivated here.
            </div>
            <div v-for="pr in profileRules" :key="pr.ruleKey" class="flex items-center justify-between py-2.5 text-xs">
              <div class="flex items-center gap-2">
                <SeverityBadge :severity="pr.severityOverride || pr.rule?.severity || 'MAJOR'" />
                <span class="font-mono font-medium">{{ pr.ruleKey }}</span>
                <span class="text-muted-foreground">{{ pr.rule?.name }}</span>
              </div>
              <Button :variant="pr.active ? 'destructive' : 'secondary'" size="xs" @click="toggleRule(pr)">
                {{ pr.active ? 'Deactivate' : 'Activate' }}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </div>
  </div>
</template>
