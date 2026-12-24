<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { ArrowUpCircle, ExternalLink, GitBranch, Globe, Link, Lock, MoreHorizontal, PanelRight, Play, RefreshCw, RotateCw, Square, Trash2 } from 'lucide-vue-next'
import AppStatusBadge from '@/components/AppStatusBadge.vue'
import BuildingBadge from '@/components/BuildingBadge.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import CopyButton from '@/components/CopyButton.vue'
import DeleteAppDialog from '@/components/DeleteAppDialog.vue'
import EmptyState from '@/components/EmptyState.vue'
import PageHeader from '@/components/PageHeader.vue'
import PageActions from '@/components/shell/PageActions.vue'
import SectionNav from '@/components/shell/SectionNav.vue'
import type { SectionItem } from '@/components/shell/SectionNav.vue'
import RelativeTime from '@/components/RelativeTime.vue'
import QueryError from '@/components/QueryError.vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useApp, useDataRoot } from '@/composables/queries'
import { useAppControls } from '@/composables/useAppControls'
import { useSession } from '@/composables/useSession'
import { nowMs } from '@/composables/useNow'
import { ApiError } from '@/lib/api'
import { APP_TABS, isConfigRoute } from '@/lib/appTabs'
import { isServerDb, pickDatabase } from '@/lib/dbvalue'
import { commitUrl, deployedVia, hostOf, shortSha } from '@/lib/format'
import { copyText } from '@/lib/notify'
import { terminalOffered } from '@/lib/terminal'
import CatalogUpdateDialog from './CatalogUpdateDialog.vue'
import PendingChanges from './PendingChanges.vue'
import UploadVersionButton from './UploadVersionButton.vue'
import ServiceSheet from './ServiceSheet.vue'
import ServiceIcon from '@/components/ServiceIcon.vue'
import { useProject, useServiceTemplates } from '@/composables/queries'
import { projectRoute } from '@/lib/appLinks'
import { appRole, internalHostOf, mayDestroy, ownerOnlyTitle, projectIdOf, publicPortText, roleTitle, templateUpdate } from '@/lib/projects'

const props = defineProps<{ slug: string; projectId?: string }>()
const route = useRoute()
const router = useRouter()
const app = useApp(() => props.slug)
const data = computed(() => app.data.value)
const thing = 'app'

// The project around the app: its other apps, one click away.
const pid = computed(() => props.projectId || (data.value ? projectIdOf(data.value) : ''))
const { list: projectList, project } = useProject(pid)
const templates = useServiceTemplates()
const role = computed(() => (data.value ? appRole(data.value, templates.data.value ?? []) : null))
// Several services (a compose file): the overview is the service grid, actions act on all of them.
// Before the sections below, which reads isWeb and multi at once.
const { actions, isWeb, multi, dep, canRebuild, canStart, canStop, busy, shownStatus, primary, pending, restart, rebuild: startRebuild } = useAppControls(() => props.slug, data)
// The address names the project; an old link with the wrong one is put right.
watch(
  () => data.value,
  (a) => {
    if (a && props.projectId && props.projectId !== projectIdOf(a) && project.value === null && projectList.data.value) {
      void router.replace({ name: route.name ?? 'app', params: { ...route.params, projectId: projectIdOf(a) }, query: route.query, hash: route.hash })
    }
  },
)

