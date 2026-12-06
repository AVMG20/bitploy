<script setup lang="ts">
import { computed } from 'vue'
import { TriangleAlert } from 'lucide-vue-next'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ApiError } from '@/lib/api'

const props = defineProps<{ error: unknown }>()
defineEmits<{ retry: [] }>()

const message = computed(() => (props.error instanceof Error ? props.error.message : 'Something went wrong.'))
const hint = computed(() => (props.error instanceof ApiError ? props.error.hint : ''))
</script>

<template>
  <Alert variant="destructive" class="flex items-start gap-3 rounded-xl border-destructive/30 bg-destructive/6 px-4 py-3.5">
    <span class="flex size-8 shrink-0 items-center justify-center rounded-full bg-destructive/15 text-destructive" aria-hidden="true">
      <TriangleAlert class="size-4" />
    </span>
    <div class="grid min-w-0 flex-1 gap-1 pt-1">
      <AlertTitle class="text-sm font-semibold text-foreground">{{ message }}</AlertTitle>
      <AlertDescription class="text-[13px] text-muted-foreground [&_p:not(:last-child)]:mb-0">
        <p v-if="hint">{{ hint }}</p>
        <Button class="mt-2.5 bg-card" variant="outline" size="sm" @click="$emit('retry')">Try again</Button>
      </AlertDescription>
    </div>
  </Alert>
</template>
