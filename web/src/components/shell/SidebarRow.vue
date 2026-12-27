<script setup lang="ts">
// One line of the sidebar: a link, and before it an arrow when something
// unfolds under it. The arrow is a button of its own, so opening a project's
// apps does not leave the page you are on.
import type { RouteLocationRaw } from 'vue-router'
import { RouterLink } from 'vue-router'
import { ChevronRight } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

withDefaults(defineProps<{
  to: RouteLocationRaw
  /** An app, under its project. */
  nested?: boolean
  current?: boolean
  /** Unfolded or not; null (or left out) when nothing is under it. */
  open?: boolean | null
  /** What the arrow opens, for screen readers. */
  name?: string
  /** Can be dragged, or moved with Alt and an arrow key. */
  sortable?: boolean
}>(), { open: null, name: '' })
defineEmits<{ toggle: [] }>()
</script>

<template>
  <div
    :draggable="sortable || undefined"
    :class="cn(
      'group/row relative flex items-center rounded-lg text-sm transition-colors',
      current ? 'bg-card font-medium text-foreground shadow-card dark:bg-accent' : 'text-foreground/85 hover:bg-foreground/5 hover:text-foreground',
      nested && 'pl-3.5',
    )"
  >
    <button
      v-if="typeof open === 'boolean'"
      type="button"
      class="inline-flex h-8 w-6 shrink-0 items-center justify-center rounded-md text-muted-foreground/70 outline-none hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring pointer-coarse:h-10 pointer-coarse:w-8"
      :aria-expanded="open"
      :aria-label="`${open ? 'Close' : 'Open'} ${name}`"
      @click="$emit('toggle')"
    >
      <ChevronRight :class="cn('size-3.5 transition-transform motion-reduce:transition-none', open && 'rotate-90')" />
    </button>
    <span v-else class="w-6 shrink-0 pointer-coarse:w-8" aria-hidden="true" />
    <RouterLink
      :to="to"
      :aria-current="current ? 'page' : undefined"
      :draggable="sortable ? false : undefined"
      :aria-keyshortcuts="sortable ? 'Alt+ArrowUp Alt+ArrowDown' : undefined"
      class="flex h-8 min-w-0 flex-1 items-center gap-2 rounded-lg pr-2.5 pl-1 outline-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring pointer-coarse:h-10"
    >
      <slot />
    </RouterLink>
  </div>
</template>
