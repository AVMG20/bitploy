<script setup lang="ts">
// Every project and app, always in reach. A project with several apps unfolds
// to them; the one you are in is unfolded by itself. The pages of an app are
// in the header, not here. The order is your own: drag a project, here or on
// the Overview ("My order"). Sits next to the page on a wide screen and in a
// sheet on a narrow one (AppLayout).
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useElementVisibility } from '@vueuse/core'
import { History, LayoutGrid, Plus, Sparkles, Users } from 'lucide-vue-next'
import StatusDot from '@/components/StatusDot.vue'
import { Skeleton } from '@/components/ui/skeleton'
import { useActiveBuilds, useAiConnected, useProjects, useServiceTemplates } from '@/composables/queries'
import { useProjectOrder } from '@/composables/useProjectOrder'
import { useSidebarTree } from '@/composables/useSidebar'
import { appRoute, projectRoute } from '@/lib/appLinks'
import { aliasOf, ownerName, projectHealth, projectIdOf, sortProjectApps } from '@/lib/projects'
import type { App } from '@/lib/types'
import SidebarRow from './SidebarRow.vue'

const route = useRoute()
const projects = useProjects()
const templates = useServiceTemplates()
const { phaseOf } = useActiveBuilds()
const aiConnected = useAiConnected()

const pages = computed(() => [
  { name: 'overview', label: 'Overview', to: '/', icon: LayoutGrid },
  { name: 'activity', label: 'Activity', to: '/activity', icon: History },
  { name: 'connect', label: 'Connect AI', to: '/connect', icon: Sparkles, dot: aiConnected.value === false },
])

const all = computed(() => projects.data.value?.projects ?? [])
// An old server (one app per project) keeps no order.
const canSort = computed(() => !projects.data.value?.fallback && all.value.length > 1)
const order = useProjectOrder(all, canSort)
const { dragId } = order
const list = computed(() => order.list.value.map((p) => ({ ...p, apps: sortProjectApps(p.apps, templates.data.value ?? []) })))
const slug = computed(() => (typeof route.params.slug === 'string' ? route.params.slug : ''))
const currentApp = computed(() => (slug.value ? list.value.flatMap((p) => p.apps).find((a) => a.slug === slug.value) : undefined))
const projectId = computed(() => (currentApp.value ? projectIdOf(currentApp.value) : typeof route.params.projectId === 'string' ? route.params.projectId : ''))
const { isOpen, toggle } = useSidebarTree(projectId)

const healthOf = (apps: readonly App[]) => {
  const s = projectHealth(apps).status
  return s === 'empty' ? 'new' : s
}
// A folded project, or one with a single app, stands in for the app you are on.
const onProject = (p: { id: string; apps: readonly App[] }) => p.id === projectId.value && (!slug.value || p.apps.length < 2 || !isOpen(p.id))

// Keep the line you are on in view, also after the list loads.
const nav = ref<HTMLElement | null>(null)
const visible = useElementVisibility(nav)
watch(
  [() => route.path, () => list.value.length, visible],
  async () => {
    await nextTick()
    nav.value?.querySelector('[aria-current="page"]')?.scrollIntoView({ block: 'nearest' })
  },
  { immediate: true },
)
</script>

<template>
  <nav ref="nav" aria-label="Projects and apps" class="min-h-0 flex-1 overflow-y-auto px-3 pt-1 pb-6" data-testid="sidebar">
    <ul class="grid gap-px">
      <li v-for="p in pages" :key="p.name">
        <RouterLink
          :to="p.to"
          :aria-current="route.name === p.name ? 'page' : undefined"
          class="flex h-8 items-center gap-2.5 rounded-lg px-2 text-sm text-foreground/85 transition-colors outline-none hover:bg-foreground/5 hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring aria-[current=page]:bg-card aria-[current=page]:font-medium aria-[current=page]:text-foreground aria-[current=page]:shadow-card pointer-coarse:h-10 dark:aria-[current=page]:bg-accent"
        >
          <component :is="p.icon" class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <span class="flex-1 truncate">{{ p.label }}</span>
          <template v-if="p.dot"><span class="size-1.5 rounded-full bg-brand" aria-hidden="true" /><span class="sr-only">Not connected yet</span></template>
        </RouterLink>
      </li>
    </ul>

    <div class="mt-5 mb-1 flex h-8 items-center justify-between pr-1 pl-2">
      <h2 class="text-[13px] font-medium text-muted-foreground">Projects</h2>
      <RouterLink
        :to="{ name: 'new-app' }"
        title="New project"
        aria-label="New project"
        class="grid size-7 place-items-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-foreground/6 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
      ><Plus class="size-4" /></RouterLink>
    </div>

    <div v-if="projects.isPending.value" class="grid gap-3 px-2 pt-1" aria-hidden="true"><Skeleton v-for="i in 5" :key="i" class="h-5" /></div>
    <p v-else-if="!list.length" class="px-2 text-[13px] text-muted-foreground">{{ projects.isError.value ? 'Could not load your projects.' : 'No projects yet.' }}</p>
    <ul v-else class="grid gap-px" @dragover="dragId && $event.preventDefault()" @drop="order.onDrop">
      <li v-for="p in list" :key="p.id" :class="p.id === dragId && 'opacity-50'" @dragover="order.onDragOver($event, p.id, 'y')">
        <SidebarRow
          :to="projectRoute(p.id)"
          :current="onProject(p)"
          :open="p.apps.length > 1 ? isOpen(p.id) : null"
          :name="p.name"
          :sortable="canSort"
          @toggle="toggle(p.id)"
          @dragstart="order.onDragStart($event, p.id)"
          @dragend="order.onDragEnd"
          @keydown="order.onKey($event, p.id)"
        >
          <StatusDot :status="healthOf(p.apps)" :building="phaseOf(p.apps)" class="mx-0.5" />
          <span class="min-w-0 flex-1 truncate" :title="p.name">{{ p.name }}</span>
          <span v-if="p.shared" class="inline-flex text-muted-foreground" :title="`Shared by ${ownerName(p)}`"><Users class="size-3.5" aria-hidden="true" /><span class="sr-only">Shared by {{ ownerName(p) }}</span></span>
          <span v-if="p.apps.length > 1" class="text-xs font-normal text-muted-foreground tabular-nums"><span class="sr-only">Apps: </span>{{ p.apps.length }}</span>
        </SidebarRow>
        <ul v-if="p.apps.length > 1 && isOpen(p.id)" class="grid gap-px pt-px">
          <li v-for="a in p.apps" :key="a.id">
            <SidebarRow :to="appRoute(a)" nested :current="a.slug === slug">
              <StatusDot :status="a.status" :building="phaseOf([a])" class="mx-0.5" />
              <span class="min-w-0 flex-1 truncate" :title="a.name">{{ aliasOf(a) }}</span>
            </SidebarRow>
          </li>
        </ul>
      </li>
    </ul>
  </nav>
</template>
