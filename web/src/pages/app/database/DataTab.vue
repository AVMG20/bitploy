<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useMutation, useQueryClient } from '@tanstack/vue-query'
import { useDebounceFn, useMediaQuery } from '@vueuse/core'
import { useRoute, useRouter } from 'vue-router'
import { ChevronLeft, ChevronRight, Info, ListFilter, Loader2, PanelRight, Pencil, Plus, Search, SlidersHorizontal, Trash2, X } from 'lucide-vue-next'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import EmptyState from '@/components/EmptyState.vue'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { useDbRows } from '@/composables/queries'
import { readableDates, useTableView } from '@/composables/useDbPrefs'
import { toast } from 'vue-sonner'
import { ApiError } from '@/lib/api'
import { filterFor, filtersFromQuery, filtersToQuery, needsNoValue } from '@/lib/dbGrid'
import type { DbSource } from '@/lib/dbSource'
import { cellView, filterValue, inputText, isBlob, isLongText, isTruncated, keyId, matchValues, rowsLabel } from '@/lib/dbvalue'
import { formatCount } from '@/lib/format'
import { toastError, toastOk } from '@/lib/notify'
import { foreignKeys } from '@/lib/sqlSchema'
import type { ForeignKeyRef } from '@/lib/sqlSchema'
import type { DbFilter, DbKey, DbRowsQuery, DbTable, DbValue } from '@/lib/types'
import BulkEditDialog from './BulkEditDialog.vue'
import DataGrid from './DataGrid.vue'
import DbError from './DbError.vue'
import ExportMenu from './ExportMenu.vue'
import FilterBar from './FilterBar.vue'
import type { FilterDraft } from './FilterBar.vue'
import type { CellAt } from './grid'
import InlineError from './InlineError.vue'
import RowDialog from './RowDialog.vue'
import RowPanel from './RowPanel.vue'
import { useRowPanel } from './useRowPanel'
import ValueDialog from './ValueDialog.vue'

// The rows of one table or view. The parent gives this component a new key per
// table, so paging, sorting, filters and the selection start fresh for each.
const props = defineProps<{ source: DbSource; table: DbTable; /** Allow changes is off on the page: nothing can be changed from here. */ readOnly: boolean }>()
const emit = defineEmits<{ /** Show the row another table has for this value. */ follow: [ref: ForeignKeyRef, value: DbValue] }>()
const qc = useQueryClient()

const PAGE_SIZES = [50, 100, 250, 500, 1000]

// ---------------------------------------------------------------- what to ask for
// The search, the filters and the sorting live in the address (&q=, &f=, &sort=), so a
// reload, a shared link and the Back button come back to the same rows.
const route = useRoute()
const router = useRouter()

const columnNames = computed(() => props.table.columns.filter((c) => !c.hidden).map((c) => c.name))
// A column the server hides cannot be filtered or sorted on (it answers column_redacted).
const filterColumns = computed(() => props.table.columns.filter((c) => !c.hidden && !c.redacted).map((c) => c.name))

const limit = ref(100)
const offset = ref(0)
const orderBy = ref<string | undefined>()
const desc = ref(false)
const searchText = ref('')
const search = ref('')
const drafts = ref<FilterDraft[]>([])
const applied = ref<DbFilter[]>([])
let draftId = 0

const text = (v: unknown) => (typeof v === 'string' ? v : '')
const draftOf = (f: DbFilter): FilterDraft => ({ id: ++draftId, column: f.column, op: f.op, value: inputText(f.value ?? null) })
const address = () => ({
  q: search.value || undefined,
  f: filtersToQuery(applied.value),
  sort: orderBy.value ? (desc.value ? '-' : '') + orderBy.value : undefined,
})
const sameAddress = () => {
  const a = address()
  return text(route.query.q) === (a.q ?? '') && text(route.query.f) === (a.f ?? '') && text(route.query.sort) === (a.sort ?? '')
}
function readAddress() {
  searchText.value = text(route.query.q)
  search.value = searchText.value.trim()
  applied.value = filtersFromQuery(route.query.f, filterColumns.value)
  drafts.value = applied.value.map(draftOf)
  const sort = text(route.query.sort)
  // A column may start with a dash itself.
  desc.value = sort.startsWith('-') && !filterColumns.value.includes(sort)
  const name = desc.value ? sort.slice(1) : sort
  orderBy.value = filterColumns.value.includes(name) ? name : undefined
  offset.value = 0
}
readAddress()

