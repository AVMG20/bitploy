<script setup lang="ts">
import { computed, ref } from 'vue'
import { useMutation, useQueryClient } from '@tanstack/vue-query'
import { History, PanelRight, Play, TriangleAlert } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Textarea } from '@/components/ui/textarea'
import { ApiError } from '@/lib/api'
import type { DbSource } from '@/lib/dbSource'
import { pushHistory } from '@/lib/dbvalue'
import { formatCount } from '@/lib/format'
import { friendlyError } from '@/lib/errors'
import type { DbSqlErrorDetails, DbSqlResult, DbValue } from '@/lib/types'
import SqlText from '@/components/SqlText.vue'
import DataGrid from './DataGrid.vue'
import ExportMenu from './ExportMenu.vue'
import type { CellAt } from './grid'
import RowPanel from './RowPanel.vue'
import { useRowPanel } from './useRowPanel'
import ValueDialog from './ValueDialog.vue'

// A place to type SQL. It runs read-only unless the page's "Allow changes" is on
// (the same switch as editing in the grid). The last queries are remembered for
// this browser tab (sessionStorage), per app, so they do not outlive a logout.
const props = defineProps<{ source: DbSource; /** A table name to start the first query with. */ startTable?: string; /** The database server's engine; none for SQLite. */ engine?: string; /** Allow changes is off on the page: the SQL runs read-only. */ readOnly: boolean }>()
const qc = useQueryClient()

const MAX_SQL_BYTES = 64 * 1024
const historyKey = computed(() => props.source.historyKey)
/** A database that can be written to at all (bitploy's own cannot). */
const writable = computed(() => !!props.source.write)

function loadHistory(): string[] {
  try {
    const raw = sessionStorage.getItem(historyKey.value)
    const list: unknown = raw ? JSON.parse(raw) : []
    return Array.isArray(list) ? list.filter((q): q is string => typeof q === 'string').slice(0, 20) : []
  } catch {
    return []
  }
}
function saveHistory(list: string[]) {
  try {
    sessionStorage.setItem(historyKey.value, JSON.stringify(list))
  } catch {
    // private window or storage blocked: the history just does not last
  }
}
const history = ref<string[]>(loadHistory())

// MySQL and MariaDB read "name" as a text, so a name goes in backticks there.
const quoteId = (n: string) => (/^(mysql|mariadb)$/.test(props.engine ?? '') ? `\`${n.replace(/`/g, '``')}\`` : `"${n.replace(/"/g, '""')}"`)
const sql = ref(props.startTable ? `SELECT * FROM ${quoteId(props.startTable)} LIMIT 100;` : '')
const sqlBytes = computed(() => new TextEncoder().encode(sql.value).length)
const tooLong = computed(() => sqlBytes.value > MAX_SQL_BYTES)

// ---------------------------------------------------------------- writes
const write = computed(() => writable.value && !props.readOnly)

// ---------------------------------------------------------------- running
const results = ref<DbSqlResult[]>([])
const tookMs = ref<number | null>(null)
/** The statement that failed (1-based) and its message, when the server says which. */
const failure = ref<{ statement: number | null; error: unknown; code: string } | null>(null)

function refreshData() {
  void qc.invalidateQueries({ queryKey: props.source.rowsKey })
  void qc.invalidateQueries({ queryKey: props.source.schemaKey })
}

// One result at a time: the last one that returned rows, until another tab is picked.
const shownIndex = ref(0)
const current = computed(() => results.value[shownIndex.value])
const active = ref<CellAt | null>(null)
function pick(i: number) {
  shownIndex.value = i
  active.value = null
}
function show(list: DbSqlResult[]) {
  results.value = list
  const withRows = list.map((r) => r.columns.length > 0).lastIndexOf(true)
  pick(withRows >= 0 ? withRows : Math.max(0, list.length - 1))
}
const body = ref<HTMLElement | null>(null)
const { docked, open: panelOpen } = useRowPanel(body)
const activeRow = computed(() => (active.value ? current.value?.rows[active.value.row] : undefined))
function step(by: number) {
  if (active.value) active.value = { row: active.value.row + by, col: active.value.col }
}

const run = useMutation({
  mutationFn: (v: { sql: string; write: boolean }) => props.source.sql(v.sql, v.write),
  onMutate: () => {
    failure.value = null
  },
  onSuccess: (res, v) => {
    show(res.results)
    tookMs.value = res.took_ms
    if (v.write) refreshData()
  },
  onError: (e, v) => {
    const d = e instanceof ApiError && e.code === 'sql_error' ? (e.details as DbSqlErrorDetails | undefined) : undefined
    show(d?.results ?? [])
    tookMs.value = null
    failure.value = { statement: typeof d?.statement === 'number' ? d.statement : null, error: e, code: e instanceof ApiError ? e.code : '' }
    // Statements before the failed one may have been applied.
    if (v.write) refreshData()
  },
  onSettled: (_r, _e, v) => {
    history.value = pushHistory(history.value, v.sql)
    saveHistory(history.value)
  },
})

