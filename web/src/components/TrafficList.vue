<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import CompactCount from '@/components/CompactCount.vue'
import QueryError from '@/components/QueryError.vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'

export interface TrafficRow {
  key: string
  label: string
  count: number
  /** The second, muted number, when the list has an extraUnit. */
  extra?: number
  /** Shown before the label in small capitals, for example a country code. */
  prefix?: string
  /** A name that is not a real value, like "Direct / none": shown muted. */
  muted?: boolean
  /** Opens in a new tab, for example the page on the live site. */
  href?: string
}

const props = defineProps<{
  title: string
  /** One plain sentence under the title: what the list is. */
  hint?: string
  unit: string
  /** A second number per row, muted, in its own column: "Requests". */
  extraUnit?: string
  /** What the second number counts, on hover over its heading. */
  extraHint?: string
  rows: TrafficRow[]
  empty: string
  /** There may be more rows than shown (the server sent a full top 10). */
  more?: boolean
  /** Loads the whole list, for "Show all". */
  fetchAll?: () => Promise<TrafficRow[]>
  /** Under the title in the full list, for example the window. */
  description?: string
}>()

// Wide enough for "Requests" and for any short count ("12.3k", "999k").
const EXTRA_COL = 'w-15 text-right'

const top = computed(() => props.rows.reduce((m, r) => Math.max(m, r.count), 0))
const width = (count: number, max: number) => (max > 0 ? Math.max(2, (count / max) * 100) : 0)

const ROW = 'group grid gap-1.5 rounded-md px-2 py-1.5 text-[13px] transition-colors hover:bg-muted/50'

/** The server sends at most this many rows of a full list. */
const LIST_MAX = 500

const canShowAll = computed(() => !!props.fetchAll && props.more)

const open = ref(false)
const all = ref<TrafficRow[] | null>(null)
const loading = ref(false)
const error = ref<unknown>(null)
const allTop = computed(() => (all.value ?? []).reduce((m, r) => Math.max(m, r.count), 0))

// Bumped on every load and on close, so an answer that arrives late (after
// closing, or for an older window) is dropped.
let seq = 0

async function load() {
  if (!props.fetchAll) return
  const mine = ++seq
  loading.value = true
  error.value = null
  try {
    const rows = await props.fetchAll()
    if (mine === seq) all.value = rows
  } catch (e) {
    if (mine === seq) error.value = e
  } finally {
    if (mine === seq) loading.value = false
  }
}

// Fetched each time the dialog opens, so it matches the numbers on the page.
watch(open, (o) => {
  if (o) return void load()
  seq++
  all.value = null
  error.value = null
  loading.value = false
})

const capped = computed(() => (all.value?.length ?? 0) >= LIST_MAX)
</script>

