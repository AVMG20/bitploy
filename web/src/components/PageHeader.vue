<script setup lang="ts">
// The one header every page starts with: an optional icon, the title with
// badges next to it, a line of facts or a description under it, and the
// page's actions on the right.
defineProps<{ title: string; description?: string }>()
</script>

<template>
  <!-- From lg up the actions keep their place on the right and the facts wrap instead. -->
  <header class="flex flex-wrap items-start justify-between gap-x-6 gap-y-4 lg:flex-nowrap">
    <div class="flex min-w-0 items-start gap-3 lg:flex-1">
      <div v-if="$slots.icon" class="shrink-0 pt-0.5"><slot name="icon" /></div>
      <div class="min-w-0">
        <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5">
          <h1 class="line-clamp-2 min-w-0 break-words text-[1.75rem] leading-tight font-semibold tracking-[-0.02em]">{{ title }}</h1>
          <slot name="badges" />
        </div>
        <!-- Each element in the meta slot is one fact, with a dot between two facts (see .meta-dots). -->
        <div v-if="$slots.meta" class="mt-2 overflow-x-clip text-sm text-muted-foreground"><div class="meta-dots"><slot name="meta" /></div></div>
        <p v-else-if="description" class="mt-1 text-sm text-muted-foreground">{{ description }}</p>
      </div>
    </div>
    <div v-if="$slots.default" class="flex flex-wrap items-center gap-2 lg:shrink-0 lg:justify-end"><slot /></div>
  </header>
</template>
