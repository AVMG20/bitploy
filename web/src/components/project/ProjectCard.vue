<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowUpRight, Box, Cog, Database, FolderOpen, GitCommitHorizontal, Globe, Moon, Rocket, Search, Server, Shuffle, Sparkles, Users, Zap } from 'lucide-vue-next'
import Sparkline from '@/components/Sparkline.vue'
import StatusDot from '@/components/StatusDot.vue'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useActiveBuilds } from '@/composables/queries'
import { nowMs } from '@/composables/useNow'
import { useTapTooltips } from '@/composables/useTapTooltips'
import { projectRoute } from '@/lib/appLinks'
import { appStatusInfo, exactTime, formatMB, hostOf } from '@/lib/format'
import type { Tone } from '@/lib/format'
import { formatHomeMetricPoint, formatHourTick, projectLastDeploy, shortRelativeTime } from '@/lib/home'
import type { ProjectMetricSummary } from '@/lib/home'
import { aliasOf, appRole, isPublicApp, mainApp, ownerName, projectHealth, projectHealthText, roleTitle, sortProjectApps } from '@/lib/projects'
import type { Project, ServiceTemplate } from '@/lib/types'
import { cn } from '@/lib/utils'

// A project card on Home: a monogram tile carrying the status dot (a pill only
// on errors and transitions), the chosen metric with its 24-hour line, the apps
// when there are several (otherwise a quiet stack line), and the last deploy.
const props = defineProps<{
  project: Project
  templates: readonly ServiceTemplate[]
  metric?: ProjectMetricSummary
}>()

const apps = computed(() => sortProjectApps(props.project.apps, props.templates))
const main = computed(() => mainApp(props.project))
const health = computed(() => projectHealth(props.project.apps))
const { phaseOf } = useActiveBuilds()
const MAX_CHIPS = 5
const healthText = computed(() => projectHealthText(props.project.apps))
const phase = computed(() => phaseOf(props.project.apps))

// Only show a loud status badge when attention is needed or the project isn't fully running.
const showStatusBadge = computed(() => {
  if (phase.value) return true
  const h = health.value
  return h.status !== 'running' || h.running < h.total
})

const PILL: Record<Tone, string> = {
  success: 'border-success/30 bg-success/8 text-success',
  warning: 'border-warning/35 bg-warning/8 text-warning-text',
  danger: 'border-destructive/35 bg-destructive/8 text-destructive',
  progress: 'border-border bg-muted/60 text-foreground',
  muted: 'border-border bg-muted/60 text-muted-foreground',
  sleep: 'border-border bg-muted/60 text-muted-foreground',
}
const pillClass = computed(() => PILL[appStatusInfo(health.value.status === 'empty' ? 'new' : health.value.status).tone])
const isFailed = computed(() => health.value.status === 'failed' || health.value.status === 'crashed')

const sparkColor = computed(() => {
  const m = props.metric
  if (!m) return 'var(--chart-1)'
  if (m.tone === 'danger') return 'var(--destructive)'
  return m.active ? 'var(--chart-1)' : 'color-mix(in oklch, var(--muted-foreground) 45%, transparent)'
})
function formatSparkPoint(v: number): string {
  return formatHomeMetricPoint(props.metric?.metric ?? 'requests', v)
}
function sparkTimeAt(index: number): string {
  return formatHourTick(props.metric?.pointTimes?.[index])
}
const last = computed(() => projectLastDeploy(props.project))

// Quiet single-app descriptor instead of repeating the project's name as a chip.
const singleAppSummary = computed(() => {
  if (apps.value.length !== 1) return ''
  const a = apps.value[0]!
  const parts = [roleTitle(appRole(a, props.templates))]
  if (a.static) parts.push('Static')
  else if (a.volume && a.volume_used_mb !== null && a.volume_used_mb > 0) parts.push(`${formatMB(a.volume_used_mb)} vol`)
  else if (a.git_source) parts.push('GitHub')
  return parts.join(' · ')
})

const sharing = computed(() => {
  const p = props.project
  if (p.shared) return `Shared with you by ${ownerName(p)}`
  if (p.member_count) return `Shared with ${p.member_count === 1 ? '1 person' : `${p.member_count} people`}`
  return ''
})
const tips = useTapTooltips()

const ROLE_ICONS = { website: Globe, api: Server, worker: Cog, database: Database, cache: Zap, queue: Shuffle, files: FolderOpen, search: Search, service: Box }
// The first letter or digit of the name, for the tile in front of it.
const initial = computed(() => props.project.name.match(/[\p{L}\p{N}]/u)?.[0] ?? '·')
</script>

