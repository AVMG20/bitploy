<script setup lang="ts">
// Right card of the Home "At a glance" row: the latest few events with semantic
// icon badges and right-aligned compact timestamps. The whole list is /activity.
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { ArrowRight } from 'lucide-vue-next'
import { Skeleton } from '@/components/ui/skeleton'
import { keys } from '@/composables/queries'
import { nowMs } from '@/composables/useNow'
import { api } from '@/lib/api'
import { ACTIVITY_ICON_CLASS, activityIcon, activityTone } from '@/lib/activityIcons'
import { activityRow, auditLabel } from '@/lib/audit'
import { channelLabel, exactTime } from '@/lib/format'
import { shortRelativeTime } from '@/lib/home'
import { cn } from '@/lib/utils'

const SHOWN = 5
// Under the same key as the Activity page, so a live update refreshes both.
const activity = useQuery({
  queryKey: [...keys.activity, 'recent'],
  queryFn: () => api.activity(),
  staleTime: 30_000,
})
const rows = computed(() => (activity.data.value?.items ?? []).slice(0, SHOWN).map(activityRow))

</script>

<template>
  <section class="flex h-full flex-col overflow-hidden rounded-xl border bg-card shadow-card" aria-label="Recent activity">
    <div class="flex items-center justify-between px-5 pt-4 pb-3">
      <h2 class="text-[13px] font-medium text-muted-foreground">Recent activity</h2>
      <RouterLink to="/activity" class="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground">
        View all <ArrowRight class="size-3.5" aria-hidden="true" />
      </RouterLink>
    </div>

    <div v-if="activity.isPending.value" class="grid gap-4 px-5 pb-5">
      <Skeleton v-for="i in SHOWN" :key="i" class="h-9 w-full" />
    </div>

    <p v-else-if="!rows.length" class="px-5 pb-5 text-sm text-muted-foreground">
      Nothing yet. What you or your AI assistant do shows up here.
    </p>

    <ol v-else class="relative flex flex-1 flex-col px-5 pb-3 text-sm">
      <li v-for="(r, i) in rows" :key="r.id" class="relative flex gap-3.5 pb-4 last:pb-2">
        <span v-if="i < rows.length - 1" class="absolute top-8 bottom-0 left-[13px] w-px bg-border" aria-hidden="true" />
        <span :class="cn('relative z-[1] flex size-7 shrink-0 items-center justify-center rounded-full border bg-card', ACTIVITY_ICON_CLASS[activityTone(r)])">
          <component :is="activityIcon(r)" class="size-3.5" aria-hidden="true" />
        </span>
        <div class="min-w-0 flex-1 pt-0.5">
          <div class="flex items-baseline gap-3">
            <div class="min-w-0 flex-1 truncate text-[13px]">
              <template v-if="r.target">
                <RouterLink v-if="r.target.to" :to="r.target.to" class="font-medium text-foreground hover:underline">{{ r.target.text }}</RouterLink>
                <span v-else class="font-medium text-foreground">{{ r.target.text }}</span>
                <span class="text-muted-foreground">{{ ' ' }}{{ (r.label ?? auditLabel(r.action)).toLowerCase() }}</span>
              </template>
              <template v-else>
                <span class="font-medium text-foreground">{{ r.who }}</span>
                <span class="text-muted-foreground">{{ ' ' }}{{ (r.label ?? auditLabel(r.action)).toLowerCase() }}</span>
              </template>
            </div>
            <time
              :datetime="r.ts"
              :title="exactTime(r.ts)"
              class="shrink-0 text-xs text-muted-foreground tabular-nums"
            >
              {{ shortRelativeTime(r.ts, nowMs) }}
            </time>
          </div>
          <div class="mt-0.5 truncate text-xs text-muted-foreground/80">
            {{ channelLabel(r.channel) }}<template v-if="r.target && r.who && r.who !== 'bitploy'"> · {{ r.who }}</template>
          </div>
        </div>
      </li>
    </ol>
  </section>
</template>
