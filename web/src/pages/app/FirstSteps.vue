<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import CopyButton from '@/components/CopyButton.vue'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { useCatalogApp } from '@/composables/queries'
import type { App } from '@/lib/types'

// What to do first in an app that came from the catalog. Whether it is folded stays in this browser.
const props = defineProps<{ app: App }>()
const entry = useCatalogApp(() => props.app.catalog_id)
const steps = computed(() => (entry.data.value?.first_steps ?? []).map((s) => split(s.replaceAll('{url}', props.app.url))))

// A step as text and links, so an address can be opened or copied in one click.
// A full stop or comma right after an address is part of the sentence, not of it.
function split(text: string): { text: string; url?: boolean }[] {
  const out: { text: string; url?: boolean }[] = []
  let last = 0
  for (const m of text.matchAll(/https?:\/\/[^\s<>"']+/g)) {
    const url = m[0].replace(/[.,;:!?)]+$/, '')
    const at = m.index ?? 0
    if (at > last) out.push({ text: text.slice(last, at) })
    out.push({ text: url, url: true })
    last = at + url.length
  }
  if (last < text.length) out.push({ text: text.slice(last) })
  return out
}

const storeKey = computed(() => `bitploy:first-steps:${props.app.id}`)
function read(): boolean {
  try {
    return localStorage.getItem(storeKey.value) !== 'closed'
  } catch {
    return true
  }
}
const open = ref(read())
function setOpen(v: boolean) {
  open.value = v
  try {
    localStorage.setItem(storeKey.value, v ? 'open' : 'closed')
  } catch {
    // Not remembered; it still folds.
  }
}
</script>

<template>
  <Card v-if="steps.length">
    <Collapsible :open="open" @update:open="setOpen">
      <CardHeader>
        <CollapsibleTrigger as-child>
          <button type="button" class="-ml-1 flex w-fit items-center gap-1.5 rounded-md px-1 text-left focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none">
            <ChevronRight :class="['size-4 text-muted-foreground transition-transform', open && 'rotate-90']" />
            <CardTitle>First steps</CardTitle>
          </button>
        </CollapsibleTrigger>
      </CardHeader>
      <CollapsibleContent>
        <CardContent class="pt-4">
          <ol class="grid gap-3 text-[13px] leading-6">
            <li v-for="(s, i) in steps" :key="i" class="flex gap-3">
              <span class="mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full border bg-muted/50 text-[11px] font-medium text-muted-foreground tabular-nums">{{ i + 1 }}</span>
              <span class="min-w-0 break-words">
                <template v-for="(part, j) in s" :key="j">
                  <span v-if="part.url" class="inline-flex max-w-full items-center gap-0.5 align-middle">
                    <a :href="part.text" target="_blank" rel="noopener noreferrer" class="truncate font-medium text-primary-text underline-offset-4 hover:underline">{{ part.text }}</a>
                    <CopyButton :value="part.text" what="Link copied" label="Copy link" icon class="size-6 text-muted-foreground hover:text-foreground" />
                  </span>
                  <template v-else>{{ part.text }}</template>
                </template>
              </span>
            </li>
          </ol>
        </CardContent>
      </CollapsibleContent>
    </Collapsible>
  </Card>
</template>
