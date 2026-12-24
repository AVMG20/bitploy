import { computed, ref, watch } from 'vue'

// How this browser likes to look at databases: dates or raw numbers, the row
// panel, and per table the hidden columns and the widths someone dragged.
const DATES_KEY = 'bitploy.db.dates'
const PANEL_KEY = 'bitploy.db.panel'
const TABLES_KEY = 'bitploy.db.tables'
/** Tables remembered at most; the ones changed longest ago go first. */
const MAX_TABLES = 100

interface TableView {
  hidden: string[]
  widths: Record<string, number>
}

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}
function save(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // storage blocked: it lasts until the page is reloaded
  }
}

/** Show Unix times as dates. */
export const readableDates = ref(read(DATES_KEY) !== 'off')
watch(readableDates, (on) => save(DATES_KEY, on ? 'on' : 'off'))

/** The panel with every value of the chosen row. */
export const rowPanelOpen = ref(read(PANEL_KEY) === 'open')
watch(rowPanelOpen, (on) => save(PANEL_KEY, on ? 'open' : 'closed'))

function readTables(): [string, TableView][] {
  try {
    const v: unknown = JSON.parse(read(TABLES_KEY) ?? '[]')
    if (!Array.isArray(v)) return []
    return (v as unknown[]).flatMap((e): [string, TableView][] => {
      if (!Array.isArray(e) || typeof e[0] !== 'string' || typeof e[1] !== 'object' || e[1] === null) return []
      const t = e[1] as Partial<TableView>
      const hidden = Array.isArray(t.hidden) ? t.hidden.filter((c) => typeof c === 'string') : []
      const widths = Object.fromEntries(Object.entries(t.widths ?? {}).filter(([, w]) => typeof w === 'number' && w > 0))
      return [[e[0], { hidden, widths }]]
    })
  } catch {
    return []
  }
}
const tables = ref(new Map(readTables()))

/** The hidden columns and widths of one table. `key` names the database and the table. */
export function useTableView(key: () => string) {
  const view = computed<TableView>(() => tables.value.get(key()) ?? { hidden: [], widths: {} })
  function set(patch: Partial<TableView>) {
    const next = { ...view.value, ...patch }
    const map = new Map(tables.value)
    map.delete(key())
    if (next.hidden.length || Object.keys(next.widths).length) map.set(key(), next)
    tables.value = new Map([...map].slice(-MAX_TABLES))
    save(TABLES_KEY, JSON.stringify([...tables.value]))
  }
  function toggleColumn(name: string) {
    const { hidden } = view.value
    set({ hidden: hidden.includes(name) ? hidden.filter((c) => c !== name) : [...hidden, name] })
  }
  function setWidth(name: string, width: number | null) {
    const widths = { ...view.value.widths }
    if (width === null) delete widths[name]
    else widths[name] = Math.round(width)
    set({ widths })
  }
  return { view, toggleColumn, setWidth, showAll: () => set({ hidden: [] }) }
}
