<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

const props = withDefaults(
  defineProps<{
    title: string
    description: string
    confirmLabel?: string
    destructive?: boolean
    loading?: boolean
    /** When set, the user must type this text before the button enables. */
    typeToConfirm?: string
    /** The action cannot run yet (the dialog says why). */
    blocked?: boolean
  }>(),
  { confirmLabel: 'Confirm', destructive: true },
)
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ confirm: [] }>()

const typed = ref('')
watch(open, (o) => {
  if (o) typed.value = ''
})
const ready = computed(() => !props.blocked && (!props.typeToConfirm || typed.value.trim() === props.typeToConfirm))
const inputId = `confirm-${Math.random().toString(36).slice(2, 8)}`
// Enter in the field confirms, once the right text is there.
function onEnter() {
  if (ready.value && !props.loading) emit('confirm')
}
</script>

<template>
  <AlertDialog v-model:open="open">
    <AlertDialogContent class="gap-5 p-5 shadow-raised">
      <AlertDialogHeader class="gap-2">
        <AlertDialogTitle class="text-[17px] leading-snug font-semibold tracking-tight">{{ title }}</AlertDialogTitle>
        <AlertDialogDescription class="text-[13px] leading-relaxed">{{ description }}</AlertDialogDescription>
      </AlertDialogHeader>
      <slot />
      <div v-if="typeToConfirm && !blocked" class="grid gap-2">
        <Label :for="inputId" class="text-[13px] font-normal text-muted-foreground">
          <span>Type <span class="rounded-md bg-muted px-1.5 py-0.5 font-mono text-xs font-semibold text-foreground">{{ typeToConfirm }}</span> to confirm.</span>
        </Label>
        <Input :id="inputId" v-model="typed" autocomplete="off" autocapitalize="off" spellcheck="false" :placeholder="typeToConfirm" @keydown.enter.prevent="onEnter" />
      </div>
      <AlertDialogFooter class="-mx-5 -mb-5 bg-muted/40 px-5 py-4 dark:bg-white/[0.015]">
        <AlertDialogCancel :disabled="loading">Cancel</AlertDialogCancel>
        <Button :variant="destructive ? 'destructive' : 'default'" :disabled="!ready || loading" @click="emit('confirm')">
          {{ loading ? 'Working...' : confirmLabel }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>
