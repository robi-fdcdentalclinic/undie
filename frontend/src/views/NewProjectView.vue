<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { apiPost } from '../api/client'
import { notify } from '../stores/toast'
import type { Project } from '../types'
import CreateFormShell from '../components/CreateFormShell.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Textarea from '../components/ui/Textarea.vue'
import Select from '../components/ui/Select.vue'
import Button from '../components/ui/Button.vue'

const router = useRouter()
const form = ref({
  key: '',
  name: '',
  defaultBranch: 'main',
  visibility: 'public',
  description: '',
})
const saving = ref(false)
const err = ref('')

async function submit() {
  err.value = ''
  saving.value = true
  try {
    const res = await apiPost<{ project: Project }>('/api/projects/create', form.value)
    notify(`Created project "${res.project.name}"`)
    router.push(`/project/${encodeURIComponent(res.project.key)}`)
  } catch (e: any) {
    err.value = e.message || 'Failed to create project'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <CreateFormShell
    title="Create Project"
    description="Register a repository to track analysis runs, quality gates, and issues."
    back-to="/projects"
    back-label="Back to Projects"
    :error="err"
  >
    <Card class="p-6">
      <form class="space-y-4" @submit.prevent="submit">
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="text-xs font-medium">Project Key</label>
            <Input v-model="form.key" required placeholder="e.g. my-service" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Display Name</label>
            <Input v-model="form.name" required placeholder="My Service" class="mt-1.5" />
          </div>
          <div>
            <label class="text-xs font-medium">Default Branch</label>
            <Input v-model="form.defaultBranch" placeholder="main" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Visibility</label>
            <Select v-model="form.visibility" class="mt-1.5 w-full">
              <option value="public">Public</option>
              <option value="private">Private</option>
            </Select>
          </div>
        </div>
        <div>
          <label class="text-xs font-medium">Description</label>
          <Textarea v-model="form.description" :rows="3" placeholder="Optional repository description..." class="mt-1.5" />
        </div>
        <div class="flex justify-end gap-2 border-t border-border pt-4">
          <Button type="button" variant="outline" @click="router.push('/projects')">Cancel</Button>
          <Button type="submit" :disabled="saving">{{ saving ? 'Creating...' : 'Create Project' }}</Button>
        </div>
      </form>
    </Card>
  </CreateFormShell>
</template>
