<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { Container, LayoutGrid, List, Plus } from 'lucide-vue-next'
import ActivityRail from '@/components/home/ActivityRail.vue'
import AttentionList from '@/components/home/AttentionList.vue'
import FirstRun from '@/components/home/FirstRun.vue'
import HomeMetricCard from '@/components/home/HomeMetricCard.vue'
import ProjectsTable from '@/components/home/ProjectsTable.vue'
import ServerCard from '@/components/home/ServerCard.vue'
import { useProjectOrder } from '@/components/home/useProjectOrder'
import { useServerUsage } from '@/components/home/useServerUsage'
import QueryError from '@/components/QueryError.vue'
import StorageAppsDialog from '@/components/StorageAppsDialog.vue'
import ProjectCard from '@/components/project/ProjectCard.vue'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectSeparator, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { useProjects, useServiceTemplates } from '@/composables/queries'
import { useHomeMetrics } from '@/composables/useHomeMetrics'
import type { CardMetricPref } from '@/composables/useHomeMetrics'
import { useSession } from '@/composables/useSession'
import { filterAndSortProjects, HOME_METRICS, homeMetricMeta, isHomeMetric, isHomeView } from '@/lib/home'
import type { HomeFilter, HomeSort, HomeView } from '@/lib/home'
import { cn } from '@/lib/utils'

// Overview: what needs you, the last 24 hours and the room on the server in
// charts, then the projects with the latest activity.
const projects = useProjects()
const templates = useServiceTemplates()
const { user } = useSession()
const { me, quota, attention, storageUsed } = useServerUsage()

const all = computed(() => projects.data.value?.projects ?? [])
const apps = computed(() => all.value.flatMap((p) => p.apps))
const storageOpen = ref(false)

const { chartMetric, cardMetricPref, cardMetric, chartSummary, cardSummary, chartLoading } = useHomeMetrics(all, quota)

const VIEW_KEY = 'bitploy.home.view'
const SORT_KEY = 'bitploy.home.sort'
function readSavedView(): HomeView {
  try {
    const raw = window.localStorage.getItem(VIEW_KEY)
    if (isHomeView(raw)) return raw
  } catch {
    // ignore storage errors
  }
  return 'grid'
}
function readSavedSort(): HomeSort {
  try {
    const raw = window.localStorage.getItem(SORT_KEY)
    if (raw === 'order' || raw === 'metric' || raw === 'recent') return raw
  } catch {
    // ignore storage errors
  }
  return 'order'
}

const filter = ref<HomeFilter>('all')
const sort = ref<HomeSort>(readSavedSort())
const view = ref<HomeView>(readSavedView())

watch(view, (next) => {
  try {
    window.localStorage.setItem(VIEW_KEY, next)
  } catch {
    // ignore storage errors
  }
})
watch(sort, (next) => {
  try {
    window.localStorage.setItem(SORT_KEY, next)
  } catch {
    // ignore storage errors
  }
})

const hasMultiApp = computed(() => all.value.some((p) => p.apps.length > 1))
const filters = computed<{ key: HomeFilter; label: string }[]>(() => [
  { key: 'all', label: 'All' },
  ...(hasMultiApp.value ? [{ key: 'multi' as const, label: 'Multi-app' }] : []),
  { key: 'active', label: 'Active' },
])
const runningApps = computed(() => apps.value.filter((a) => a.status === 'running').length)
const failedApps = computed(() => apps.value.filter((a) => a.status === 'failed' || a.status === 'crashed' || a.current_deployment?.state === 'failed').length)

// In "My order" the projects can be dragged. An old server (one app per project) keeps no order.
const canSort = computed(() => sort.value === 'order' && !projects.data.value?.fallback && all.value.length > 1)
const order = useProjectOrder(all, canSort)
const { dragId } = order

const visibleProjects = computed(() =>
  filterAndSortProjects(order.list.value, {
    filter: filter.value,
    sort: sort.value,
    values: cardSummary.value.byProject,
  }),
)

const quietSelect = 'border-transparent bg-transparent text-[13px] font-medium text-muted-foreground hover:border-transparent hover:bg-foreground/6 hover:text-foreground dark:bg-transparent'
const cardMeta = computed(() => homeMetricMeta(cardMetric.value))

function onCardMetricChange(v: unknown) {
  if (v === 'match' || isHomeMetric(v)) cardMetricPref.value = v as CardMetricPref
}

function onSortChange(v: unknown) {
  if (v === 'order' || v === 'metric' || v === 'recent') sort.value = v
}

const firstName = computed(() => (user.value?.name || user.value?.email.split('@')[0] || '').trim().split(/\s+/)[0] ?? '')
</script>

