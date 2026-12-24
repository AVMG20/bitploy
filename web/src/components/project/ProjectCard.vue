<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowUpRight, Box, Cog, Database, FolderOpen, GitCommitHorizontal, Globe, Rocket, Search, Server, Shuffle, Sparkles, Users, Zap } from 'lucide-vue-next'
import Sparkline from '@/components/Sparkline.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import StatusDot from '@/components/StatusDot.vue'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useActiveBuilds } from '@/composables/queries'
import { nowMs } from '@/composables/useNow'
import { useTapTooltips } from '@/composables/useTapTooltips'
import { projectRoute } from '@/lib/appLinks'
import { appStatusInfo, exactTime, formatMB, hostOf } from '@/lib/format'
import { formatHomeMetricPoint, formatHourTick, projectLastDeploy, shortRelativeTime } from '@/lib/home'
import type { ProjectMetricSummary } from '@/lib/home'
import { aliasOf, appRole, isPublicApp, mainApp, ownerName, projectHealth, projectHealthText, roleTitle, sortProjectApps } from '@/lib/projects'
import type { Project, ServiceTemplate } from '@/lib/types'
import { cn } from '@/lib/utils'

// A project card on Home: the name with its status dot (a pill only on errors
// and transitions), the chosen metric with its 24-hour line, the apps when
// there are several (otherwise a quiet stack line), and the last deploy.
const props = defineProps<{
  project: Project
  templates: readonly ServiceTemplate[]
  metric?: ProjectMetricSummary
  /** It can be dragged, or moved with Alt and an arrow key. */
  sortable?: boolean
}>()

const apps = computed(() => sortProjectApps(props.project.apps, props.templates))
const main = computed(() => mainApp(props.project))
const health = computed(() => projectHealth(props.project.apps))
const { phaseOf } = useActiveBuilds()
const MAX_CHIPS = 4
const healthText = computed(() => projectHealthText(props.project.apps))
const phase = computed(() => phaseOf(props.project.apps))

// Only show a loud status badge when attention is needed or the project isn't fully running.
const showStatusBadge = computed(() => {
  if (phase.value) return true
  const h = health.value
  return h.status !== 'running' || h.running < h.total
})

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
</script>

<template>
  <article
    :class="cn(
      'sheet group relative flex min-w-0 flex-col p-5 transition-shadow duration-150 hover:shadow-raised has-[h3>a:focus-visible]:outline-2 has-[h3>a:focus-visible]:outline-offset-2 has-[h3>a:focus-visible]:outline-ring',
      isFailed && 'ring-1 ring-destructive/40',
    )"
  >
    <!-- The name and the address; a status pill when something is off -->
    <div class="flex min-w-0 items-start gap-2">
      <div class="min-w-0 flex-1">
        <div class="flex min-w-0 items-center gap-2.5">
          <StatusDot :status="health.status === 'empty' ? 'new' : health.status" :building="phase" />
          <h3 class="min-w-0 truncate text-base leading-snug font-semibold">
            <RouterLink
              :to="projectRoute(project.id)"
              :data-project-link="project.id"
              draggable="false"
              :aria-keyshortcuts="sortable ? 'Alt+ArrowUp Alt+ArrowDown' : undefined"
              class="outline-none after:absolute after:inset-0 after:rounded-xl"
            >{{ project.name }}</RouterLink>
          </h3>
        </div>
        <a
          v-if="main && isPublicApp(main)"
          :href="main.url"
          target="_blank"
          rel="noopener noreferrer"
          class="relative z-10 mt-1 inline-flex max-w-full items-center gap-1 text-[13px] text-muted-foreground transition-colors hover:text-primary-text"
        >
          <span class="truncate">{{ hostOf(main.url) }}</span>
          <ArrowUpRight class="size-3.5 shrink-0" />
        </a>
        <p v-else class="mt-1 text-[13px] text-muted-foreground">{{ apps.length ? 'No web address' : 'No apps yet' }}</p>
      </div>

      <StatusBadge
        v-if="showStatusBadge"
        class="shrink-0"
        :label="phase === 'running' ? 'Deploying' : phase === 'queued' ? 'Queued' : healthText"
        :tone="phase ? 'progress' : appStatusInfo(health.status === 'empty' ? 'new' : health.status).tone"
      />
      <Tooltip v-if="sharing" :open="tips.open('shared')" disable-closing-trigger @update:open="tips.onOpen('shared', $event)">
        <TooltipTrigger as-child>
          <span
            data-tap-tooltip="shared"
            class="relative z-10 inline-flex h-6 shrink-0 cursor-default items-center gap-1 text-xs text-muted-foreground tabular-nums hover:text-foreground"
            :aria-label="sharing"
            @pointerup="tips.onTap('shared', $event)"
          >
            <Users class="size-3.5 shrink-0" aria-hidden="true" />
            <span class="max-w-20 truncate">{{ project.shared ? ownerName(project) : project.member_count }}</span>
          </span>
        </TooltipTrigger>
        <TooltipContent side="top" @pointer-down-outside="tips.onOutside('shared', $event)" @escape-key-down="tips.close">{{ sharing }}</TooltipContent>
      </Tooltip>
    </div>

    <!-- The chosen metric: the figure on the left, its last 24 hours on the right -->
    <div v-if="metric && metric.value !== null" class="mt-5 flex items-end justify-between gap-4" :title="metric.title">
      <p class="flex shrink-0 items-baseline gap-1.5">
        <span
          :class="cn(
            'text-[1.375rem] leading-none font-semibold tracking-[-0.02em] tabular-nums',
            metric.tone === 'danger' ? 'text-destructive' : metric.active ? 'text-foreground' : 'text-muted-foreground',
          )"
        >{{ metric.display }}</span>
        <span class="text-[13px] text-muted-foreground">{{ metric.unit }}</span>
      </p>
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
    <div v-if="apps.length" class="mt-5 mb-3 flex flex-wrap items-center gap-x-3.5 gap-y-1 text-[13px] text-muted-foreground">
      <template v-if="apps.length > 1">
        <span
          v-for="a in apps.slice(0, MAX_CHIPS)"
          :key="a.id"
          :class="cn('inline-flex max-w-full min-w-0 items-center gap-1.5', (a.status === 'failed' || a.status === 'crashed') && 'font-medium text-destructive')"
          :title="`${a.name}: ${appRole(a, templates).label}`"
        >
          <component :is="ROLE_ICONS[appRole(a, templates).key]" class="size-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{{ aliasOf(a) }}</span>
        </span>
        <span v-if="apps.length > MAX_CHIPS">+{{ apps.length - MAX_CHIPS }}</span>
      </template>
      <template v-else>{{ singleAppSummary }}</template>
    </div>

    <!-- Where the last version came from, and when -->
    <div class="mt-auto flex min-w-0 items-center gap-2 border-t pt-3.5 text-[13px] text-muted-foreground">
      <template v-if="last">
        <Sparkles v-if="last.channel === 'mcp'" class="size-3.5 shrink-0 text-primary-text" aria-hidden="true" />
        <GitCommitHorizontal v-else-if="last.channel === 'github'" class="size-3.5 shrink-0" aria-hidden="true" />
        <Rocket v-else class="size-3.5 shrink-0" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate">
          <template v-if="last.app"><span class="text-foreground">{{ last.app }}</span> · </template>{{ last.what }}
        </span>
        <time :datetime="last.at" :title="exactTime(last.at)" class="shrink-0 tabular-nums">{{ shortRelativeTime(last.at, nowMs) }}</time>
      </template>
      <span v-else class="min-w-0 truncate">Nothing deployed yet</span>
    </div>
  </article>
</template>