const page = route.name
const mine = () => alive && route.name === page && (!route.query.table || route.query.table === props.table.name)
let alive = true
onBeforeUnmount(() => (alive = false))
/** What to ask for changed here: from the first page, and in the address. */
function changed() {
  offset.value = 0
  if (mine() && !sameAddress()) void router.replace({ query: { ...route.query, ...address() } })
}
// The address changed without us: Back, or a link to other rows of this table.
watch(
  () => [route.query.q, route.query.f, route.query.sort],
  () => {
    if (mine() && !sameAddress()) readAddress()
  },
)

// ---------------------------------------------------------------- search
// One box that looks in every column.
const searchInput = ref<{ $el: HTMLInputElement } | null>(null)
function applySearch() {
  const q = searchText.value.trim()
  if (!alive || q === search.value) return
  search.value = q
  changed()
}
const applySearchSoon = useDebounceFn(applySearch, 300)
watch(searchText, () => void applySearchSoon())
function clearSearch() {
  searchText.value = ''
  applySearch()
  searchInput.value?.$el.focus()
}

// ---------------------------------------------------------------- filters
const filterBar = ref<InstanceType<typeof FilterBar> | null>(null)
async function addFilter(column = filterColumns.value[0] ?? '') {
  const id = ++draftId
  drafts.value.push({ id, column, op: '=', value: '' })
  await nextTick()
  void filterBar.value?.focusValue(id)
}
function toFilter(d: FilterDraft): DbFilter {
  if (needsNoValue(d.op)) return { column: d.column, op: d.op }
  // A pattern stays text; a number in a comparison is sent as one.
  return { column: d.column, op: d.op, value: d.op === 'like' || d.op === 'not like' ? d.value : filterValue(d.value) }
}
function applyFilters() {
  const next = drafts.value.filter((d) => d.column && (needsNoValue(d.op) || d.value !== '')).map(toFilter)
  if (!alive || JSON.stringify(next) === JSON.stringify(applied.value)) return
  applied.value = next
  changed()
}
const applyFiltersSoon = useDebounceFn(applyFilters, 400)
function removeFilter(id: number) {
  drafts.value = drafts.value.filter((d) => d.id !== id)
  applyFilters()
}
function clearFilters() {
  drafts.value = []
  applyFilters()
}
/** Only the rows with the value of this cell, or all but those. */
function filterCell(ri: number, ci: number, not: boolean) {
  const f = filterFor(data.value?.columns[ci] ?? '', data.value?.rows[ri]?.values[ci] ?? null, not)
  if (!f) return
  drafts.value = [...drafts.value.filter((d) => needsNoValue(d.op) || d.value !== ''), draftOf(f)]
  // As it is, not as its text would be read: the text "007" is not the number 7.
  applied.value = [...applied.value, f]
  changed()
}

function sortBy(column: string | undefined, down: boolean) {
  orderBy.value = column
  desc.value = down
  changed()
}

const query = computed<DbRowsQuery>(() => ({
  table: props.table.name,
  limit: limit.value,
  offset: offset.value,
  ...(orderBy.value ? { order_by: orderBy.value, desc: desc.value } : {}),
  ...(applied.value.length ? { filters: applied.value } : {}),
  ...(search.value ? { search: search.value } : {}),
}))
const rows = useDbRows(() => props.source, query)
const data = computed(() => rows.data.value)
const narrowed = computed(() => !!search.value || applied.value.length > 0)
const loading = computed(() => rows.isPlaceholderData.value || (rows.isFetching.value && !!data.value))

// A filter on a column that is gone (the schema changed under us) must not loop on errors.
watch(
  () => props.table.columns,
  () => {
    const names = new Set(columnNames.value)
    if (orderBy.value && !names.has(orderBy.value)) orderBy.value = undefined
  },
)

