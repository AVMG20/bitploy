<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowDown, ArrowUp, ArrowUpRight, Braces, Check, ChevronDown, Copy, EyeOff, Filter, FilterX, KeyRound, Maximize2, Minus, PanelRight, Pencil } from 'lucide-vue-next'
import { Checkbox } from '@/components/ui/checkbox'
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuTrigger } from '@/components/ui/context-menu'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { readableDates } from '@/composables/useDbPrefs'
import { filterFor, rowObject } from '@/lib/dbGrid'
import { cellView, copyableText } from '@/lib/dbvalue'
import { copyText } from '@/lib/notify'
import type { ForeignKeyRef } from '@/lib/sqlSchema'
import type { DbColumn, DbValue } from '@/lib/types'
import GridRow from './GridRow.vue'
import { gridColumns } from './grid'
import type { CellAt } from './grid'

// A grid of values that fills its box and scrolls inside it. Used for the rows of a
// table and for SQL results. One cell is chosen at a time: the arrow keys move it,
// Enter edits or opens it, Space opens its row, Ctrl/Cmd+C copies it.
const props = withDefaults(
  defineProps<{
    columns: string[]
    rows: DbValue[][]
    /** What the table says about its columns (type, key, secret). SQL results have none. */
    meta?: DbColumn[]
    refs?: Record<string, ForeignKeyRef>
    hidden?: string[]
    widths?: Record<string, number>
    /** The number of the first row, on a later page. */
    firstNumber?: number
    /** One id per row; with `selectable`, a checkbox in front of it. */
    rowIds?: string[]
    selectable?: boolean
    selected?: Set<string>
    /** Sort and filter by column (a table, not a SQL result). */
    sortable?: boolean
    orderBy?: string
    desc?: boolean
    /** Can this cell be edited in place? */
    cellEditable?: (row: number, col: number) => boolean
    editing?: CellAt | null
    editValue?: DbValue
    /** The cell whose new value is on its way to the server. */
    savingCell?: CellAt | null
    /** The cell that was just saved: it flashes. */
    flashCell?: CellAt | null
    dim?: boolean
  }>(),
  { firstNumber: 1 },
)
const active = defineModel<CellAt | null>('active', { default: null })
const emit = defineEmits<{
  sort: [column: string | undefined, desc: boolean]
  toggle: [id: string]
  toggleRange: [from: number, to: number]
  toggleAll: [checked: boolean]
  edit: [row: number, col: number]
  view: [row: number, col: number]
  open: [row: number]
  follow: [row: number, col: number]
  filter: [row: number, col: number, not: boolean]
  filterColumn: [column: string]
  hide: [column: string]
  resize: [column: string, width: number | null]
  saveCell: [value: DbValue]
  cancelEdit: []
  nextCell: [back: boolean]
}>()

const root = ref<HTMLElement | null>(null)
const shown = computed(() => gridColumns(props.columns, props.rows, props))
const metaOf = (index: number) => props.meta?.find((c) => c.name === props.columns[index]) ?? null
const canEdit = (at: CellAt) => at.col >= 0 && (props.cellEditable?.(at.row, at.col) ?? false)

// ---------------------------------------------------------------- the mouse
function cellOf(e: Event): CellAt | null {
  const td = (e.target as HTMLElement).closest<HTMLElement>('td[data-r]')
  return td ? { row: Number(td.dataset.r), col: td.dataset.c === undefined ? -1 : Number(td.dataset.c) } : null
}
const inEditor = (e: Event) => !!(e.target as HTMLElement).closest('input, textarea')

let shift = false
/** Where a Shift+click on another checkbox starts from. */
let anchor: number | null = null
function onPointerdown(e: PointerEvent) {
  shift = e.shiftKey
  if (inEditor(e)) return
  const at = cellOf(e)
  if (at && at.col >= 0) active.value = at
}
function onClick(e: MouseEvent) {
  const at = cellOf(e)
  const act = (e.target as HTMLElement).closest<HTMLElement>('[data-act]')?.dataset.act
  if (!at || !act) return
  if (act === 'open') {
    active.value = { row: at.row, col: active.value?.row === at.row ? active.value.col : -1 }
    emit('open', at.row)
  } else if (act === 'view') emit('view', at.row, at.col)
  else if (act === 'follow') emit('follow', at.row, at.col)
}
function onDblclick(e: MouseEvent) {
  const at = cellOf(e)
  if (at && at.col >= 0 && !inEditor(e) && !(e.target as HTMLElement).closest('button')) enter(at)
}
/** What a double-click and Enter do: edit the cell, or show all of a long value. */
function enter(at: CellAt) {
  const column = shown.value.find((c) => c.index === at.col)
  if (!column || column.redacted) return
  if (props.cellEditable?.(at.row, at.col)) emit('edit', at.row, at.col)
  else if (cellView(props.rows[at.row]?.[at.col] ?? null).expandable) emit('view', at.row, at.col)
}
function onToggle(row: number) {
  const id = props.rowIds?.[row]
  if (!id) return
  if (shift && anchor !== null && anchor !== row) emit('toggleRange', Math.min(anchor, row), Math.max(anchor, row))
  else emit('toggle', id)
  anchor = row
}

