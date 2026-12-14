<script setup lang="ts">
import { computed } from 'vue'
import type { Severity } from '../types'
import Badge from './ui/Badge.vue'

const props = defineProps<{ severity: Severity | string }>()

const variant = computed(() => {
  switch (props.severity) {
    case 'BLOCKER':
    case 'CRITICAL':
      return 'destructive' as const
    case 'MAJOR':
      return 'warning' as const
    case 'MINOR':
      return 'info' as const
    default:
      return 'secondary' as const
  }
})
</script>

<template>
  <Badge :variant="variant" class="text-[11px] tracking-wide" :class="severity === 'BLOCKER' ? 'bg-rose-700 text-white border-rose-700' : ''">
    {{ severity }}
  </Badge>
</template>
