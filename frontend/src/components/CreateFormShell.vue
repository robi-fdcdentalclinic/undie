<script setup lang="ts">
import { useRouter } from 'vue-router'
import { ArrowLeft } from 'lucide-vue-next'
import { authState } from '../stores/auth'
import Button from './ui/Button.vue'
import Card from './ui/Card.vue'
import Alert from './ui/Alert.vue'

defineProps<{
  title: string
  description?: string
  backTo: string
  backLabel: string
  error?: string
}>()

const router = useRouter()
</script>

<template>
  <div class="w-full space-y-6">
    <div class="space-y-1">
      <Button variant="ghost" size="xs" class="-ml-2 text-muted-foreground" @click="router.push(backTo)">
        <ArrowLeft class="h-3.5 w-3.5" />
        {{ backLabel }}
      </Button>
      <h1 class="text-2xl font-bold tracking-tight">{{ title }}</h1>
      <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
    </div>

    <Alert v-if="error" variant="destructive">{{ error }}</Alert>

    <Card v-if="!authState.user" class="p-8 text-center text-sm text-muted-foreground">
      Please
      <button class="cursor-pointer font-semibold text-foreground underline" @click="authState.loginModalOpen = true">
        sign in
      </button>
      to continue.
    </Card>

    <slot v-else />
  </div>
</template>
