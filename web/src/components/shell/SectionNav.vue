<script setup lang="ts">
// The second row of the header: the sections of where you are (home, a
// project, an app, Settings, Admin). One flat row for every place, so there is
// a single spot to look for "what else is here". A page renders it anywhere;
// it shows up in the header. On a narrow screen the row scrolls sideways: the
// open section is kept in view and a faded edge says there is more.
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { useEventListener, useResizeObserver } from '@vueuse/core'

export interface SectionItem {
  key: string
  label: string
  to: RouteLocationRaw
  /** A small dot after the label: something here wants a look. */
  dot?: string
}

const props = defineProps<{ label: string; items: readonly SectionItem[]; current: string }>()

const bar = ref<HTMLElement | null>(null)
const fade = ref({ left: false, right: false })
function updateFade() {
  const el = bar.value
  if (!el) return
  fade.value = { left: el.scrollLeft > 2, right: el.scrollLeft + el.clientWidth < el.scrollWidth - 2 }
}
function showCurrent() {
  const el = bar.value
  const active = el?.querySelector<HTMLElement>('[aria-current="page"]')
  if (el && active) {
    const a = active.getBoundingClientRect()
    const b = el.getBoundingClientRect()
    if (a.left < b.left + 24 || a.right > b.right - 24) el.scrollTo({ left: el.scrollLeft + a.left - b.left - (b.width - a.width) / 2 })
  }
  updateFade()
}
watch([() => props.current, () => props.items.length, bar], () => void nextTick(showCurrent), { immediate: true })
useResizeObserver(bar, updateFade)
useEventListener(bar, 'scroll', updateFade, { passive: true })

const mask = computed(() => {
  const { left, right } = fade.value
  if (!left && !right) return undefined
  return { maskImage: `linear-gradient(to right, ${left ? 'transparent, #000 2.5rem' : '#000'}, ${right ? '#000 calc(100% - 2.5rem), transparent' : '#000'})` }
})
</script>

<template>
  <Teleport defer to="#section-nav">
    <nav
      ref="bar"
      :aria-label="label"
      :style="mask"
      data-testid="section-nav"
      class="scrollbar-none -mx-4 flex items-center gap-0.5 overflow-x-auto px-4 py-1.5 md:-ml-3 md:mr-0 md:pr-1 md:pl-0.5"
    >
      <RouterLink
        v-for="i in items"
        :key="i.key"
        :to="i.to"
        :aria-current="current === i.key ? 'page' : undefined"
        class="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg px-3 text-sm font-medium whitespace-nowrap text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring aria-[current=page]:bg-card aria-[current=page]:text-foreground aria-[current=page]:shadow-card dark:aria-[current=page]:bg-accent"
      >
        {{ i.label }}
        <span v-if="i.dot" class="size-1.5 rounded-full bg-brand" aria-hidden="true" /><span v-if="i.dot" class="sr-only">{{ i.dot }}</span>
      </RouterLink>
    </nav>
  </Teleport>
</template>
