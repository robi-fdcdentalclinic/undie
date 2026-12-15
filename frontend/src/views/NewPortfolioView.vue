<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { apiPost } from '../api/client'
import { notify } from '../stores/toast'
import CreateFormShell from '../components/CreateFormShell.vue'
import Card from '../components/ui/Card.vue'
import Input from '../components/ui/Input.vue'
import Textarea from '../components/ui/Textarea.vue'
import Button from '../components/ui/Button.vue'
import Select from '../components/ui/Select.vue'

const router = useRouter()
const form = ref({ key: '', name: '', kind: 'portfolio', description: '' })
const saving = ref(false)
const err = ref('')

async function submit() {
  err.value = ''
  saving.value = true
  try {
    await apiPost('/api/portfolios/create', form.value)
    notify(`Created portfolio "${form.value.name || form.value.key}"`)
    router.push('/portfolios')
  } catch (e: any) {
    err.value = e.message || 'Failed to create portfolio'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <CreateFormShell
    title="Create Portfolio"
    description="Group multiple repositories for aggregated releasability ratings and executive reports."
    back-to="/portfolios"
    back-label="Back to Portfolios"
    :error="err"
  >
    <Card class="p-6">
      <form class="space-y-4" @submit.prevent="submit">
        <div class="grid gap-4 sm:grid-cols-3">
          <div>
            <label class="text-xs font-medium">Portfolio Key</label>
            <Input v-model="form.key" required placeholder="e.g. core-platform" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Portfolio Name</label>
            <Input v-model="form.name" required placeholder="Core Platform" class="mt-1.5" />
          </div>
          <div>
            <label class="text-xs font-medium">Kind</label>
            <Select v-model="form.kind" class="mt-1.5 w-full">
              <option value="portfolio">Portfolio</option>
              <option value="application">Application</option>
            </Select>
          </div>
        </div>
        <div>
          <label class="text-xs font-medium">Description</label>
          <Textarea v-model="form.description" :rows="3" placeholder="Optional scope notes..." class="mt-1.5" />
        </div>
        <div class="flex justify-end gap-2 border-t border-border pt-4">
          <Button type="button" variant="outline" @click="router.push('/portfolios')">Cancel</Button>
          <Button type="submit" :disabled="saving">{{ saving ? 'Creating...' : 'Create Portfolio' }}</Button>
        </div>
      </form>
    </Card>
  </CreateFormShell>
</template>
