<script setup lang="ts">
import type { QualityImpact } from '../types'
import Badge from './ui/Badge.vue'

defineProps<{
  attribute?: string
  impacts?: QualityImpact[]
}>()

function impactVariant(sev: string) {
  if (sev === 'HIGH') return 'destructive' as const
  if (sev === 'MEDIUM') return 'warning' as const
  return 'info' as const
}
</script>

<template>
  <div class="inline-flex flex-wrap items-center gap-1">
    <Badge v-if="attribute" variant="outline" class="font-mono text-[10px] uppercase">
      {{ attribute }}
    </Badge>
    <Badge
      v-for="imp in impacts || []"
      :key="imp.softwareQuality + imp.severity"
      :variant="impactVariant(imp.severity)"
      class="text-[10px]"
    >
      {{ imp.softwareQuality }}: {{ imp.severity }}
    </Badge>
  </div>
</template>