// ---------------------------------------------------------------- how it looks
const { view, toggleColumn, setWidth, showAll } = useTableView(() => `${props.source.schemaKey.join('/')}#${props.table.name}`)
const refs = computed(() => foreignKeys(props.table.sql))
const exportColumns = computed(() => (data.value?.columns ?? []).map((name, i) => ({ name, i })).filter((c) => !view.value.hidden.includes(c.name)))
const exportRows = computed(() => (data.value?.rows ?? []).map((r) => exportColumns.value.map((c) => r.values[c.i] ?? null)))

// The chosen cell, and the panel with the whole row it is in.
const active = ref<CellAt | null>(null)
const body = ref<HTMLElement | null>(null)
const { docked, open: panelOpen } = useRowPanel(body)
const activeRow = computed(() => (active.value ? data.value?.rows[active.value.row] : undefined))
function step(by: number) {
  if (active.value) active.value = { row: active.value.row + by, col: active.value.col }
}
function follow(ri: number, ci: number) {
  const target = refs.value[data.value?.columns[ci] ?? '']
  if (target) emit('follow', target, data.value?.rows[ri]?.values[ci] ?? null)
}

// ---------------------------------------------------------------- paging
const first = computed(() => (data.value?.rows.length ? data.value.offset + 1 : 0))
const last = computed(() => (data.value?.offset ?? 0) + (data.value?.rows.length ?? 0))
const hasPrev = computed(() => offset.value > 0)
const hasNext = computed(() => {
  const d = data.value
  if (!d) return false
  return d.total !== null ? d.offset + d.rows.length < d.total : d.rows.length === d.limit
})
function setLimit(v: unknown) {
  limit.value = Number(v)
  offset.value = 0
}
// The page after the last one disappeared (rows were deleted): go back.
watch(
  () => [data.value?.rows.length, data.value?.total] as const,
  ([n, total]) => {
    if (n === 0 && offset.value > 0 && !rows.isPlaceholderData.value) offset.value = total ? Math.max(0, Math.floor((total - 1) / limit.value) * limit.value) : 0
  },
)

// ---------------------------------------------------------------- selection
const selected = ref(new Set<string>())
const rowKeys = computed(() => (data.value?.rows ?? []).map((r) => r.key))
const editable = computed(() => (data.value?.editable ?? props.table.editable) && rowKeys.value.every((k) => k !== null))
const rowIds = computed(() => rowKeys.value.map((k) => (k ? keyId(k) : '')))
watch([() => props.table.name, query], () => {
  selected.value = new Set()
  editing.value = null
  active.value = null
})
watch(
  () => props.readOnly,
  (ro) => {
    if (!ro) return
    selected.value = new Set()
    editing.value = null
  },
)

function toggle(id: string) {
  const next = new Set(selected.value)
  if (!next.delete(id)) next.add(id)
  selected.value = next
}
/** Shift+click ticks every row between the two. */
function toggleRange(from: number, to: number) {
  selected.value = new Set([...selected.value, ...rowIds.value.slice(from, to + 1).filter(Boolean)])
}
function toggleAll(checked: boolean) {
  selected.value = checked ? new Set(rowIds.value.filter(Boolean)) : new Set()
}

const readOnlyReason = computed(() => {
  if (!props.source.write) return '' // bitploy's own database: the page already says it is read-only
  if (props.table.type === 'view') return 'This is a view, so its rows are read-only.'
  if (editable.value) return ''
  return 'This table has no primary key or rowid that identifies a row, so its rows are read-only here. Use the SQL console to change them.'
})

// ---------------------------------------------------------------- viewing a value
const viewing = ref<{ value: DbValue; column: string; full?: () => Promise<DbValue> } | null>(null)
/** Show a value in full. A text the grid shows cut can be fetched whole (to copy it). */
function openView(ri: number, ci: number) {
  const row = data.value?.rows[ri]
  const value = row?.values[ci] ?? null
  const column = data.value?.columns[ci] ?? ''
  const cell = props.source.cell
  const key = row?.key
  viewing.value = { value, column, full: isLongText(value) && cell && key ? () => cell(props.table.name, key, column) : undefined }
}
const viewOpen = computed({
  get: () => viewing.value !== null,
  set: (v) => {
    if (!v) viewing.value = null
  },
})

