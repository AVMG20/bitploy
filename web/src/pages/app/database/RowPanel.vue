<script setup lang="ts">
import { computed } from 'vue'
import { ArrowUpRight, ChevronDown, ChevronUp, Copy, KeyRound, Lock, X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { readableDates } from '@/composables/useDbPrefs'
import { gridTime, prettyJson, unixTime } from '@/lib/dbGrid'
import { copyableText, fullView, isBlob } from '@/lib/dbvalue'
import { formatCount } from '@/lib/format'
import { copyText } from '@/lib/notify'
import type { ForeignKeyRef } from '@/lib/sqlSchema'
import type { DbColumn, DbValue } from '@/lib/types'
import { gridColumns } from './grid'

// Every value of the chosen row under each other, next to the grid (over it where
// there is no room). It follows the chosen row.
const props = defineProps<{
  /** Next to the grid instead of over it. */
  docked: boolean
  /** The row's number as the grid shows it; null when no row is chosen. */
  number: number | null
  columns: string[]
  values: DbValue[]
  meta?: DbColumn[]
  refs?: Record<string, ForeignKeyRef>
  hasPrev: boolean
  hasNext: boolean
}>()
const emit = defineEmits<{ close: []; step: [by: number]; view: [col: number]; follow: [col: number] }>()

/** Longer than this, and the value has a place of its own. */
const MAX = 1200

const fields = computed(() =>
  gridColumns(props.columns, [props.values], { meta: props.meta, refs: props.refs }).map((c) => {
    const value = props.values[c.index] ?? null
    const full = fullView(value)
    const time = c.time && readableDates.value ? unixTime(value) : null
    const text = full.hex ? full.text.split('\n').slice(0, 4).join('\n') : (prettyJson(full.text) ?? full.text)
    return { ...c, value, kind: full.kind, hex: full.hex, text: text.slice(0, MAX), more: full.truncated || text.length > MAX || full.hex, time: time ? gridTime(time) : null }
  }),
)
</script>

<template>
  <aside class="flex flex-col border-l bg-card" :class="docked ? 'w-84 shrink-0' : 'absolute inset-y-0 right-0 z-40 w-full max-w-sm shadow-raised'" aria-label="Row" data-testid="db-row-panel">
    <header class="flex h-9 shrink-0 items-center gap-0.5 border-b pr-1.5 pl-4">
      <p class="flex-1 text-[13px] font-medium tabular-nums">{{ number === null ? 'Row' : `Row ${formatCount(number)}` }}</p>
      <Button variant="ghost" size="icon-xs" class="text-muted-foreground" :disabled="!hasPrev" aria-label="Previous row" title="Previous row" @click="emit('step', -1)"><ChevronUp /></Button>
      <Button variant="ghost" size="icon-xs" class="text-muted-foreground" :disabled="!hasNext" aria-label="Next row" title="Next row" @click="emit('step', 1)"><ChevronDown /></Button>
      <Button variant="ghost" size="icon-xs" class="text-muted-foreground" aria-label="Close" title="Close" @click="emit('close')"><X /></Button>
    </header>
    <p v-if="number === null" class="px-4 py-6 text-[13px] text-muted-foreground">Click a row to see all its values.</p>
    <dl v-else class="min-h-0 flex-1 overflow-y-auto overscroll-contain py-1.5">
      <div v-for="f in fields" :key="f.index" class="group/field px-4 py-2">
        <dt class="flex h-5 items-center gap-1.5 text-xs text-muted-foreground">
          <KeyRound v-if="f.pk" class="size-3 shrink-0 text-warning-text" aria-label="Primary key" />
          <span class="min-w-0 truncate font-medium">{{ f.name }}</span>
          <span v-if="f.type" class="min-w-0 shrink-[4] truncate font-mono text-[11px] opacity-70">{{ f.type.toLowerCase() }}</span>
          <span class="flex-1" />
          <button
            v-if="!f.redacted && f.value !== null"
            type="button"
            class="-mr-1 inline-flex size-5 items-center justify-center rounded opacity-0 group-hover/field:opacity-100 hover:bg-foreground/8 hover:text-foreground focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-ring pointer-coarse:opacity-100"
            :aria-label="`Copy ${f.name}`"
            title="Copy"
            @click="copyText(copyableText(f.value), isBlob(f.value) ? 'Base64 copied' : 'Value copied')"
          >
            <Copy class="size-3" />
          </button>
        </dt>
        <dd class="mt-0.5 text-[13px]">
          <span v-if="f.redacted" class="inline-flex items-center gap-1.5 text-muted-foreground/70"><Lock class="size-3" /> hidden</span>
          <span v-else-if="f.value === null" class="text-xs tracking-wide text-muted-foreground/55">NULL</span>
          <span v-else-if="f.value === ''" class="text-muted-foreground/55 italic">empty</span>
          <template v-else>
            <template v-if="f.time">
              <span class="font-mono text-[12.5px]">{{ f.time }}</span>
              <span class="ml-2 font-mono text-[11px] text-muted-foreground">{{ f.text }}</span>
            </template>
            <span v-else class="font-mono text-[12.5px] leading-relaxed" :class="f.hex ? 'block overflow-x-auto whitespace-pre' : 'break-words whitespace-pre-wrap'">{{ f.text }}<template v-if="f.more && !f.hex">…</template></span>
            <button v-if="f.more" type="button" class="mt-1 block text-xs font-medium text-primary-text underline-offset-4 hover:underline" @click="emit('view', f.index)">Show all of it</button>
            <button v-if="f.ref" type="button" class="mt-1 flex items-center gap-0.5 text-xs font-medium text-primary-text underline-offset-4 hover:underline" @click="emit('follow', f.index)">Open in {{ f.ref.table }} <ArrowUpRight class="size-3.5" /></button>
          </template>
        </dd>
      </div>
    </dl>
  </aside>
</template>
