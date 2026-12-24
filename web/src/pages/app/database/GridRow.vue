<script setup lang="ts">
import { computed } from 'vue'
import { ArrowUpRight, Lock, Maximize2 } from 'lucide-vue-next'
import { Checkbox } from '@/components/ui/checkbox'
import { gridTime, unixTime } from '@/lib/dbGrid'
import { cellView } from '@/lib/dbvalue'
import type { DbColumn, DbValue } from '@/lib/types'
import CellEditor from './CellEditor.vue'
import type { GridColumn } from './grid'

// One row of the grid. It is a component of its own so that moving through a page of
// 1000 rows redraws the two rows that change, not all of them: it gets only plain
// values, and the grid listens for clicks on the table (data-r, data-c, data-act).
const props = defineProps<{
  row: number
  number: number
  values: DbValue[]
  columns: GridColumn[]
  dates: boolean
  selectable: boolean
  /** This row can be ticked (it has a key). */
  hasKey: boolean
  checked: boolean
  /** The column of the chosen cell, when it is in this row; -1: the row itself is chosen; null: another row is. */
  active: number | null
  saving: number | null
  flash: number | null
  editing: number | null
  editColumn: DbColumn | null
  editValue: DbValue
}>()
const emit = defineEmits<{ toggle: [row: number]; save: [value: DbValue]; cancel: []; next: [back: boolean] }>()

const cells = computed(() =>
  props.columns.map((c) => {
    const value = props.values[c.index] ?? null
    const time = props.dates && c.time ? unixTime(value) : null
    const view = cellView(value)
    return {
      ...c,
      kind: c.redacted ? 'redacted' : value === '' ? 'empty' : view.kind,
      text: time ? gridTime(time) : view.text,
      title: time ? `${view.text} · ${time.toISOString()}` : undefined,
      expandable: view.expandable,
      follow: c.ref !== null && value !== null && !c.redacted,
    }
  }),
)
</script>

<template>
  <tr class="group/row [--row:var(--card)] hover:[--row:color-mix(in_oklab,var(--muted)_45%,var(--card))]" :class="(checked || active !== null) && '[--row:color-mix(in_oklab,var(--brand)_9%,var(--card))]!'">
    <td class="sticky left-0 z-10 h-9 border-b border-border/60 bg-(--row) px-3 py-0" :data-r="row">
      <div class="flex items-center gap-2.5">
        <Checkbox v-if="selectable" :aria-label="`Select row ${number}`" :model-value="checked" :disabled="!hasKey" @update:model-value="emit('toggle', row)" />
        <button type="button" tabindex="-1" data-act="open" class="min-w-5 flex-1 rounded text-right text-[11px] text-muted-foreground/70 tabular-nums hover:text-foreground" :aria-label="`Open row ${number}`" title="Open row">{{ number }}</button>
      </div>
    </td>
    <td
      v-for="c in cells"
      :id="active === c.index ? 'db-active-cell' : undefined"
      :key="c.index"
      :data-r="row"
      :data-c="c.index"
      class="group/cell h-9 border-b border-border/60 bg-(--row) px-3 py-0 font-mono text-[12.5px]"
      :class="[
        c.numeric && 'text-right tabular-nums',
        active === c.index && 'shadow-[inset_0_0_0_1.5px_var(--ring)]',
        editing === c.index && 'relative',
        saving === c.index && 'opacity-50',
        flash === c.index && 'bg-success/20!',
      ]"
      :title="c.title"
    >
      <CellEditor v-if="editing === c.index && editColumn" :column="editColumn" :value="editValue" @save="(v) => emit('save', v)" @cancel="emit('cancel')" @next="(back) => emit('next', back)" />
      <!-- Still there under the editor, so the column keeps its width. -->
      <div class="flex items-center gap-1" :class="[editing === c.index && 'invisible', c.numeric && 'justify-end', !c.width && 'max-w-[22rem]']" :style="c.width ? { width: `${c.width}px` } : undefined">
        <span v-if="c.kind === 'redacted'" class="inline-flex items-center gap-1.5 font-sans text-xs text-muted-foreground/70" title="The server does not show this value"><Lock class="size-3" /> hidden</span>
        <span v-else-if="c.kind === 'null'" class="font-sans text-[11px] tracking-wide text-muted-foreground/55">NULL</span>
        <span v-else-if="c.kind === 'empty'" class="font-sans text-xs text-muted-foreground/55 italic">empty</span>
        <span v-else class="min-w-0 truncate" :class="c.kind === 'blob' && 'text-muted-foreground'">{{ c.text }}</span>
        <button v-if="c.follow" type="button" tabindex="-1" data-act="follow" class="cell-act" :aria-label="`Open this row in ${c.ref!.table}`" :title="`Open in ${c.ref!.table}`"><ArrowUpRight class="size-3.5" /></button>
        <button v-if="c.expandable && c.kind !== 'redacted'" type="button" tabindex="-1" data-act="view" class="cell-act" aria-label="See the whole value" title="See the whole value"><Maximize2 class="size-3" /></button>
      </div>
    </td>
    <!-- Takes what is left, so few columns stay next to each other on a wide screen. -->
    <td class="border-b border-border/60 bg-(--row) p-0" />
  </tr>
</template>

<style scoped>
@reference "@/style.css";
.cell-act {
  @apply inline-flex size-5 shrink-0 items-center justify-center rounded-md text-muted-foreground opacity-0 group-hover/cell:opacity-100 hover:bg-foreground/8 hover:text-foreground pointer-coarse:opacity-100;
}
</style>
