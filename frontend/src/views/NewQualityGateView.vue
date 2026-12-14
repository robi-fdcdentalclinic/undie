<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { apiPost } from '../api/client'
import { notify } from '../stores/toast'
import CreateFormShell from '../components/CreateFormShell.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Button from '../components/ui/Button.vue'

const router = useRouter()
const name = ref('')
const saving = ref(false)
const err = ref('')

async function submit() {
  if (!name.value.trim()) return
  err.value = ''
  saving.value = true
  try {
    await apiPost('/api/qualitygates/create', { name: name.value.trim() })
    notify(`Created quality gate "${name.value.trim()}"`)
    router.push('/quality-gates')
  } catch (e: any) {
    err.value = e.message || 'Failed to create quality gate'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <CreateFormShell
    title="Create Quality Gate"
    description="Create a named gate, then add metric thresholds on the Quality Gates page."
    back-to="/quality-gates"
    back-label="Back to Quality Gates"
    :error="err"
  >
    <Card class="p-6">
      <form class="space-y-4" @submit.prevent="submit">
        <div>
          <label class="text-xs font-medium">Gate Name</label>
          <Input v-model="name" required placeholder="e.g. Strict Release Gate" class="mt-1.5" />
        </div>
        <div class="flex justify-end gap-2 border-t border-border pt-4">
          <Button type="button" variant="outline" @click="router.push('/quality-gates')">Cancel</Button>
          <Button type="submit" :disabled="saving">{{ saving ? 'Creating...' : 'Create Gate' }}</Button>
        </div>
      </form>
    </Card>
  </CreateFormShell>
</template>
