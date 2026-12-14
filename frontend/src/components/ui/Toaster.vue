<script setup lang="ts">
import { CheckCircle2, AlertCircle, Info } from 'lucide-vue-next'
import { toastState } from '../../stores/toast'
</script>

<template>
  <div class="pointer-events-none fixed bottom-4 right-4 z-[60] flex max-w-sm flex-col gap-2">
    <div
      v-for="item in toastState.items"
      :key="item.id"
      class="pointer-events-auto flex items-center gap-2 rounded-lg border px-3.5 py-2.5 text-xs font-medium shadow-lg"
      :class="
        item.variant === 'destructive'
          ? 'border-rose-300 bg-rose-50 text-rose-900 dark:border-rose-800 dark:bg-rose-950 dark:text-rose-100'
          : item.variant === 'success'
            ? 'border-emerald-300 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-100'
            : 'border-border bg-card text-foreground'
      "
    >
      <CheckCircle2 v-if="item.variant === 'success'" class="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
      <AlertCircle v-else-if="item.variant === 'destructive'" class="h-4 w-4 shrink-0 text-rose-600 dark:text-rose-400" />
      <Info v-else class="h-4 w-4 shrink-0 text-muted-foreground" />
      <span>{{ item.title }}</span>
    </div>
  </div>
</template>