const openPort = computed(() => (data.value ? publicPortText(data.value, nowMs.value) : null))
// Background workers have no visitors and no web address. A static site has
// no container to open a terminal in, and an admin may not open one in
// another user's app.
const { user } = useSession()
const hasTerminal = computed(() => terminalOffered(data.value, user.value?.id ?? ''))
const onOverview = computed(() => route.name === 'app')
const onConfigure = computed(() => isConfigRoute(route.name))
const onDbViewer = computed(() => String(route.name ?? '').startsWith('app-database'))
// Every page of the app is one section in the header, only the ones this app
// has. Whether its files hold a database is looked up by the Overview (that
// look starts a helper container), so here its answer is only read, not asked for.
const dataRoot = useDataRoot(() => props.slug, () => false)
const hasDatabase = computed(() => isServerDb(data.value) || onDbViewer.value || !!pickDatabase(dataRoot.data.value?.items ?? [], props.slug))
const sections = computed<SectionItem[]>(() =>
  APP_TABS.filter((t) => (!t.webOnly || isWeb.value) && (!t.terminal || hasTerminal.value) && (!t.database || hasDatabase.value)).map((t) => ({
    key: t.name,
    label: multi.value && t.name === 'app' ? 'Services' : t.label,
    to: { name: t.name, params: { slug: props.slug } },
  })),
)
const current = computed(() => (onDbViewer.value ? 'app-database-default' : String(route.name)))
const notFound = computed(() => app.error.value instanceof ApiError && app.error.value.status === 404)

// The browser tab says which app this is.
const tabLabel = computed(() => (route.meta.title as string | undefined) ?? APP_TABS.find((t) => t.name === String(route.name) && t.name !== 'app')?.label ?? '')
// route.fullPath too: the router's own title (set after every navigation, also
// within a tab, like the Data and SQL views of the Database tab) would drop the app name.
watch(
  () => [data.value?.name, tabLabel.value, project.value?.name, route.fullPath] as const,
  ([name, tab, pname]) => {
    if (name) document.title = `${tab ? `${tab} - ` : ''}${name}${pname && pname !== name ? ` - ${pname}` : ''} - bitploy`
  },
  { immediate: true, flush: 'post' },
)

// ---------------------------------------------------------------- actions (in the header, so every section has them)
// Show the new deployment's progress where it is listed.
function rebuild() {
  startRebuild(() => void router.push({ name: 'app-deployments', params: { slug: props.slug } }))
}

const confirmStop = ref(false)
function stop() {
  confirmStop.value = false
  actions.stop.mutate()
}

const updateOpen = ref(false)
const deleteOpen = ref(false)
</script>

