<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { ContextMenuContent, ContextMenuPortal } from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<{ class?: HTMLAttributes['class'] }>()
const emit = defineEmits<{ closeAutoFocus: [event: Event] }>()
</script>

<template>
  <ContextMenuPortal>
    <ContextMenuContent
      data-slot="context-menu-content"
      :class="cn('data-open:animate-in data-closed:animate-out data-closed:fade-out-0 data-open:fade-in-0 data-closed:zoom-out-95 data-open:zoom-in-95 bg-popover text-popover-foreground min-w-44 rounded-xl p-1.5 shadow-raised duration-100 z-50 max-h-(--reka-context-menu-content-available-height) origin-(--reka-context-menu-content-transform-origin) overflow-x-hidden overflow-y-auto', props.class)"
      @close-auto-focus="(e) => emit('closeAutoFocus', e)"
    >
      <slot />
    </ContextMenuContent>
  </ContextMenuPortal>
</template>