// ---------------------------------------------------------------- the keyboard
async function moveTo(row: number, place: number) {
  const r = Math.max(0, Math.min(props.rows.length - 1, row))
  const c = shown.value[Math.max(0, Math.min(shown.value.length - 1, place))]
  if (!c || !props.rows.length) return
  active.value = { row: r, col: c.index }
  await nextTick()
  root.value?.querySelector(`td[data-r="${r}"][data-c="${c.index}"]`)?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}
function onKeydown(e: KeyboardEvent) {
  if (e.target !== root.value) return
  const at = active.value
  const place = at ? shown.value.findIndex((c) => c.index === at.col) : -1
  const mod = e.metaKey || e.ctrlKey
  if (mod && e.key.toLowerCase() === 'c') {
    if (!at || place < 0 || window.getSelection()?.toString()) return
    e.preventDefault()
    copyCell(at)
    return
  }
  if (e.altKey || (mod && !e.key.startsWith('Arrow'))) return
  const row = at?.row ?? -1
  const lastRow = props.rows.length - 1
  const lastCol = shown.value.length - 1
  const jump = Math.max(1, Math.floor((root.value?.clientHeight ?? 400) / 36) - 2)
  const moves: Record<string, () => void> = {
    ArrowDown: () => void moveTo(mod ? lastRow : row + 1, Math.max(0, place)),
    ArrowUp: () => void moveTo(mod ? 0 : row - 1, Math.max(0, place)),
    ArrowRight: () => void moveTo(Math.max(0, row), mod ? lastCol : place + 1),
    ArrowLeft: () => void moveTo(Math.max(0, row), mod ? 0 : place - 1),
    Home: () => void moveTo(Math.max(0, row), 0),
    End: () => void moveTo(Math.max(0, row), lastCol),
    PageDown: () => void moveTo(row + jump, Math.max(0, place)),
    PageUp: () => void moveTo(row - jump, Math.max(0, place)),
    Enter: () => at && place >= 0 && enter(at),
    ' ': () => at && emit('open', at.row),
  }
  const go = moves[e.key]
  if (!go) return
  e.preventDefault()
  go()
}
// After an edit the keys work on the grid again, unless the person went somewhere else.
watch(
  () => props.editing,
  async (now, before) => {
    if (now) active.value = { row: now.row, col: now.col }
    if (now || !before) return
    await nextTick()
    if (document.activeElement === document.body) root.value?.focus({ preventScroll: true })
  },
)
defineExpose({ focus: () => root.value?.focus({ preventScroll: true }) })

/**
 * A closing menu puts the focus back where it was, which would close an editor that just
 * opened. So what opens a field waits for the menu to be gone.
 */
let afterMenu: (() => void) | null = null
function onMenuClosed(e: Event) {
  e.preventDefault()
  const go = afterMenu ?? (() => root.value?.focus({ preventScroll: true }))
  afterMenu = null
  // The page behind an open menu cannot take the focus until the menu has let go of it.
  setTimeout(go)
}
/** The menu of a column gives the focus back to its button, unless something opens. */
function onHeadMenuClosed(e: Event) {
  if (afterMenu) onMenuClosed(e)
}
const later = (go: () => void) => (afterMenu = go)

// ---------------------------------------------------------------- the menu of a cell
const menuAt = ref<CellAt | null>(null)
const menuColumn = computed(() => shown.value.find((c) => c.index === menuAt.value?.col) ?? null)
const menuValue = computed(() => (menuAt.value ? (props.rows[menuAt.value.row]?.[menuAt.value.col] ?? null) : null))
const menuFilter = computed(() => !!props.sortable && !!menuColumn.value && !menuColumn.value.redacted && filterFor(menuColumn.value.name, menuValue.value) !== null)
function onContextmenu(e: Event) {
  const at = cellOf(e)
  // Text someone marked, and a field being edited, keep the browser's own menu.
  if (!at || inEditor(e) || window.getSelection()?.toString()) {
    e.stopImmediatePropagation()
    return
  }
  active.value = menuAt.value = at
}
function copyCell(at: CellAt) {
  void copyText(copyableText(props.rows[at.row]?.[at.col] ?? null), 'Value copied')
}
function copyRow(row: number) {
  void copyText(JSON.stringify(rowObject(props.columns, props.rows[row] ?? []), null, 2), 'Row copied as JSON')
}

