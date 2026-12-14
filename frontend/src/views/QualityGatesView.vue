<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Plus } from 'lucide-vue-next'
import { apiGet, apiPost } from '../api/client'
import { authState } from '../stores/auth'
import { notify } from '../stores/toast'
import type { QualityGate } from '../types'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import Card from '../components/ui/Card.vue'
import Select from '../components/ui/Select.vue'

const router = useRouter()
const gates = ref<QualityGate[]>([])
const condForms = ref<Record<string, { metric: string; op: 'GT' | 'LT'; error: number }>>({})

const metricLabels: Record<string, string> = {
  bugs: 'Bugs',
  vulnerabilities: 'Vulnerabilities',
  code_smells: 'Code Smells',
  security_hotspots_to_review: 'Hotspots to Review',
  coverage: 'Line Coverage (%)',
  duplicated_lines_density: 'Duplicated Lines (%)',
  new_bugs: 'New Bugs',
  new_vulnerabilities: 'New Vulnerabilities',
  new_code_smells: 'New Code Smells',
  new_security_hotspots_to_review: 'New Hotspots to Review',
  new_coverage: 'New Code Coverage (%)',
  new_duplicated_lines_density: 'New Duplicated Lines (%)',
  reliability_rating: 'Reliability Rating (1=A..5=E)',
  security_rating: 'Security Rating (1=A..5=E)',
  sqale_rating: 'Maintainability Rating (1=A..5=E)',
}

const metricOptions = Object.keys(metricLabels)

async function load() {
  const res = await apiGet<{ qualitygates: QualityGate[] }>('/api/qualitygates/list')
  gates.value = res.qualitygates || []
  for (const g of gates.value) {
    if (!condForms.value[g.id]) {
      condForms.value[g.id] = { metric: 'bugs', op: 'GT', error: 0 }
    }
  }
}

async function setDefault(id: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  try {
    await apiPost('/api/qualitygates/set_as_default', { id })
    notify('Updated default quality gate')
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to set default', 'destructive')
  }
}

async function addCondition(gateId: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  try {
    const f = condForms.value[gateId]
    await apiPost('/api/qualitygates/create_condition', {
      gateId,
      metric: f.metric,
      op: f.op,
      error: Number(f.error),
    })
    notify(`Added condition for ${metricLabels[f.metric] || f.metric}`)
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to add condition', 'destructive')
  }
}

async function deleteCondition(id: string) {
  if (!authState.user) {
    authState.loginModalOpen = true
    return
  }
  try {
    await apiPost('/api/qualitygates/delete_condition', { id })
    notify('Removed condition', 'default')
    await load()
  } catch (e: any) {
    notify(e.message || 'Failed to remove condition', 'destructive')
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">Quality Gates</h1>
        <p class="text-sm text-muted-foreground">Define pass/fail release thresholds enforced by the Compute Engine.</p>
      </div>
      <Button @click="router.push('/quality-gates/new')">
        <Plus class="h-4 w-4" />
        Create Gate
      </Button>
    </div>

    <div class="grid gap-5">
      <Card v-for="g in gates" :key="g.id" class="p-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-2.5">
            <h2 class="text-lg font-semibold">{{ g.name }}</h2>
            <Badge v-if="g.isDefault" variant="success" class="rounded-full">Default</Badge>
          </div>
          <Button v-if="!g.isDefault" variant="outline" size="xs" @click="setDefault(g.id)">
            Set as Default
          </Button>
        </div>

        <div class="mt-4 overflow-hidden rounded-lg border border-border">
          <table class="w-full text-left text-xs">
            <thead class="bg-muted/50 text-muted-foreground">
              <tr>
                <th class="px-3 py-2 font-medium">Metric</th>
                <th class="px-3 py-2 font-medium">Fails When</th>
                <th class="px-3 py-2 font-medium">Threshold</th>
                <th class="px-3 py-2 text-right font-medium">Action</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-border">
              <tr v-for="c in g.conditions" :key="c.id">
                <td class="px-3 py-2">
                  <div class="font-medium">{{ metricLabels[c.metricKey] || c.metricKey }}</div>
                  <div class="font-mono text-[10px] text-muted-foreground">{{ c.metricKey }}</div>
                </td>
                <td class="px-3 py-2">{{ c.operator === 'GT' ? 'is greater than (>)' : 'is less than (<)' }}</td>
                <td class="px-3 py-2 font-semibold">{{ c.errorThreshold }}</td>
                <td class="px-3 py-2 text-right">
                  <Button variant="link" size="xs" class="text-destructive" @click="deleteCondition(c.id)">Remove</Button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-if="condForms[g.id]" class="mt-3 flex flex-wrap items-center gap-2">
          <Select v-model="condForms[g.id].metric" class="h-8 text-xs">
            <option v-for="m in metricOptions" :key="m" :value="m">{{ metricLabels[m] }} ({{ m }})</option>
          </Select>
          <Select v-model="condForms[g.id].op" class="h-8 text-xs">
            <option value="GT">Greater than (&gt;)</option>
            <option value="LT">Less than (&lt;)</option>
          </Select>
          <input
            v-model.number="condForms[g.id].error"
            type="number"
            step="0.1"
            class="h-8 w-24 rounded-md border border-input bg-card px-2.5 text-xs shadow-2xs"
          />
          <Button size="xs" @click="addCondition(g.id)">Add Condition</Button>
        </div>
      </Card>
    </div>
  </div>
</template>