<template>
  <Card>
    <CardHeader>
      <div class="flex items-baseline justify-between gap-2">
        <CardTitle>{{ title }}</CardTitle>
        <span v-if="extraUnit" class="flex gap-3 text-xs font-medium text-muted-foreground">
          <span>{{ unit }}</span><span :class="EXTRA_COL" :title="extraHint">{{ extraUnit }}</span>
        </span>
        <span v-else class="text-xs font-medium text-muted-foreground">{{ unit }}</span>
      </div>
      <CardDescription v-if="hint" class="text-xs">{{ hint }}</CardDescription>
    </CardHeader>
    <CardContent class="px-3 group-data-[size=sm]/card:px-2">
      <p v-if="rows.length === 0" class="py-8 text-center text-sm text-muted-foreground">{{ empty }}</p>
      <ul v-else class="grid grid-cols-[minmax(0,1fr)] gap-0.5">
        <li v-for="r in rows" :key="r.key" :class="ROW">
          <span class="flex items-center justify-between gap-3">
            <span class="flex min-w-0 items-center gap-2" :title="r.label">
              <span v-if="r.prefix" class="w-6 shrink-0 rounded-sm bg-muted py-px text-center text-[10px] font-medium text-muted-foreground" aria-hidden="true">{{ r.prefix }}</span>
              <a
                v-if="r.href"
                :href="r.href"
                target="_blank"
                rel="noopener noreferrer"
                class="truncate text-foreground/90 underline-offset-4 hover:text-foreground hover:underline focus-visible:underline focus-visible:outline-none"
              >{{ r.label }}</a>
              <span v-else :class="['truncate', r.muted ? 'text-muted-foreground' : 'text-foreground/90']">{{ r.label }}</span>
            </span>
            <span class="flex shrink-0 gap-3 tabular-nums">
              <span class="font-medium"><CompactCount :n="r.count" /><span v-if="extraUnit" class="sr-only"> {{ unit.toLowerCase() }},</span></span>
              <span v-if="extraUnit" :class="[EXTRA_COL, 'text-muted-foreground']"><CompactCount :n="r.extra ?? 0" /><span class="sr-only"> {{ extraUnit.toLowerCase() }}</span></span>
            </span>
          </span>
          <span class="block h-1 overflow-hidden rounded-full bg-muted" aria-hidden="true">
            <span class="block h-full rounded-full bg-brand/70 transition-[width] duration-500 group-hover:bg-brand" :style="{ width: `${width(r.count, top)}%` }" />
          </span>
        </li>
      </ul>
      <p v-if="$slots.footer && !canShowAll" class="mt-3 px-2 text-xs text-muted-foreground"><slot name="footer" /></p>
    </CardContent>
    <CardFooter v-if="canShowAll" class="mt-auto justify-between gap-3 py-2">
      <p class="text-xs text-muted-foreground"><slot name="footer" /></p>
      <Button variant="ghost" size="sm" class="-mr-2 text-xs text-muted-foreground hover:text-foreground" @click="open = true">Show all</Button>
    </CardFooter>
  </Card>

  <Dialog v-if="fetchAll" v-model:open="open">
    <DialogContent class="flex max-h-[85vh] flex-col sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
        <DialogDescription>{{ [description, unit, extraUnit, capped && 'Top 500'].filter(Boolean).join(' · ') }}</DialogDescription>
      </DialogHeader>
      <QueryError v-if="error" :error="error" @retry="load" />
      <div v-else-if="loading && !all" class="grid gap-2">
        <Skeleton v-for="i in 6" :key="i" class="h-9 w-full" />
      </div>
      <ul v-else-if="all" class="-mx-2 grid min-h-0 grid-cols-[minmax(0,1fr)] gap-0.5 overflow-y-auto px-0.5">
        <li v-if="all.length === 0" class="py-8 text-center text-sm text-muted-foreground">{{ empty }}</li>
        <li v-for="r in all" :key="r.key" :class="ROW">
          <span class="flex items-center justify-between gap-3">
            <span class="flex min-w-0 items-center gap-2" :title="r.label">
              <span v-if="r.prefix" class="w-6 shrink-0 rounded-sm bg-muted py-px text-center text-[10px] font-medium text-muted-foreground" aria-hidden="true">{{ r.prefix }}</span>
              <a
                v-if="r.href"
                :href="r.href"
                target="_blank"
                rel="noopener noreferrer"
                class="truncate text-foreground/90 underline-offset-4 hover:text-foreground hover:underline focus-visible:underline focus-visible:outline-none"
              >{{ r.label }}</a>
              <span v-else :class="['truncate', r.muted ? 'text-muted-foreground' : 'text-foreground/90']">{{ r.label }}</span>
            </span>
            <span class="flex shrink-0 gap-3 tabular-nums">
              <span class="font-medium"><CompactCount :n="r.count" /><span v-if="extraUnit" class="sr-only"> {{ unit.toLowerCase() }},</span></span>
              <span v-if="extraUnit" :class="[EXTRA_COL, 'text-muted-foreground']"><CompactCount :n="r.extra ?? 0" /><span class="sr-only"> {{ extraUnit.toLowerCase() }}</span></span>
            </span>
          </span>
          <span class="block h-1 overflow-hidden rounded-full bg-muted" aria-hidden="true">
            <span class="block h-full rounded-full bg-brand/70 transition-[width] duration-500 group-hover:bg-brand" :style="{ width: `${width(r.count, allTop)}%` }" />
          </span>
        </li>
      </ul>
    </DialogContent>
  </Dialog>
</template>
