<script setup lang="ts">
import { computed } from 'vue'
import { AxisType, CurveType } from '@unovis/ts'
import { VisArea, VisAxis, VisLine, VisPlotband, VisXYContainer } from '@unovis/vue'
import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
} from '@/components/ui/chart'
import type { ChartConfig } from '@/components/ui/chart'
import { bandsAt, bandTooltipLines, buildBands, escapeHtml } from '@/lib/builds'
import type { BuildRecord, MetricPoint, MetricWindow } from '@/lib/types'

const props = defineProps<{
  /** App metrics, or the server's history (the same fields). */
  points: Pick<MetricPoint, 'ts' | 'cpu' | 'memory_mb'>[]
  field: 'cpu' | 'memory_mb'
  label: string
  unit: string
  window: MetricWindow
  /** Upper bound for the y axis (the app's limit, or the server's RAM), in the scaled unit. */
  limit?: number
  /** Multiplies the value, e.g. 0.01 to show CPU (sent as % of one core) in CPUs, or 1/1024 to show memory in GB. */
  scale?: number
  /** Line colour; the brand chart colour by default. */
  color?: string
  /** Builds to shade behind the line (Admin > Server); the crosshair tooltip names the builds at its time. */
  builds?: BuildRecord[] | null
}>()

interface Datum {
  date: Date
  [key: string]: number | Date
}

const config = computed<ChartConfig>(() => ({
  [props.field]: { label: `${props.label} (${props.unit})`, color: props.color ?? 'var(--chart-1)' },
}))

const data = computed<Datum[]>(() =>
  props.points.map((p) => ({
    date: new Date(p.ts),
    [props.field]: props.field === 'cpu' ? Math.round(p.cpu * (props.scale ?? 1) * 1000) / 1000 : Math.round(p.memory_mb * (props.scale ?? 1) * 100) / 100,
  })),
)

const maxY = computed(() => {
  const peak = data.value.reduce((m, d) => Math.max(m, d[props.field] as number), 0)
  const top = props.limit && props.limit > 0 ? Math.max(props.limit, peak) : peak * 1.2
  return top > 0 ? top : 1
})

const x = (d: Datum) => d.date.getTime()
const y = (d: Datum) => d[props.field] as number

// The axis picked its own ticks, and over a short span they came out a few
// seconds apart: every label read the same minute. These are round times,
// at most 5 of them, never closer than a minute (a day once the range is days).
const STEPS_MIN = [1, 2, 5, 10, 15, 30, 60, 120, 180, 360, 720, 1440, 2880]
const MAX_TICKS = 5
const tickStepMs = computed(() => {
  const d = data.value
  if (d.length < 2) return 0
  const span = d[d.length - 1]!.date.getTime() - d[0]!.date.getTime()
  const step = STEPS_MIN.find((m) => span / (m * 60_000) <= MAX_TICKS - 1) ?? STEPS_MIN[STEPS_MIN.length - 1]!
  return step * 60_000
})
const xTicks = computed<number[] | undefined>(() => {
  const step = tickStepMs.value
  const d = data.value
  if (!step) return undefined
  const from = d[0]!.date.getTime()
  const to = d[d.length - 1]!.date.getTime()
  const out: number[] = []
  if (step >= 86_400_000) {
    // Local midnights: a day is not always 24 hours.
    const t = new Date(from)
    t.setHours(0, 0, 0, 0)
    for (let i = 0; i < 400 && t.getTime() <= to; i++) {
      if (t.getTime() >= from) out.push(t.getTime())
      t.setDate(t.getDate() + step / 86_400_000)
    }
  } else {
    // Multiples of the step on the local clock.
    const offset = -new Date(from).getTimezoneOffset() * 60_000
    for (let t = Math.ceil((from + offset) / step) * step - offset; t <= to; t += step) out.push(t)
  }
  return out.length >= 2 ? out : undefined
})

function fmtTime(ms: number | Date): string {
  const d = ms instanceof Date ? ms : new Date(ms)
  return tickStepMs.value >= 86_400_000
    ? d.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric' })
    : d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', hour12: false })
}

const valueTooltip = componentToString(config.value, ChartTooltipContent, {
  labelFormatter: (d: number | Date) => (d instanceof Date ? d : new Date(d)).toLocaleString(undefined, { hour12: false }),
})

// Builds as faint bands over the time of the chart's points; a failed one is tinted red.
const bands = computed(() => {
  const d = data.value
  if (!props.builds?.length || d.length < 2) return []
  return buildBands(props.builds, [d[0]!.date.getTime(), d[d.length - 1]!.date.getTime()])
})
// The crosshair snaps to the nearest point, so a build between two points counts for both.
const snap = computed(() => {
  const d = data.value
  return d.length < 2 ? 0 : (d[d.length - 1]!.date.getTime() - d[0]!.date.getTime()) / (d.length - 1) / 2
})
function template(d: Datum, x: number | Date): string {
  const html = valueTooltip?.(d, x) ?? ''
  if (!bands.value.length) return html
  const hits = bandsAt(bands.value, x instanceof Date ? x.getTime() : x, snap.value)
  if (!hits.length) return html
  const lines = bandTooltipLines(hits)
    .map((l) => `<div class="text-muted-foreground">${escapeHtml(l)}</div>`)
    .join('')
  const end = html.lastIndexOf('</div>') // inside the tooltip's box
  const extra = `<div class="grid gap-1 border-t pt-1.5">${lines}</div>`
  return end < 0 ? html + extra : html.slice(0, end) + extra + html.slice(end)
}
</script>

<template>
  <ChartContainer :config="config" class="aspect-auto! h-48 w-full" cursor>
    <VisXYContainer :data="data" :y-domain="[0, maxY]" :margin="{ top: 8, left: 4, right: 4 }">
      <VisPlotband
        v-for="b in bands"
        :key="b.id"
        :axis="AxisType.X"
        :from="b.from"
        :to="b.to"
        :color="b.failed ? 'var(--build-band-failed)' : 'var(--build-band)'"
        :duration="0"
      />
      <VisArea :x="x" :y="y" :color="`var(--color-${field})`" :opacity="0.14" :curve-type="CurveType.MonotoneX" />
      <VisLine :x="x" :y="y" :color="`var(--color-${field})`" :line-width="2" :curve-type="CurveType.MonotoneX" />
      <VisAxis type="x" :x="x" :num-ticks="4" :tick-values="xTicks" :tick-format="(t: number | Date) => fmtTime(t)" :grid-line="false" :domain-line="false" />
      <VisAxis type="y" :num-ticks="4" :tick-format="(t: number) => `${field === 'cpu' ? Math.round(t * 100) / 100 : Math.round(t * 10) / 10}`" :domain-line="false" />
      <ChartCrosshair :x="x" :y="[y]" :template="template" :color="`var(--color-${field})`" />
      <ChartTooltip />
    </VisXYContainer>
  </ChartContainer>
</template>
