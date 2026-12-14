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
const form = ref({ name: '', language: 'go' })
const saving = ref(false)
const err = ref('')

async function submit() {
  err.value = ''
  saving.value = true
  try {
    await apiPost('/api/qualityprofiles/create', form.value)
    notify(`Created quality profile "${form.value.name}"`)
    router.push('/profiles')
  } catch (e: any) {
    err.value = e.message || 'Failed to create profile'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <CreateFormShell
    title="Create Quality Profile"
    description="Define a language-specific rule profile to activate or override rule severities."
    back-to="/profiles"
    back-label="Back to Quality Profiles"
    :error="err"
  >
    <Card class="p-6">
      <form class="space-y-4" @submit.prevent="submit">
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="text-xs font-medium">Profile Name</label>
            <Input v-model="form.name" required placeholder="e.g. Strict Go Profile" class="mt-1.5" />
          </div>
          <div>
            <label class="text-xs font-medium">Language</label>
            <Input v-model="form.language" required placeholder="go" class="mt-1.5 font-mono" />
          </div>
        </div>
        <div class="flex justify-end gap-2 border-t border-border pt-4">
          <Button type="button" variant="outline" @click="router.push('/profiles')">Cancel</Button>
          <Button type="submit" :disabled="saving">{{ saving ? 'Creating...' : 'Create Profile' }}</Button>
        </div>
      </form>
    </Card>
  </CreateFormShell>
</template>
