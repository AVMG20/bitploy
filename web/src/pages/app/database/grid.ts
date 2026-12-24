import { isTimeColumn } from '@/lib/dbGrid'
import { kindOf } from '@/lib/dbvalue'
import type { ForeignKeyRef } from '@/lib/sqlSchema'
import type { DbColumn, DbValue } from '@/lib/types'

/** A column as the grid shows it. `index` is its place in the rows, also when columns before it are hidden. */
export interface GridColumn {
  index: number
  name: string
  type: string
  pk: boolean
  redacted: boolean
  /** Its numbers can be shown as dates. */
  time: boolean
  /** Only numbers: they line up on the right. */
  numeric: boolean
  /** The row in another table that its values point to. */
  ref: ForeignKeyRef | null
  width: number | null
}

/** The place of a cell; `col` is -1 for a whole row. */
export interface CellAt {
  row: number
  col: number
}

export interface ColumnOptions {
  meta?: DbColumn[]
  refs?: Record<string, ForeignKeyRef>
  hidden?: string[]
  widths?: Record<string, number>
}

export function gridColumns(names: string[], rows: DbValue[][], { meta, refs, hidden, widths }: ColumnOptions): GridColumn[] {
  const byName = new Map(meta?.map((c) => [c.name, c]))
  const sample = rows.slice(0, 50)
  return names
    .map((name, index): GridColumn => {
      const col = byName.get(name)
      const time = isTimeColumn(name)
      const ref = refs?.[name] ?? null
      const kinds = new Set(sample.map((r) => kindOf(r[index] ?? null)))
      kinds.delete('null')
      const numeric = kinds.size > 0 && [...kinds].every((k) => k === 'int' || k === 'real') && !time && !ref && !col?.pk
      return { index, name, type: col?.type ?? '', pk: (col?.pk ?? 0) > 0, redacted: col?.redacted ?? false, time, numeric, ref, width: widths?.[name] ?? null }
    })
    .filter((c) => !hidden?.includes(c.name))
}