<template>
  <article
    :class="cn(
      'group relative flex min-w-0 flex-col rounded-xl border bg-card shadow-card transition-[border-color,box-shadow,translate] duration-200 hover:-translate-y-0.5 hover:border-foreground/15 hover:shadow-raised motion-reduce:hover:translate-y-0',
      isFailed && 'border-destructive/40 hover:border-destructive/60',
    )"
  >
    <!-- Header: monogram with status, name and address; a status pill when something is off -->
    <div class="flex min-w-0 items-start gap-3 px-4 pt-4">
      <span class="relative shrink-0">
        <span class="flex size-10 items-center justify-center rounded-lg border bg-linear-to-b from-background to-muted text-base font-semibold text-foreground/85 uppercase dark:from-white/[0.06] dark:to-white/[0.02]" aria-hidden="true">
          {{ initial }}
        </span>
        <span class="absolute -right-1 -bottom-1 flex size-4 items-center justify-center rounded-full bg-card">
          <StatusDot :status="health.status === 'empty' ? 'new' : health.status" :building="phase" />
        </span>
      </span>

      <div class="min-w-0 flex-1">
        <h3 class="min-w-0 truncate text-[15px] leading-snug font-semibold tracking-tight">
          <RouterLink :to="projectRoute(project.id)" class="after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none">
            {{ project.name }}
          </RouterLink>
        </h3>
        <a
          v-if="main && isPublicApp(main)"
          :href="main.url"
          target="_blank"
          rel="noopener noreferrer"
          class="relative z-10 mt-0.5 inline-flex max-w-full items-center gap-1 text-[13px] text-muted-foreground hover:text-foreground"
        >
          <span class="truncate">{{ hostOf(main.url) }}</span>
          <ArrowUpRight class="size-3.5 shrink-0 opacity-60" />
        </a>
        <p v-else class="mt-0.5 text-[13px] text-muted-foreground/80">{{ apps.length ? 'No web address' : 'No apps yet' }}</p>
      </div>

      <div v-if="showStatusBadge || sharing" class="flex shrink-0 items-center gap-1.5">
      <span
        v-if="showStatusBadge"
        :class="cn('inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full border px-2 text-[11px] font-medium whitespace-nowrap', pillClass)"
      >
        <Moon v-if="!phase && health.status === 'sleeping'" class="size-3" aria-hidden="true" />
        {{ phase === 'running' ? 'Deploying' : phase === 'queued' ? 'Queued' : healthText }}
      </span>
      <Tooltip v-if="sharing" :open="tips.open('shared')" disable-closing-trigger @update:open="tips.onOpen('shared', $event)">
        <TooltipTrigger as-child>
          <span
            data-tap-tooltip="shared"
            class="relative z-10 inline-flex h-6 shrink-0 cursor-default items-center gap-1 rounded-full border px-2 text-[11px] text-muted-foreground tabular-nums hover:text-foreground"
            :aria-label="sharing"
            @pointerup="tips.onTap('shared', $event)"
          >
            <Users class="size-3 shrink-0" aria-hidden="true" />
            <span class="max-w-20 truncate">{{ project.shared ? ownerName(project) : project.member_count }}</span>
          </span>
        </TooltipTrigger>
        <TooltipContent side="top" @pointer-down-outside="tips.onOutside('shared', $event)" @escape-key-down="tips.close">{{ sharing }}</TooltipContent>
      </Tooltip>
      </div>
    </div>

    <!-- The chosen metric: the figure on the left, its last 24 hours on the right -->
    <div v-if="metric && metric.value !== null" class="flex items-end justify-between gap-4 px-4 pt-4" :title="metric.title">
      <div class="flex shrink-0 items-baseline gap-1.5">
        <span
          :class="cn(
            'text-lg leading-none font-semibold tracking-tight tabular-nums',
            metric.tone === 'danger' ? 'text-destructive' : metric.active ? 'text-foreground' : 'text-muted-foreground',
          )"
        >
          {{ metric.display }}
        </span>
        <span class="text-xs text-muted-foreground">{{ metric.unit }}</span>
      </div>
      <Sparkline
        v-if="metric.points.length > 1"
        class="relative z-10 w-32 min-w-0 shrink"
        svg-class="h-8"
        :values="metric.points"
        :color="sparkColor"
        :format="formatSparkPoint"
        :label-at="sparkTimeAt"
        :label="`${project.name} ${metric.unit}`"
      />
    </div>

    <!-- The apps of the project, or what the one app is -->
    <div class="flex min-h-7 flex-wrap items-center gap-1.5 px-4 pt-3.5 pb-4">
      <template v-if="apps.length > 1">
        <span
          v-for="a in apps.slice(0, MAX_CHIPS)"
          :key="a.id"
          :class="cn(
            'inline-flex max-w-full min-w-0 items-center gap-1.5 rounded-md border px-1.5 py-0.5 text-xs',
            a.status === 'failed' || a.status === 'crashed'
              ? 'border-destructive/35 bg-destructive/10 text-destructive'
              : 'bg-muted/50 text-foreground/80',
          )"
          :title="`${a.name}: ${appRole(a, templates).label}`"
        >
          <component :is="ROLE_ICONS[appRole(a, templates).key]" class="size-3 shrink-0 opacity-60" aria-hidden="true" />
          <span class="truncate">{{ aliasOf(a) }}</span>
        </span>
        <span v-if="apps.length > MAX_CHIPS" class="px-1 text-xs text-muted-foreground">+{{ apps.length - MAX_CHIPS }}</span>
      </template>
      <span v-else-if="apps.length === 1" class="text-xs text-muted-foreground">{{ singleAppSummary }}</span>
      <span v-else class="text-xs text-muted-foreground">Open it to add an app or a database.</span>
    </div>

    <!-- Footer: where the last version came from, and when -->
    <div class="mt-auto flex min-w-0 items-center gap-2 rounded-b-xl border-t bg-muted/30 px-4 py-2.5 text-xs text-muted-foreground dark:bg-white/[0.015]">
      <template v-if="last">
        <Sparkles v-if="last.channel === 'mcp'" class="size-3.5 shrink-0 text-primary-text" aria-hidden="true" />
        <GitCommitHorizontal v-else-if="last.channel === 'github'" class="size-3.5 shrink-0" aria-hidden="true" />
        <Rocket v-else class="size-3.5 shrink-0" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate">
          <template v-if="last.app"><span class="text-foreground/80">{{ last.app }}</span> · </template>{{ last.what }}
        </span>
        <time
          :datetime="last.at"
          :title="exactTime(last.at)"
          class="shrink-0 tabular-nums"
        >
          {{ shortRelativeTime(last.at, nowMs) }}
        </time>
      </template>
      <span v-else class="min-w-0 truncate">Nothing deployed yet</span>
    </div>
  </article>
</template>