<template>
  <div class="grid grid-cols-[minmax(0,1fr)] gap-6">
    <EmptyState v-if="notFound" title="App not found." description="It may have been deleted, or the address has a typo.">
      <Button as-child><RouterLink to="/">Back to your projects</RouterLink></Button>
    </EmptyState>
    <QueryError v-else-if="app.isError.value && !data" :error="app.error.value" @retry="app.refetch()" />

    <template v-else>
      <SectionNav label="App" :items="sections" :current="current" />
      <PageActions v-if="data">
        <template v-if="isWeb && primary !== 'open'">
          <Tooltip v-if="dep">
            <TooltipTrigger as-child>
              <Button as-child variant="ghost" size="icon-sm" class="text-muted-foreground"><a :href="data.url" target="_blank" rel="noopener noreferrer" aria-label="Open website"><ExternalLink /></a></Button>
            </TooltipTrigger>
            <TooltipContent>Open website</TooltipContent>
          </Tooltip>
          <span v-else title="Available once the first deploy is live"><Button variant="ghost" size="icon-sm" disabled aria-label="Open website"><ExternalLink /></Button></span>
        </template>
        <Tooltip v-if="!canStart">
          <TooltipTrigger as-child>
            <Button variant="ghost" size="icon-sm" class="relative text-muted-foreground" :disabled="busy || !dep" :aria-label="actions.restart.isPending.value ? 'Restarting' : 'Restart'" @click="restart">
              <RotateCw :class="actions.restart.isPending.value && 'animate-spin'" />
              <span v-if="pending.reasons.value.length && !pending.needsBuild.value" class="absolute top-1 right-1 size-1.5 rounded-full bg-warning" aria-label="(changes waiting)" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{{ multi ? 'Restart every service of this app' : 'Restart' }}</TooltipContent>
        </Tooltip>
        <Button v-if="canStart" variant="outline" size="sm" :disabled="busy" @click="actions.start.mutate()">
          <Play /> {{ actions.start.isPending.value ? 'Starting...' : 'Start' }}
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="ghost" size="icon-sm" class="text-muted-foreground" aria-label="More actions"><MoreHorizontal /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="w-60">
            <DropdownMenuItem v-if="primary !== 'git'" :disabled="busy || !canRebuild" @click="rebuild">
              <RefreshCw /> Deploy again
            </DropdownMenuItem>
            <DropdownMenuItem v-if="canStop" :disabled="busy" @click="confirmStop = true"><Square /> Stop {{ thing }}</DropdownMenuItem>
            <DropdownMenuItem v-if="isWeb" @click="copyText(data.url, 'Link copied')"><Link /> Copy link</DropdownMenuItem>
            <DropdownMenuItem v-if="project" @click="router.push(projectRoute(project.id, { app: slug }))"><PanelRight /> Show on the canvas</DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem v-if="mayDestroy(data)" variant="destructive" @click="deleteOpen = true"><Trash2 /> Delete app</DropdownMenuItem>
            <DropdownMenuItem v-else disabled :title="ownerOnlyTitle('delete this app')"><Trash2 /> Delete app (owner only)</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>

        <div class="max-lg:order-first max-lg:flex-1">
          <Button v-if="primary === 'git'" size="sm" :disabled="busy || !canRebuild" :title="`Build the newest commit of ${data.git_source?.branch} and put it online`" @click="rebuild">
            <RefreshCw :class="actions.redeploy.isPending.value && 'animate-spin'" /> Deploy latest
          </Button>
          <UploadVersionButton v-else-if="primary === 'upload'" :slug="slug" variant="default" size="sm" :label="dep ? 'Upload new version' : 'Upload files'" />
          <Button v-else-if="primary === 'update'" size="sm" @click="updateOpen = true"><ArrowUpCircle /> Update to {{ data.catalog_update }}</Button>
          <Button v-else-if="primary === 'open'" size="sm" as-child>
            <a :href="data.url" target="_blank" rel="noopener noreferrer">Open website <ExternalLink /></a>
          </Button>
        </div>
      </PageActions>

      <!-- The name and the facts are on the Overview; the other sections start with their content. -->
      <h1 v-if="data && !onOverview" class="sr-only">{{ data.name }}: {{ tabLabel }}</h1>
      <PageHeader v-else-if="data" :title="data.name">
        <template v-if="role" #icon><ServiceIcon :role="role.key" size="lg" /></template>
        <template #badges>
          <span v-if="role" class="text-sm text-muted-foreground">{{ roleTitle(role) }}</span>
          <AppStatusBadge :status="shownStatus" />
          <BuildingBadge :app-id="data.id" />
          <span v-if="templateUpdate(data)" class="text-xs text-muted-foreground" :title="templateUpdate(data)!.title" data-testid="template-update">{{ templateUpdate(data)!.text }}</span>
          <button
            v-if="data.catalog_update"
            type="button"
            class="inline-flex h-6 items-center gap-1.5 rounded-full bg-brand/8 px-2.5 text-xs font-medium whitespace-nowrap text-primary-text transition-colors hover:bg-brand/15 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            @click="updateOpen = true"
          >
            <ArrowUpCircle class="size-3" aria-hidden="true" /> Update to {{ data.catalog_update }}
          </button>
        </template>
        <template #meta>
          <span v-if="isWeb" class="inline-flex max-w-full items-center gap-1">
            <a :href="data.url" target="_blank" rel="noopener noreferrer" class="truncate font-medium text-primary-text underline-offset-4 hover:underline">{{ hostOf(data.url) }}</a>
            <CopyButton :value="data.url" what="Link copied" label="Copy link" icon class="size-6 shrink-0 text-muted-foreground hover:text-foreground" />
            <span v-if="data.protected" class="inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 text-xs font-medium" :title="`Password-protected. Visitors sign in as ${data.protected_username}.`">
              <Lock class="size-3" aria-hidden="true" /> Private
            </span>
          </span>
          <span v-else-if="openPort" class="inline-flex items-center gap-1 font-medium text-primary-text" :title="openPort.title" data-testid="header-public-port">
            <Globe class="size-3.5" aria-hidden="true" /> {{ openPort.text }}
          </span>
          <span v-else-if="internalHostOf(data)" class="inline-flex items-center gap-1" :title="`The other apps of the project reach it at ${internalHostOf(data)}. The internet cannot.`">
            <Lock class="size-3.5" aria-hidden="true" /> Private, at <span class="font-mono text-[12.5px] text-foreground">{{ internalHostOf(data) }}</span>
          </span>
          <span v-else>Runs in the background, no web address</span>
          <span v-if="data.git_source || dep?.commit_sha || dep?.commit_message" class="inline-flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
            <span v-if="data.git_source" class="inline-flex items-center gap-1"><GitBranch class="size-3.5" aria-hidden="true" /> {{ data.git_source.branch }}</span>
            <template v-if="dep?.commit_sha">
              <a v-if="commitUrl(data, dep.commit_sha)" :href="commitUrl(data, dep.commit_sha)" target="_blank" rel="noopener noreferrer" class="font-mono text-[12.5px] text-foreground underline-offset-4 hover:underline">{{ shortSha(dep.commit_sha) }}</a>
              <span v-else class="font-mono text-[12.5px] text-foreground">{{ shortSha(dep.commit_sha) }}</span>
            </template>
            <span v-if="dep?.commit_message" class="max-w-[18rem] truncate" :title="dep.commit_message">{{ dep.commit_message.split('\n')[0] }}</span>
          </span>
          <span v-if="dep">Deployed <RelativeTime :date="dep.finished_at ?? dep.queued_at" /> {{ deployedVia(dep.channel) }}</span>
          <span v-else-if="data.status !== 'deploying'">Not deployed yet</span>
        </template>
      </PageHeader>
      <div v-else-if="onOverview" class="grid gap-3">
        <Skeleton class="h-9 w-72 max-w-full" />
        <Skeleton class="h-4 w-96 max-w-full" />
      </div>

      <!-- Saved changes that the running app does not use yet. On most sections the bar stays here; where you change things it sticks to the bottom (below). -->
      <PendingChanges
        v-if="pending.reasons.value.length && !onConfigure"
        :text="pending.text.value"
        :needs-build="pending.needsBuild.value"
        :busy="busy"
        :can-rebuild="canRebuild"
        :restarting="actions.restart.isPending.value"
        :redeploying="actions.redeploy.isPending.value"
        @rebuild="rebuild"
        @restart="restart"
      />

      <!-- Keyed on the app: switching apps recreates the tab, so no edit or open form carries over to the other app. -->
      <div :class="onConfigure && 'mx-auto w-full max-w-4xl min-w-0'">
        <RouterView v-slot="{ Component }">
          <component :is="Component" :key="slug" />
        </RouterView>
      </div>

      <PendingChanges
        v-if="pending.reasons.value.length && onConfigure"
        sticky
        class="mx-auto w-full max-w-4xl"
        :text="pending.text.value"
        :needs-build="pending.needsBuild.value"
        :busy="busy"
        :can-rebuild="canRebuild"
        :restarting="actions.restart.isPending.value"
        :redeploying="actions.redeploy.isPending.value"
        @rebuild="rebuild"
        @restart="restart"
      />
    </template>

    <ConfirmDialog
      v-model:open="confirmStop"
      :title="`Stop ${data?.name ?? 'this app'}?`"
      :description="multi ? 'Every service stops. Visitors see a page that says the app is stopped until you start it again.' : 'Visitors see a page that says the app is stopped until you start it again.'"
      :confirm-label="`Stop ${thing}`"
      @confirm="stop"
    />
    <ServiceSheet v-if="data && multi" :app="data" />
    <DeleteAppDialog v-if="data" v-model:open="deleteOpen" :app="data" />
    <CatalogUpdateDialog v-if="data?.catalog_update && updateOpen" v-model:open="updateOpen" :app="data" />
  </div>
</template>
