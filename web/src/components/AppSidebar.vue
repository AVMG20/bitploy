<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { RouterLink, useRoute } from 'vue-router'
import { CircleAlert, Clock, History, House, LoaderCircle, Plus, Search, Settings, Sparkles, Users } from 'lucide-vue-next'
import BrandMark from './BrandMark.vue'
import StatusDock from './shell/StatusDock.vue'
import StatusDot from './StatusDot.vue'
import UserMenu from './UserMenu.vue'
import { Button } from '@/components/ui/button'
import { Kbd } from '@/components/ui/kbd'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarRail,
  useSidebar,
} from '@/components/ui/sidebar'
import { keys, useActiveBuilds, useAiConnected, useProjects, useServiceTemplates } from '@/composables/queries'
import type { ProjectList } from '@/composables/queries'
import { api } from '@/lib/api'
import { modKey, paletteOpen } from '@/composables/useShortcuts'
import { appRoute, projectRoute } from '@/lib/appLinks'
import { toastError } from '@/lib/notify'
import { aliasOf, ownerName, placeId, projectHealth, sortByIds, sortProjectApps } from '@/lib/projects'

const route = useRoute()
const { setOpenMobile } = useSidebar()
const projects = useProjects()
const templates = useServiceTemplates()
const { buildOf, phaseOf } = useActiveBuilds()
// Connect AI leaves the footer once an assistant used one of your tokens (the command palette still has it).
const aiConnected = useAiConnected()

// Settings and Admin live in the user menu (and Settings as a gear next to it);
// Connect AI is a highlighted item in the footer until an assistant is connected.
const items = computed(() => [
  { title: 'Home', to: '/', icon: House, active: route.path === '/' },
  // Ready-made apps are one of the ways on the New project page.
  {
    title: 'New project',
    to: '/new',
    icon: Plus,
    active: !route.query.project && (route.name === 'new-app' || route.name === 'ready-made' || route.name === 'new-catalog'),
  },
  { title: 'Activity', to: '/activity', icon: History, active: route.path.startsWith('/activity') },
])

/** A project with an app that failed or crashed shows a small alert. */
const hasFailed = (apps: readonly { status: string }[]) => apps.some((a) => a.status === 'failed' || a.status === 'crashed')

// Your projects and the ones shared with you, in the order the server keeps
// for you (a new one on top); the one you are in shows its apps.
const currentProject = computed(() => (typeof route.params.projectId === 'string' ? route.params.projectId : ''))
const currentSlug = computed(() => (typeof route.params.slug === 'string' ? route.params.slug : ''))
// All of them: a long list scrolls with the sidebar.
const all = computed(() => projects.data.value?.projects ?? [])
// While dragging: the order the list shows, saved on drop.
const preview = ref<string[] | null>(null)
const list = computed(() => (preview.value ? sortByIds(all.value, preview.value) : all.value))
// One app per project on an old server: it keeps no order.
const canSort = computed(() => !projects.data.value?.fallback && all.value.length > 1)

const qc = useQueryClient()
/** Saves the projects in `ids` order. */
async function saveOrder(ids: string[]) {
  if (ids.join() === all.value.map((p) => p.id).join()) return
  await qc.cancelQueries({ queryKey: keys.projects })
  qc.setQueryData<ProjectList>(keys.projects, (old) => (old ? { ...old, projects: sortByIds(old.projects, ids) } : old))
  try {
    await api.orderProjects(ids)
  } catch (e) {
    toastError(e)
  }
  void qc.invalidateQueries({ queryKey: keys.projects })
}

const dragId = ref<string | null>(null)
let dropped = false
function onDragStart(e: DragEvent, id: string) {
  // The apps under the open project are links of their own, not handles.
  if (!canSort.value || (e.target instanceof Element && e.target.closest('[data-sidebar=menu-sub]'))) {
    e.preventDefault()
    return
  }
  dragId.value = id
  dropped = false
  preview.value = list.value.map((p) => p.id)
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', id) // Firefox starts no drag without data
  }
}
// The dragged project goes before the one under the pointer, or after it
// past its middle; deciding by the middle keeps a tall item from flipping.
function onDragOver(e: DragEvent, id: string) {
  if (!dragId.value || !preview.value) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
  preview.value = placeId(preview.value, dragId.value, id, e.clientY > r.top + r.height / 2)
}
function onDrop(e: DragEvent) {
  if (!dragId.value) return
  e.preventDefault()
  dropped = true
}
function onDragEnd() {
  const order = preview.value
  dragId.value = null
  preview.value = null
  if (dropped && order) void saveOrder(order)
}

