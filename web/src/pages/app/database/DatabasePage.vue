<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowLeft, Database, Download, Lock, RefreshCw, SquareTerminal } from 'lucide-vue-next'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import EmptyState from '@/components/EmptyState.vue'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { useApp, useDataRoot, useDbSchema } from '@/composables/queries'
import { useFillHeight } from '@/composables/useFillHeight'
import { api } from '@/lib/api'
import { filtersToQuery } from '@/lib/dbGrid'
import { adminDbSource, appDbSource } from '@/lib/dbSource'
import { engineName, isDbFileName, isServerDb, pickDatabase } from '@/lib/dbvalue'
import { formatBytes } from '@/lib/format'
import type { ForeignKeyRef } from '@/lib/sqlSchema'
import type { DbValue } from '@/lib/types'
import DataTab from './DataTab.vue'
import DbError from './DbError.vue'
import InlineError from './InlineError.vue'
import SqlConsole from './SqlConsole.vue'
import StructureTab from './StructureTab.vue'
import TableSidebar from './TableSidebar.vue'
import TableTitle from './TableTitle.vue'

// The database viewer. It shows a SQLite file in an app's /data (the Database tab, or a file opened
// from Storage: ?path=app.db), the server of a PostgreSQL, MariaDB or MySQL app (the Database tab;
// ?db=name picks another database on it) or, with `admin`, bitploy's own database (read-only). Everything below
// talks to a DbSource, so both share this UI. The table and the tab live in the address too
// (&table=users&tab=structure), so a reload or a shared link comes back to the same place.
const props = defineProps<{ slug?: string; admin?: boolean }>()
const route = useRoute()
const router = useRouter()
const qc = useQueryClient()
const slug = computed(() => props.slug ?? '')
const app = useApp(slug, () => !props.admin)

type Tab = 'data' | 'structure' | 'sql'
const TABS: Tab[] = ['data', 'structure', 'sql']

const first = (v: unknown) => (typeof v === 'string' ? v : '')
// The Database tab (/apps/:slug/database) opens the app's main database from the top of /data;
// a database opened from Storage names its file in the address (?path=).
const isTab = computed(() => !props.admin && route.name === 'app-database-default')
const server = computed(() => !props.admin && isServerDb(app.data.value))
const root = useDataRoot(slug, () => isTab.value && !!app.data.value?.volume && !server.value)
const rootDatabases = computed(() => (root.data.value?.items ?? []).filter((f) => f.type === 'file' && isDbFileName(f.name)))
const picked = computed(() => pickDatabase(root.data.value?.items ?? [], slug.value))
const resolving = computed(
  () => isTab.value && (!app.data.value || (!server.value && !picked.value && !!app.data.value.volume && root.isPending.value)),
)
// For a database server the path is the name of a database on it; empty is the one the app was made with.
const path = computed(() => (props.admin ? '' : server.value ? first(route.query.db) : isTab.value ? (picked.value ?? '') : first(route.query.path)))
// Nothing to show here without a database at the top of /data: Storage says what is there.
watch(
  [isTab, resolving, picked],
  () => {
    if (isTab.value && !resolving.value && !server.value && !picked.value) void router.replace({ name: 'app-storage', params: { slug: slug.value } })
  },
  { immediate: true },
)

const fileName = computed(() => path.value.split('/').pop() || path.value)
const tab = computed<Tab>(() => TABS.find((t) => t === route.query.tab) ?? 'data')
const source = computed(() => (props.admin ? adminDbSource : appDbSource(slug.value, path.value)))
// A source can be read-only for good (bitploy's own database); an app's database has the page's Allow changes switch.
const fixedReadOnly = computed(() => !source.value.write)

const schema = useDbSchema(source, () => props.admin || server.value || !!path.value)
const db = computed(() => schema.data.value)
const tables = computed(() => db.value?.tables ?? [])
// No (or an unknown) table in the address: the first one.
const table = computed(() => tables.value.find((t) => t.name === first(route.query.table)) ?? tables.value[0])