// ---------------------------------------------------------------- insert
function refreshAll() {
  void qc.invalidateQueries({ queryKey: props.source.rowsKey })
  void qc.invalidateQueries({ queryKey: props.source.schemaKey })
}

/** What changes data. Nothing here calls it on a read-only database; this is the guard. */
function writer() {
  const w = props.source.write
  if (!w) throw new Error('This database is read-only.')
  return w
}

const valuesOf = (columns: string[], values: DbValue[]) => Object.fromEntries(columns.map((c, j) => [c, values[j] ?? null]))

const formOpen = ref(false)
function openInsert() {
  insert.reset()
  formOpen.value = true
}
const insert = useMutation({
  mutationFn: (values: Record<string, DbValue>) => writer().insert(props.table.name, values),
  onSuccess: () => {
    toastOk('Row added')
    formOpen.value = false
    refreshAll()
  },
  // The message shows in the form, so the person can fix the value.
})

// ---------------------------------------------------------------- edit in place
// A one-time hint per browser session (sessionStorage; try/catch: it may be blocked).
const HINT_KEY = 'bitploy:db-edit-hint'
function hintSeen(): boolean {
  try {
    return sessionStorage.getItem(HINT_KEY) === '1'
  } catch {
    return false
  }
}
const hintDismissed = ref(hintSeen())
// A double-click is a mouse thing: on a touch screen rows are ticked and then edited.
const touch = useMediaQuery('(pointer: coarse)')
function dismissHint() {
  hintDismissed.value = true
  try {
    sessionStorage.setItem(HINT_KEY, '1')
  } catch {
    // not remembered
  }
}

// Double-click a value to change it right there. Each save sends the row's key
// and the row as it was loaded (`match`), so a change made meanwhile is noticed.
const canWrite = computed(() => !!props.source.write && !props.readOnly && editable.value)
const editing = ref<{ row: number; col: number } | null>(null)
/** The cell whose new value is on its way: it shows that value, dimmed, until the rows are loaded again. */
const pending = ref<{ row: number; col: number; value: DbValue } | null>(null)
/** Tab moved on while a save was still running: that cell opens when the save is done. */
let queued: { row: number; col: number } | null = null

const columnAt = (ci: number) => props.table.columns.find((c) => c.name === data.value?.columns[ci])

// BLOBs cannot be typed here; generated and hidden columns cannot be written.
function cellEditable(ri: number, ci: number): boolean {
  if (!canWrite.value) return false
  const row = data.value?.rows[ri]
  const col = columnAt(ci)
  if (!row?.key || !col || col.hidden || col.generated) return false
  const v = row.values[ci] ?? null
  // A cut text can be edited once its whole value has been fetched; a cut BLOB or a BLOB never.
  if (isLongText(v)) return !!props.source.cell
  return !isBlob(v) && !isTruncated(v)
}

/** The whole text of the cell being edited, when the grid only shows its beginning. */
const fullText = ref<string | null>(null)
/** A cut text is being fetched: the cell shows it as busy. */
const fetchingCell = ref<{ row: number; col: number } | null>(null)
watch(editing, (e) => {
  if (!e) fullText.value = null
})

async function editCell(ri: number, ci: number) {
  const d = data.value
  const row = d?.rows[ri]
  if (!d || !row || pending.value || fetchingCell.value) return
  const v = row.values[ci] ?? null
  if (!cellEditable(ri, ci)) {
    openView(ri, ci)
    return
  }
  if (!isLongText(v)) {
    editing.value = { row: ri, col: ci }
    return
  }
  // A cut text: fetch the whole of it, then edit that. The grid keeps showing the beginning.
  const col = columnAt(ci)
  if (!row.key || !col || !props.source.cell) return
  const asked = keyId(row.key)
  fetchingCell.value = { row: ri, col: ci }
  try {
    const full = await props.source.cell(props.table.name, row.key, col.name)
    const still = data.value?.rows[ri]?.key
    if (!still || keyId(still) !== asked) return // the page moved on meanwhile
    if (typeof full === 'string') {
      fullText.value = full
      editing.value = { row: ri, col: ci }
    } else {
      toast.info('This text is too long to edit here', { description: 'It opens for reading instead. Use the SQL console to change it.' })
      viewing.value = { value: full, column: col.name }
    }
  } catch (e) {
    toastError(e)
  } finally {
    fetchingCell.value = null
  }
}

