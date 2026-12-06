<script setup lang="ts">
import { computed } from 'vue'
import { Moon } from 'lucide-vue-next'
import type { Tone } from '@/lib/format'
import { cn } from '@/lib/utils'

const props = defineProps<{ label: string; tone: Tone; pulse?: boolean }>()

const toneClass: Record<Tone, string> = {
  success: 'border-success/30 bg-success/8 text-success',
  warning: 'border-warning/35 bg-warning/8 text-warning-text',
  danger: 'border-destructive/35 bg-destructive/8 text-destructive',
  progress: 'border-border bg-muted/60 text-foreground',
  muted: 'border-border bg-muted/60 text-muted-foreground',
  sleep: 'border-border bg-muted/60 text-muted-foreground',
}
const dotClass: Record<Tone, string> = {
  success: 'bg-success',
  warning: 'bg-warning',
  danger: 'bg-destructive',
  progress: 'bg-foreground',
  muted: 'bg-muted-foreground/50',
  sleep: '',
}
const animate = computed(() => props.pulse ?? props.tone === 'progress')
</script>

<template>
  <span
    :class="cn(
      'inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-xs font-medium whitespace-nowrap',
      toneClass[tone],
    )"
  >
    <Moon v-if="tone === 'sleep'" class="size-3" aria-hidden="true" />
    <span v-else :class="cn('inline-flex size-1.5 rounded-full', dotClass[tone], animate && 'status-pulse')" />
    <span>{{ label }}</span>
  </span>
</template>
