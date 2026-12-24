<script setup lang="ts">
// The last deployments as bars, oldest on the left: how tall is how long it
// took, the colour is how it ended. Each bar opens its build log.
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { deploymentStateInfo, formatDuration, versionLabel } from '@/lib/format'
import type { Deployment } from '@/lib/types'
import { cn } from '@/lib/utils'

const props = defineProps<{ slug: string; deployments: readonly Deployment[] }>()
const MAX = 24
const bars = computed(() => {
  const list = props.deployments.slice(0, MAX).reverse()
  const top = Math.max(1, ...list.map((d) => d.duration_seconds ?? 0))
  return list.map((d) => {
    const failed = d.state === 'failed'
    const live = d.state === 'running' || d.state === 'superseded'
    return {
      d,
      height: `${Math.max(10, Math.round(((d.duration_seconds ?? 0) / top) * 100))}%`,
      color: failed ? 'bg-destructive' : live ? 'bg-brand' : 'bg-foreground/25',
      title: `${versionLabel(d.seq)}: ${failed ? 'failed' : live ? 'went live' : deploymentStateInfo(d.state).label.toLowerCase()}${d.duration_seconds !== null ? `, took ${formatDuration(d.duration_seconds)}` : ''}`,
    }
  })
})
const ended = computed(() => bars.value.filter((b) => ['running', 'superseded', 'failed'].includes(b.d.state)))
const good = computed(() => ended.value.filter((b) => b.d.state !== 'failed').length)
const typical = computed(() => {
  const t = ended.value.filter((b) => b.d.state !== 'failed' && b.d.duration_seconds !== null).map((b) => b.d.duration_seconds!).sort((a, b) => a - b)
  return t.length ? t[Math.floor(t.length / 2)]! : null
})
</script>

<template>
  <section v-if="bars.length > 1" class="sheet flex flex-wrap items-end justify-between gap-x-10 gap-y-5 px-5 py-5" aria-label="Deploy history" data-testid="deploy-history">
    <dl class="flex gap-10">
      <div>
        <dt class="text-[13px] text-muted-foreground">Went live</dt>
        <dd class="mt-1 text-2xl leading-tight font-semibold tracking-[-0.02em] tabular-nums">{{ good }} <span class="text-sm font-normal tracking-normal text-muted-foreground">of {{ ended.length }}</span></dd>
      </div>
      <div v-if="typical !== null">
        <dt class="text-[13px] text-muted-foreground">Usually takes</dt>
        <dd class="mt-1 text-2xl leading-tight font-semibold tracking-[-0.02em] tabular-nums">{{ formatDuration(typical) }}</dd>
      </div>
    </dl>
    <ol class="flex h-16 min-w-40 flex-1 items-end justify-end gap-1.5">
      <li v-for="b in bars" :key="b.d.id" class="flex h-full max-w-6 min-w-1.5 flex-1 items-end">
        <RouterLink
          :to="{ name: 'app-logs', params: { slug }, query: { kind: 'build', deployment: b.d.id } }"
          :title="b.title"
          :aria-label="`${b.title}. Open the build log.`"
          class="group flex h-full w-full items-end rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          <span :class="cn('block w-full rounded-sm opacity-80 transition-opacity group-hover:opacity-100', b.color)" :style="{ height: b.height }" />
        </RouterLink>
      </li>
    </ol>
  </section>
</template>
