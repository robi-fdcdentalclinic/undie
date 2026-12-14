<script setup lang="ts">
import { computed } from 'vue'
import type { DuplicatedBlock, Issue } from '../types'
import { highlightLine as formatCodeLine } from '../utils/highlight'
import SeverityBadge from './SeverityBadge.vue'
import TypeBadge from './TypeBadge.vue'

const props = defineProps<{
  filePath: string
  language?: string
  lines: string[]
  issues: Issue[]
  coveredLines?: number[]
  uncoveredLines?: number[]
  duplicatedLines?: number[]
  duplicatedBlocks?: DuplicatedBlock[]
  complexity?: number
  highlightLine?: number
}>()

const issuesByLine = computed(() => {
  const map = new Map<number, Issue[]>()
  for (const iss of props.issues) {
    const ln = iss.line > 0 ? iss.line : 1
    const arr = map.get(ln) || []
    arr.push(iss)
    map.set(ln, arr)
  }
  return map
})

const coveredSet = computed(() => new Set(props.coveredLines || []))
const uncoveredSet = computed(() => new Set(props.uncoveredLines || []))
const dupSet = computed(() => new Set(props.duplicatedLines || []))
</script>

<template>
  <div class="overflow-hidden rounded-xl border border-border bg-card shadow-xs">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/50 px-4 py-2 text-xs text-muted-foreground">
      <div class="flex items-center gap-2 font-mono font-medium text-foreground">
        <span>{{ filePath }}</span>
        <span v-if="language" class="rounded bg-secondary px-1.5 py-0.5 text-[10px] uppercase text-secondary-foreground">
          {{ language }}
        </span>
      </div>
      <div class="flex items-center gap-3 text-[11px]">
        <span v-if="coveredSet.size || uncoveredSet.size" class="flex items-center gap-1">
          <span class="inline-block h-2.5 w-1.5 rounded-xs bg-emerald-500" /> Covered ({{ coveredSet.size }})
          <span class="ml-1 inline-block h-2.5 w-1.5 rounded-xs bg-rose-500" /> Uncovered ({{ uncoveredSet.size }})
        </span>
        <span v-if="dupSet.size" class="flex items-center gap-1">
          <span class="inline-block h-2.5 w-1.5 rounded-xs bg-amber-400" /> Duplicated ({{ dupSet.size }})
        </span>
        <span v-if="complexity && complexity > 0" class="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] text-foreground">
          Complexity {{ complexity }}
        </span>
        <span>{{ lines.length }} lines · {{ issues.length }} findings</span>
      </div>
    </div>

    <div
      v-if="duplicatedBlocks && duplicatedBlocks.length > 0"
      class="border-b border-amber-500/20 bg-amber-500/5 px-4 py-2 text-[11px] text-muted-foreground"
    >
      <div class="font-semibold text-amber-700 dark:text-amber-400">
        Duplicated Blocks ({{ duplicatedBlocks.length }})
      </div>
      <div class="mt-1 flex flex-wrap gap-2">
        <span
          v-for="(blk, bi) in duplicatedBlocks"
          :key="bi"
          class="rounded border border-amber-500/30 bg-card px-2 py-0.5 font-mono"
        >
          L{{ blk.startLine }}–{{ blk.endLine }} ↔ {{ blk.targetPath }}:{{ blk.targetStartLine }}–{{ blk.targetEndLine }}
        </span>
      </div>
    </div>

    <div v-if="lines.length === 0 || (lines.length === 1 && lines[0] === '')" class="p-6 text-center text-sm text-slate-500">
      Source snapshot was not uploaded for this file. Submit a scan with source collection enabled to view inline code.
      <div v-if="issues.length" class="mt-4 space-y-2 text-left">
        <div
          v-for="iss in issues"
          :key="iss.id"
          class="rounded border border-amber-200 bg-amber-50 p-3 text-xs"
        >
          <div class="flex flex-wrap items-center gap-2">
            <TypeBadge :type="iss.issueType" />
            <SeverityBadge :severity="iss.severity" />
            <span class="font-mono text-slate-600">Line {{ iss.line }}</span>
            <span class="font-mono text-slate-500">{{ iss.ruleKey }}</span>
          </div>
          <p class="mt-1 font-medium text-slate-800">{{ iss.message }}</p>
        </div>
      </div>
    </div>

    <div v-else class="max-h-[600px] overflow-auto font-mono text-xs leading-5">
      <table class="w-full border-collapse">
        <tbody>
          <template v-for="(line, idx) in lines" :key="idx">
            <tr
              :class="[
                highlightLine === idx + 1 ? 'bg-amber-500/15' : 'hover:bg-muted/50',
                issuesByLine.has(idx + 1) ? 'bg-rose-500/10' : '',
              ]"
            >
              <td class="w-12 select-none border-r border-border bg-muted/40 px-2 py-0.5 text-right text-muted-foreground">
                {{ idx + 1 }}
              </td>
              <td
                class="w-1.5 select-none"
                :title="coveredSet.has(idx + 1) ? 'Covered by tests' : uncoveredSet.has(idx + 1) ? 'Not covered by tests' : ''"
                :class="
                  coveredSet.has(idx + 1)
                    ? 'bg-emerald-500'
                    : uncoveredSet.has(idx + 1)
                      ? 'bg-rose-500'
                      : 'bg-transparent'
                "
              />
              <td
                class="w-1 select-none"
                :title="dupSet.has(idx + 1) ? 'Duplicated line block' : ''"
                :class="dupSet.has(idx + 1) ? 'bg-amber-400' : 'bg-transparent'"
              />
              <td
                class="whitespace-pre px-3 py-0.5 text-foreground"
                v-html="formatCodeLine(line, language)"
              />
            </tr>
            <tr v-if="issuesByLine.has(idx + 1)">
              <td colspan="4" class="border-y border-amber-500/30 bg-amber-500/10 px-4 py-2 font-sans">
                <div class="space-y-2">
                  <div
                    v-for="iss in issuesByLine.get(idx + 1)"
                    :key="iss.id"
                    class="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-card px-3 py-2 shadow-2xs"
                  >
                    <div class="space-y-0.5">
                      <div class="flex flex-wrap items-center gap-2">
                        <TypeBadge :type="iss.issueType" />
                        <SeverityBadge :severity="iss.severity" />
                        <span class="font-mono text-[11px] text-muted-foreground">{{ iss.ruleKey }}</span>
                        <span class="rounded bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                          {{ iss.status }}
                        </span>
                      </div>
                      <div class="text-xs font-medium text-foreground">{{ iss.message }}</div>
                    </div>
                  </div>
                </div>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
  </div>
</template>
