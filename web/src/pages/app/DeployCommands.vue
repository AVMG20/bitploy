<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useMutation, useQueryClient } from '@tanstack/vue-query'
import FormCard from '@/components/FormCard.vue'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { keys } from '@/composables/queries'
import { useSaveBarEntry } from '@/composables/useSaveBar'
import { api } from '@/lib/api'
import { deployCommandError } from '@/lib/deployCommands'
import { toastError, toastOk } from '@/lib/notify'
import type { App, UpdateAppInput } from '@/lib/types'

// The before- and after-deploy commands of an app (Settings, "Deploy
// commands"). Read by the next deploy, not by the running app.
const props = defineProps<{ app: App }>()
const qc = useQueryClient()

const before = ref('')
const after = ref('')
const savedBefore = computed(() => props.app.before_deploy_command ?? '')
const savedAfter = computed(() => props.app.after_deploy_command ?? '')
let loadedFor = ''
watch(
  () => [props.app.id, savedBefore.value, savedAfter.value] as const,
  ([id, b, a]) => {
    // Follow the saved commands, but never wipe what someone is typing during a poll.
    if (loadedFor !== `${id}:${b}:${a}`) {
      loadedFor = `${id}:${b}:${a}`
      before.value = b
      after.value = a
    }
  },
  { immediate: true },
)

const beforeError = computed(() => deployCommandError(before.value))
const afterError = computed(() => deployCommandError(after.value))
const changes = computed(() => Number(before.value.trim() !== savedBefore.value) + Number(after.value.trim() !== savedAfter.value))

const save = useMutation({
  mutationFn: () => {
    const input: UpdateAppInput = {}
    if (before.value.trim() !== savedBefore.value) input.before_deploy_command = before.value.trim()
    if (after.value.trim() !== savedAfter.value) input.after_deploy_command = after.value.trim()
    return api.updateApp(props.app.slug, input)
  },
  onSuccess: (updated) => {
    qc.setQueryData(keys.app(updated.slug), updated)
    void qc.invalidateQueries({ queryKey: keys.app(updated.slug) })
    const any = !!updated.before_deploy_command || !!updated.after_deploy_command
    toastOk('Deploy commands saved', any ? 'They run from the next deploy on.' : 'No commands run on the next deploy.')
  },
  onError: (e) => toastError(e),
})

useSaveBarEntry({
  changes,
  later: true,
  save: async () => {
    if (beforeError.value || afterError.value) return false
    try {
      await save.mutateAsync()
      return true
    } catch {
      return false
    }
  },
  discard: () => {
    before.value = savedBefore.value
    after.value = savedAfter.value
  },
})
</script>

<template>
  <form id="deploy-commands" class="scroll-mt-16" novalidate @submit.prevent>
    <FormCard title="Deploy commands" description="They run on every deploy, in your app's image with its variables and saved files (/data).">
      <div class="grid gap-5 lg:grid-cols-2">
        <div class="grid gap-1.5">
          <Label for="deploy-before">Before the new version goes live</Label>
          <Textarea
            id="deploy-before"
            v-model="before"
            class="font-mono text-[13px]"
            rows="2"
            spellcheck="false"
            autocapitalize="off"
            placeholder="php artisan migrate --force"
            :aria-invalid="!!beforeError"
            :disabled="save.isPending.value"
          />
          <p v-if="beforeError" class="text-xs font-medium text-destructive">{{ beforeError }}</p>
          <p v-else class="text-xs text-muted-foreground">For database migrations. If it fails or takes over 10 minutes, the deploy stops and the current version stays online.</p>
        </div>
        <div class="grid gap-1.5">
          <Label for="deploy-after">After the new version is live</Label>
          <Textarea
            id="deploy-after"
            v-model="after"
            class="font-mono text-[13px]"
            rows="2"
            spellcheck="false"
            autocapitalize="off"
            placeholder="php artisan cache:clear"
            :aria-invalid="!!afterError"
            :disabled="save.isPending.value"
          />
          <p v-if="afterError" class="text-xs font-medium text-destructive">{{ afterError }}</p>
          <p v-else class="text-xs text-muted-foreground">For example to clear a cache. If it fails or takes over 5 minutes, the new version stays online with a warning.</p>
        </div>
      </div>
      <p class="mt-5 text-xs text-muted-foreground">Their output is in the deployment's log. Going back to an earlier version runs neither.</p>
    </FormCard>
  </form>
</template>
