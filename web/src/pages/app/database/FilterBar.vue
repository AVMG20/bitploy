<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { Plus, X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { needsNoValue } from '@/lib/dbGrid'
import type { DbFilterOp } from '@/lib/types'

/** A filter as it is being written. Without a value (where it needs one) it does nothing yet. */
export interface FilterDraft {
  id: number
  column: string
  op: DbFilterOp
  value: string
}

// The filters of a table, one pill each. They work as soon as they are complete.
defineProps<{ drafts: FilterDraft[]; columns: string[] }>()
const emit = defineEmits<{
  /** `now`: do not wait for the person to stop typing. */
  change: [now: boolean]
  add: []
  remove: [id: number]
  clear: []
}>()

const OPS: { value: DbFilterOp; label: string }[] = [
  { value: '=', label: 'is' },
  { value: '!=', label: 'is not' },
  { value: 'like', label: 'is like' },
  { value: 'not like', label: 'is not like' },
  { value: '<', label: 'less than' },
  { value: '<=', label: 'at most' },
  { value: '>', label: 'greater than' },
  { value: '>=', label: 'at least' },
  { value: 'is null', label: 'is NULL' },
  { value: 'is not null', label: 'is not NULL' },
]
const like = (op: DbFilterOp) => op === 'like' || op === 'not like'

const root = ref<HTMLElement | null>(null)
/** Put the cursor in the value of a filter that was just added. */
async function focusValue(id: number) {
  await nextTick()
  root.value?.querySelector<HTMLInputElement>(`input[data-filter="${id}"]`)?.focus()
}
defineExpose({ focusValue })

const part = 'h-full! rounded-none border-0 bg-transparent! px-2.5 text-[13px] shadow-none hover:bg-muted! focus-visible:ring-0 focus-visible:bg-muted!'
</script>

<template>
  <div ref="root" class="flex flex-wrap items-center gap-2 border-b px-3 py-2">
    <div
      v-for="d in drafts"
      :key="d.id"
      role="group"
      :aria-label="`Filter on ${d.column}`"
      class="flex h-8 max-w-full items-stretch divide-x overflow-hidden rounded-lg border border-input bg-card focus-within:border-ring dark:bg-white/[0.03]"
    >
      <Select v-model="d.column" @update:model-value="emit('change', true)">
        <SelectTrigger :class="[part, 'max-w-44 font-medium [&>svg]:hidden']" aria-label="Column"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem v-for="c in columns" :key="c" :value="c" class="text-[13px]">{{ c }}</SelectItem>
        </SelectContent>
      </Select>
      <Select v-model="d.op" @update:model-value="emit('change', true)">
        <SelectTrigger :class="[part, 'text-muted-foreground [&>svg]:hidden']" aria-label="Condition"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem v-for="o in OPS" :key="o.value" :value="o.value" class="text-[13px]">{{ o.label }}</SelectItem>
        </SelectContent>
      </Select>
      <input
        v-if="!needsNoValue(d.op)"
        v-model="d.value"
        :data-filter="d.id"
        class="field-sizing-content max-w-72 min-w-24 bg-transparent px-2.5 font-mono text-[12.5px] outline-none placeholder:font-sans placeholder:text-muted-foreground"
        :placeholder="like(d.op) ? '% stands for any text' : 'Value'"
        aria-label="Value"
        autocapitalize="off"
        autocomplete="off"
        spellcheck="false"
        @input="emit('change', false)"
        @keydown.enter="emit('change', true)"
      />
      <button type="button" class="inline-flex w-7 shrink-0 items-center justify-center text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:bg-muted" title="Remove filter" aria-label="Remove filter" @click="emit('remove', d.id)"><X class="size-3.5" /></button>
    </div>
    <Button variant="ghost" size="sm" class="text-muted-foreground" @click="emit('add')"><Plus /> Add filter</Button>
    <Button v-if="drafts.length > 1" variant="ghost" size="sm" class="text-muted-foreground" @click="emit('clear')">Clear all</Button>
  </div>
</template>
