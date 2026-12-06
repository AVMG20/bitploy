<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowRight, ChevronRight } from 'lucide-vue-next'
import RelativeTime from '@/components/RelativeTime.vue'
import { Progress } from '@/components/ui/progress'
import { useAppMetrics } from '@/composables/queries'
import { CPU_HINT, cpuFromPercent, formatCPU, formatMB, pct, versionLabel } from '@/lib/format'
import { serviceStatus, sortServices } from '@/lib/services'
import type { App } from '@/lib/types'
import ServiceCard from './ServiceCard.vue'

// The overview of a project with several services: a strip with the whole
// project's numbers, then one card per service, the website first and the
// databases last.
const props = defineProps<{ app: App }>()

const services = computed(() => sortServices(props.app.services))
const runningCount = computed(() => props.app.services.filter((s) => serviceStatus(props.app, s) === 'running').length)
const memoryMB = computed(() => props.app.services.reduce((n, s) => n + s.memory_mb, 0))
const cpuLimit = computed(() => props.app.services.reduce((n, s) => n + s.cpu_millis, 0) / 1000)
const storedMB = computed(() => props.app.volumes.reduce((n, v) => n + (v.used_mb ?? 0), 0))
const storedLimit = computed(() => props.app.volumes.reduce((n, v) => n + v.size_mb, 0))
const measured = computed(() => props.app.volumes.some((v) => v.used_mb !== null))

const running = computed(() => props.app.status === 'running')
// Without a service the server sums every service.
const metrics = useAppMetrics(() => props.app.slug, '1h', running)
const live = computed(() => (running.value ? (metrics.data.value?.latest ?? props.app.live ?? metrics.data.value?.points?.at(-1) ?? null) : null))
const dep = computed(() => props.app.current_deployment)
</script>

<template>
  <div class="grid gap-6">
    <div class="grid grid-cols-2 overflow-hidden rounded-xl border bg-card shadow-card lg:grid-cols-4">
      <div class="grid content-start gap-3 border-b px-5 py-4 lg:border-b-0">
        <p class="text-[13px] font-medium text-muted-foreground">Services</p>
        <p class="flex items-baseline gap-1.5 tabular-nums">
          <span class="text-2xl leading-none font-semibold tracking-[-0.02em]">{{ runningCount }}</span>
          <span class="text-[13px] text-muted-foreground">of {{ app.services.length }} running</span>
        </p>
      </div>
      <div class="grid content-start gap-3 border-b border-l px-5 py-4 lg:border-b-0">
        <p class="text-[13px] font-medium text-muted-foreground">Memory now</p>
        <p class="flex items-baseline gap-1.5 tabular-nums">
          <span class="text-2xl leading-none font-semibold tracking-[-0.02em]">{{ live ? formatMB(live.memory_mb) : '-' }}</span>
          <span class="truncate text-[13px] whitespace-nowrap text-muted-foreground">of {{ formatMB(memoryMB) }}</span>
        </p>
        <Progress class="h-1.5" :model-value="live ? pct(live.memory_mb, memoryMB) : 0" />
      </div>
      <div class="grid content-start gap-3 px-5 py-4 lg:border-l">
        <p class="text-[13px] font-medium text-muted-foreground">CPU now</p>
        <p class="flex items-baseline gap-1.5 tabular-nums">
          <span class="text-2xl leading-none font-semibold tracking-[-0.02em]">{{ live ? formatCPU(cpuFromPercent(live.cpu)).replace(' CPU', '') : '-' }}</span>
          <span class="truncate text-[13px] text-muted-foreground" :title="CPU_HINT">of {{ formatCPU(cpuLimit) }}</span>
        </p>
        <Progress class="h-1.5" :model-value="live ? pct(cpuFromPercent(live.cpu), cpuLimit) : 0" />
      </div>
      <RouterLink :to="{ name: 'app-storage', params: { slug: app.slug } }" class="group grid content-start gap-3 border-l px-5 py-4 transition-colors hover:bg-muted/50">
        <p class="inline-flex items-center gap-1 text-[13px] font-medium text-muted-foreground group-hover:text-foreground">
          Saved files
          <ChevronRight class="size-3.5 opacity-0 transition-all group-hover:translate-x-0.5 group-hover:opacity-100" aria-hidden="true" />
        </p>
        <p class="flex items-baseline gap-1.5 tabular-nums">
          <template v-if="!app.volumes.length"><span class="text-[13px] text-muted-foreground">None</span></template>
          <template v-else>
            <span class="text-2xl leading-none font-semibold tracking-[-0.02em]">{{ measured ? formatMB(storedMB) : '-' }}</span>
            <span class="truncate text-[13px] text-muted-foreground">of {{ formatMB(storedLimit) }}</span>
          </template>
        </p>
        <p v-if="app.volumes.length" class="text-xs text-muted-foreground">In {{ app.volumes.length === 1 ? '1 volume' : `${app.volumes.length} volumes` }}, kept between deploys</p>
      </RouterLink>
    </div>

    <section class="grid gap-3" aria-labelledby="services-title">
      <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id="services-title" class="text-[15px] font-semibold tracking-tight">What runs in this app</h2>
        <p class="text-xs text-muted-foreground">Open a service to see its logs, usage and settings.</p>
      </div>
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        <ServiceCard v-for="s in services" :key="s.name" :app="app" :service="s" />
      </div>
    </section>

    <div v-if="dep" class="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card px-5 py-3.5 text-sm shadow-card">
      <p class="min-w-0 text-muted-foreground">
        <span class="font-medium text-foreground">{{ versionLabel(dep.seq) }}</span> is live, deployed <RelativeTime :date="dep.finished_at ?? dep.queued_at" />.
      </p>
      <RouterLink :to="{ name: 'app-deployments', params: { slug: app.slug } }" class="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground">
        All deployments <ArrowRight class="size-3.5" aria-hidden="true" />
      </RouterLink>
    </div>
  </div>
</template>
