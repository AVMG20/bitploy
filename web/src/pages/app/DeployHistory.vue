<script setup lang="ts">
// The last deployments as a chart, oldest on the left: how tall is how long it
// took, the colour is how it ended. One that still builds stands on the right in
// a softer green and grows every second. Hovering names the deployment, a click
// opens its build log (the list below has the same link for the keyboard).
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useElementSize } from '@vueuse/core'
import { AxisType } from '@unovis/ts'
import { VisAxis, VisPlotline, VisStackedBar, VisXYContainer } from '@unovis/vue'
import { ChartContainer, ChartCrosshair, ChartTooltip } from '@/components/ui/chart'
import { useSecondsNow } from '@/composables/useNow'
import { escapeHtml } from '@/lib/builds'
import { barSlots, durationTicks } from '@/lib/deployChart'
import { deploymentInProgress, deploymentStateInfo, elapsedSeconds, formatDuration, shortSha, versionLabel } from '@/lib/format'
import type { Deployment } from '@/lib/types'

const props = defineProps<{ slug: string; deployments: readonly Deployment[] }>()
const router = useRouter()
const MAX = 40

type Outcome = 'live' | 'failed' | 'other' | 'busy'
interface Bar {
  i: number
  d: Deployment
  /** 0 while it still builds: its height comes from the clock (busyY). */
  seconds: number
  outcome: Outcome
}
const COLOR: Record<Outcome, string> = { live: 'var(--chart-1)', failed: 'var(--destructive)', other: 'var(--chart-4)', busy: 'color-mix(in oklab, var(--chart-1) 50%, transparent)' }
const WORD: Record<Exclude<Outcome, 'busy'>, string> = { live: 'Went live', failed: 'Failed', other: 'Cancelled' }

function outcomeOf(d: Deployment): Outcome {
  if (deploymentInProgress(d.state)) return 'busy'
  return d.state === 'failed' ? 'failed' : d.state === 'cancelled' ? 'other' : 'live'
}
const bars = computed<Bar[]>(() =>
  props.deployments
    .filter((d) => d.duration_seconds !== null || deploymentInProgress(d.state))
    .slice(0, MAX)
    .reverse()
    .map((d, i) => ({ i, d, seconds: d.duration_seconds ?? 0, outcome: outcomeOf(d) })),
)
const ended = computed(() => bars.value.filter((b) => b.outcome === 'live' || b.outcome === 'failed'))
const good = computed(() => ended.value.filter((b) => b.outcome === 'live'))
const typical = computed(() => {
  const t = good.value.map((b) => b.seconds).sort((a, b) => a - b)
  return t.length ? t[Math.floor(t.length / 2)]! : null
})
const slowest = computed(() => (good.value.length ? good.value.reduce((a, b) => (b.seconds > a.seconds ? b : a)) : null))

const x = (b: Bar) => b.i
const y = (b: Bar) => b.seconds
const color = (b: Bar) => COLOR[b.outcome]

// The bars that still build are a layer of their own: only that layer is drawn
// again each second, since new data for the whole chart would close the tooltip.
const busy = computed(() => bars.value.filter((b) => b.outcome === 'busy'))
const now = useSecondsNow(() => busy.value.some((b) => b.d.started_at))
const soFar = (b: Bar) => (b.outcome === 'busy' && b.d.started_at ? elapsedSeconds(b.d.started_at, now.value) : 0)
/** A new function each second, which is what makes the layer draw again. */
const busyY = computed(() => {
  void now.value
  return (b: Bar) => soFar(b)
})
// A number first, so the axis changes only when a growing bar passes the top.
const topY = computed(() => durationTicks(Math.max(0, ...bars.value.map(y), ...busy.value.map(soFar))).at(-1)!)
const ticksY = computed(() => durationTicks(topY.value))
const slots = computed(() => barSlots(bars.value.length))

const box = ref<HTMLElement | null>(null)
const { width } = useElementSize(box)
// A label is about 40px wide; the newest version always has one.
const ticksX = computed(() => {
  const n = bars.value.length
  const step = Math.max(1, Math.ceil((slots.value * 44) / Math.max(1, width.value - 60)))
  return bars.value.filter((b) => (n - 1 - b.i) % step === 0).map(x)
})

