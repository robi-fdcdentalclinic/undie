<script setup lang="ts">
import { cn } from '../../lib/utils'

const props = defineProps<{
  variant?: 'default' | 'destructive' | 'success'
  class?: string
}>()
</script>

<template>
  <div
    role="alert"
    :class="
      cn(
        'rounded-lg border px-4 py-3 text-xs font-medium',
        variant === 'destructive'
          ? 'border-rose-200 bg-rose-50 text-rose-800'
          : variant === 'success'
            ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
            : 'border-border bg-muted/50 text-foreground',
        props.class,
      )
    "
  >
    <slot />
  </div>
</template>
