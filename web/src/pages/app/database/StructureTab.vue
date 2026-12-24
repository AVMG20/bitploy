<script setup lang="ts">
import { computed } from 'vue'
import { ArrowUpRight, KeyRound, Lock } from 'lucide-vue-next'
import CodeBlock from '@/components/CodeBlock.vue'
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { foreignKeys } from '@/lib/sqlSchema'
import type { DbTable } from '@/lib/types'

const props = defineProps<{ table: DbTable; /** Every table of the database, to find what points here. */ tables: DbTable[] }>()
const emit = defineEmits<{ open: [table: string] }>()

// The schema does not list foreign keys; they are read out of the CREATE statement.
const references = computed(() => foreignKeys(props.table.sql))

/** The columns of other tables that point to this one. */
const usedBy = computed(() =>
  props.tables.flatMap((t) =>
    Object.entries(foreignKeys(t.sql))
      .filter(([, ref]) => ref.table.toLowerCase() === props.table.name.toLowerCase())
      .map(([column]) => ({ table: t.name, column })),
  ),
)
const known = computed(() => new Set(props.tables.map((t) => t.name)))

const indexSql = computed(() =>
  props.table.indexes
    .map((i) => i.sql)
    .filter((s): s is string => !!s)
    .map((s) => (s.trim().endsWith(';') ? s.trim() : s.trim() + ';'))
    .join('\n'),
)
</script>

<template>
  <div class="min-h-0 flex-1 overflow-y-auto">
    <div class="flex flex-wrap items-center gap-3 border-b px-3 py-2"><slot name="title" /></div>
    <section class="border-b pb-2">
      <h3 class="structure-title">Columns <span>{{ table.columns.length }}</span></h3>
      <div class="overflow-x-auto">
        <Table class="[&_td]:py-2">
          <TableHeader>
            <TableRow class="hover:bg-transparent">
              <TableHead class="h-8!">Name</TableHead>
              <TableHead class="h-8!">Type</TableHead>
              <TableHead class="h-8!">Not null</TableHead>
              <TableHead class="h-8!">Default</TableHead>
              <TableHead class="h-8!">Key</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="c in table.columns" :key="c.name" class="last:border-b-0">
              <TableCell class="text-[13px] font-medium">
                {{ c.name }}
                <Lock v-if="c.redacted" class="ml-1 inline size-3 align-middle text-muted-foreground" aria-label="Hidden: the server does not show this column's values" />
                <Badge v-if="c.generated" variant="secondary" class="ml-1.5 align-middle" title="The database computes this column from others">generated</Badge>
                <Badge v-else-if="c.hidden" variant="secondary" class="ml-1.5 align-middle" title="Not part of the table's visible columns">hidden</Badge>
              </TableCell>
              <TableCell class="font-mono text-xs text-muted-foreground">{{ c.type.toLowerCase() || 'any' }}</TableCell>
              <TableCell class="text-[13px] text-muted-foreground">{{ c.notnull ? 'Yes' : '' }}</TableCell>
              <TableCell class="font-mono text-xs">
                <span v-if="c.default !== null">{{ c.default }}</span>
              </TableCell>
              <TableCell>
                <span class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[13px]">
                  <span v-if="c.pk > 0" class="inline-flex items-center gap-1 whitespace-nowrap">
                    <KeyRound class="size-3.5 text-warning-text" /> Primary key<template v-if="table.columns.filter((x) => x.pk > 0).length > 1"> ({{ c.pk }})</template>
                  </span>
                  <component
                    :is="known.has(references[c.name]!.table) ? 'button' : 'span'"
                    v-if="references[c.name]"
                    type="button"
                    class="structure-link"
                    title="Foreign key"
                    @click="known.has(references[c.name]!.table) && emit('open', references[c.name]!.table)"
                  >
                    {{ references[c.name]!.table }}<template v-if="references[c.name]!.column">.{{ references[c.name]!.column }}</template><ArrowUpRight v-if="known.has(references[c.name]!.table)" class="size-3.5" />
                  </component>
                </span>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </section>

    <section v-if="usedBy.length" class="border-b pb-4">
      <h3 class="structure-title">Used by <span>{{ usedBy.length }}</span></h3>
      <ul class="flex flex-wrap gap-x-5 gap-y-1.5 px-5">
        <li v-for="u in usedBy" :key="`${u.table}.${u.column}`">
          <button type="button" class="structure-link" @click="emit('open', u.table)">{{ u.table }}.{{ u.column }}<ArrowUpRight class="size-3.5" /></button>
        </li>
      </ul>
    </section>

    <section v-if="table.indexes.length" class="border-b pb-2">
      <h3 class="structure-title">Indexes <span>{{ table.indexes.length }}</span></h3>
      <div class="overflow-x-auto">
        <Table class="[&_td]:py-2">
          <TableHeader>
            <TableRow class="hover:bg-transparent">
              <TableHead class="h-8!">Name</TableHead>
              <TableHead class="h-8!">Columns</TableHead>
              <TableHead class="h-8!">Unique</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="i in table.indexes" :key="i.name" class="last:border-b-0">
              <TableCell class="text-[13px] font-medium">
                {{ i.name }}
                <Badge v-if="i.name.startsWith('sqlite_autoindex_')" variant="secondary" class="ml-1.5 align-middle" title="Made by SQLite for a UNIQUE or PRIMARY KEY constraint">auto</Badge>
              </TableCell>
              <TableCell class="font-mono text-xs text-muted-foreground">{{ i.columns.join(', ') }}</TableCell>
              <TableCell class="text-[13px] text-muted-foreground">{{ i.unique ? 'Yes' : '' }}</TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </section>

    <section v-if="table.sql || indexSql" class="grid gap-3 px-5 pb-5">
      <h3 class="structure-title -mx-5 -mb-3">SQL</h3>
      <CodeBlock v-if="table.sql" :code="table.sql" what="SQL copied" sql />
      <CodeBlock v-if="indexSql" :code="indexSql" what="SQL copied" sql />
    </section>
  </div>
</template>

<style scoped>
@reference "@/style.css";
.structure-title {
  @apply px-5 pt-4 pb-2 text-[13px] font-semibold;
}
.structure-title span {
  @apply ml-1 text-xs font-normal text-muted-foreground tabular-nums;
}
.structure-link {
  @apply inline-flex items-center gap-0.5 rounded-sm font-mono text-xs whitespace-nowrap text-muted-foreground;
}
button.structure-link {
  @apply text-primary-text underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring;
}
</style>
