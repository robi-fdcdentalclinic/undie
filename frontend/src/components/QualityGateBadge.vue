<script setup lang="ts">
import { computed } from 'vue'
import type { QGStatus } from '../types'
import Badge from './ui/Badge.vue'

const props = defineProps<{ status: QGStatus | string }>()

const cfg = computed(() => {
  if (props.status === 'OK') {
    return { label: 'Passed', variant: 'success' as const, dot: 'bg-emerald-500' }
  }
  if (props.status === 'ERROR') {
    return { label: 'Failed', variant: 'destructive' as const, dot: 'bg-rose-500' }
  }
  return { label: 'Not computed', variant: 'secondary' as const, dot: 'bg-slate-400' }
})
</script>

<template>
  <Badge :variant="cfg.variant" class="rounded-full px-2.5">
    <span class="h-1.5 w-1.5 rounded-full" :class="cfg.dot" />
    {{ cfg.label }}
  </Badge>
</template>