// ---------------------------------------------------------------- the header
function cycleSort(column: string) {
  // ascending, then descending, then the table's own order again
  if (props.orderBy !== column) emit('sort', column, false)
  else if (!props.desc) emit('sort', column, true)
  else emit('sort', undefined, false)
}
const headTitle = (c: (typeof shown.value)[number]) =>
  [c.name, c.type.toLowerCase(), c.pk && 'primary key', c.ref && `points to ${c.ref.table}`].filter(Boolean).join(' · ')

const dragging = ref<string | null>(null)
function startResize(e: PointerEvent, column: string) {
  const handle = e.currentTarget as HTMLElement
  const th = handle.closest('th')
  if (!th) return
  const startX = e.clientX
  // Without the cell's own padding (px-3).
  const startWidth = th.offsetWidth - 24
  handle.setPointerCapture(e.pointerId)
  dragging.value = column
  const move = (ev: PointerEvent) => emit('resize', column, Math.max(48, Math.min(1200, startWidth + ev.clientX - startX)))
  const stop = () => {
    dragging.value = null
    handle.removeEventListener('pointermove', move)
    handle.removeEventListener('lostpointercapture', stop)
  }
  handle.addEventListener('pointermove', move)
  handle.addEventListener('lostpointercapture', stop)
}
</script>

