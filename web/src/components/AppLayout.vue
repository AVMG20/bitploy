<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useMediaQuery, useScroll, useWindowScroll } from '@vueuse/core'
import { Check, ChevronsUpDown, PanelLeft, Plus, Search } from 'lucide-vue-next'
import StatusDot from '@/components/StatusDot.vue'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Button } from '@/components/ui/button'
import { Kbd } from '@/components/ui/kbd'
import { Sheet, SheetContent, SheetDescription, SheetTitle } from '@/components/ui/sheet'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useActiveBuilds, useAiConnected, useApp, useProject, useServiceTemplates } from '@/composables/queries'
import { openAdd } from '@/composables/useAddToProject'
import { appRoute, projectRoute } from '@/lib/appLinks'
import { aliasOf, sortProjectApps } from '@/lib/projects'
import type { App } from '@/lib/types'
import { cn } from '@/lib/utils'
import { useEvents } from '@/composables/useEvents'
import { modKey, paletteOpen, usePaletteShortcut } from '@/composables/useShortcuts'
import { sidebarShown } from '@/composables/useSidebar'
import BrandMark from './BrandMark.vue'
import BuildsCard from './BuildsCard.vue'
import CommandPalette from './CommandPalette.vue'
import AppSidebar from './shell/AppSidebar.vue'
import ProjectMenu from './shell/ProjectMenu.vue'
import SectionNav from './shell/SectionNav.vue'
import type { SectionItem } from './shell/SectionNav.vue'
import UserMenu from './UserMenu.vue'
import AddToProjectDialog from './project/AddToProjectDialog.vue'

const route = useRoute()
// Live updates for everything below: opens when you are signed in, closes when you leave (logout).
useEvents()
usePaletteShortcut()

// Where you are, next to the logo: "Shop / web", each with a switcher. The
// sections of that place are the row below (SectionNav).
// The pages ask for the same app and projects, so this costs no extra request.
const slug = computed(() => (typeof route.params.slug === 'string' ? route.params.slug : ''))
// Adding to a project (/new?project=, /ready-made?project=) shows that project in the crumbs too.
const intoProject = computed(() => (typeof route.query.project === 'string' ? route.query.project : ''))
const projectId = computed(() => (typeof route.params.projectId === 'string' ? route.params.projectId : intoProject.value))
const app = useApp(slug, () => !!slug.value)
const { list: projectList, project } = useProject(projectId)
const templates = useServiceTemplates()
const { phaseOf } = useActiveBuilds()
const appName = computed(() => (app.data.value?.slug === slug.value ? app.data.value.name : slug.value))
const projectName = computed(() => project.value?.name ?? (app.data.value?.slug === slug.value ? app.data.value.project?.name : '') ?? '')
// Pages outside a project say what they are; home, Activity and Connect AI are sections of home.
const pages = computed<{ label: string; to?: string }[]>(() => {
  const title = String(route.meta.title ?? '')
  if (projectId.value) return route.params.projectId ? [] : [{ label: route.name === 'new-app' ? 'Add an app' : title }]
  if (slug.value || onHome.value) return []
  if (route.path.startsWith('/settings')) return [{ label: 'Settings', to: '/settings' }]
  if (route.path.startsWith('/admin')) return [{ label: 'Admin', to: '/admin' }]
  // Ready-made is one of the ways on the New project page.
  if (route.name === 'ready-made') return [{ label: 'New project', to: '/new' }, { label: title }]
  if (route.name === 'new-catalog') return [{ label: 'Ready-made', to: '/ready-made' }, { label: title }]
  return [{ label: title }]
})

// The sections of home. Connect AI carries a dot until an assistant used one of your tokens.
const HOME = ['overview', 'activity', 'connect']
const onHome = computed(() => HOME.includes(String(route.name)))
const aiConnected = useAiConnected()
const homeSections = computed<SectionItem[]>(() => [
  { key: 'overview', label: 'Overview', to: '/' },
  { key: 'activity', label: 'Activity', to: '/activity' },
  { key: 'connect', label: 'Connect AI', to: '/connect', dot: aiConnected.value === false ? 'Not connected yet' : undefined },
])

// The app crumb switches to another app of the project, on the same tab.
const siblings = computed(() => (slug.value && project.value ? sortProjectApps(project.value.apps, templates.data.value ?? []) : []))
const canAdd = computed(() => !!project.value && !projectList.data.value?.fallback)
function sameTab(a: App) {
  const name = typeof route.name === 'string' && route.name.startsWith('app') && !route.name.startsWith('app-database') ? route.name : 'app'
  return appRoute(a, name)
}

