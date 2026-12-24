<script setup lang="ts">
import { computed, ref } from 'vue'
import { Eye, Search, SquareTerminal, Table2 } from 'lucide-vue-next'
import { compactCount, formatCount } from '@/lib/format'
import type { DbTable } from '@/lib/types'

const props = defineProps<{ tables: DbTable[]; /** The open table; undefined while the SQL console is open. */ selected: string | undefined }>()
const emit = defineEmits<{ select: [name: string]; sql: [] }>()

const query = ref('')
const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q ? props.tables.filter((t) => t.name.toLowerCase().includes(q)) : props.tables
})
const hasViews = computed(() => props.tables.some((t) => t.type === 'view'))
const groups = computed(() =>
  [
    { label: 'Tables', items: shown.value.filter((t) => t.type === 'table') },
    { label: 'Views', items: shown.value.filter((t) => t.type === 'view') },
  ].filter((g) => g.items.length),
)

function openFirst() {
  const t = groups.value[0]?.items[0]
  if (query.value.trim() && t) emit('select', t.name)
}
const item = 'group flex h-8 w-full items-center gap-2.5 rounded-md px-2 text-left text-[13px] transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring'
const look = (on: boolean) => (on ? 'bg-foreground/8 font-medium text-foreground' : 'text-foreground/80 hover:bg-foreground/5 hover:text-foreground')
</script>

<template>
  <div class="flex min-h-0 flex-col">
    <label class="relative block shrink-0 border-b">
      <Search class="pointer-events-none absolute top-1/2 left-4 size-3.5 -translate-y-1/2 text-muted-foreground" />
      <input
        v-model="query"
        type="search"
        class="h-12 w-full bg-transparent pr-3 pl-10 text-[13px] outline-none placeholder:text-muted-foreground focus-visible:shadow-[inset_0_0_0_1.5px_var(--ring)] [&::-webkit-search-cancel-button]:hidden"
        :placeholder="`Find in ${tables.length} ${tables.length === 1 ? 'table' : 'tables'}`"
        aria-label="Search tables and views"
        autocomplete="off"
        spellcheck="false"
        @keydown.enter="openFirst"
        @keydown.esc="query = ''"
      />
    </label>
    <nav class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain p-2" aria-label="Tables and views">
      <p v-if="!tables.length" class="px-2 py-2 text-[13px] text-muted-foreground">No tables yet.</p>
      <p v-else-if="!shown.length" class="px-2 py-2 text-[13px] text-muted-foreground">Nothing matches.</p>
      <div v-for="g in groups" :key="g.label" class="mb-3 last:mb-0">
        <p v-if="hasViews" class="px-2 pt-1 pb-1.5 text-xs font-medium text-muted-foreground">{{ g.label }}</p>
        <ul class="grid grid-cols-[minmax(0,1fr)] gap-px">
          <li v-for="t in g.items" :key="t.name">
            <button type="button" :class="[item, look(selected === t.name)]" :aria-current="selected === t.name ? 'true' : undefined" @click="emit('select', t.name)">
              <component :is="t.type === 'view' ? Eye : Table2" class="size-3.5 shrink-0" :class="selected === t.name ? 'text-primary-text' : 'text-muted-foreground/70'" />
              <span class="min-w-0 flex-1 truncate" :class="t.rows === 0 && selected !== t.name && 'text-muted-foreground'" :title="t.name">{{ t.name }}</span>
              <span class="shrink-0 text-[11px] font-normal text-muted-foreground tabular-nums" :title="t.rows === null ? 'Counting took too long' : `${formatCount(t.rows)} rows`">{{ t.rows === null ? '?' : t.rows === 0 ? '' : compactCount(t.rows) }}</span>
            </button>
          </li>
        </ul>
      </div>
    </nav>
    <div class="shrink-0 border-t p-2">
      <button type="button" :class="[item, look(selected === undefined)]" :aria-current="selected === undefined ? 'true' : undefined" @click="emit('sql')">
        <SquareTerminal class="size-3.5 shrink-0" :class="selected === undefined ? 'text-primary-text' : 'text-muted-foreground/70'" /> SQL console
      </button>
    </div>
  </div>
</template>
