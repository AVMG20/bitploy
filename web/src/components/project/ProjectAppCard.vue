<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowUpRight, Cable, Eye, Globe, HardDrive, Lock } from 'lucide-vue-next'
import ServiceIcon from '@/components/ServiceIcon.vue'
import Sparkline from '@/components/Sparkline.vue'
import StatusDot from '@/components/StatusDot.vue'
import { useActiveBuilds, useAppMetrics } from '@/composables/queries'
import { nowMs } from '@/composables/useNow'
import { appRoute, projectRoute } from '@/lib/appLinks'
import { appStatusInfo, cpuFromPercent, formatCPU, formatMB, hostOf } from '@/lib/format'
import { aliasOf, appSourceText, internalHostOf, isPublicApp, projectIdOf, publicPortText, roleTitle, templateUpdate } from '@/lib/projects'
import type { AppRole } from '@/lib/projects'
import { isMulti, serviceRole, serviceStatus, sortServices } from '@/lib/services'
import type { App, ServiceTemplate } from '@/lib/types'
import { cn } from '@/lib/utils'

// One app on the project canvas: what it is for, whether it runs, where it is
// reached, how busy it is, and which apps it talks to. A compose app shows its
// services inside. The whole card opens the app's page; the eye opens a quick
// look at it in a panel over the canvas.
const props = defineProps<{
  app: App
  role: AppRole
  templates: readonly ServiceTemplate[]
  talksTo: readonly App[]
  usedBy: readonly App[]
  /** Another card is hovered and this one is not linked to it. */
  dim?: boolean
  /** Linked to the hovered card. */
  lit?: boolean
  /** Its panel is open. */
  selected?: boolean
}>()
const { phaseOf } = useActiveBuilds()
const emit = defineEmits<{ hover: [id: string | null] }>()

const running = computed(() => props.app.status === 'running')
const status = computed(() => appStatusInfo(props.app.status))
const publicApp = computed(() => isPublicApp(props.app))
const host = computed(() => internalHostOf(props.app))
// A database with an open public port is not private any more: the card says so first.
const openPort = computed(() => publicPortText(props.app, nowMs.value))
const metrics = useAppMetrics(() => props.app.slug, '1h', running, '', true)
const points = computed(() => metrics.data.value?.points ?? [])
const latest = computed(() => (running.value ? (metrics.data.value?.latest ?? props.app.live ?? points.value.at(-1) ?? null) : null))
const cpu = computed(() => points.value.map((p) => cpuFromPercent(p.cpu)))
const memory = computed(() => points.value.map((p) => p.memory_mb))
const idle = computed(() => (!running.value ? 'Not running' : !latest.value ? '...' : ''))
const cpuReading = computed(() => idle.value || formatCPU(cpuFromPercent(latest.value!.cpu)))
const memoryReading = computed(() => idle.value || `${formatMB(latest.value!.memory_mb)} of ${formatMB(props.app.memory_mb)}`)
const services = computed(() => (isMulti(props.app) ? sortServices(props.app.services) : []))
const storedMB = computed(() => props.app.volumes.reduce((n, v) => n + (v.used_mb ?? 0), 0))
const source = computed(() => appSourceText(props.app, props.templates))
const panelOf = (a: App) => projectRoute(projectIdOf(a), { app: a.slug })
</script>

