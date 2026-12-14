<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  value?: number
  size?: 'sm' | 'md' | 'lg'
}>()

const letter = computed(() => {
  const n = Math.round(props.value ?? 1)
  return ['A', 'A', 'B', 'C', 'D', 'E'][Math.min(Math.max(n, 1), 5)]
})

const colorClass = computed(() => {
  switch (letter.value) {
    case 'A':
      return 'bg-emerald-500 text-white'
    case 'B':
      return 'bg-lime-500 text-white'
    case 'C':
      return 'bg-amber-400 text-slate-900'
    case 'D':
      return 'bg-orange-500 text-white'
    default:
      return 'bg-rose-600 text-white'
  }
})

const sizeClass = computed(() => {
  if (props.size === 'lg') return 'h-9 w-9 text-base'
  if (props.size === 'sm') return 'h-5 w-5 text-xs'
  return 'h-7 w-7 text-sm'
})
</script>

<template>
  <span
    class="inline-flex items-center justify-center rounded-full font-bold shadow-xs"
    :class="[colorClass, sizeClass]"
  >
    {{ letter }}
  </span>
</template>
