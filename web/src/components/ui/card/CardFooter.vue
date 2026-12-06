<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="card-footer"
    :class="cn('bg-muted/40 dark:bg-white/[0.015] rounded-b-xl border-t px-5 py-3.5 group-data-[size=sm]/card:px-4 group-data-[size=sm]/card:py-3 flex items-center', props.class)"
  >
    <slot />
  </div>
</template>
