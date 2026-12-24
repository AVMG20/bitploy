<script setup lang="ts">
import { computed } from 'vue'
import { Moon } from 'lucide-vue-next'
import type { Tone } from '@/lib/format'
import { cn } from '@/lib/utils'

const props = defineProps<{ label: string; tone: Tone; pulse?: boolean }>()

// A quiet label: a coloured dot and plain text while all is well, a tint only for what needs a look.
const toneClass: Record<Tone, string> = {
  success: 'bg-brand/10 text-success',
  warning: 'bg-warning/16 text-warning-text',
  danger: 'bg-destructive/10 text-destructive',
  progress: 'bg-foreground/7 text-foreground',
  muted: 'bg-foreground/7 text-muted-foreground',
  sleep: 'bg-foreground/7 text-muted-foreground',
}
const dotClass: Record<Tone, string> = {
  success: 'bg-brand',
  warning: 'bg-warning',
  danger: 'bg-destructive',
  progress: 'bg-foreground',
  muted: 'bg-muted-foreground/60',
  sleep: '',
}
const animate = computed(() => props.pulse ?? props.tone === 'progress')
</script>

<template>
  <span
    :class="cn(
      'inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium whitespace-nowrap',
      toneClass[tone],
    )"
  >
    <Moon v-if="tone === 'sleep'" class="size-3" aria-hidden="true" />
    <span v-else :class="cn('inline-flex size-1.5 rounded-full', dotClass[tone], animate && 'status-pulse')" />
    <span>{{ label }}</span>
  </span>
</template>