<template>
  <div class="grid gap-6">
    <FirstRun v-if="!projects.isPending.value && !projects.isError.value && !all.length" :name="firstName" />

    <template v-else>
      <header class="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
        <div class="min-w-0">
          <h1 class="text-[1.75rem] leading-tight font-semibold tracking-[-0.02em]">Overview</h1>
          <p v-if="apps.length" class="mt-1.5 flex items-center gap-2 text-sm text-muted-foreground">
            <span :class="cn('size-2 rounded-full', failedApps > 0 ? 'bg-destructive' : 'bg-brand')" aria-hidden="true" />
            <span v-if="failedApps > 0" class="font-medium text-destructive">{{ failedApps }} {{ failedApps === 1 ? 'app needs' : 'apps need' }} attention</span>
            <template v-else-if="runningApps === apps.length">{{ apps.length === 1 ? 'Your app is running' : `All ${apps.length} apps are running` }}</template>
            <template v-else>{{ runningApps }} of {{ apps.length }} apps running</template>
          </p>
          <Skeleton v-else-if="projects.isPending.value" class="mt-2 h-4 w-40" />
        </div>
        <Button as-child><RouterLink :to="{ name: 'new-app' }"><Plus /> New project</RouterLink></Button>
      </header>

      <AttentionList :apps="apps" :resources="attention" @storage="storageOpen = true" />

      <div class="grid gap-5 lg:grid-cols-[minmax(0,1fr)_19rem] xl:grid-cols-[minmax(0,1fr)_21rem]">
        <HomeMetricCard v-model:metric="chartMetric" :summary="chartSummary" :loading="chartLoading" />
        <ServerCard @storage="storageOpen = true" />
      </div>

      <StorageAppsDialog v-if="me.data.value" v-model:open="storageOpen" :projects="all" :owner-id="me.data.value.user.id" :used-mb="storageUsed" />

      <div class="grid items-start gap-5 pt-2 lg:grid-cols-[minmax(0,1fr)_19rem] xl:grid-cols-[minmax(0,1fr)_21rem]">
        <QueryError v-if="projects.isError.value && !projects.data.value" :error="projects.error.value" @retry="projects.refetch()" />

        <section v-else class="grid min-w-0 gap-4" aria-label="Projects">
          <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
            <div class="flex flex-wrap items-center gap-4">
              <h2 class="text-lg font-semibold">Projects <span class="ml-1 text-sm font-normal text-muted-foreground tabular-nums">{{ visibleProjects.length }}</span></h2>
              <div class="inline-flex h-9 items-center rounded-lg bg-foreground/6 p-[3px]" role="group" aria-label="Filter projects">
                <button
                  v-for="f in filters"
                  :key="f.key"
                  type="button"
                  :aria-pressed="filter === f.key"
                  :class="cn('h-full rounded-md px-3 text-[13px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring', filter === f.key ? 'bg-card text-foreground shadow-card dark:bg-foreground/12' : 'text-muted-foreground hover:text-foreground')"
                  @click="filter = f.key"
                >
                  {{ f.label }}
                </button>
              </div>
            </div>

            <div class="flex items-center gap-1 max-sm:w-full">
              <!-- The number on the cards; follows the chart on the right until you pick one. -->
              <Select :model-value="cardMetricPref" @update:model-value="onCardMetricChange">
                <SelectTrigger aria-label="Metric shown on project cards" :class="quietSelect">
                  <span>{{ cardMeta.label }}</span>
                </SelectTrigger>
                <SelectContent position="popper" align="end">
                  <SelectItem value="match">Same as the chart ({{ chartSummary.meta.label }})</SelectItem>
                  <SelectSeparator />
                  <SelectItem v-for="m in HOME_METRICS" :key="m.key" :value="m.key">{{ m.label }}</SelectItem>
                </SelectContent>
              </Select>

              <Select :model-value="sort" @update:model-value="onSortChange">
                <SelectTrigger aria-label="Sort projects" :class="quietSelect">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper" align="end">
                  <SelectItem value="order" title="Drag a project to move it, or press Alt and an arrow key on it.">My order</SelectItem>
                  <SelectItem value="metric">{{ cardMeta.sortLabel }}</SelectItem>
                  <SelectItem value="recent">Recent deploy</SelectItem>
                </SelectContent>
              </Select>

              <div class="ml-auto flex items-center" role="group" aria-label="Layout view">
                <Button variant="ghost" size="icon-sm" title="Cards" aria-label="Cards view" :aria-pressed="view === 'grid'" :class="view === 'grid' ? 'text-foreground' : 'text-muted-foreground opacity-70'" @click="view = 'grid'"><LayoutGrid /></Button>
                <Button variant="ghost" size="icon-sm" title="List" aria-label="Compact list view" :aria-pressed="view === 'list'" :class="view === 'list' ? 'text-foreground' : 'text-muted-foreground opacity-70'" @click="view = 'list'"><List /></Button>
              </div>
            </div>
          </div>

          <div v-if="projects.isPending.value" class="grid gap-4 sm:grid-cols-2">
            <Skeleton v-for="i in 6" :key="i" class="h-48 rounded-xl" />
          </div>

          <template v-else>
            <p v-if="!visibleProjects.length" class="sheet px-6 py-12 text-center text-sm text-muted-foreground">
              No projects match this filter.
              <button type="button" class="ml-1 font-medium text-primary-text hover:underline" @click="filter = 'all'">Show all</button>
            </p>

            <ProjectsTable
              v-else-if="view === 'list'"
              :projects="visibleProjects"
              :templates="templates.data.value ?? []"
              :metric-meta="cardMeta"
              :metrics-by-project="cardSummary.byProject"
              :order="canSort ? order : undefined"
            />

            <div v-else class="grid gap-4 sm:grid-cols-2" @dragover="dragId && $event.preventDefault()" @drop="order.onDrop">
              <ProjectCard
                v-for="p in visibleProjects"
                :key="p.id"
                :project="p"
                :templates="templates.data.value ?? []"
                :metric="cardSummary.byProject[p.id]"
                :draggable="canSort"
                :sortable="canSort"
                :class="p.id === dragId && 'opacity-50'"
                @dragstart="order.onDragStart($event, p.id)"
                @dragover="order.onDragOver($event, p.id, 'x')"
                @drop="order.onDrop"
                @dragend="order.onDragEnd"
                @keydown="order.onKey($event, p.id)"
              />
            </div>

            <p v-if="projects.data.value?.fallback" class="text-xs text-muted-foreground">
              <Container class="mr-1 inline size-3.5 align-[-2px]" />This server keeps one app per project.
            </p>
          </template>
        </section>

        <ActivityRail />
      </div>
    </template>
  </div>
</template>
