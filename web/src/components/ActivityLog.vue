<script setup lang="ts">
// An activity list with its search, filter and refresh: Admin > Activity log
// (every row) and the Activity page (a user's own). The page fetches the
// entries and turns them into rows (lib/audit.ts); this shows them the same
// way on both: a timeline per day, like Recent activity on Home.
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { RefreshCw, SearchX } from 'lucide-vue-next'
import EmptyState from '@/components/EmptyState.vue'
import ListSearch from '@/components/ListSearch.vue'
import Toolbar from '@/components/Toolbar.vue'
import QueryError from '@/components/QueryError.vue'
import RelativeTime from '@/components/RelativeTime.vue'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { useQueryParam } from '@/composables/useQueryParam'
import { ACTIVITY_ICON_CLASS, activityIcon, activityTone } from '@/lib/activityIcons'
import { AUDIT_GROUPS, auditLabel, filterAuditRows } from '@/lib/audit'
import type { AuditGroup, AuditRow } from '@/lib/audit'
import { channelLabel } from '@/lib/format'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    rows: AuditRow[]
    pending: boolean
    error: unknown
    fetching: boolean
    hasMore: boolean
    fetchingMore: boolean
    /** A "Where from" column with the IP address (admins). Else the address, when known, goes under the channel. */
    whereColumn?: boolean
    /** The app or project in a column of its own, else after what happened. */
    targetColumn?: boolean
    /** Other words for the kinds in the filter. */
    groupLabels?: Partial<Record<AuditGroup, string>>
    emptyTitle?: string
    emptyDescription?: string
  }>(),
  {
    whereColumn: false,
    targetColumn: false,
    groupLabels: () => ({}),
    emptyTitle: 'Nothing logged yet.',
    emptyDescription: 'Every change shows up here for 90 days.',
  },
)
const emit = defineEmits<{ refresh: []; more: [] }>()

const groups = computed(() => AUDIT_GROUPS.map((g) => ({ ...g, label: props.groupLabels[g.value] ?? g.label })))

// ---------------------------------------------------------------- filters, kept in the address
const kind = useQueryParam('kind', 'all', ['all', ...AUDIT_GROUPS.map((g) => g.value)])
const search = useQueryParam('q', '')
const shown = computed(() => filterAuditRows(props.rows, kind.value, search.value))
const filtering = computed(() => kind.value !== 'all' || !!search.value.trim())

