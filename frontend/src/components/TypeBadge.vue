<script setup lang="ts">
import { computed } from 'vue'
import type { IssueType } from '../types'
import Badge from './ui/Badge.vue'

const props = defineProps<{ type: IssueType | string }>()

const cfg = computed(() => {
  switch (props.type) {
    case 'BUG':
      return { label: 'Bug', variant: 'destructive' as const }
    case 'VULNERABILITY':
      return { label: 'Vulnerability', variant: 'outline' as const, extra: 'border-purple-200 bg-purple-50 text-purple-700' }
    case 'SECURITY_HOTSPOT':
      return { label: 'Hotspot', variant: 'warning' as const }
    default:
      return { label: 'Code Smell', variant: 'info' as const }
  }
})
</script>

<template>
  <Badge :variant="cfg.variant" class="text-[11px] font-medium" :class="cfg.extra">
    {{ cfg.label }}
  </Badge>
</template>
