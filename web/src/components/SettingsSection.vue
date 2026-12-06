<script setup lang="ts">
import { inject } from 'vue'
import { STACK_SECTIONS } from '@/lib/settingsSection'

defineProps<{ title: string; description?: string }>()
// Next to a side menu (Configure) a second column of text is too much: the heading goes above the cards.
const stacked = inject(STACK_SECTIONS, false)
</script>

<template>
  <section v-if="stacked" class="grid gap-4">
    <div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
      <div class="min-w-0">
        <h2 class="text-base font-semibold tracking-tight">{{ title }}</h2>
        <p v-if="description" class="mt-1 max-w-3xl text-sm text-muted-foreground">{{ description }}</p>
      </div>
      <div v-if="$slots.aside" class="shrink-0"><slot name="aside" /></div>
    </div>
    <div class="min-w-0"><slot /></div>
  </section>
  <section v-else class="grid gap-x-10 gap-y-4 md:grid-cols-[15rem_minmax(0,1fr)]">
    <div class="md:sticky md:top-16 md:self-start">
      <h2 class="text-sm font-semibold">{{ title }}</h2>
      <p v-if="description" class="mt-1 text-sm text-muted-foreground">{{ description }}</p>
      <div v-if="$slots.aside" class="mt-3"><slot name="aside" /></div>
    </div>
    <div class="min-w-0"><slot /></div>
  </section>
</template>