<template>
  <article
    :data-app="app.id"
    :class="cn(
      'group relative flex w-full min-w-0 flex-col gap-3.5 rounded-xl border bg-card p-4 shadow-card transition-[border-color,opacity,box-shadow] duration-150 hover:border-foreground/15 hover:shadow-raised focus-within:border-foreground/20',
      lit && 'border-brand/40 ring-1 ring-brand/20',
      selected && 'border-foreground/60 shadow-raised ring-1 ring-foreground/50 hover:border-foreground/60',
      dim && 'opacity-45',
    )"
    @mouseenter="emit('hover', app.id)"
    @mouseleave="emit('hover', null)"
    @focusin="emit('hover', app.id)"
    @focusout="emit('hover', null)"
  >
    <div class="flex min-w-0 items-start gap-3">
      <ServiceIcon :role="role.key" />
      <div class="min-w-0 flex-1">
        <h3 class="flex min-w-0 items-baseline gap-2">
          <RouterLink :to="appRoute(app)" class="max-w-full shrink-0 truncate text-[15px] leading-snug font-semibold tracking-tight after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none">
            {{ app.name }}
          </RouterLink>
          <span v-if="aliasOf(app) !== app.name" class="min-w-0 truncate text-xs text-muted-foreground">{{ aliasOf(app) }}</span>
        </h3>
        <!-- A database or cache names its product on the bottom line. -->
        <p class="mt-0.5 truncate text-[13px] text-muted-foreground">{{ app.template ? role.label : roleTitle(role) }}</p>
      </div>
      <span class="inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
        <StatusDot :status="app.status" :building="phaseOf([app])" /> <span aria-hidden="true">{{ status.label }}</span>
        <RouterLink
          :to="panelOf(app)"
          :aria-current="selected ? 'true' : undefined"
          :aria-label="`Quick look at ${app.name}`"
          title="Quick look"
          :class="cn(
            'relative z-10 -my-1 -mr-1.5 ml-0.5 grid size-7 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            selected && 'bg-muted text-foreground',
          )"
        ><Eye class="size-4" /></RouterLink>
      </span>
    </div>

    <!-- Where it is reached. -->
    <div class="relative z-10 min-w-0 text-[13px]">
      <a v-if="publicApp" :href="app.url" target="_blank" rel="noopener noreferrer" class="inline-flex max-w-full items-center gap-1 text-foreground/85 hover:text-foreground">
        <span class="truncate">{{ hostOf(app.url) }}</span><ArrowUpRight class="size-3.5 shrink-0 opacity-60" />
      </a>
      <span
        v-else-if="openPort"
        class="inline-flex max-w-full items-center gap-1.5 rounded-md border border-brand/30 bg-brand/10 px-1.5 py-0.5 text-xs font-medium text-primary-text"
        :title="openPort.title"
        data-testid="public-port-badge"
      >
        <Globe class="size-3 shrink-0" /> <span class="truncate">{{ openPort.text }}</span>
      </span>
      <span v-else-if="host" class="inline-flex max-w-full items-center gap-1.5 text-muted-foreground" :title="`The other apps of this project reach it at ${host}. The internet cannot.`">
        <Lock class="size-3.5 shrink-0" /> Private, at <span class="truncate font-mono text-xs text-foreground/80">{{ host }}</span>
      </span>
      <span v-else class="inline-flex items-center gap-1.5 text-muted-foreground"><Lock class="size-3.5 shrink-0" /> No web address</span>
    </div>

    <!-- A compose app: its services, each with its own status. -->
    <ul v-if="services.length" class="relative z-10 grid gap-0.5 rounded-lg border bg-muted/40 p-1.5 dark:bg-white/[0.02]" :aria-label="`Services of ${app.name}`">
      <li v-for="s in services" :key="s.name" class="flex min-w-0 items-center gap-2 rounded-md px-1.5 py-1 text-xs">
        <ServiceIcon :role="serviceRole(s).key" size="sm" class="size-5 rounded-md [&>svg]:size-3" />
        <span class="truncate font-medium">{{ s.name }}</span>
        <span class="truncate text-muted-foreground">{{ serviceRole(s).label }}</span>
        <span class="ml-auto flex shrink-0 items-center gap-2">
          <span v-if="s.depends_on?.length" class="hidden text-muted-foreground sm:inline" :title="`${s.name} reaches ${s.depends_on.join(', ')} by name`">talks to {{ s.depends_on.join(', ') }}</span>
          <StatusDot :status="serviceStatus(app, s)" />
        </span>
      </li>
    </ul>

    <!-- CPU and memory side by side; a narrow card shows only the numbers. -->
    <div class="@container">
      <div class="grid grid-cols-2 gap-4 text-xs">
        <div v-for="m in [
          { name: 'CPU', reading: cpuReading, values: cpu, max: app.cpu_millis / 1000, color: 'var(--chart-1)', format: formatCPU },
          { name: 'Memory', reading: memoryReading, values: memory, max: app.memory_mb, color: 'var(--chart-2)', format: formatMB },
        ]" :key="m.name" class="min-w-0">
          <p class="flex min-w-0 flex-col gap-x-2 @xs:flex-row @xs:items-baseline @xs:justify-between">
            <span class="text-muted-foreground">{{ m.name }}</span>
            <span :class="cn('truncate tabular-nums', running ? 'font-medium text-foreground' : 'text-muted-foreground')">{{ m.reading }}</span>
          </p>
          <Sparkline
            class="mt-1 hidden @xs:block"
            :values="m.values"
            :max="m.max"
            :color="m.color"
            :format="m.format"
            :label="`${m.name} of ${app.name} in the last hour`"
          />
        </div>
      </div>
    </div>

    <div class="-mx-4 -mb-4 mt-auto grid gap-1.5 rounded-b-xl border-t bg-muted/30 px-4 py-2.5 text-xs text-muted-foreground dark:bg-white/[0.015]">
      <p v-for="row in [{ label: 'Talks to', apps: talksTo }, { label: 'Used by', apps: usedBy }].filter((r) => r.apps.length)" :key="row.label" class="flex min-w-0 flex-wrap items-center gap-1.5">
        <Cable class="size-3 shrink-0" /> <span>{{ row.label }}</span>
        <RouterLink
          v-for="t in row.apps"
          :key="t.id"
          :to="appRoute(t)"
          class="relative z-10 rounded-md border bg-card px-1.5 py-0.5 text-xs text-foreground/85 hover:border-foreground/25 hover:text-foreground"
        >{{ aliasOf(t) }}</RouterLink>
      </p>
      <p class="flex min-w-0 items-center gap-1.5">
        <span class="truncate">{{ source }}</span>
        <span v-if="templateUpdate(app)" class="relative z-10 shrink-0 rounded-md border border-brand/30 bg-brand/10 px-1.5 text-[11px] font-medium text-primary-text" :title="templateUpdate(app)!.title">{{ templateUpdate(app)!.text }}</span>
        <span v-if="app.volumes.length && role.lane === 'data'" class="ml-auto inline-flex shrink-0 items-center gap-1" :title="app.backups_supported ? 'Saved files, kept between deploys and backed up' : 'Saved files, kept between deploys. Not backed up.'">
          <HardDrive class="size-3" /> <span class="tabular-nums">{{ formatMB(storedMB) }}</span>
        </span>
      </p>
    </div>
  </article>
</template>