// Another database on the server: its first table, the Data tab.
function pickDb(name: string) {
  void router.replace({ query: { db: name } })
}

function go(patch: { tab?: Tab; table?: string }) {
  void router.replace({ query: { ...route.query, ...patch } })
}

/** The search, filters and sorting of one table say nothing about the next. */
const FRESH = { q: undefined, f: undefined, sort: undefined }
function selectTable(name: string) {
  const other = name !== table.value?.name
  // Each table is a step of its own, so Back returns to the one before.
  void (other ? router.push : router.replace)({ query: { ...route.query, ...(other ? FRESH : {}), table: name, tab: tab.value === 'sql' ? undefined : route.query.tab } })
}
/** The row a foreign key points to. */
function follow(ref: ForeignKeyRef, value: DbValue) {
  const target = tables.value.find((t) => t.name.toLowerCase() === ref.table.toLowerCase())
  const column = ref.column || target?.columns.find((c) => c.pk === 1)?.name
  if (!target || !column) return
  void router.push({ query: { ...route.query, ...FRESH, tab: undefined, table: target.name, f: filtersToQuery([{ column, op: '=', value }]) } })
}

// The viewer is as tall as what is left of the window; only its parts scroll.
const bench = ref<HTMLElement | null>(null)
const { maxHeight: height } = useFillHeight(bench, 20, 440)

function refresh() {
  void qc.invalidateQueries({ queryKey: source.value.schemaKey })
  void qc.invalidateQueries({ queryKey: source.value.rowsKey })
}

// Read-only until "Allow changes" is turned on: then cells can be edited, rows added and deleted, and
// the SQL console writes. One switch for all of them, asked once and remembered for this browser tab
// (sessionStorage) per app and database, so a new visit starts read-only again.
const allowKey = computed(() => `bitploy:db-allow-changes:${slug.value}:${path.value}`)
function loadAllow(): boolean {
  try {
    return sessionStorage.getItem(allowKey.value) === '1'
  } catch {
    return false
  }
}
const allowChanges = ref(loadAllow())
watch(allowKey, () => (allowChanges.value = loadAllow()))
const readOnly = computed(() => fixedReadOnly.value || !allowChanges.value)
const confirmAllowOpen = ref(false)
function storeAllow(on: boolean) {
  allowChanges.value = on
  try {
    if (on) sessionStorage.setItem(allowKey.value, '1')
    else sessionStorage.removeItem(allowKey.value)
  } catch {
    // storage blocked: it lasts until the page is left
  }
}
function setAllow(on: boolean) {
  if (on) confirmAllowOpen.value = true
  else storeAllow(false)
}
function confirmAllow() {
  storeAllow(true)
  confirmAllowOpen.value = false
}

const volumeOff = computed(() => !props.admin && !server.value && app.data.value && !app.data.value.volume)
const toStorage = computed(() => ({ name: 'app-storage', params: { slug: slug.value } }))
// A database server has no file to download: its dumps are in Backups.
const toBackups = computed(() => ({ ...toStorage.value, hash: '#backups' }))
const back = computed(() => (props.admin || isTab.value ? null : { to: toStorage.value, label: 'Storage' }))
const meta = computed(() => {
  const d = db.value
  if (!d) return ''
  if (d.engine) return [`${engineName(d.engine)} ${(d.server_version ?? '').split(/[-\s]/)[0]}`.trim(), formatBytes(d.size)].join(' · ')
  return [formatBytes(d.size), `${d.journal_mode} journal`, `${formatBytes(d.page_size)} pages`, `SQLite ${d.sqlite_version}`].join(' · ')
})
</script>