// The projects and apps sit next to the page where there is room (xl) and this
// browser did not hide them; else the button in the header opens them in a sheet.
const roomy = useMediaQuery('(min-width: 1280px)')
const docked = computed(() => roomy.value && sidebarShown.value)
const sheetOpen = ref(false)
function showSidebar() {
  if (roomy.value) sidebarShown.value = true
  else sheetOpen.value = true
}
watch([() => route.fullPath, roomy], () => (sheetOpen.value = false))

// From md up this element scrolls, not the window; reset it on navigation the
// same way the router's scrollBehavior resets the window. It is `relative` so
// that sr-only text (absolute) in a long page scrolls with it, instead of making
// the window scroll too.
const page = ref<HTMLElement | null>(null)
const { y } = useScroll(page)
const { y: windowY } = useWindowScroll() // a phone scrolls the window
const scrolled = computed(() => y.value > 8 || windowY.value > 8)
watch(
  () => route.path,
  () => page.value?.scrollTo({ top: 0 }),
)
</script>

<template>
  <div class="flex">
    <a href="#content" class="sr-only z-50 rounded-lg bg-primary px-4 py-2 text-sm font-medium text-primary-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3">Skip to content</a>

    <aside v-if="docked" class="sticky top-0 flex h-svh w-64 shrink-0 flex-col border-r">
      <div class="flex h-14 shrink-0 items-center justify-between pr-3 pl-4">
        <RouterLink to="/" class="inline-flex items-center gap-2 rounded-lg p-1 outline-none focus-visible:outline-2 focus-visible:outline-ring" aria-label="bitploy, all projects">
          <BrandMark class="size-7" />
          <span class="text-base font-semibold tracking-tight">bitploy</span>
        </RouterLink>
        <Button variant="ghost" size="icon-sm" class="text-muted-foreground" title="Hide sidebar" aria-label="Hide sidebar" @click="sidebarShown = false"><PanelLeft /></Button>
      </div>
      <AppSidebar />
    </aside>
    <Sheet v-else v-model:open="sheetOpen">
      <SheetContent side="left" class="w-72 gap-0 bg-background data-[side=left]:w-72">
        <div class="flex h-14 shrink-0 items-center gap-2 px-5">
          <BrandMark class="size-7" />
          <SheetTitle class="text-base font-semibold tracking-tight">bitploy</SheetTitle>
          <SheetDescription class="sr-only">Your projects and apps</SheetDescription>
        </div>
        <AppSidebar />
      </SheetContent>
    </Sheet>

    <div ref="page" class="relative flex min-h-svh min-w-0 flex-1 flex-col md:h-svh md:overflow-y-auto md:[scrollbar-gutter:stable]">
      <!-- The first row scrolls away; the sections stay on top. Without sections the first row stays. -->
      <header
        :class="cn(
          'sticky top-0 z-30 transition-[background-color,box-shadow] has-[#section-nav_nav]:-top-14 max-md:has-[#section-nav_nav]:top-[-3.25rem]',
          scrolled && 'bg-background/90 shadow-[0_1px_0_var(--border)] backdrop-blur-lg',
        )"
      >
        <div class="page-width flex h-13 items-center gap-1.5 md:h-14">
          <Button v-if="!docked" variant="ghost" size="icon" class="-ml-2 text-muted-foreground" title="Projects and apps" aria-label="Show projects and apps" @click="showSidebar"><PanelLeft /></Button>
          <RouterLink v-if="!docked" to="/" class="-ml-1 inline-flex shrink-0 items-center gap-2 rounded-lg p-1 outline-none focus-visible:outline-2 focus-visible:outline-ring" aria-label="bitploy, all projects">
            <BrandMark class="size-7" />
            <span v-if="onHome" class="pr-1 text-base font-semibold tracking-tight">bitploy</span>
          </RouterLink>

          <nav aria-label="Where you are" class="flex min-w-0 flex-1 items-center text-sm font-medium">
            <template v-if="projectId">
              <span v-if="!docked" class="px-0.5 text-muted-foreground/50 sm:px-1.5 md:px-2" aria-hidden="true">/</span>
              <RouterLink
                :to="projectRoute(projectId)"
                :aria-current="!slug && !pages.length ? 'page' : undefined"
                :class="cn('min-w-6 shrink-[3] truncate rounded-md px-1 py-1 transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring', slug || pages.length ? 'text-muted-foreground' : 'text-foreground')"
              >{{ projectName || 'Project' }}</RouterLink>
              <!-- A phone has room for one switcher: inside an app it is the app's. -->
              <ProjectMenu :current="projectId" :class="(slug || pages.length > 0) && 'max-sm:hidden'" />
            </template>
            <template v-if="slug">
              <span class="px-0.5 text-muted-foreground/50 sm:px-1.5 md:px-2" aria-hidden="true">/</span>
              <StatusDot v-if="app.data.value" :status="app.data.value.status" :building="phaseOf([app.data.value])" class="mr-1 ml-0.5" />
              <RouterLink :to="{ name: 'app', params: { projectId: projectId || '-', slug } }" class="min-w-0 truncate rounded-md px-1 py-1 focus-visible:outline-2 focus-visible:outline-ring" aria-current="page">{{ appName }}</RouterLink>
              <DropdownMenu v-if="siblings.length > 1 || canAdd">
                <DropdownMenuTrigger
                  class="inline-flex h-8 w-6 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-foreground/6 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring aria-expanded:bg-foreground/6"
                  aria-label="Switch to another app of the project"
                >
                  <ChevronsUpDown class="size-3.5" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start" class="w-64">
                  <DropdownMenuLabel>{{ project?.name }}</DropdownMenuLabel>
                  <DropdownMenuItem v-for="a in siblings" :key="a.id" as-child>
                    <RouterLink :to="sameTab(a)" :class="a.slug === slug && 'font-medium'">
                      <span class="grid size-4 shrink-0 place-items-center"><StatusDot :status="a.status" :building="phaseOf([a])" /></span>
                      <span class="min-w-0 flex-1 truncate">{{ a.name }}</span>
                      <span v-if="aliasOf(a) !== a.name" class="truncate text-xs text-muted-foreground">{{ aliasOf(a) }}</span>
                      <Check v-if="a.slug === slug" class="size-3.5!" />
                    </RouterLink>
                  </DropdownMenuItem>
                  <template v-if="canAdd">
                    <DropdownMenuSeparator />
                    <DropdownMenuItem @click="openAdd(project!.id)"><Plus /> Add to {{ project!.name }}</DropdownMenuItem>
                  </template>
                </DropdownMenuContent>
              </DropdownMenu>
            </template>
            <template v-for="(c, i) in pages" :key="i">
              <span v-if="!docked || i > 0 || projectId" class="px-0.5 text-muted-foreground/50 sm:px-1.5 md:px-2" aria-hidden="true">/</span>
              <RouterLink v-if="c.to" :to="c.to" :class="cn('truncate rounded-md px-1 py-1 transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring', i < pages.length - 1 && 'text-muted-foreground')">{{ c.label }}</RouterLink>
              <span v-else class="truncate px-1" aria-current="page">{{ c.label }}</span>
            </template>
          </nav>

          <div class="flex shrink-0 items-center gap-1 md:gap-2">
            <BuildsCard />
            <button
              type="button"
              class="hidden h-9 w-56 items-center gap-2 rounded-lg bg-foreground/5 pr-2 pl-3 text-sm text-muted-foreground transition-colors outline-none hover:bg-foreground/8 hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring lg:flex"
              aria-keyshortcuts="Meta+K Control+K"
              @click="paletteOpen = true"
            >
              <Search class="size-4" aria-hidden="true" /> <span class="flex-1 text-left">Search</span> <Kbd class="bg-transparent">{{ modKey }} K</Kbd>
            </button>
            <Button variant="ghost" size="icon" class="text-muted-foreground lg:hidden" aria-label="Search or jump to" @click="paletteOpen = true"><Search /></Button>
            <!-- Home has its own New project button. -->
            <Tooltip v-if="route.name !== 'overview'">
              <TooltipTrigger as-child>
                <Button as-child variant="ghost" size="icon" class="text-muted-foreground max-sm:hidden"><RouterLink :to="{ name: 'new-app' }" aria-label="New project"><Plus /></RouterLink></Button>
              </TooltipTrigger>
              <TooltipContent>New project</TooltipContent>
            </Tooltip>
            <UserMenu />
          </div>
        </div>
        <div class="page-width flex items-center gap-4 empty-row">
          <div id="section-nav" class="min-w-0 flex-1" />
          <div id="page-actions" class="shrink-0 max-lg:hidden" />
        </div>
      </header>

      <!-- The sidebar has these too. -->
      <SectionNav v-if="onHome && !docked" label="Home" :items="homeSections" :current="String(route.name)" />

      <main id="content" tabindex="-1" :class="['page-width flex-1 outline-none', route.meta.fill ? 'pt-5 pb-5' : 'pt-6 pb-16 md:pt-8', route.meta.wide && 'max-w-[110rem]']">
        <div id="page-actions-narrow" class="lg:hidden" />
        <RouterView />
      </main>

      <CommandPalette />
      <AddToProjectDialog />
    </div>
  </div>
</template>

<style scoped>
/* A page arrives softly instead of snapping in. */
@keyframes page-in {
  from { opacity: 0; transform: translateY(6px); }
}
@media (prefers-reduced-motion: no-preference) {
  main > :deep(div:not([id])) {
    animation: page-in 0.2s ease-out;
  }
}
/* A page without sections and buttons has no second row. */
.empty-row:not(:has(nav, button, a)) {
  display: none;
}
</style>