<template>
  <ContextMenu>
    <div
      ref="root"
      tabindex="0"
      role="region"
      aria-label="Rows"
      :aria-activedescendant="active && active.col >= 0 ? 'db-active-cell' : undefined"
      class="h-full scroll-pt-9 scroll-pl-20 overflow-auto outline-none focus-visible:shadow-[inset_0_0_0_1px_var(--ring)]"
      @pointerdown="onPointerdown"
      @click="onClick"
      @dblclick="onDblclick"
      @keydown="onKeydown"
    >
      <table class="w-max min-w-full border-separate border-spacing-0 text-[13px] transition-opacity" :class="dim && 'opacity-60'">
        <thead>
          <tr class="[&>th]:sticky [&>th]:top-0 [&>th]:z-20 [&>th]:h-9 [&>th]:border-b [&>th]:bg-[color-mix(in_oklab,var(--muted)_50%,var(--card))]">
            <th class="left-0 z-30! w-px px-3 text-left">
              <Checkbox
                v-if="selectable"
                aria-label="Select all rows"
                :model-value="!!rows.length && selected?.size === rows.length ? true : selected?.size ? 'indeterminate' : false"
                class="data-[state=indeterminate]:border-primary data-[state=indeterminate]:bg-primary data-[state=indeterminate]:text-primary-foreground"
                @update:model-value="(v) => emit('toggleAll', v === true)"
              >
                <template #default="{ modelValue }"><Minus v-if="modelValue === 'indeterminate'" /><Check v-else /></template>
              </Checkbox>
              <span v-else class="sr-only">Row</span>
            </th>
            <th
              v-for="c in shown"
              :key="c.index"
              class="group/head px-3 text-left text-xs font-medium whitespace-nowrap text-muted-foreground"
              :aria-sort="orderBy === c.name ? (desc ? 'descending' : 'ascending') : undefined"
            >
              <div class="flex items-center gap-1" :class="c.numeric && 'flex-row-reverse'" :style="c.width ? { width: `${c.width}px` } : undefined" :title="headTitle(c)">
                <KeyRound v-if="c.pk" class="size-3 shrink-0 text-warning-text" aria-label="Primary key" />
                <button v-if="sortable && !c.redacted" type="button" class="inline-flex min-w-0 items-center gap-1 rounded-sm py-1 transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" :class="orderBy === c.name && 'text-foreground'" @click="cycleSort(c.name)">
                  <span class="truncate">{{ c.name }}</span>
                  <component :is="desc ? ArrowDown : ArrowUp" v-if="orderBy === c.name" class="size-3 shrink-0 text-primary-text" />
                </button>
                <span v-else class="truncate">{{ c.name }}</span>
                <DropdownMenu v-if="sortable">
                  <DropdownMenuTrigger class="inline-flex size-5 shrink-0 items-center justify-center rounded opacity-0 outline-none group-hover/head:opacity-100 hover:bg-foreground/8 hover:text-foreground focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-ring aria-expanded:bg-foreground/8 aria-expanded:opacity-100 pointer-coarse:opacity-100" :class="c.numeric ? '-ml-1.5' : '-mr-1.5'" :aria-label="`Options of ${c.name}`">
                    <ChevronDown class="size-3.5" />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" class="w-52" @close-auto-focus="onHeadMenuClosed">
                    <template v-if="!c.redacted">
                      <DropdownMenuItem @select="emit('sort', c.name, false)"><ArrowUp /> Sort ascending</DropdownMenuItem>
                      <DropdownMenuItem @select="emit('sort', c.name, true)"><ArrowDown /> Sort descending</DropdownMenuItem>
                      <DropdownMenuItem @select="later(() => emit('filterColumn', c.name))"><Filter /> Filter</DropdownMenuItem>
                      <DropdownMenuSeparator />
                    </template>
                    <DropdownMenuItem @select="copyText(c.name, 'Name copied')"><Copy /> Copy name</DropdownMenuItem>
                    <DropdownMenuItem :disabled="shown.length < 2" @select="emit('hide', c.name)"><EyeOff /> Hide column</DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
              <span
                v-if="sortable"
                class="absolute inset-y-0 right-0 w-1.5 cursor-col-resize touch-none after:absolute after:inset-y-2 after:right-0 after:w-px after:bg-border after:transition-colors hover:after:inset-y-0 hover:after:w-0.5 hover:after:bg-ring"
                :class="dragging === c.name && 'after:inset-y-0 after:w-0.5 after:bg-ring'"
                title="Drag to resize, double-click to reset"
                @pointerdown.prevent="startResize($event, c.name)"
                @dblclick.stop="emit('resize', c.name, null)"
              />
            </th>
            <th class="w-full p-0" aria-hidden="true" />
          </tr>
        </thead>
        <ContextMenuTrigger as-child>
          <tbody @contextmenu.capture="onContextmenu">
            <GridRow
              v-for="(values, i) in rows"
              :key="rowIds?.[i] || i"
              :row="i"
              :number="firstNumber + i"
              :values="values"
              :columns="shown"
              :dates="readableDates"
              :selectable="!!selectable"
              :has-key="!!rowIds?.[i]"
              :checked="!!rowIds && !!selected?.has(rowIds[i]!)"
              :active="active?.row === i ? active.col : null"
              :saving="savingCell?.row === i ? savingCell.col : null"
              :flash="flashCell?.row === i ? flashCell.col : null"
              :editing="editing?.row === i ? editing.col : null"
              :edit-column="editing?.row === i ? metaOf(editing.col) : null"
              :edit-value="editing?.row === i ? (editValue ?? null) : null"
              @toggle="onToggle"
              @save="(v) => emit('saveCell', v)"
              @cancel="emit('cancelEdit')"
              @next="(back) => emit('nextCell', back)"
            />
          </tbody>
        </ContextMenuTrigger>
      </table>
    </div>
    <ContextMenuContent v-if="menuAt" class="w-60" @close-auto-focus="onMenuClosed">
      <template v-if="menuColumn && !menuColumn.redacted">
        <ContextMenuItem v-if="canEdit(menuAt)" @select="later(() => menuAt && emit('edit', menuAt.row, menuAt.col))"><Pencil /> Edit value</ContextMenuItem>
        <ContextMenuItem @select="copyCell(menuAt)"><Copy /> Copy value</ContextMenuItem>
        <ContextMenuItem v-if="cellView(menuValue).expandable" @select="emit('view', menuAt.row, menuAt.col)"><Maximize2 /> See the whole value</ContextMenuItem>
        <ContextMenuItem v-if="menuColumn.ref && menuValue !== null" @select="emit('follow', menuAt.row, menuAt.col)"><ArrowUpRight /> Open in {{ menuColumn.ref.table }}</ContextMenuItem>
        <template v-if="menuFilter">
          <ContextMenuSeparator />
          <ContextMenuItem @select="emit('filter', menuAt.row, menuAt.col, false)"><Filter /> Only rows with this value</ContextMenuItem>
          <ContextMenuItem @select="emit('filter', menuAt.row, menuAt.col, true)"><FilterX /> Leave out this value</ContextMenuItem>
        </template>
        <ContextMenuSeparator />
      </template>
      <ContextMenuItem @select="emit('open', menuAt.row)"><PanelRight /> Open row</ContextMenuItem>
      <ContextMenuItem @select="copyRow(menuAt.row)"><Braces /> Copy row as JSON</ContextMenuItem>
    </ContextMenuContent>
  </ContextMenu>
</template>
