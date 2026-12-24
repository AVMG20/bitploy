<script setup lang="ts">
// One topic of a settings page: what it is on the left, the cards on the right.
defineProps<{ title: string; description?: string }>()
</script>

<template>
  <section class="grid gap-x-12 gap-y-4 md:grid-cols-[14rem_minmax(0,1fr)] lg:grid-cols-[16rem_minmax(0,1fr)]">
    <div class="md:sticky md:top-20 md:self-start md:pt-5">
      <h2 class="text-base font-semibold">{{ title }}</h2>
      <p v-if="description" class="mt-1.5 text-sm text-muted-foreground">{{ description }}</p>
      <div v-if="$slots.aside" class="mt-4"><slot name="aside" /></div>
    </div>
    <div class="min-w-0"><slot /></div>
  </section>
</template>