// The crosshair snaps to the nearest bar and asks for its tooltip each time it moves: that is
// how a click knows its bar. Not a ref: drawing the chart again would close the tooltip.
let hovered: Bar | null = null
/** The crosshair is as wide as a bar and the space around it, so it lights up the whole column. */
const columnWidth = computed(() => `${Math.round(Math.max(0, width.value - 60) / slots.value)}px`)
const tickX = (i: number) => (bars.value[i] ? `v${bars.value[i].d.seq}` : '')
const tickY = (s: number) => (s === 0 ? '0' : formatDuration(s).replace(/ 0 (s|min)$/, ''))
const when = (iso: string) => new Date(iso).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false })
function template(b: Bar | undefined): string {
  if (!b) return ''
  hovered = b
  const { d } = b
  const source = [d.commit_sha && shortSha(d.commit_sha), d.commit_message?.split('\n')[0]].filter(Boolean).join(' ')
  const word = b.outcome === 'busy' ? deploymentStateInfo(d.state).label : WORD[b.outcome]
  const row = (label: string, value: string, attrs = '') => `<div class="flex justify-between gap-6"><span class="text-muted-foreground">${label}</span><span class="font-medium tabular-nums" ${attrs}>${escapeHtml(value)}</span></div>`
  return `<div class="grid max-w-72 min-w-48 gap-1.5 rounded-lg bg-popover px-3 py-2.5 text-xs text-popover-foreground shadow-raised">
    <div class="flex items-center gap-2 font-medium"><span class="size-2 rounded-full" style="background:${COLOR[b.outcome]}"></span>${escapeHtml(versionLabel(d.seq))}<span class="ml-auto font-normal text-muted-foreground">${word}</span></div>
    ${source ? `<div class="truncate text-muted-foreground">${escapeHtml(source)}</div>` : ''}
    ${b.outcome !== 'busy' ? row('Took', formatDuration(b.seconds)) : d.started_at ? row('So far', formatDuration(soFar(b)), 'data-so-far') : ''}
    ${row('Started', when(d.queued_at))}
  </div>`
}
// The tooltip is plain HTML, so its time is written into it while it is open.
watch(now, () => {
  const el = box.value?.querySelector('[data-so-far]')
  if (el && hovered?.outcome === 'busy') el.textContent = formatDuration(soFar(hovered))
})
function openLog() {
  if (hovered) void router.push({ name: 'app-logs', params: { slug: props.slug }, query: { kind: 'build', deployment: hovered.d.id } })
}
</script>

<template>
  <section v-if="bars.length > 1" class="sheet grid gap-x-8 gap-y-4 px-5 py-5 lg:grid-cols-[11rem_minmax(0,1fr)]" aria-label="Deploy history" data-testid="deploy-history">
    <dl class="flex flex-wrap content-between gap-x-10 gap-y-4 lg:flex-col lg:flex-nowrap lg:justify-between">
      <div>
        <dt class="text-[13px] text-muted-foreground">Went live</dt>
        <dd class="mt-1 text-2xl leading-tight font-semibold tracking-[-0.02em] tabular-nums">{{ good.length }} <span class="text-sm font-normal tracking-normal text-muted-foreground">of {{ ended.length }}</span></dd>
      </div>
      <div v-if="typical !== null">
        <dt class="text-[13px] text-muted-foreground">Usually takes</dt>
        <dd class="mt-1 text-2xl leading-tight font-semibold tracking-[-0.02em] tabular-nums">{{ formatDuration(typical) }}</dd>
      </div>
      <div v-if="slowest && slowest.seconds !== typical">
        <dt class="text-[13px] text-muted-foreground">Slowest</dt>
        <dd class="mt-1 text-sm font-medium tabular-nums">{{ formatDuration(slowest.seconds) }} <span class="font-normal text-muted-foreground">{{ versionLabel(slowest.d.seq).toLowerCase() }}</span></dd>
      </div>
    </dl>
    <div ref="box" class="min-w-0 cursor-pointer" role="img" :aria-label="`How long the last ${bars.length - busy.length} deployments took. ${good.length} of ${ended.length} went live.${busy.length ? ` ${busy.length} in progress.` : ''}`" @click="openLog" @mouseleave="hovered = null">
      <ChartContainer :config="{}" class="aspect-auto! h-48 w-full">
        <VisXYContainer class="column-cursor" :data="bars" :x-domain="[-0.5, slots - 0.5]" :y-domain="[0, topY]" :margin="{ top: 8, left: 4, right: 4 }" :duration="0">
          <VisStackedBar :x="x" :y="[y]" :color="color" :data-step="1" :bar-max-width="36" :bar-padding="0.25" :rounded-corners="4" :duration="0" />
          <VisStackedBar v-if="busy.length" :x="x" :y="[busyY]" :color="color" :data-step="1" :bar-max-width="36" :bar-padding="0.25" :rounded-corners="4" :duration="900" />
          <VisPlotline v-if="typical !== null" :axis="AxisType.Y" :value="typical" color="color-mix(in oklch, var(--foreground) 35%, transparent)" :line-width="1" :line-style="[4, 4]" :duration="0" />
          <VisAxis type="x" :tick-values="ticksX" :tick-format="tickX" :grid-line="false" :domain-line="false" :tick-line="false" />
          <VisAxis type="y" :tick-values="ticksY" :tick-format="tickY" :domain-line="false" :tick-line="false" />
          <ChartCrosshair :x="x" :y="[y]" :template="template" color="transparent" :hide-when-far-from-pointer="false" />
          <ChartTooltip />
        </VisXYContainer>
      </ChartContainer>
    </div>
  </section>
</template>

<style scoped>
.column-cursor {
  --vis-crosshair-line-stroke-width: v-bind(columnWidth);
  --vis-crosshair-line-stroke-color: color-mix(in oklab, var(--foreground) 9%, transparent);
}
</style>