const flash = ref<{ row: number; col: number } | null>(null)

const inline = useMutation({
  mutationFn: (v: { key: DbKey; values: Record<string, DbValue>; match: Record<string, DbValue> }) =>
    writer().update(props.table.name, v.key, v.values, v.match),
  onSuccess: async () => {
    await qc.invalidateQueries({ queryKey: props.source.rowsKey })
    // A brief tint on the cell says it is saved; no toast.
    const p = pending.value
    if (p) {
      flash.value = { row: p.row, col: p.col }
      setTimeout(() => (flash.value = null), 1200)
    }
    dismissHint()
  },
  onError: (e) => {
    if (e instanceof ApiError && e.code === 'row_changed') toastError(new Error('This row changed since it was loaded, so your edit was not saved. Its latest values are shown now.'))
    else toastError(e)
    refreshAll()
  },
  onSettled: () => {
    pending.value = null
    if (queued) {
      editing.value = queued
      queued = null
    }
  },
})

/** The cell that was edited last: Tab goes on from there. */
let edited: CellAt | null = null
function endEdit() {
  edited = editing.value
  editing.value = null
}
function saveCell(value: DbValue) {
  if (!editing.value) return
  const { row: ri, col: ci } = editing.value
  const d = data.value
  const row = d?.rows[ri]
  const col = columnAt(ci)
  endEdit()
  if (!d || !row?.key || !col) return
  pending.value = { row: ri, col: ci, value }
  inline.mutate({ key: row.key, values: { [col.name]: value }, match: matchValues(props.table.columns, valuesOf(d.columns, row.values)) })
}

/** Tab (or Shift+Tab): on to the next cell that can be edited. */
function moveEdit(back: boolean) {
  if (!edited) return
  const { row: ri, col: ci } = edited
  const n = data.value?.columns.length ?? 0
  const total = (data.value?.rows.length ?? 0) * n
  const step = back ? -1 : 1
  for (let pos = ri * n + ci + step; pos >= 0 && pos < total; pos += step) {
    const next = { row: Math.floor(pos / n), col: pos % n }
    // A cut text needs its whole value first (a double-click fetches it), so Tab skips it.
    if (view.value.hidden.includes(data.value?.columns[next.col] ?? '')) continue
    if (!cellEditable(next.row, next.col) || isLongText(data.value?.rows[next.row]?.values[next.col] ?? null)) continue
    if (pending.value) queued = next
    else editing.value = next
    return
  }
}

const gridRows = computed(() =>
  (data.value?.rows ?? []).map((r, ri) => (pending.value?.row === ri ? r.values.map((v, ci) => (ci === pending.value?.col ? pending.value.value : v)) : r.values)),
)

// ---------------------------------------------------------------- edit many, delete many
const editValue = computed<DbValue>(() => (editing.value ? (fullText.value ?? data.value?.rows[editing.value.row]?.values[editing.value.col] ?? null) : null))

const chosenRows = () => (data.value?.rows ?? []).filter((r) => r.key && selected.value.has(keyId(r.key)))
const matchOf = (values: DbValue[]) => matchValues(props.table.columns, valuesOf(data.value?.columns ?? [], values))

const bulkOpen = ref(false)
function openBulk() {
  bulk.reset()
  bulkOpen.value = true
}
const bulk = useMutation({
  mutationFn: (v: { column: string; value: DbValue }) => {
    const chosen = chosenRows()
    return writer().updateMany(
      props.table.name,
      chosen.map((r) => r.key as DbKey),
      { [v.column]: v.value },
      chosen.map((r) => matchOf(r.values)),
    )
  },
  onSuccess: (res) => {
    toastOk(res.updated === 1 ? 'Updated 1 row' : `Updated ${res.updated} rows`)
    bulkOpen.value = false
    selected.value = new Set()
    refreshAll()
  },
  onError: (e) => {
    if (!(e instanceof ApiError && e.code === 'row_changed')) return // shown in the dialog
    bulkOpen.value = false
    toastError(new Error('A selected row changed since it was loaded, so nothing was saved. The list has been reloaded: check it and try again.'))
    selected.value = new Set()
    refreshAll()
  },
})

