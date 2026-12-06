<script setup lang="ts">
import { computed, ref } from 'vue'
import { Eye, Search, Table2 } from 'lucide-vue-next'
import { Input } from '@/components/ui/input'
import { compactCount, formatCount } from '@/lib/format'
import type { DbTable } from '@/lib/types'

const props = defineProps<{ tables: DbTable[]; selected: string | undefined }>()
const emit = defineEmits<{ select: [name: string] }>()

const query = ref('')
const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q ? props.tables.filter((t) => t.name.toLowerCase().includes(q)) : props.tables
})
const groups = computed(() =>
  [
    { label: 'Tables', items: shown.value.filter((t) => t.type === 'table') },
    { label: 'Views', items: shown.value.filter((t) => t.type === 'view') },
  ].filter((g) => g.items.length),
)
const hasViews = computed(() => props.tables.some((t) => t.type === 'view'))
</script>

<template>
  <div class="flex min-h-0 flex-col overflow-hidden rounded-xl border bg-card shadow-card">
    <div class="grid gap-2.5 border-b px-3 pt-3 pb-3">
      <p class="flex items-baseline justify-between gap-2 px-0.5 text-[13px] font-medium">
        {{ hasViews ? 'Tables and views' : 'Tables' }}
        <span class="text-xs font-normal text-muted-foreground tabular-nums">{{ tables.length }}</span>
      </p>
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input v-model="query" class="h-8 pl-8 text-[13px]" placeholder="Search tables" aria-label="Search tables and views" autocomplete="off" spellcheck="false" />
      </div>
    </div>
    <nav class="max-h-60 overflow-x-hidden overflow-y-auto p-1.5 md:max-h-[calc(100svh-17rem)]" aria-label="Tables and views">
      <p v-if="!tables.length" class="px-2 py-3 text-[13px] text-muted-foreground">This database has no tables.</p>
      <p v-else-if="!shown.length" class="px-2 py-3 text-[13px] text-muted-foreground">Nothing matches.</p>
      <div v-for="g in groups" :key="g.label" class="mb-2 last:mb-0">
        <p v-if="hasViews" class="px-2 pt-1.5 pb-1 text-xs font-medium text-muted-foreground">{{ g.label }}</p>
        <ul class="grid grid-cols-[minmax(0,1fr)] gap-px">
          <li v-for="t in g.items" :key="t.name">
            <button
              type="button"
              class="group flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-[13px] transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
              :class="selected === t.name ? 'bg-muted font-medium text-foreground dark:bg-white/[0.07]' : 'text-foreground/80 hover:bg-muted/60 hover:text-foreground'"
              :aria-current="selected === t.name ? 'true' : undefined"
              @click="emit('select', t.name)"
            >
              <component
                :is="t.type === 'view' ? Eye : Table2"
                class="size-3.5 shrink-0"
                :class="selected === t.name ? 'text-foreground' : 'text-muted-foreground group-hover:text-foreground'"
              />
              <span class="min-w-0 flex-1 truncate" :title="t.name">{{ t.name }}</span>
              <span class="shrink-0 text-xs font-normal text-muted-foreground tabular-nums" :title="t.rows === null ? 'Counting took too long' : `${formatCount(t.rows)} rows`">{{ t.rows === null ? '?' : compactCount(t.rows) }}</span>
            </button>
          </li>
        </ul>
      </div>
    </nav>
  </div>
</template>
