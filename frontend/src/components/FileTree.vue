<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, ChevronRight, FileCode2, Folder } from 'lucide-vue-next'
import type { Component } from '../types'

interface TreeNode {
  name: string
  path: string
  isDir: boolean
  component?: Component
  children: TreeNode[]
  loc: number
  bugs: number
  vulns: number
  smells: number
}

const props = defineProps<{
  components: Component[]
  selectedId?: string
}>()

const emit = defineEmits<{
  select: [component: Component]
}>()

const collapsed = ref<Set<string>>(new Set())

function toggleDir(path: string) {
  const next = new Set(collapsed.value)
  if (next.has(path)) next.delete(path)
  else next.add(path)
  collapsed.value = next
}

const flatRows = computed(() => {
  const files = props.components.filter((c) => c.qualifier === 'FIL')
  const root: TreeNode = { name: '', path: '', isDir: true, children: [], loc: 0, bugs: 0, vulns: 0, smells: 0 }

  for (const f of files) {
    const parts = f.path.split('/').filter(Boolean)
    let curr = root
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i]
      const isLast = i === parts.length - 1
      const nodePath = parts.slice(0, i + 1).join('/')
      let child = curr.children.find((c) => c.name === part && c.isDir === !isLast)
      if (!child) {
        child = {
          name: part,
          path: nodePath,
          isDir: !isLast,
          component: isLast ? f : undefined,
          children: [],
          loc: 0,
          bugs: 0,
          vulns: 0,
          smells: 0,
        }
        curr.children.push(child)
      }
      if (isLast) {
        child.loc = f.linesCount
        child.bugs = f.measures?.bugs ?? 0
        child.vulns = f.measures?.vulnerabilities ?? 0
        child.smells = f.measures?.code_smells ?? 0
      }
      curr = child
    }
  }

  function rollup(node: TreeNode): void {
    if (!node.isDir) return
    node.children.sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1
      return a.name.localeCompare(b.name)
    })
    let loc = 0, bugs = 0, vulns = 0, smells = 0
    for (const ch of node.children) {
      rollup(ch)
      loc += ch.loc
      bugs += ch.bugs
      vulns += ch.vulns
      smells += ch.smells
    }
    node.loc = loc
    node.bugs = bugs
    node.vulns = vulns
    node.smells = smells
  }
  rollup(root)

  const rows: { node: TreeNode; depth: number }[] = []
  function walk(node: TreeNode, depth: number) {
    for (const ch of node.children) {
      rows.push({ node: ch, depth })
      if (ch.isDir && !collapsed.value.has(ch.path)) {
        walk(ch, depth + 1)
      }
    }
  }
  walk(root, 0)
  return rows
})
</script>

<template>
  <div class="max-h-[600px] divide-y divide-slate-100 overflow-auto">
    <div v-if="flatRows.length === 0" class="p-6 text-center text-xs text-slate-500">
      No files recorded on this branch.
    </div>
    <div
      v-for="row in flatRows"
      :key="row.node.path"
      class="flex cursor-pointer items-center justify-between px-3 py-2 text-xs hover:bg-indigo-50/50"
      :class="row.node.component && row.node.component.id === selectedId ? 'bg-indigo-50 font-semibold' : ''"
      :style="{ paddingLeft: `${12 + row.depth * 16}px` }"
      @click="row.node.isDir ? toggleDir(row.node.path) : row.node.component && emit('select', row.node.component)"
    >
      <div class="flex min-w-0 items-center gap-1.5">
        <template v-if="row.node.isDir">
          <ChevronRight v-if="collapsed.has(row.node.path)" class="h-3.5 w-3.5 shrink-0 text-slate-400" />
          <ChevronDown v-else class="h-3.5 w-3.5 shrink-0 text-slate-400" />
          <Folder class="h-3.5 w-3.5 shrink-0 text-amber-500" />
          <span class="truncate font-medium text-slate-800">{{ row.node.name }}</span>
        </template>
        <template v-else>
          <FileCode2 class="ml-4 h-3.5 w-3.5 shrink-0 text-slate-400" />
          <span class="truncate font-mono text-slate-800">{{ row.node.name }}</span>
        </template>
      </div>

      <div class="ml-2 flex shrink-0 items-center gap-1.5 text-[11px] text-slate-500">
        <span>{{ row.node.loc }}</span>
        <span v-if="!row.node.isDir && row.node.component?.measures?.coverage !== undefined" class="rounded bg-emerald-100 px-1.5 text-emerald-700">
          {{ row.node.component.measures.coverage.toFixed(0) }}%
        </span>
        <span v-if="row.node.bugs > 0" class="rounded bg-rose-100 px-1.5 text-rose-700">{{ row.node.bugs }}B</span>
        <span v-if="row.node.vulns > 0" class="rounded bg-purple-100 px-1.5 text-purple-700">{{ row.node.vulns }}V</span>
        <span v-if="row.node.smells > 0" class="rounded bg-blue-100 px-1.5 text-blue-700">{{ row.node.smells }}S</span>
      </div>
    </div>
  </div>
</template>