const confirmDelete = ref(false)
/** "Delete row id 13 from users?" for one row, "Delete 5 rows from users?" for several. */
const deleteTitle = computed(() => {
  const name = props.table.name
  const chosen = chosenRows()
  if (chosen.length !== 1) return `Delete ${selected.value.size} rows from ${name}?`
  const row = chosen[0]!
  const pks = props.table.columns.filter((c) => c.pk > 0)
  const cols = data.value?.columns ?? []
  const parts = pks.length && pks.every((c) => cols.includes(c.name))
    ? pks.map((c) => `${c.name} ${cellView(row.values[cols.indexOf(c.name)] ?? null).text}`)
    : Object.entries(row.key ?? {}).map(([k, v]) => `${k} ${cellView(v).text}`)
  const label = parts.join(', ').slice(0, 60)
  return label ? `Delete row ${label} from ${name}?` : `Delete 1 row from ${name}?`
})
const remove = useMutation({
  mutationFn: () => {
    const chosen = chosenRows()
    return writer().remove(
      props.table.name,
      chosen.map((r) => r.key as DbKey),
      chosen.map((r) => matchOf(r.values)),
    )
  },
  onSuccess: (res) => {
    toastOk(res.deleted === 1 ? 'Row deleted' : `${res.deleted} rows deleted`)
    confirmDelete.value = false
    selected.value = new Set()
    refreshAll()
  },
  onError: (e) => {
    confirmDelete.value = false
    if (e instanceof ApiError && e.code === 'row_changed') {
      toastError(new Error('A selected row changed since it was loaded, so nothing was deleted. The list has been reloaded: check it and try again.'))
      selected.value = new Set()
      refreshAll()
      return
    }
    toastError(e)
  },
})
</script>

