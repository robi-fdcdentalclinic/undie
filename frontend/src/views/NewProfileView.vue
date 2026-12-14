<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { apiGet, apiPost } from '../api/client'
import { notify } from '../stores/toast'
import type { QualityProfile } from '../types'
import CreateFormShell from '../components/CreateFormShell.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Select from '../components/ui/Select.vue'
import Button from '../components/ui/Button.vue'

const router = useRouter()
const form = ref({ name: '', language: 'go', parentId: '' })
const profiles = ref<QualityProfile[]>([])
const saving = ref(false)
const err = ref('')

const matchingParents = computed(() =>
  profiles.value.filter((p) => p.language === form.value.language.trim()),
)

onMounted(async () => {
  try {
    const res = await apiGet<{ profiles: QualityProfile[] }>('/api/qualityprofiles/search')
    profiles.value = res.profiles || []
  } catch {
    // ignore
  }
})

async function submit() {
  err.value = ''
  saving.value = true
  try {
    await apiPost('/api/qualityprofiles/create', {
      name: form.value.name,
      language: form.value.language,
      parentId: form.value.parentId || null,
    })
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
    description="Define a language-specific rule profile (optionally inheriting from a parent profile) to activate or override rule severities."
    back-to="/profiles"
    back-label="Back to Quality Profiles"
    :error="err"
  >
    <Card class="p-6">
      <form class="space-y-4" @submit.prevent="submit">
        <div class="grid gap-4 sm:grid-cols-3">
          <div>
            <label class="text-xs font-medium">Profile Name</label>
            <Input v-model="form.name" required placeholder="e.g. Strict Go Profile" class="mt-1.5" />
          </div>
          <div>
            <label class="text-xs font-medium">Language</label>
            <Input v-model="form.language" required placeholder="go" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Inherit From (optional)</label>
            <Select v-model="form.parentId" class="mt-1.5 w-full">
              <option value="">None (Standalone)</option>
              <option v-for="p in matchingParents" :key="p.id" :value="p.id">{{ p.name }}</option>
            </Select>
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
