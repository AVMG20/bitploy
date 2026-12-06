<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useMutation, useQueryClient } from '@tanstack/vue-query'
import { toast } from 'vue-sonner'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import DangerRow from '@/components/DangerRow.vue'
import DangerZone from '@/components/DangerZone.vue'
import FormCard from '@/components/FormCard.vue'
import SettingsSection from '@/components/SettingsSection.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { deletingProjects, keys } from '@/composables/queries'
import type { ProjectList } from '@/composables/queries'
import { useProjectData } from '@/composables/useProjectData'
import { api } from '@/lib/api'
import { friendlyError } from '@/lib/errors'
import { toastError, toastOk } from '@/lib/notify'
import { ownerName } from '@/lib/projects'

// The project's name, when it goes to sleep, and deleting it with everything
// in it. All are up to its owner: someone it is shared with sees them and can
// leave.
const props = defineProps<{ projectId: string }>()
const router = useRouter()
const qc = useQueryClient()
const { project, apps } = useProjectData(() => props.projectId)
const isOwner = computed(() => !project.value?.role || project.value.role === 'owner')

const name = ref('')
watch(
  () => project.value?.name,
  (n) => (name.value = n ?? ''),
  { immediate: true },
)
const rename = useMutation({
  mutationFn: () => api.updateProject(props.projectId, { name: name.value.trim() }),
  onSuccess: () => {
    toastOk('Project renamed')
    void qc.invalidateQueries({ queryKey: keys.projects })
  },
})
const renameError = computed(() => (rename.error.value ? friendlyError(rename.error.value).message : ''))
const unchanged = computed(() => name.value.trim() === (project.value?.name ?? ''))

// Sleep: after this many hours without requests every app of the project
// stops; the next request starts them again.
const MAX_SLEEP_HOURS = 720
const savedHours = computed(() => project.value?.sleep_after_hours ?? 0)
const sleepOn = ref(false)
const sleepHours = ref('24')
watch(
  savedHours,
  (h) => {
    sleepOn.value = h > 0
    if (h > 0) sleepHours.value = String(h)
  },
  { immediate: true },
)
const hoursValue = computed(() => (sleepOn.value ? Number(sleepHours.value) : 0))
const hoursValid = computed(() => !sleepOn.value || (Number.isInteger(hoursValue.value) && hoursValue.value >= 1 && hoursValue.value <= MAX_SLEEP_HOURS))
const sleepUnchanged = computed(() => hoursValue.value === savedHours.value)
const hasPublicPort = computed(() => apps.value.some((a) => !!a.public_port?.enabled))
const saveSleep = useMutation({
  mutationFn: () => api.updateProject(props.projectId, { sleep_after_hours: hoursValue.value }),
  onSuccess: (p) => {
    const h = p.sleep_after_hours ?? 0
    toastOk(h > 0 ? `Sleeps after ${h} ${h === 1 ? 'hour' : 'hours'} without requests` : 'The project stays awake')
    void qc.invalidateQueries({ queryKey: keys.projects })
  },
})
const sleepError = computed(() => {
  if (!hoursValid.value) return `Enter a whole number of hours from 1 to ${MAX_SLEEP_HOURS}.`
  return saveSleep.error.value ? friendlyError(saveSleep.error.value).message : ''
})

const deleteOpen = ref(false)
// Deleting stops and removes every app, which takes a while: the dialog
// closes and the project leaves the sidebar at once, a toast follows the
// delete. Not a mutation of this page, which is gone before it ends.
async function deleteProject() {
  const id = props.projectId
  const name = project.value?.name ?? ''
  const label = name || 'the project'
  const withApps = apps.value.length > 0
  deleteOpen.value = false
  const t = toast.loading(`Deleting ${label}...`)
  deletingProjects.add(id)
  await qc.cancelQueries({ queryKey: keys.projects })
  qc.setQueryData<ProjectList>(keys.projects, (old) => (old ? { ...old, projects: old.projects.filter((p) => p.id !== id) } : old))
  void router.push('/')
  try {
    await api.deleteProject(id, name, withApps)
    toast.success(`Deleted ${label}`, { id: t })
  } catch (e) {
    toastError(e, undefined, t)
  } finally {
    deletingProjects.delete(id)
    void qc.invalidateQueries({ queryKey: keys.apps })
  }
}
const leaveOpen = ref(false)
const leave = useMutation({
  mutationFn: () => api.removeProjectMember(props.projectId, 'me'),
  onSuccess: () => {
    toastOk(`You left ${project.value?.name ?? 'the project'}`)
    leaveOpen.value = false
    void qc.invalidateQueries({ queryKey: keys.apps })
    void router.push('/')
  },
  onError: (e) => toastError(e),
})
const deleteText = computed(() => {
  const n = apps.value.length
  if (!n) return 'The project is empty, so nothing else is deleted.'
  const names = apps.value.map((a) => a.name).join(', ')
  return `This deletes ${n === 1 ? 'its app' : `its ${n} apps`} (${names}) with their saved files, databases, domains and backups. This cannot be undone. Download a backup first (each app's Storage tab) if you may need the data.`
})
</script>