<template>
  <div class="grid min-w-0 gap-4">
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
      <div class="grid min-w-0 gap-2">
        <RouterLink v-if="back" :to="back.to" class="inline-flex w-fit items-center gap-1 text-[13px] text-muted-foreground hover:text-foreground">
          <ArrowLeft class="size-3.5" /> {{ back.label }}
        </RouterLink>
        <div class="flex min-w-0 items-center gap-3">
          <div class="grid min-w-0 gap-1">
            <h1 v-if="admin" class="min-w-0 truncate text-xl leading-tight font-semibold tracking-tight">bitploy database</h1>
            <h2 v-else-if="server" class="min-w-0 truncate text-xl leading-tight font-semibold tracking-tight">{{ db?.database || path || 'Database' }}</h2>
            <h2 v-else class="min-w-0 truncate text-xl leading-tight font-semibold tracking-tight" :title="`/data/${path}`">{{ fileName || 'Database' }}</h2>
            <p v-if="meta || (!server && path && path !== fileName)" class="flex min-w-0 flex-wrap items-center gap-x-2 text-[13px] text-muted-foreground">
              <span v-if="!server && path && path !== fileName" class="truncate font-mono">/data/{{ path }}</span>
              <span v-if="meta" class="tabular-nums">{{ meta }}</span>
            </p>
          </div>
        </div>
        <p v-if="isTab && rootDatabases.length > 1" class="text-xs text-muted-foreground">
          Other databases are in <RouterLink :to="toStorage" class="font-medium text-foreground underline underline-offset-4">Storage</RouterLink>.
        </p>
      </div>
      <div v-if="db" class="flex flex-wrap items-center gap-2">
        <Select v-if="server && (db.databases?.length ?? 0) > 1" :model-value="db.database" @update:model-value="(v) => pickDb(String(v))">
          <SelectTrigger size="sm" class="text-[13px]" aria-label="Database on this server"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem v-for="name in db.databases" :key="name" :value="name" class="text-[13px]">{{ name }}</SelectItem>
          </SelectContent>
        </Select>
        <span v-if="fixedReadOnly" class="mr-1 inline-flex items-center gap-1.5 text-[13px] text-muted-foreground"><Lock class="size-3.5" /> Read-only, secrets are hidden</span>
        <label
          v-else
          class="inline-flex h-8 cursor-pointer items-center gap-2 rounded-lg border px-2.5 text-[13px] font-medium transition-colors"
          :class="readOnly ? 'bg-card text-muted-foreground hover:text-foreground' : 'bg-warning/12 text-warning-text'"
          :title="readOnly ? 'Read-only now. Turn on to edit cells, add and delete rows, and run INSERT, UPDATE or DELETE in SQL.' : 'Changes are saved to the database at once. Turn off to make it read-only again.'"
          data-testid="db-allow-changes"
        >
          <Lock v-if="readOnly" class="size-3.5" /><span v-else class="size-1.5 rounded-full bg-warning" aria-hidden="true" /> Allow changes
          <Switch size="sm" :model-value="!readOnly" aria-label="Allow changes" @update:model-value="(v) => setAllow(v === true)" />
        </label>
        <Button variant="outline" size="sm" @click="refresh"><RefreshCw :class="schema.isFetching.value && 'animate-spin'" /> Refresh</Button>
        <Button v-if="!admin && !server" as-child variant="outline" size="sm">
          <a :href="api.dataFileDownloadUrl(slug, path)" download><Download /> Download</a>
        </Button>
        <Button v-else-if="!admin && app.data.value?.backups_supported !== false" as-child variant="outline" size="sm" title="Back up the database as a dump and download it">
          <RouterLink :to="toBackups"><Download /> Download a dump</RouterLink>
        </Button>
      </div>
    </div>

    <div v-if="resolving" class="flex overflow-hidden sheet h-[60svh]" aria-hidden="true">
      <div class="grid w-60 content-start gap-3 border-r p-4 max-md:hidden"><Skeleton v-for="n in 9" :key="n" class="h-5" /></div>
      <div class="grid flex-1 content-start gap-3 p-4"><Skeleton v-for="n in 9" :key="n" class="h-5" /></div>
    </div>
    <EmptyState v-else-if="!admin && !server && (!path || !isDbFileName(fileName))" title="No database chosen." description="Open a SQLite file from the Storage tab.">
      <Button as-child variant="outline"><RouterLink :to="toStorage">Back to Storage</RouterLink></Button>
    </EmptyState>
    <DbError v-else-if="volumeOff" :error="null" code="volume_off" :back-to="toStorage" />
    <DbError v-else-if="schema.isError.value && !db" :server="server" :error="schema.error.value" :back-to="back?.to ?? toStorage" :back-label="back?.label" :download-href="admin ? undefined : api.dataFileDownloadUrl(slug, path)" @retry="schema.refetch()" />
    <div v-else-if="!db" class="flex overflow-hidden sheet h-[60svh]" aria-hidden="true">
      <div class="grid w-60 content-start gap-3 border-r p-4 max-md:hidden"><Skeleton v-for="n in 9" :key="n" class="h-5" /></div>
      <div class="grid flex-1 content-start gap-3 p-4"><Skeleton v-for="n in 9" :key="n" class="h-5" /></div>
    </div>

    <template v-else>
      <InlineError v-if="schema.isError.value" :error="schema.error.value" @retry="schema.refetch()" />
      <div ref="bench" class="sheet flex min-w-0 overflow-hidden max-md:flex-col" :style="{ height }" data-testid="db-viewer">
        <TableSidebar class="w-60 shrink-0 border-r bg-[color-mix(in_oklab,var(--background)_45%,var(--card))] max-md:hidden 2xl:w-68" :tables="tables" :selected="tab === 'sql' ? undefined : (table?.name ?? '')" @select="selectTable" @sql="go({ tab: 'sql' })" />
        <!-- Below md the list of tables is a plain select. -->
        <div class="flex gap-2 border-b px-3 py-2 md:hidden">
          <Select v-if="tables.length" :model-value="tab === 'sql' ? undefined : table?.name" @update:model-value="(v) => selectTable(String(v))">
            <SelectTrigger class="min-w-0 flex-1 text-[13px]" aria-label="Table"><SelectValue placeholder="Pick a table" /></SelectTrigger>
            <SelectContent>
              <SelectItem v-for="t in tables" :key="t.name" :value="t.name" class="text-[13px]">{{ t.name }}<span v-if="t.type === 'view'" class="ml-1 text-xs text-muted-foreground">view</span></SelectItem>
            </SelectContent>
          </Select>
          <Button :variant="tab === 'sql' ? 'secondary' : 'outline'" :aria-pressed="tab === 'sql'" @click="go({ tab: 'sql' })"><SquareTerminal /> SQL</Button>
        </div>

        <template v-if="tab !== 'sql'">
          <EmptyState v-if="!table" class="flex-1 bg-transparent! shadow-none!" :icon="Database" title="This database has no tables." :description="fixedReadOnly ? undefined : 'Create one in the SQL console.'" />
          <DataTab v-else-if="tab === 'data'" :key="`${path}:${table.name}`" :source="source" :table="table" :read-only="readOnly" @follow="follow">
            <template #title><TableTitle :table="table" tab="data" @tab="(t) => go({ tab: t })" /></template>
          </DataTab>
          <StructureTab v-else :table="table" :tables="tables" @open="selectTable">
            <template #title><TableTitle :table="table" tab="structure" @tab="(t) => go({ tab: t })" /></template>
          </StructureTab>
        </template>
        <SqlConsole v-show="tab === 'sql'" :source="source" :engine="db.engine" :start-table="table?.name" :read-only="readOnly" />
      </div>
    </template>

    <ConfirmDialog
      v-model:open="confirmAllowOpen"
      title="Allow changes?"
      description="Changes in the grid and in SQL are saved at once and cannot be undone. A running app may be using this database, so make a backup first if you are unsure. It stays on until you turn it off or close this tab."
      confirm-label="Allow changes"
      @confirm="confirmAllow"
    />
  </div>
</template>