<template>
  <div class="flex min-h-0 min-w-0 flex-1 flex-col">
    <div class="flex flex-wrap items-center gap-x-4 gap-y-2 border-b px-3 py-2">
      <slot name="title" />
      <div class="flex min-w-0 flex-1 basis-80 items-center justify-end gap-1">
        <form class="relative mr-1 min-w-0 flex-1 lg:max-w-72" role="search" @submit.prevent="applySearch">
          <Search class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            ref="searchInput"
            v-model="searchText"
            type="search"
            maxlength="200"
            class="h-8 pr-8 pl-8 text-[13px] [&::-webkit-search-cancel-button]:hidden"
            placeholder="Search rows"
            aria-label="Search all columns"
            title="Text columns: contains. Numbers: starts with. BLOBs are not searched."
            autocomplete="off"
            spellcheck="false"
            @keydown.esc.stop="searchText && clearSearch()"
          />
          <button
            v-if="searchText"
            type="button"
            class="absolute top-1/2 right-1.5 inline-flex size-5 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            aria-label="Clear search"
            @click="clearSearch"
          >
            <X class="size-3.5" />
          </button>
        </form>
        <Button variant="ghost" size="icon-sm" class="relative" :class="applied.length ? 'text-primary-text' : 'text-muted-foreground'" aria-label="Add a filter" title="Add a filter" @click="addFilter()"><ListFilter /></Button>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="ghost" size="icon-sm" :class="view.hidden.length ? 'text-primary-text' : 'text-muted-foreground'" aria-label="Columns and dates" title="Columns and dates"><SlidersHorizontal /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" class="w-60">
            <DropdownMenuCheckboxItem v-model="readableDates" class="min-h-8.5 pl-2.5" @select.prevent>Show Unix times as dates</DropdownMenuCheckboxItem>
            <DropdownMenuSeparator />
            <DropdownMenuLabel>Columns</DropdownMenuLabel>
            <DropdownMenuCheckboxItem v-for="c in columnNames" :key="c" :model-value="!view.hidden.includes(c)" :disabled="!view.hidden.includes(c) && exportColumns.length < 2" class="min-h-8 pl-2.5 text-[13px]" @select.prevent="toggleColumn(c)">
              <span class="truncate">{{ c }}</span>
            </DropdownMenuCheckboxItem>
            <template v-if="view.hidden.length">
              <DropdownMenuSeparator />
              <DropdownMenuItem @select="showAll">Show all columns</DropdownMenuItem>
            </template>
          </DropdownMenuContent>
        </DropdownMenu>
        <ExportMenu :name="table.name" :columns="exportColumns.map((c) => c.name)" :rows="exportRows" />
        <Button variant="ghost" size="icon-sm" :class="panelOpen ? 'bg-foreground/6 text-foreground' : 'text-muted-foreground'" :aria-pressed="panelOpen" aria-label="Row panel" title="Row panel: every value of the chosen row" :disabled="!docked && !active" @click="panelOpen = !panelOpen"><PanelRight /></Button>
        <Button v-if="canWrite" size="sm" class="ml-1.5" @click="openInsert"><Plus /> New row</Button>
      </div>
    </div>

    <FilterBar
      v-if="drafts.length"
      ref="filterBar"
      :drafts="drafts"
      :columns="filterColumns"
      @change="(now) => (now ? applyFilters() : applyFiltersSoon())"
      @add="addFilter()"
      @remove="removeFilter"
      @clear="clearFilters"
    />
    <p v-if="readOnlyReason && data" class="flex items-start gap-1.5 border-b px-4 py-2 text-xs text-muted-foreground"><Info class="mt-px size-3.5 shrink-0" /> {{ readOnlyReason }}</p>
    <InlineError v-if="rows.isError.value && data" class="rounded-none!" :error="rows.error.value" @retry="rows.refetch()" />

    <div ref="body" class="relative flex min-h-0 flex-1" @keydown.esc="panelOpen = false">
      <div class="min-w-0 flex-1">
        <div v-if="rows.isError.value && !data" class="p-4"><DbError :error="rows.error.value" @retry="rows.refetch()" /></div>
        <div v-else-if="!data" class="grid gap-3 p-4" aria-hidden="true"><Skeleton v-for="n in 8" :key="n" class="h-6" :style="{ opacity: 1 - n * 0.11 }" /></div>
        <EmptyState
          v-else-if="!data.rows.length"
          class="h-full bg-transparent! shadow-none!"
          :title="search ? `No rows match “${search}”` : applied.length ? 'No rows match these filters.' : 'This table is empty.'"
          :description="narrowed ? undefined : canWrite ? 'Add the first row with New row.' : undefined"
        >
          <Button v-if="search" variant="outline" size="sm" @click="clearSearch">Clear search</Button>
          <Button v-if="applied.length" variant="outline" size="sm" @click="clearFilters">Clear filters</Button>
        </EmptyState>
        <DataGrid
          v-else
          v-model:active="active"
          :columns="data.columns"
          :rows="gridRows"
          :meta="table.columns"
          :refs="refs"
          :hidden="view.hidden"
          :widths="view.widths"
          :first-number="data.offset + 1"
          :row-ids="rowIds"
          :selectable="canWrite"
          :selected="selected"
          :cell-editable="cellEditable"
          :editing="editing"
          :edit-value="editValue"
          :saving-cell="pending ?? fetchingCell"
          :flash-cell="flash"
          sortable
          :order-by="orderBy"
          :desc="desc"
          :dim="loading"
          @sort="sortBy"
          @toggle="toggle"
          @toggle-range="toggleRange"
          @toggle-all="toggleAll"
          @edit="editCell"
          @view="openView"
          @open="panelOpen = true"
          @follow="follow"
          @filter="filterCell"
          @filter-column="addFilter"
          @hide="toggleColumn"
          @resize="setWidth"
          @save-cell="saveCell"
          @cancel-edit="endEdit"
          @next-cell="moveEdit"
        />
      </div>
      <RowPanel
        v-if="panelOpen && data?.rows.length && (docked || activeRow)"
        :docked="docked"
        :number="active && activeRow ? data.offset + active.row + 1 : null"
        :columns="data.columns"
        :values="activeRow?.values ?? []"
        :meta="table.columns"
        :refs="refs"
        :has-prev="!!active && active.row > 0"
        :has-next="!!active && active.row < data.rows.length - 1"
        @close="panelOpen = false"
        @step="step"
        @view="(ci) => active && openView(active.row, ci)"
        @follow="(ci) => active && follow(active.row, ci)"
      />
    </div>

    <footer v-if="data" class="flex min-h-11 flex-wrap items-center gap-x-4 gap-y-1 border-t px-3 py-1.5 text-xs text-muted-foreground tabular-nums">
      <div v-if="selected.size && canWrite" class="flex items-center gap-1.5">
        <span class="mr-1.5 font-medium text-foreground">{{ formatCount(selected.size) }} selected</span>
        <Button variant="outline" size="xs" @click="openBulk"><Pencil /> Edit</Button>
        <Button variant="destructive" size="xs" :disabled="remove.isPending.value" @click="confirmDelete = true"><Trash2 /> Delete</Button>
        <Button variant="ghost" size="icon-xs" aria-label="Clear selection" title="Clear selection" @click="selected = new Set()"><X /></Button>
      </div>
      <template v-else>
        <span v-if="data.total !== null">{{ rowsLabel(data.total, narrowed) }}</span>
        <span v-else>Count not available</span>
        <span v-if="canWrite && !hintDismissed && data.rows.length" class="inline-flex items-center gap-1 max-sm:hidden">
          {{ touch ? 'Tick rows, then Edit' : 'Double-click a cell to edit it' }}
          <button type="button" class="inline-flex size-4 items-center justify-center rounded-md hover:bg-muted hover:text-foreground" aria-label="Dismiss" @click="dismissHint"><X class="size-3" /></button>
        </span>
      </template>
      <Loader2 v-if="loading" class="size-3.5 animate-spin" aria-label="Loading" />
      <div class="ml-auto flex items-center gap-1">
        <Select :model-value="String(limit)" @update:model-value="setLimit">
          <SelectTrigger class="h-7! gap-1 border-transparent bg-transparent px-2 text-xs tabular-nums hover:bg-muted dark:bg-transparent dark:hover:bg-muted" size="sm" aria-label="Rows per page"><SelectValue /></SelectTrigger>
          <SelectContent align="end">
            <SelectItem v-for="n in PAGE_SIZES" :key="n" :value="String(n)" class="text-[13px]">{{ n }} per page</SelectItem>
          </SelectContent>
        </Select>
        <template v-if="hasPrev || hasNext">
          <span class="mx-1.5">{{ formatCount(first) }}-{{ formatCount(last) }}</span>
          <Button variant="ghost" size="icon-xs" :disabled="!hasPrev || loading" aria-label="Previous page" title="Previous page" @click="offset = Math.max(0, offset - limit)"><ChevronLeft /></Button>
          <Button variant="ghost" size="icon-xs" :disabled="!hasNext || loading" aria-label="Next page" title="Next page" @click="offset += limit"><ChevronRight /></Button>
        </template>
      </div>
    </footer>

    <RowDialog v-model:open="formOpen" :table="table" :saving="insert.isPending.value" :error="insert.error.value" @submit="(v) => insert.mutate(v)" />
    <BulkEditDialog v-model:open="bulkOpen" :table="table" :count="selected.size" :saving="bulk.isPending.value" :error="bulk.error.value" @submit="(column, value) => bulk.mutate({ column, value })" />
    <ValueDialog v-if="viewing" v-model:open="viewOpen" :value="viewing.value" :column="viewing.column" :full="viewing.full" />
    <ConfirmDialog
      v-model:open="confirmDelete"
      :title="deleteTitle"
      :description="`${selected.size === 1 ? 'This row is' : 'These rows are'} deleted from ${table.name}. This cannot be undone.`"
      confirm-label="Delete"
      :loading="remove.isPending.value"
      @confirm="remove.mutate()"
    />
  </div>
</template>