const canRun = computed(() => !!sql.value.trim() && !tooLong.value && !run.isPending.value)
function execute() {
  if (canRun.value) run.mutate({ sql: sql.value, write: write.value })
}

const isMac = typeof navigator !== 'undefined' && /mac|iphone|ipad/i.test(navigator.platform)
const shortcut = isMac ? 'Cmd+Enter' : 'Ctrl+Enter'

function pickQuery(q: string) {
  sql.value = q
}
function clearHistory() {
  history.value = []
  saveHistory([])
}

const failedMessage = computed(() => (failure.value ? friendlyError(failure.value.error) : null))
/** A line for what a statement did: the rows it returned, or the rows it changed. */
function outcome(r: DbSqlResult): string {
  const n = (k: number, word: string) => `${formatCount(k)} ${word}${k === 1 ? '' : 's'}`
  const what = r.columns.length ? n(r.rows.length, 'row') : r.rows_affected !== null ? `${n(r.rows_affected, 'row')} changed` : 'Done'
  return `${what} · ${r.took_ms} ms`
}

// ---------------------------------------------------------------- viewing a value
const viewing = ref<{ value: DbValue; column: string } | null>(null)
const viewOpen = computed({
  get: () => viewing.value !== null,
  set: (v) => {
    if (!v) viewing.value = null
  },
})

const underlay = ref<HTMLElement | null>(null)
function syncScroll(e: Event) {
  const el = e.target as HTMLElement
  if (!underlay.value) return
  underlay.value.scrollTop = el.scrollTop
  underlay.value.scrollLeft = el.scrollLeft
}

