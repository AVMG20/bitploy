// What the database viewer's grid does with rows besides showing them: reading
// Unix times, saving rows as CSV or JSON, and keeping filters in the address.
// Pure on purpose, so Node can run its test: tests/dbGrid.test.ts.

import { copyableText, isBigInt, isBlob, isLongText, isRealWrapper, isTruncated } from './dbvalue.ts'
import type { DbFilter, DbFilterOp, DbValue } from './types'

// ---------------------------------------------------------------- times

/** Does a column of this name hold moments? Only those columns show a number as a date. */
export function isTimeColumn(name: string): boolean {
  return /(^|_)(at|ts|time|timestamp|date|until|since|expires|expiry|created|updated|deleted|hour|day)$/i.test(name) || /[a-z](At|Date|Time|Timestamp)$/.test(name) || /_not_(after|before)$/i.test(name)
}

const FROM = Date.UTC(2000, 0, 1)
const TO = Date.UTC(2100, 0, 1)

/** A Unix time in seconds or milliseconds, if the number can be one (2000 to 2100). */
export function unixTime(v: DbValue): Date | null {
  if (typeof v !== 'number') return null
  if (v * 1000 >= FROM && v * 1000 < TO) return new Date(v * 1000)
  if (v >= FROM && v < TO) return new Date(v)
  return null
}

/** "2026-12-24 14:20:05" in the person's own time zone: every date is as wide as the next one. */
export function gridTime(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

/** A JSON object or array in a text, laid out over lines. Null for any other text. */
export function prettyJson(text: string): string | null {
  const t = text.trim()
  if (!/^[[{]/.test(t)) return null
  try {
    const parsed: unknown = JSON.parse(t)
    // Numbers beyond 2^53 would come out changed: leave such a text as it is.
    if (/\d{16,}/.test(t)) return null
    return JSON.stringify(parsed, null, 2)
  } catch {
    return null
  }
}

// ---------------------------------------------------------------- saving rows

function csvCell(v: DbValue): string {
  if (v === null) return ''
  const s = copyableText(v)
  return /[",\r\n]/.test(s) || s === '' ? `"${s.replaceAll('"', '""')}"` : s
}

/** CSV as RFC 4180 has it. NULL is an empty field, an empty text is "". */
export function toCsv(columns: string[], rows: DbValue[][]): string {
  return [columns.map(csvCell), ...rows.map((r) => columns.map((_, i) => csvCell(r[i] ?? null)))].map((r) => r.join(',') + '\r\n').join('')
}

/** One row as a JSON object. Two columns of the same name (a join) become "id" and "id_2". */
export function rowObject(columns: string[], row: DbValue[]): Record<string, unknown> {
  const out: [string, unknown][] = []
  const used = new Set<string>()
  columns.forEach((c, i) => {
    let name = c
    for (let n = 2; used.has(name); n++) name = `${c}_${n}`
    used.add(name)
    const v = row[i] ?? null
    // A big integer stays exact as text; NaN and infinity have no JSON either.
    out.push([name, v === null || typeof v !== 'object' ? v : isBigInt(v) ? v.int : isRealWrapper(v) ? v.real : isBlob(v) ? v.blob : v.text])
  })
  return Object.fromEntries(out)
}

export function toJson(columns: string[], rows: DbValue[][]): string {
  return JSON.stringify(rows.map((r) => rowObject(columns, r)), null, 2)
}

/** How many of these values the server cut: a file made of them holds only their beginning. */
export function countCut(rows: DbValue[][]): number {
  return rows.reduce((n, r) => n + r.filter(isTruncated).length, 0)
}

// ---------------------------------------------------------------- filters in the address

const OPS = new Set<DbFilterOp>(['=', '!=', '<', '<=', '>', '>=', 'like', 'not like', 'is null', 'is not null'])

export const needsNoValue = (op: DbFilterOp) => op === 'is null' || op === 'is not null'

export function filtersToQuery(filters: DbFilter[]): string | undefined {
  return filters.length ? JSON.stringify(filters.map((f) => (needsNoValue(f.op) ? [f.column, f.op] : [f.column, f.op, f.value ?? null]))) : undefined
}

/** The filters of an address; whatever is not one (a hand-edited or old link) is left out. */
export function filtersFromQuery(raw: unknown, columns: string[]): DbFilter[] {
  if (typeof raw !== 'string') return []
  let list: unknown
  try {
    list = JSON.parse(raw)
  } catch {
    return []
  }
  if (!Array.isArray(list)) return []
  const out: DbFilter[] = []
  for (const f of list as unknown[]) {
    if (!Array.isArray(f)) continue
    const [column, op, value] = f as unknown[]
    if (typeof column !== 'string' || !columns.includes(column) || !OPS.has(op as DbFilterOp)) continue
    if (needsNoValue(op as DbFilterOp)) out.push({ column, op: op as DbFilterOp })
    else if (typeof value === 'string' || typeof value === 'number') out.push({ column, op: op as DbFilterOp, value })
    else if (typeof value === 'object' && value !== null && typeof (value as { int?: unknown }).int === 'string') out.push({ column, op: op as DbFilterOp, value: { int: (value as { int: string }).int } })
  }
  return out
}

/** The filter "this column has this value" (or not). Null for a value that cannot be compared: a BLOB, or a text the server cut. */
export function filterFor(column: string, value: DbValue, not = false): DbFilter | null {
  if (value === null) return { column, op: not ? 'is not null' : 'is null' }
  if (isBlob(value) || isLongText(value) || isRealWrapper(value)) return null
  return { column, op: not ? '!=' : '=', value }
}