<template>
  <div v-if="project" class="grid max-w-6xl gap-10">
    <SettingsSection title="General">
      <div class="grid gap-4">
        <form novalidate @submit.prevent="name.trim() && !unchanged && rename.mutate()">
          <FormCard title="Project name">
            <div class="grid gap-2">
              <Label for="project-name" class="sr-only">Project name</Label>
              <Input id="project-name" v-model="name" class="max-w-sm" autocomplete="off" :disabled="!isOwner" :aria-invalid="!!renameError || undefined" />
              <p v-if="renameError" class="text-xs text-destructive">{{ renameError }}</p>
              <p v-if="!isOwner" class="text-[13px] text-muted-foreground">Only {{ ownerName(project) }}, who owns the project, can rename it.</p>
            </div>
            <template #hint>Up to 80 characters.</template>
            <template v-if="isOwner" #actions>
              <Button type="submit" :disabled="!name.trim() || unchanged || rename.isPending.value">{{ rename.isPending.value ? 'Saving...' : 'Save name' }}</Button>
            </template>
          </FormCard>
        </form>

        <form novalidate @submit.prevent="hoursValid && !sleepUnchanged && saveSleep.mutate()">
          <FormCard title="Sleep when unused" description="Stops every app and database of this project after some hours without use, so they use no memory. The next request starts them again within a few seconds.">
            <div class="grid gap-4">
              <div class="flex items-center gap-3">
                <Switch id="project-sleep" v-model="sleepOn" :disabled="!isOwner" data-testid="project-sleep-switch" />
                <Label for="project-sleep" class="text-[13px] font-medium">Put this project to sleep when nobody uses it</Label>
              </div>
              <div v-if="sleepOn" class="grid gap-2">
                <Label for="project-sleep-hours" class="text-[13px] font-medium">Hours without requests</Label>
                <div class="flex items-center gap-2">
                  <Input
                    id="project-sleep-hours"
                    v-model="sleepHours"
                    type="number"
                    inputmode="numeric"
                    min="1"
                    :max="MAX_SLEEP_HOURS"
                    step="1"
                    class="w-28 tabular-nums"
                    :disabled="!isOwner"
                    :aria-invalid="!!sleepError || undefined"
                    data-testid="project-sleep-hours"
                  />
                  <span class="text-sm text-muted-foreground">hours</span>
                </div>
                <p v-if="sleepError" class="text-xs text-destructive">{{ sleepError }}</p>
              </div>
              <p v-if="project.asleep" class="inline-flex w-fit items-center gap-2 rounded-full border bg-muted/60 px-2.5 py-1 text-xs font-medium text-muted-foreground">Asleep now. The next request to one of its apps wakes it up.</p>
              <p v-if="sleepOn && hasPublicPort" class="rounded-xl border border-warning/30 bg-warning/6 px-3.5 py-2.5 text-[13px] text-muted-foreground">An app here has a public port, so the project stays awake until that port is closed.</p>
              <p v-if="!isOwner" class="text-[13px] text-muted-foreground">Only {{ ownerName(project) }}, who owns the project, can change this.</p>
            </div>
            <template #hint>Browsers, API calls and webhooks wake it; crawlers and scanners do not. Scheduled jobs do not run while it sleeps.</template>
            <template v-if="isOwner" #actions>
              <Button type="submit" :disabled="!hoursValid || sleepUnchanged || saveSleep.isPending.value">{{ saveSleep.isPending.value ? 'Saving...' : 'Save' }}</Button>
            </template>
          </FormCard>
        </form>
      </div>
    </SettingsSection>

    <SettingsSection v-if="!isOwner && project.role === 'member'" id="danger" title="Danger zone">
      <DangerZone>
        <DangerRow title="Leave project" :description="`You lose access to ${project.name} and its apps. The apps stay as they are; to come back you need a new invite from ${ownerName(project)}.`">
          <Button variant="destructive" @click="leaveOpen = true">Leave project</Button>
        </DangerRow>
      </DangerZone>
    </SettingsSection>

    <SettingsSection v-if="isOwner" id="danger" title="Danger zone">
      <DangerZone>
        <DangerRow title="Delete project" :description="apps.length ? `Deletes ${project.name} and its ${apps.length === 1 ? 'app' : `${apps.length} apps`}, with their saved files, databases, domains and backups. Download a backup first if you may need the data.` : `Deletes ${project.name}.`">
          <Button variant="destructive" @click="deleteOpen = true">Delete project</Button>
        </DangerRow>
      </DangerZone>
    </SettingsSection>

    <ConfirmDialog
      v-model:open="deleteOpen"
      :title="`Delete ${project.name}?`"
      :description="deleteText"
      confirm-label="Delete project"
      :type-to-confirm="apps.length ? project.name : undefined"
      @confirm="deleteProject"
    />
    <ConfirmDialog
      v-model:open="leaveOpen"
      :title="`Leave ${project.name}?`"
      :description="`You lose access to ${project.name} and its apps straight away. To come back you need a new invite from ${ownerName(project)}.`"
      confirm-label="Leave project"
      :loading="leave.isPending.value"
      @confirm="leave.mutate()"
    />
  </div>
</template>
