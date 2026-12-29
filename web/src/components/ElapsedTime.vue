<script setup lang="ts">
import { computed } from 'vue'
import { useSecondsNow } from '@/composables/useNow'
import { elapsedSeconds, formatDuration } from '@/lib/format'

/** How long something has been running, counting every second. */
const props = defineProps<{ since: string }>()
const now = useSecondsNow(() => true)
const text = computed(() => formatDuration(elapsedSeconds(props.since, now.value)))
</script>

<template>
  <span class="whitespace-nowrap tabular-nums">{{ text }}</span>
</template>
