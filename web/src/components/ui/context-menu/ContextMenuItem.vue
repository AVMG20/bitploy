<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { ContextMenuItem } from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<{ class?: HTMLAttributes['class']; disabled?: boolean }>()
const emit = defineEmits<{ select: [event: Event] }>()
</script>

<template>
  <ContextMenuItem
    data-slot="context-menu-item"
    :disabled="disabled"
    :class="cn('focus:bg-accent focus:text-accent-foreground min-h-8.5 gap-2.5 rounded-md px-2.5 py-1.5 text-sm [&_svg:not([class*=text-])]:text-muted-foreground [&_svg:not([class*=size-])]:size-4 relative flex cursor-default items-center outline-hidden select-none data-disabled:pointer-events-none data-disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0', props.class)"
    @select="(e) => emit('select', e)"
  >
    <slot />
  </ContextMenuItem>
</template>
