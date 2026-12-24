<script setup lang="ts">
import BrandMark from './BrandMark.vue'
import ThemeToggle from './ThemeToggle.vue'

defineProps<{ title: string; description?: string }>()
</script>

<template>
  <div class="relative flex min-h-svh flex-col items-center px-4 py-12">
    <div class="absolute top-3 right-3 z-10"><ThemeToggle /></div>

    <main class="my-auto w-full max-w-[400px]">
      <div class="flex flex-col items-center text-center">
        <span class="flex items-center gap-2.5">
          <BrandMark class="size-10" />
          <span class="text-lg font-semibold tracking-tight">bitploy</span>
        </span>
        <h1 class="mt-8 text-2xl leading-tight font-semibold tracking-[-0.02em] text-balance">{{ title }}</h1>
        <p v-if="description" class="mt-2 max-w-[22rem] text-sm text-balance text-muted-foreground">{{ description }}</p>
      </div>

      <div class="sheet mt-7 p-6 shadow-raised sm:p-7">
        <slot />
      </div>
    </main>
  </div>
</template>
