<script setup lang="ts">
import { ChevronRight } from 'lucide-vue-next'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

// One number, what it is out of, and a bar for that same fraction. `sub` adds a
// second, smaller fact (like what is in use right now); `alert` says what is wrong and what to do.
// With `to` the whole card is a link to a page with the details.
// `compact` is the small tile of the app Overview: a smaller number, `change`
// (like "↑ 12%") beside it, and the `aside` slot for a sparkline.
// `memory` draws the bar in memory's colour, as in the charts.
defineProps<{
  title: string
  value?: string
  suffix?: string
  sub?: string
  progress?: number
  loading?: boolean
  hint?: string
  alert?: string
  to?: RouteLocationRaw
  compact?: boolean
  memory?: boolean
  change?: { text: string; words: string; tone: 'good' | 'bad' | 'same' } | null
}>()
const changeClass = { good: 'text-success', bad: 'text-destructive', same: 'text-muted-foreground' } as const
</script>

<template>
  <component
    :is="to ? RouterLink : 'div'"
    :to="to"
    :class="to && 'group/stat block rounded-xl outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50'"
  >
    <Card :class="cn('h-full', to && 'transition-colors group-hover/stat:border-foreground/20 group-hover/stat:shadow-raised')">
      <CardHeader :class="compact ? 'px-4 pb-0' : 'pb-0'">
        <CardTitle class="flex items-center justify-between gap-2 text-[13px] font-medium tracking-normal text-muted-foreground" :title="hint">
          {{ title }}
          <ChevronRight
            v-if="to"
            class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover/stat:translate-x-0.5 group-hover/stat:text-foreground"
            aria-hidden="true"
          />
        </CardTitle>
      </CardHeader>
      <CardContent :class="compact ? 'grid gap-1.5 px-4' : 'grid gap-2'">
        <template v-if="loading">
          <Skeleton class="h-8 w-24" />
          <Skeleton class="h-3 w-32" />
        </template>
        <template v-else>
          <div class="flex items-end justify-between gap-2">
            <div class="flex flex-wrap items-baseline gap-x-1.5">
              <span :class="compact ? 'text-xl font-semibold tracking-tight tabular-nums' : 'text-2xl leading-tight sm:text-[1.75rem] font-semibold tracking-[-0.02em] tabular-nums'">{{ value }}</span>
              <span v-if="suffix" class="text-sm whitespace-nowrap text-muted-foreground">{{ suffix }}</span>
              <span v-if="change" :class="['text-xs font-medium', changeClass[change.tone]]">
                <span aria-hidden="true">{{ change.text }}</span><span class="sr-only">{{ change.words }}</span>
              </span>
            </div>
            <div v-if="$slots.aside" class="w-16 shrink-0"><slot name="aside" /></div>
          </div>
          <Progress
            v-if="progress !== undefined"
            :model-value="progress"
            :class="cn(memory && '[&>[data-slot=progress-indicator]]:bg-chart-2', progress >= 90 && '[&>[data-slot=progress-indicator]]:bg-destructive', progress >= 75 && progress < 90 && '[&>[data-slot=progress-indicator]]:bg-warning')"
          />
          <p v-if="sub" class="text-xs text-muted-foreground">{{ sub }}</p>
          <p v-if="alert" class="text-xs font-medium text-destructive" role="status">{{ alert }}</p>
        </template>
      </CardContent>
    </Card>
  </component>
</template>
