<script setup lang="ts">
// How full something is, as a ring with the share in the middle: green while
// there is room, amber near the limit, red over it.
import { cn } from '@/lib/utils'

defineProps<{ pct: number; tone: 'calm' | 'near' | 'warn' | 'over'; label: string }>()
const R = 26
const C = 2 * Math.PI * R
const STROKE = { calm: 'stroke-brand', near: 'stroke-warning', warn: 'stroke-warning', over: 'stroke-destructive' }
</script>

<template>
  <span class="relative grid size-16 shrink-0 place-items-center" role="img" :aria-label="label">
    <svg viewBox="0 0 64 64" class="absolute inset-0 -rotate-90" aria-hidden="true">
      <circle cx="32" cy="32" :r="R" fill="none" stroke-width="6" class="stroke-foreground/8" />
      <circle
        v-if="pct > 0"
        cx="32"
        cy="32"
        :r="R"
        fill="none"
        stroke-width="6"
        stroke-linecap="round"
        :class="cn('transition-[stroke-dashoffset] duration-700 ease-out motion-reduce:transition-none', STROKE[tone])"
        :stroke-dasharray="C"
        :stroke-dashoffset="C * (1 - Math.min(100, Math.max(2, pct)) / 100)"
      />
    </svg>
    <span class="text-[13px] font-semibold tabular-nums" aria-hidden="true">{{ Math.round(pct) }}%</span>
  </span>
</template>
