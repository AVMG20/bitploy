<script setup lang="ts">
// The builds that wait or run, in the header: how many there are, and a list
// behind it. Hidden while nothing builds; each row opens the build log
// of that build. Only your own builds (and those of projects shared with
// you) show; a build that waits says how many of the server's builds, of
// anyone, go before it.
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { Clock, LoaderCircle } from 'lucide-vue-next'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { useBuilds } from '@/composables/queries'
import { deploymentStateInfo } from '@/lib/format'
import type { ActiveBuild } from '@/lib/types'

const MAX_ROWS = 8

const open = ref(false)
const builds = useBuilds()
const data = computed(() => builds.data.value)
const running = computed(() => data.value?.running ?? [])
const queued = computed(() => data.value?.queued ?? [])
const total = computed(() => running.value.length + queued.value.length)
// The server disk is almost full: nothing new builds until an admin frees space.
const paused = computed(() => !!data.value?.slots.paused_for_disk && queued.value.length > 0)
const visible = computed(() => open.value && total.value > 0)

// Running first, then the line; past MAX_ROWS the rest is "and N more".
const rows = computed(() => [...running.value, ...queued.value].slice(0, MAX_ROWS))
const hidden = computed(() => total.value - rows.value.length)

const summary = computed(() => {
  const parts: string[] = []
  if (running.value.length) parts.push(`${running.value.length} running`)
  if (queued.value.length) parts.push(`${queued.value.length} waiting`)
  return parts.join(' · ')
})

// A clock of its own, every second, only while the list is open.
const now = ref(Date.now())
let timer: number | null = null
watch(
  visible,
  (on) => {
    if (on && timer === null) {
      now.value = Date.now()
      timer = window.setInterval(() => (now.value = Date.now()), 1_000)
    } else if (!on && timer !== null) {
      window.clearInterval(timer)
      timer = null
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => timer !== null && window.clearInterval(timer))

function elapsed(b: ActiveBuild): string {
  const from = Date.parse(b.started_at ?? b.queued_at)
  const s = Math.max(0, Math.floor((now.value - from) / 1000))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const ss = String(s % 60).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

function label(b: ActiveBuild): string {
  if (b.state !== 'queued') return deploymentStateInfo(b.state).label
  // Behind the app's own build: it starts when that one is done.
  if (running.value.some((r) => r.app.id === b.app.id)) return 'Up after this'
  if (paused.value && b.source_kind !== 'rollback') return 'Paused: disk full'
  if (!b.position) return 'Waiting'
  return b.position === 1 ? 'Next up' : `${b.position - 1} ahead`
}

function hint(b: ActiveBuild): string {
  const what = b.commit_message?.split('\n')[0] || `${b.app.name}: version ${b.seq}`
  if (b.state !== 'queued' || !b.position || running.value.some((r) => r.app.id === b.app.id)) return what
  if (paused.value) return `${what}\nBuilds are paused: the server disk is almost full. It starts once your admin frees space.`
  const ahead = b.position - 1
  return `${what}\n${ahead ? `${ahead} ${ahead === 1 ? 'build goes' : 'builds go'} before this one on the server (someone with fewer builds running goes first)` : 'Starts as soon as a build on the server finishes'}`
}

function link(b: ActiveBuild) {
  return {
    name: 'app-logs',
    params: { projectId: b.app.project_id || b.app.id, slug: b.app.slug },
    query: { kind: 'build', deployment: b.id },
  }
}
</script>

<template>
  <DropdownMenu v-if="total" v-model:open="open">
    <DropdownMenuTrigger
      class="inline-flex h-9 items-center gap-2 rounded-lg px-2.5 text-sm font-medium whitespace-nowrap transition-colors outline-none hover:bg-foreground/6 focus-visible:outline-2 focus-visible:outline-ring aria-expanded:bg-foreground/6"
      :aria-label="`Builds: ${summary}`"
      data-testid="builds-card"
    >
      <LoaderCircle v-if="running.length" class="size-4 animate-spin text-primary-text [animation-duration:1.4s] motion-reduce:animate-none" aria-hidden="true" />
      <Clock v-else class="size-4 text-muted-foreground" aria-hidden="true" />
      <span class="tabular-nums"><span class="max-md:hidden">{{ running.length ? `${running.length} building` : `${queued.length} waiting` }}</span><span class="md:hidden">{{ total }}</span></span>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="w-88 max-w-[calc(100vw-2rem)]">
      <DropdownMenuLabel>Builds</DropdownMenuLabel>
      <DropdownMenuItem v-for="b in rows" :key="b.id" as-child>
        <RouterLink :to="link(b)" :title="hint(b)">
          <Clock v-if="b.state === 'queued'" aria-hidden="true" />
          <LoaderCircle v-else class="animate-spin text-primary-text [animation-duration:1.4s] motion-reduce:animate-none" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate font-medium">{{ b.app.name }}</span>
          <span class="max-w-[45%] truncate text-[13px] text-muted-foreground">{{ label(b) }}</span>
          <span class="min-w-9 shrink-0 text-right text-[13px] text-muted-foreground tabular-nums">{{ elapsed(b) }}</span>
        </RouterLink>
      </DropdownMenuItem>
      <p v-if="hidden" class="px-2.5 py-1.5 text-[13px] text-muted-foreground tabular-nums">and {{ hidden }} more</p>
      <p v-if="paused" class="px-2.5 py-1.5 text-[13px] text-destructive" role="status">Builds are paused: the server disk is almost full.</p>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