// ---------------------------------------------------------------- one timeline per day
function dayKey(ts: string): string {
  const d = new Date(ts)
  return Number.isNaN(d.getTime()) ? '' : `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
}
function dayLabel(ts: string): string {
  const d = new Date(ts)
  if (Number.isNaN(d.getTime())) return 'Earlier'
  const today = new Date()
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1)
  if (dayKey(ts) === dayKey(today.toISOString())) return 'Today'
  if (dayKey(ts) === dayKey(yesterday.toISOString())) return 'Yesterday'
  return d.toLocaleDateString(undefined, {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    year: d.getFullYear() === today.getFullYear() ? undefined : 'numeric',
  })
}
const days = computed(() => {
  const out: { key: string; label: string; rows: AuditRow[] }[] = []
  for (const r of shown.value) {
    const key = dayKey(r.ts)
    const last = out[out.length - 1]
    if (last && last.key === key) last.rows.push(r)
    else out.push({ key, label: dayLabel(r.ts), rows: [r] })
  }
  return out
})

</script>

<template>
  <!-- min-w-0: long lines truncate in their box instead of widening the page. -->
  <div class="grid min-w-0 gap-4">
    <Toolbar>
      <ListSearch v-model="search" class="min-w-0 flex-[1_1_12rem] sm:max-w-xs" placeholder="Search who, what or which app" label="Search the activity" />
      <Select v-model="kind">
        <SelectTrigger class="w-44" aria-label="Kind of activity"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem value="all">Everything</SelectItem>
          <SelectItem v-for="g in groups" :key="g.value" :value="g.value">{{ g.label }}</SelectItem>
        </SelectContent>
      </Select>
      <Button variant="outline" class="ml-auto" :disabled="fetching" @click="emit('refresh')">
        <RefreshCw :class="cn('text-muted-foreground', fetching && 'animate-spin motion-reduce:animate-none')" /> Refresh
      </Button>
    </Toolbar>
    <QueryError v-if="error" :error="error" @retry="emit('refresh')" />
    <div v-else-if="pending" class="grid gap-5 rounded-xl border bg-card px-5 py-5 shadow-card">
      <div v-for="i in 5" :key="i" class="flex items-center gap-3.5">
        <Skeleton class="size-7 shrink-0 rounded-full" />
        <div class="grid flex-1 gap-1.5">
          <Skeleton class="h-3.5 w-2/3 max-w-sm" />
          <Skeleton class="h-3 w-1/3 max-w-40" />
        </div>
      </div>
    </div>
    <EmptyState v-else-if="!rows.length" :title="emptyTitle" :description="emptyDescription" />
    <template v-else>
      <EmptyState
        v-if="!shown.length"
        :icon="SearchX"
        title="Nothing matches."
        :description="hasMore ? 'Only the entries loaded so far are searched. Load older ones below, or change the filter.' : 'Change the search or the kind of activity.'"
      >
        <Button variant="outline" @click="search = ''; kind = 'all'">Show everything</Button>
      </EmptyState>
      <div v-else class="min-w-0 overflow-hidden rounded-xl border bg-card shadow-card">
        <section v-for="(d, di) in days" :key="`${d.key}:${di}`" :aria-label="d.label" :class="di > 0 && 'border-t'">
          <h2 class="flex items-center justify-between gap-3 bg-muted/40 px-5 py-2 text-xs font-medium text-muted-foreground dark:bg-white/[0.02]">
            {{ d.label }}
            <span class="font-normal tabular-nums">{{ d.rows.length }}</span>
          </h2>
          <ol class="px-5 pt-4 pb-1">
            <li v-for="(r, i) in d.rows" :key="r.id" class="relative flex gap-3.5 pb-4">
              <span v-if="i < d.rows.length - 1" class="absolute top-8 bottom-0 left-[13px] w-px bg-border" aria-hidden="true" />
              <span :class="cn('relative z-[1] flex size-7 shrink-0 items-center justify-center rounded-full border bg-card', ACTIVITY_ICON_CLASS[activityTone(r)])">
                <component :is="activityIcon(r)" class="size-3.5" aria-hidden="true" />
              </span>

              <div class="min-w-0 flex-1 pt-0.5">
                <div class="flex items-baseline gap-3">
                  <div class="min-w-0 flex-1 text-[13px] max-sm:break-words sm:truncate">
                    <!-- The action's code (deployment.queue) is on hover and in the search, not in the way. -->
                    <span class="font-medium text-foreground" :title="r.action">{{ r.label ?? auditLabel(r.action) }}</span>
                    <!-- With a column for it, the app sits on the right on a wide screen and here on a smaller one. -->
                    <span v-if="r.target" :class="targetColumn && 'md:hidden'">
                      <span class="text-muted-foreground">{{ ' · ' }}</span>
                      <RouterLink v-if="r.target.to" :to="r.target.to" class="text-foreground/90 hover:underline">{{ r.target.text }}</RouterLink>
                      <span v-else class="text-muted-foreground">{{ r.target.text }}</span>
                    </span>
                  </div>
                  <span v-if="targetColumn && r.target" class="hidden max-w-[14rem] min-w-0 shrink text-right text-[13px] md:block">
                    <RouterLink
                      v-if="r.target.to"
                      :to="r.target.to"
                      class="inline-flex max-w-full items-center rounded-md border bg-muted/50 px-1.5 py-0.5 text-xs font-medium text-foreground hover:border-foreground/20 hover:bg-accent"
                    >
                      <span class="truncate">{{ r.target.text }}</span>
                    </RouterLink>
                    <span v-else class="inline-flex max-w-full items-center rounded-md border px-1.5 py-0.5 text-xs text-muted-foreground"><span class="truncate">{{ r.target.text }}</span></span>
                    <span v-if="r.target.sub" class="mt-0.5 block truncate text-xs text-muted-foreground">{{ r.target.sub }}</span>
                  </span>
                  <RelativeTime :date="r.ts" class="shrink-0 text-xs text-muted-foreground tabular-nums" />
                </div>

                <div class="mt-0.5 flex min-w-0 flex-wrap items-center gap-x-1.5 text-xs text-muted-foreground">
                  <span class="text-foreground/80">{{ r.who }}</span>
                  <span aria-hidden="true">·</span>
                  <span>{{ channelLabel(r.channel) }}</span>
                  <template v-if="r.ip">
                    <span aria-hidden="true">·</span>
                    <span class="font-mono" :title="whereColumn ? 'Where from' : undefined">{{ r.ip }}</span>
                  </template>
                </div>

                <p
                  v-if="r.details.length"
                  class="mt-1 text-xs text-muted-foreground/90 max-sm:line-clamp-2 max-sm:break-words sm:max-w-2xl sm:truncate"
                  :title="r.details.join('\n')"
                >
                  {{ r.details.join(' · ') }}
                </p>
              </div>
            </li>
          </ol>
        </section>
      </div>
      <div v-if="hasMore" class="flex flex-wrap items-center justify-center gap-3">
        <Button variant="outline" :disabled="fetchingMore" @click="emit('more')">
          {{ fetchingMore ? 'Loading...' : 'Show older entries' }}
        </Button>
        <span v-if="filtering" class="text-xs text-muted-foreground">The filter looks at the entries loaded so far.</span>
      </div>
    </template>
  </div>
</template>