function openView(ri: number, ci: number) {
  viewing.value = { value: current.value?.rows[ri]?.[ci] ?? null, column: current.value?.columns[ci] ?? '' }
}
const verb = (q: string) => (/^[\s(]*([a-z]+)/i.exec(q.replace(/^(\s*(--[^\n]*\n|\/\*[\s\S]*?\*\/))*/, ''))?.[1] ?? 'SQL').toUpperCase()

const oneLine = (q: string) => q.replace(/\s+/g, ' ').trim()
</script>

<template>
  <div class="flex min-h-0 min-w-0 flex-1 flex-col">
    <div class="flex flex-wrap items-center gap-x-4 gap-y-2 border-b px-3 py-2">
      <h2 class="text-[15px] font-semibold tracking-tight max-md:sr-only">SQL console</h2>
      <p v-if="!writable" class="text-xs text-muted-foreground">Hidden columns come back as NULL.</p>
      <p v-else-if="!write" class="text-xs text-muted-foreground">Runs read-only. Turn on Allow changes to run INSERT, UPDATE or DELETE.</p>
      <span v-else class="inline-flex items-center gap-1.5 text-xs font-medium text-warning-text"><span class="size-1.5 rounded-full bg-warning" aria-hidden="true" />Changes are saved at once</span>
      <div class="ml-auto flex items-center gap-1.5">
        <span v-if="tooLong" class="text-xs text-destructive">Too long: SQL can be up to 64 KB.</span>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="ghost" size="sm" class="text-muted-foreground" :disabled="!history.length"><History /> History</Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="w-[min(32rem,calc(100vw-2rem))]">
            <DropdownMenuItem v-for="q in history" :key="q" class="font-mono text-xs" @select="pickQuery(q)">
              <span class="truncate"><SqlText :sql="oneLine(q)" /></span>
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem @select="clearHistory">Clear history</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <Button size="sm" :disabled="!canRun" :title="shortcut" @click="execute"><Play /> {{ run.isPending.value ? 'Running...' : 'Run' }}</Button>
      </div>
    </div>

    <!-- The coloured copy sits under the textarea, which has transparent text: same font, padding, wrapping and scroll. -->
    <div class="relative shrink-0 border-b focus-within:shadow-[inset_0_0_0_1.5px_var(--ring)]">
      <pre
        ref="underlay"
        aria-hidden="true"
        class="pointer-events-none absolute inset-0 overflow-hidden border border-transparent px-4 py-3 font-mono text-[13px] leading-relaxed break-words whitespace-pre-wrap [font-variant-ligatures:none] [scrollbar-width:none]"
      ><SqlText :sql="sql" />{{ sql.endsWith('\n') ? '\u200b' : '' }}</pre>
      <Textarea
        v-model="sql"
        class="relative max-h-[35svh] min-h-32 rounded-none border-transparent bg-transparent px-4 py-3 font-mono text-[13px] leading-relaxed break-words whitespace-pre-wrap text-transparent caret-foreground shadow-none selection:bg-brand/25 selection:text-transparent hover:border-transparent focus-visible:border-transparent focus-visible:ring-0 md:text-[13px] dark:bg-transparent [font-variant-ligatures:none] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
        placeholder="SELECT * FROM my_table LIMIT 100;"
        aria-label="SQL"
        autocapitalize="off"
        autocomplete="off"
        spellcheck="false"
        @scroll="syncScroll"
        @keydown.ctrl.enter.prevent="execute"
        @keydown.meta.enter.prevent="execute"
      />
    </div>

    <!-- What stopped the run; the results before it did run. -->
    <div v-if="failure && failedMessage" class="flex shrink-0 items-start gap-2.5 border-b bg-destructive/8 px-4 py-2.5 text-[13px] text-destructive" role="alert">
      <TriangleAlert class="mt-0.5 size-4 shrink-0" />
      <div class="min-w-0 flex-1">
        <template v-if="failure.code === 'db_read_only'">This runs read-only, so nothing was changed.<template v-if="writable && readOnly"> Turn on Allow changes to run it.</template></template>
        <template v-else>
          <span v-if="failure.statement && (failure.statement > 1 || results.length)" class="font-medium">Statement {{ failure.statement }}: </span>
          <span class="break-words">{{ failedMessage.message }}</span>
          <span v-if="failedMessage.hint && failure.code !== 'sql_error'" class="block text-destructive/80">{{ failedMessage.hint }}</span>
        </template>
      </div>
    </div>

    <div v-if="results.length > 1" class="scrollbar-none flex shrink-0 gap-1 overflow-x-auto border-b px-3 py-1.5" role="group" aria-label="Results">
      <button
        v-for="(r, i) in results"
        :key="i"
        type="button"
        class="inline-flex h-7 shrink-0 items-center gap-2 rounded-md px-2.5 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring"
        :class="i === shownIndex ? 'bg-foreground/8 text-foreground' : 'text-muted-foreground hover:bg-foreground/5 hover:text-foreground'"
        :aria-pressed="i === shownIndex"
        :title="oneLine(r.sql)"
        @click="pick(i)"
      >
        {{ i + 1 }}. {{ verb(r.sql) }} <span class="font-normal text-muted-foreground tabular-nums">{{ r.columns.length ? formatCount(r.rows.length) : (r.rows_affected ?? '') }}</span>
      </button>
    </div>

    <div ref="body" class="relative flex min-h-0 flex-1" :class="run.isPending.value && 'opacity-60'" @keydown.esc="panelOpen = false">
      <div class="min-w-0 flex-1">
        <DataGrid v-if="current?.columns.length && current.rows.length" :key="shownIndex" v-model:active="active" :columns="current.columns" :rows="current.rows" @view="openView" @open="panelOpen = true" />
        <p v-else-if="current" class="px-4 py-10 text-center text-[13px] text-muted-foreground">{{ current.columns.length ? 'No rows came back.' : current.rows_affected !== null ? `${formatCount(current.rows_affected)} ${current.rows_affected === 1 ? 'row' : 'rows'} changed.` : 'Done.' }}</p>
        <p v-else-if="!failure" class="px-4 py-10 text-center text-[13px] text-muted-foreground">Run a query to see its rows here.</p>
      </div>
      <RowPanel
        v-if="panelOpen && current?.rows.length && (docked || activeRow)"
        :docked="docked"
        :number="active && activeRow ? active.row + 1 : null"
        :columns="current.columns"
        :values="activeRow ?? []"
        :has-prev="!!active && active.row > 0"
        :has-next="!!active && active.row < current.rows.length - 1"
        @close="panelOpen = false"
        @step="step"
        @view="(ci) => active && openView(active.row, ci)"
      />
    </div>

    <footer v-if="current" class="flex min-h-11 shrink-0 items-center gap-x-4 border-t px-3 py-1.5 text-xs text-muted-foreground tabular-nums">
      <span>{{ outcome(current) }}</span>
      <span v-if="current.truncated" class="text-warning-text">Only the first {{ formatCount(current.rows.length) }} rows are shown. Add a LIMIT or a WHERE to see the rest.</span>
      <span v-if="results.length > 1 && tookMs !== null" class="max-sm:hidden">{{ results.length }} statements, {{ tookMs }} ms</span>
      <div v-if="current.columns.length" class="ml-auto flex items-center gap-1">
        <ExportMenu name="query" :columns="current.columns" :rows="current.rows" />
        <Button variant="ghost" size="icon-sm" :class="panelOpen ? 'bg-foreground/6 text-foreground' : 'text-muted-foreground'" :aria-pressed="panelOpen" aria-label="Row panel" title="Row panel: every value of the chosen row" :disabled="!docked && !active" @click="panelOpen = !panelOpen"><PanelRight /></Button>
      </div>
    </footer>

    <ValueDialog v-if="viewing" v-model:open="viewOpen" :value="viewing.value" :column="viewing.column" />
  </div>
</template>
