<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { ArrowRight, Check, LoaderCircle, RefreshCw, ScrollText } from 'lucide-vue-next'
import CopyForAiButton from '@/components/CopyForAiButton.vue'
import LogLines from '@/components/LogLines.vue'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { keys, liveMs } from '@/composables/queries'
import { liveBuildLogs } from '@/composables/useEvents'
import { useAppActions } from '@/composables/useAppActions'
import { api } from '@/lib/api'
import type { App } from '@/lib/types'
import DeployFailure from './DeployFailure.vue'

// The first deploy of an app, live: the step it is on, the build log, and the
// reason in plain words when it fails. Shown on the Overview while the app has
// no running version yet; with no deployment at all the slot is shown instead.
const props = defineProps<{ slug: string; app?: App }>()
const qc = useQueryClient()
const { redeploy } = useAppActions(() => props.slug)

const STEPS = [
  { state: 'queued', label: 'Waiting' },
  { state: 'fetching', label: 'Getting code' },
  { state: 'validating', label: 'Checking' },
  { state: 'building', label: 'Building' },
  { state: 'starting', label: 'Starting' },
  { state: 'health_check', label: 'Testing' },
  { state: 'swapping', label: 'Going live' },
]

const list = useQuery({
  queryKey: computed(() => keys.deployments(props.slug)),
  queryFn: () => api.deployments(props.slug),
  // Live events keep it fresh; without them, quick while something is going on
  // so the log and the steps still feel live.
  refetchInterval: (q) => {
    const s = q.state.data?.[0]?.state
    return liveMs(s && !['running', 'failed', 'superseded', 'cancelled'].includes(s) ? 1500 : 5000)
  },
})

const latest = computed(() => list.data.value?.[0] ?? null)
const step = computed(() => STEPS.findIndex((s) => s.state === latest.value?.state))
const failed = computed(() => latest.value?.state === 'failed')
// A cancelled build is not a failure: no red, no "copy for AI", just a way to start again.
const cancelled = computed(() => latest.value?.state === 'cancelled')
const active = computed(() => !!latest.value && !['running', 'failed', 'superseded', 'cancelled'].includes(latest.value.state))
// While the build runs, the lines come live from the event stream; the polled
// log tail is the fallback, and what is shown once the deployment has ended.
const log = computed(() => {
  const live = latest.value && active.value ? liveBuildLogs.value[latest.value.id] : undefined
  return (live?.length ? live : (latest.value?.log_tail ?? [])).slice(-14)
})

const logEl = ref<HTMLElement | null>(null)
watch(
  log,
  async () => {
    await nextTick()
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
  },
)
// The app itself only shows a running version after the swap: ask for it at once.
watch(
  () => latest.value?.state,
  (s) => {
    if (s === 'running' || s === 'failed') void qc.invalidateQueries({ queryKey: keys.app(props.slug) })
  },
)
</script>

<template>
  <Skeleton v-if="list.isPending.value" class="h-48 w-full rounded-xl" />
  <slot v-else-if="!latest" />
  <Card v-else class="gap-4">
    <CardHeader>
      <CardTitle>{{ failed ? 'The deploy failed' : cancelled ? 'The build was cancelled' : latest.state === 'running' ? 'Your app is online' : 'Putting your app online' }}</CardTitle>
    </CardHeader>
    <CardContent class="grid gap-4">
      <ol v-if="!failed && !cancelled" class="grid grid-cols-2 gap-x-4 gap-y-3 text-[13px] sm:grid-cols-4 lg:grid-cols-7" aria-label="Deploy steps">
        <li
          v-for="(s, i) in STEPS"
          :key="s.state"
          class="grid gap-2"
          :class="i > step && latest.state !== 'running' ? 'text-muted-foreground' : ''"
          :aria-current="i === step ? 'step' : undefined"
        >
          <span
            class="h-1 rounded-full"
            :class="i < step || latest.state === 'running' ? 'bg-success' : i === step ? 'bg-brand motion-safe:animate-pulse' : 'bg-muted'"
            aria-hidden="true"
          />
          <span class="flex items-center gap-1.5">
            <Check v-if="i < step || latest.state === 'running'" class="size-3.5 shrink-0 text-success" />
            <LoaderCircle v-else-if="i === step" class="size-3.5 shrink-0 animate-spin text-primary-text" />
            <span v-else class="size-3.5 shrink-0 rounded-full border border-dashed border-muted-foreground/50" aria-hidden="true" />
            <span :class="i === step && 'font-medium text-foreground'">{{ s.label }}</span>
          </span>
        </li>
      </ol>

      <DeployFailure v-if="latest.error && !cancelled" alert :error="latest.error" :log-tail="latest.log_tail" :slug="slug" />

      <div v-if="log.length" class="grid gap-1.5">
        <p class="text-xs font-medium text-muted-foreground">{{ failed ? 'The last lines of the log' : 'Log' }}</p>
        <div ref="logEl" class="max-h-56 overflow-auto rounded-lg border bg-muted/40 p-3 font-mono text-xs leading-relaxed dark:bg-white/[0.02]"><LogLines :lines="log" /></div>
      </div>

      <div v-if="failed || cancelled" class="flex flex-wrap items-center gap-2">
        <Button :disabled="redeploy.isPending.value" @click="redeploy.mutate()">
          <RefreshCw :class="redeploy.isPending.value && 'animate-spin'" /> {{ cancelled ? 'Deploy again' : 'Try again' }}
        </Button>
        <CopyForAiButton v-if="app && failed" :app="app" :deployment="latest" variant="outline" />
      </div>

      <div class="-mx-5 -mb-5 flex flex-wrap items-center justify-end gap-2 border-t bg-muted/40 px-5 py-3 dark:bg-white/[0.015]">
        <Button as-child size="sm" variant="ghost" class="text-muted-foreground">
          <RouterLink :to="{ name: 'app-logs', params: { slug }, query: { kind: 'build' } }"><ScrollText /> Open the full build log</RouterLink>
        </Button>
        <Button as-child size="sm" variant="outline">
          <RouterLink :to="{ name: 'app-deployments', params: { slug } }">All deployments <ArrowRight /></RouterLink>
        </Button>
      </div>
    </CardContent>
  </Card>
</template>