// Alt+Up and Alt+Down move the focused project.
async function moveBy(id: string, step: number) {
  if (!canSort.value) return
  const ids = list.value.map((p) => p.id)
  const i = ids.indexOf(id)
  const target = ids[i + step]
  if (i < 0 || !target) return
  const done = saveOrder(placeId(ids, id, target, step > 0))
  await nextTick()
  document.querySelector<HTMLElement>(`[data-project-link="${id}"]`)?.focus()
  await done
}

// The open project lists its apps; past MAX_SUB_APPS the rest collapse into "and N more",
// but the app being viewed always stays in the list.
const MAX_SUB_APPS = 5
const expanded = (p: { id: string; apps: unknown[] }) => p.id === currentProject.value && p.apps.length > 1
function subApps(p: (typeof list.value)[number]) {
  const sorted = sortProjectApps(p.apps, templates.data.value ?? [])
  if (sorted.length <= MAX_SUB_APPS) return { shown: sorted, hidden: 0 }
  const head = sorted.slice(0, MAX_SUB_APPS)
  if (currentSlug.value && !head.some((a) => a.slug === currentSlug.value)) {
    const cur = sorted.find((a) => a.slug === currentSlug.value)
    if (cur) head.splice(MAX_SUB_APPS - 1, 1, cur)
  }
  return { shown: head, hidden: sorted.length - MAX_SUB_APPS }
}
</script>

