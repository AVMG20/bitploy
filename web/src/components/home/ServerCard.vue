<script setup lang="ts">
// "Your server" on Home: memory, CPU, storage and apps, a ring each.
// Rings stay calm while there is plenty of room, turn orange/amber when
// nearing a limit, and red over it. Storage is interactive (opens per-app view).
import { computed } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import { Skeleton } from '@/components/ui/skeleton'
import { cpuFromPercent, formatCPUMillis, formatMB } from '@/lib/format'
import { usageBar } from '@/lib/usage'
import type { UsageBar } from '@/lib/usage'
import { cn } from '@/lib/utils'
import RingGauge from '@/components/RingGauge.vue'
import { useServerUsage } from './useServerUsage'

const emit = defineEmits<{ storage: [] }>()
const { me, usage, quota, unlimited, storageTaken, storageUsed } = useServerUsage()

interface Tile {
  key: string
  label: string
  main: string
  of: string
  pct: number
  pctLabel: string
  tone: 'calm' | 'near' | 'warn' | 'over'
  title: string
}

/** Splits "19.5 / 60.0 GB" into primary ("19.5") and denominator ("/ 60.0 GB"). */
function splitPair(a: number, b: number, f: (n: number) => string): { main: string; of: string } {
  const x = f(a)
  const y = f(b)
  const unit = (s: string) => s.match(/ (\D+)$/)?.[1]
  const u = unit(x)
  const left = u && u === unit(y) ? x.slice(0, -u.length - 1) : x
  return { main: left, of: `/ ${y}` }
}

function toneOf(pct: number, level: UsageBar['level']): Tile['tone'] {
  if (level === 'over') return 'over'
  if (level === 'warn' || level === 'full') return 'warn'
  if (pct >= 75) return 'near'
  return 'calm'
}

const tiles = computed<Tile[]>(() => {
  const u = usage.value
  const q = quota.value
  if (!u || !q) return []
  const pct = (n: number, of: number) => (of > 0 ? Math.min(100, (n / of) * 100) : 0)

  const limited = (key: string, label: string, used: number, allocated: number, max: number, f: (n: number) => string): Tile => {
    const p = pct(allocated, max)
    const bar = usageBar(used, allocated, max)
    const parts = splitPair(allocated, max, f)
    return {
      key,
      label,
      main: parts.main,
      of: parts.of,
      pct: p,
      pctLabel: `${Math.round(p)}%`,
      tone: toneOf(p, bar.level),
      title: `${f(allocated)} allocated of ${f(max)}, ${f(used)} in use`,
    }
  }

  const open = (key: string, label: string, used: number, allocated: number, f: (n: number) => string): Tile => {
    const p = pct(used, allocated)
    const parts = splitPair(used, allocated, f)
    return {
      key,
      label,
      main: parts.main,
      of: parts.of,
      pct: p,
      pctLabel: `${Math.round(p)}%`,
      tone: 'calm',
      title: `${f(used)} in use of ${f(allocated)} allocated. No limit.`,
    }
  }

  const cpuUsed = cpuFromPercent(u.cpu_now_percent) * 1000
  return [
    unlimited.value
      ? open('memory', 'Memory', u.memory_used_mb, u.memory_reserved_mb, formatMB)
      : limited('memory', 'Memory', u.memory_used_mb, u.memory_reserved_mb, q.memory_mb, formatMB),
    unlimited.value
      ? open('cpu', 'CPU', cpuUsed, u.cpu_reserved_millis, formatCPUMillis)
      : limited('cpu', 'CPU', cpuUsed, u.cpu_reserved_millis, q.cpu_millis, formatCPUMillis),
    q.volume_mb > 0
      ? limited('storage', 'Storage', storageUsed.value, storageTaken.value, q.volume_mb, formatMB)
      : open('storage', 'Storage', storageUsed.value, storageTaken.value, formatMB),
    { ...limited('apps', 'Apps', u.apps_running, u.apps, q.apps, String), title: `${u.apps} apps of ${q.apps}, ${u.apps_running} running` },
  ]
})
</script>

<template>
  <section class="sheet flex flex-col p-5" aria-label="Your server" data-testid="server-card">
    <h2 class="text-sm font-semibold">Your server</h2>
    <div v-if="me.isPending.value" class="mt-5 grid grid-cols-4 gap-4 lg:grid-cols-2">
      <Skeleton v-for="i in 4" :key="i" class="h-28 w-full" />
    </div>
    <ul v-else-if="tiles.length" class="mt-2 grid flex-1 grid-cols-2 gap-1 sm:grid-cols-4 lg:grid-cols-2">
      <li v-for="t in tiles" :key="t.key" class="grid">
        <component
          :is="t.key === 'storage' ? 'button' : 'div'"
          :type="t.key === 'storage' ? 'button' : undefined"
          :class="cn('grid content-center justify-items-center gap-2 rounded-lg py-1.5 text-center', t.key === 'storage' && 'group transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring')"
          :title="t.key === 'storage' ? `${t.title}. Click to see storage per app.` : t.title"
          @click="t.key === 'storage' && emit('storage')"
        >
          <RingGauge :pct="t.pct" :tone="t.tone" :label="`${t.label}: ${t.pctLabel}, ${t.title}`" />
          <span class="grid gap-0.5">
            <span class="inline-flex items-center justify-center gap-0.5 text-[13px] font-medium">
              {{ t.label }}<ChevronRight v-if="t.key === 'storage'" class="size-3.5 text-muted-foreground transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
            </span>
            <span class="text-xs text-muted-foreground tabular-nums">{{ t.main }} {{ t.of }}</span>
          </span>
        </component>
      </li>
    </ul>
  </section>
</template>
