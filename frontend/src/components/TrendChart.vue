<script setup lang="ts">
import { computed } from 'vue'
import type { MeasureHistoryPoint } from '../types'

const props = defineProps<{
  history: MeasureHistoryPoint[]
}>()

const W = 520
const H = 140
const PAD = 16

function buildPolyline(values: number[], maxOverride?: number): string {
  if (values.length === 0) return ''
  const maxVal = maxOverride ?? Math.max(1, ...values)
  return values
    .map((v, i) => {
      const x = values.length === 1 ? W / 2 : PAD + (i * (W - PAD * 2)) / (values.length - 1)
      const y = H - PAD - (Math.min(v, maxVal) / maxVal) * (H - PAD * 2)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')
}

const bugsSeries = computed(() => props.history.map((p) => p.metrics.bugs ?? 0))
const smellsSeries = computed(() => props.history.map((p) => p.metrics.code_smells ?? 0))
const covSeries = computed(() => props.history.map((p) => p.metrics.coverage ?? 0))
const dupSeries = computed(() => props.history.map((p) => p.metrics.duplicated_lines_density ?? 0))
const maxIssues = computed(() => Math.max(1, ...bugsSeries.value, ...smellsSeries.value))
</script>

<template>
  <div v-if="history.length > 0" class="grid gap-4 lg:grid-cols-2">
    <div class="rounded-xl border border-border bg-card p-4 shadow-xs">
      <div class="flex items-center justify-between text-xs">
        <span class="font-semibold uppercase text-muted-foreground">Issues Trend ({{ history.length }} scans)</span>
        <div class="flex items-center gap-3">
          <span class="flex items-center gap-1 text-rose-600"><span class="h-2 w-2 rounded-full bg-rose-500" /> Bugs</span>
          <span class="flex items-center gap-1 text-indigo-600"><span class="h-2 w-2 rounded-full bg-indigo-500" /> Code Smells</span>
        </div>
      </div>
      <svg :viewBox="`0 0 ${W} ${H}`" class="mt-2 h-32 w-full">
        <line :x1="PAD" :y1="H - PAD" :x2="W - PAD" :y2="H - PAD" stroke="#e2e8f0" stroke-width="1" />
        <polyline
          fill="none"
          stroke="#6366f1"
          stroke-width="2"
          :points="buildPolyline(smellsSeries, maxIssues)"
        />
        <polyline
          fill="none"
          stroke="#e11d48"
          stroke-width="2.5"
          :points="buildPolyline(bugsSeries, maxIssues)"
        />
      </svg>
    </div>

    <div class="rounded-xl border border-border bg-card p-4 shadow-xs">
      <div class="flex items-center justify-between text-xs">
        <span class="font-semibold uppercase text-muted-foreground">Coverage & Duplication (%)</span>
        <div class="flex items-center gap-3">
          <span class="flex items-center gap-1 text-emerald-700"><span class="h-2 w-2 rounded-full bg-emerald-500" /> Coverage</span>
          <span class="flex items-center gap-1 text-amber-600"><span class="h-2 w-2 rounded-full bg-amber-500" /> Duplication</span>
        </div>
      </div>
      <svg :viewBox="`0 0 ${W} ${H}`" class="mt-2 h-32 w-full">
        <line :x1="PAD" :y1="H - PAD" :x2="W - PAD" :y2="H - PAD" stroke="#e2e8f0" stroke-width="1" />
        <polyline
          fill="none"
          stroke="#10b981"
          stroke-width="2.5"
          :points="buildPolyline(covSeries, 100)"
        />
        <polyline
          fill="none"
          stroke="#f59e0b"
          stroke-width="2"
          :points="buildPolyline(dupSeries, 100)"
        />
      </svg>
    </div>
  </div>
</template>