<template>
  <Sidebar collapsible="icon" variant="inset">
    <SidebarHeader>
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton size="lg" as-child tooltip="bitploy" class="hover:bg-transparent active:bg-transparent">
            <RouterLink to="/" @click="setOpenMobile(false)">
              <span class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-foreground text-background shadow-card">
                <BrandMark class="size-5! text-background" />
              </span>
              <span class="text-[15px] font-semibold tracking-tight text-sidebar-accent-foreground">bitploy</span>
            </RouterLink>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton
            tooltip="Search or jump to…"
            class="mt-1 rounded-lg border border-sidebar-border bg-background/70 text-muted-foreground shadow-card hover:bg-background hover:text-foreground dark:bg-white/[0.03] dark:hover:bg-white/[0.06]"
            aria-keyshortcuts="Meta+K Control+K"
            @click="paletteOpen = true"
          >
            <Search />
            <span class="flex-1 text-left">Search or jump to…</span>
            <Kbd class="h-4.5 bg-transparent text-[10px] group-data-[collapsible=icon]:hidden">{{ modKey }} K</Kbd>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarHeader>
    <SidebarContent class="justify-start">
      <SidebarGroup class="flex-none">
        <SidebarGroupContent>
          <SidebarMenu>
            <SidebarMenuItem v-for="item in items" :key="item.to">
              <SidebarMenuButton as-child :is-active="item.active" :tooltip="item.title">
                <RouterLink :to="item.to" @click="setOpenMobile(false)">
                  <component :is="item.icon" />
                  <span>{{ item.title }}</span>
                </RouterLink>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>

      <SidebarGroup v-if="list.length" class="flex-none group-data-[collapsible=icon]:hidden">
        <SidebarGroupLabel>Projects</SidebarGroupLabel>
        <SidebarGroupAction as-child title="New project">
          <RouterLink :to="{ name: 'new-app' }" @click="setOpenMobile(false)"><Plus /><span class="sr-only">New project</span></RouterLink>
        </SidebarGroupAction>
        <SidebarGroupContent>
          <SidebarMenu class="content-start" @dragover="dragId && $event.preventDefault()" @drop="onDrop">
            <SidebarMenuItem
              v-for="p in list"
              :key="p.id"
              :draggable="canSort"
              :class="p.id === dragId && 'opacity-50'"
              @dragstart="onDragStart($event, p.id)"
              @dragover="onDragOver($event, p.id)"
              @drop="onDrop"
              @dragend="onDragEnd"
            >
              <SidebarMenuButton as-child :is-active="p.id === currentProject && !currentSlug">
                <RouterLink
                  :to="projectRoute(p.id)"
                  :data-project-link="p.id"
                  draggable="false"
                  :aria-keyshortcuts="canSort ? 'Alt+ArrowUp Alt+ArrowDown' : undefined"
                  @click="setOpenMobile(false)"
                  @keydown.alt.up.prevent="moveBy(p.id, -1)"
                  @keydown.alt.down.prevent="moveBy(p.id, 1)"
                >
                  <StatusDot :status="projectHealth(p.apps).status === 'empty' ? 'new' : projectHealth(p.apps).status" :building="phaseOf(p.apps)" class="mx-1" />
                  <span class="truncate">{{ p.name }}</span>
                  <!-- Not a span: the button truncates its last span, which cut the count off next to a long name. -->
                  <small v-if="p.shared || hasFailed(p.apps) || (p.apps.length > 1 && !expanded(p))" class="ml-auto flex shrink-0 items-center gap-1.5 pl-1 text-xs text-muted-foreground tabular-nums">
                    <CircleAlert v-if="hasFailed(p.apps)" class="size-3.5! text-destructive" aria-label="An app failed" />
                    <span v-if="p.shared" class="inline-flex" :title="`Shared by ${ownerName(p)}`"><Users class="size-3.5!" aria-hidden="true" /><span class="sr-only">Shared by {{ ownerName(p) }}</span></span>
                    <template v-if="p.apps.length > 1 && !expanded(p)">{{ p.apps.length }}</template>
                  </small>
                </RouterLink>
              </SidebarMenuButton>
              <SidebarMenuSub v-if="expanded(p)">
                <SidebarMenuSubItem v-for="a in subApps(p).shown" :key="a.id">
                  <SidebarMenuSubButton as-child :is-active="a.slug === currentSlug">
                    <RouterLink :to="appRoute(a)" @click="setOpenMobile(false)">
                      <span class="truncate text-[13px]">{{ aliasOf(a) }}</span>
                      <template v-if="buildOf(a.id)">
                        <Clock v-if="buildOf(a.id)!.state === 'queued'" class="ml-auto size-3! shrink-0 text-muted-foreground" aria-label="A new version waits to build" />
                        <LoaderCircle v-else class="ml-auto size-3! shrink-0 animate-spin text-muted-foreground motion-reduce:animate-none" aria-label="Building a new version" />
                      </template>
                      <LoaderCircle
                        v-else-if="a.status === 'restarting' || a.status === 'starting'"
                        class="ml-auto size-3! shrink-0 animate-spin text-muted-foreground motion-reduce:animate-none"
                        :aria-label="a.status === 'restarting' ? 'Restarting' : 'Starting'"
                      />
                    </RouterLink>
                  </SidebarMenuSubButton>
                </SidebarMenuSubItem>
                <SidebarMenuSubItem v-if="subApps(p).hidden">
                  <SidebarMenuSubButton as-child class="text-muted-foreground">
                    <RouterLink :to="projectRoute(p.id)" @click="setOpenMobile(false)"><span class="text-xs">and {{ subApps(p).hidden }} more</span></RouterLink>
                  </SidebarMenuSubButton>
                </SidebarMenuSubItem>
              </SidebarMenuSub>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
    </SidebarContent>
    <SidebarFooter>
      <StatusDock />
      <SidebarMenu v-if="aiConnected === false">
        <SidebarMenuItem>
          <SidebarMenuButton as-child :is-active="route.path.startsWith('/connect')" tooltip="Connect AI" class="bg-brand/10 font-medium text-primary-text hover:bg-brand/15 hover:text-primary-text data-[active=true]:bg-brand/15 data-[active=true]:text-primary-text">
            <RouterLink to="/connect" @click="setOpenMobile(false)"><Sparkles /><span>Connect AI</span></RouterLink>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
      <div class="flex items-center gap-1">
        <div class="min-w-0 flex-1"><UserMenu /></div>
        <Button as-child variant="ghost" size="icon" class="size-8 shrink-0 text-muted-foreground group-data-[collapsible=icon]:hidden" title="Settings">
          <RouterLink to="/settings" aria-label="Settings" @click="setOpenMobile(false)"><Settings /></RouterLink>
        </Button>
      </div>
    </SidebarFooter>
    <SidebarRail />
  </Sidebar>
</template>
