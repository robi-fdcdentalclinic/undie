<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { apiPost } from '../api/client'
import { notify } from '../stores/toast'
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
  description: '',
  whyIssue: '',
  howToFix: '',
  noncompliantExample: '',
  compliantExample: '',
  language: 'go',
  issueType: 'CODE_SMELL',
  severity: 'MAJOR',
  cleanCodeAttribute: 'CONVENTIONAL',
  remediationMinutes: 10,
})
const saving = ref(false)
const err = ref('')

async function submit() {
  err.value = ''
  saving.value = true
  try {
    await apiPost('/api/rules/create', form.value)
    notify(`Created coding rule "${form.value.key}"`)
    router.push('/rules')
  } catch (e: any) {
    err.value = e.message || 'Failed to create rule'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <CreateFormShell
    title="Create Custom Rule"
    description="Define rule metadata, Clean Code taxonomy, remediation guidance, and examples."
    back-to="/rules"
    back-label="Back to Coding Rules"
    :error="err"
  >
    <Card class="p-6">
      <form class="space-y-5" @submit.prevent="submit">
        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="text-xs font-medium">Rule Key</label>
            <Input v-model="form.key" required placeholder="e.g. custom:no-fmt-print" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Rule Title</label>
            <Input v-model="form.name" required placeholder="Avoid fmt.Println in production" class="mt-1.5" />
          </div>
        </div>

        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <label class="text-xs font-medium">Language</label>
            <Input v-model="form.language" required placeholder="go" class="mt-1.5 font-mono" />
          </div>
          <div>
            <label class="text-xs font-medium">Issue Type</label>
            <Select v-model="form.issueType" class="mt-1.5 w-full">
              <option value="CODE_SMELL">Code Smell</option>
              <option value="BUG">Bug</option>
              <option value="VULNERABILITY">Vulnerability</option>
              <option value="SECURITY_HOTSPOT">Hotspot</option>
            </Select>
          </div>
          <div>
            <label class="text-xs font-medium">Severity</label>
            <Select v-model="form.severity" class="mt-1.5 w-full">
              <option value="INFO">Info</option>
              <option value="MINOR">Minor</option>
              <option value="MAJOR">Major</option>
              <option value="CRITICAL">Critical</option>
              <option value="BLOCKER">Blocker</option>
            </Select>
          </div>
          <div>
            <label class="text-xs font-medium">Clean Code Attribute</label>
            <Select v-model="form.cleanCodeAttribute" class="mt-1.5 w-full">
              <option value="CONVENTIONAL">CONVENTIONAL</option>
              <option value="LOGICAL">LOGICAL</option>
              <option value="TRUSTWORTHY">TRUSTWORTHY</option>
              <option value="CLEAR">CLEAR</option>
              <option value="MODULAR">MODULAR</option>
              <option value="LAWFUL">LAWFUL</option>
            </Select>
          </div>
        </div>

        <div>
          <label class="text-xs font-medium">Short Summary</label>
          <Textarea v-model="form.description" :rows="2" placeholder="Concise description of what this rule detects..." class="mt-1.5" />
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="text-xs font-medium">Why is this an issue?</label>
            <Textarea v-model="form.whyIssue" :rows="3" placeholder="Optional risk/impact explanation..." class="mt-1.5" />
          </div>
          <div>
            <label class="text-xs font-medium">How to fix it?</label>
            <Textarea v-model="form.howToFix" :rows="3" placeholder="Optional remediation steps..." class="mt-1.5" />
          </div>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <div>
            <label class="text-xs font-medium">Noncompliant Example</label>
            <Textarea v-model="form.noncompliantExample" :rows="4" placeholder="Code triggering the rule..." class="mt-1.5 font-mono text-xs" />
          </div>
          <div>
            <label class="text-xs font-medium">Compliant Example</label>
            <Textarea v-model="form.compliantExample" :rows="4" placeholder="Fixed code..." class="mt-1.5 font-mono text-xs" />
          </div>
        </div>

        <div class="flex justify-end gap-2 border-t border-border pt-4">
          <Button type="button" variant="outline" @click="router.push('/rules')">Cancel</Button>
          <Button type="submit" :disabled="saving">{{ saving ? 'Creating...' : 'Create Rule' }}</Button>
        </div>
      </form>
    </Card>
  </CreateFormShell>
</template>
