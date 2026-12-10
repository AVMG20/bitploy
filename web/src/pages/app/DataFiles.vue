<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { RouterLink } from 'vue-router'
import { ArchiveRestore, ArchiveX, ChevronRight, Database, Download, File as FileIcon, FileX, Folder, FolderPlus, FolderX, Link as LinkIcon, Loader2, Trash2, Upload } from 'lucide-vue-next'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import EmptyState from '@/components/EmptyState.vue'
import QueryError from '@/components/QueryError.vue'
import RelativeTime from '@/components/RelativeTime.vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { keys, useApp } from '@/composables/queries'
import { ApiError, api } from '@/lib/api'
import { isDbFileName } from '@/lib/dbvalue'
import { mayDestroy, ownerOnlyTitle } from '@/lib/projects'
import { quietDestructive } from '@/lib/utils'
import { formatBytes, formatDateTime } from '@/lib/format'
import { toastError, toastOk } from '@/lib/notify'
import type { DataFile } from '@/lib/types'

// A small file browser for /data: look around, download a file (a database, a
// JSON file), upload a file into a folder, make a folder, delete.
// canOpenDatabase defaults to true: Vue reads a missing boolean prop as false.
const props = withDefaults(defineProps<{
  slug: string
  running: boolean
  /** One volume of a project with several; empty for the first (the only one of a normal project). */
  volume?: string
  /** The database viewer reads the first volume only. */
  canOpenDatabase?: boolean
  /** Where the service sees the volume. */
  mountPath?: string
  /** Backups are made of this volume, so files and folders can be left out of them. */
  backups?: boolean
  /** A backup, upload or restore runs: what backups leave out cannot change meanwhile. */
  backupBusy?: boolean
}>(), { canOpenDatabase: true, volume: '', mountPath: '', backups: true, backupBusy: false })
const root = computed(() => props.mountPath || '/data')
const vol = computed(() => props.volume || undefined)
const qc = useQueryClient()
// In a project shared with you, adding files is fine; deleting or replacing one is up to its owner.
const app = useApp(() => props.slug)
const owner = computed(() => mayDestroy(app.data.value))

const path = ref('') // the open folder, relative to /data
const crumbs = computed(() => {
  const parts = path.value ? path.value.split('/') : []
  return parts.map((name, i) => ({ name, path: parts.slice(0, i + 1).join('/') }))
})

const files = useQuery({
  queryKey: computed(() => ['files', props.slug, path.value, ...(props.volume ? [props.volume] : [])] as const),
  // The list keeps the folder it was asked for: while the next folder loads, the rows shown are still this one's.
  queryFn: async ({ queryKey }) => ({ ...(await api.files(props.slug, queryKey[2], vol.value)), folder: queryKey[2] }),
  placeholderData: keepPreviousData,
  retry: false,
})
const list = computed(() => files.data.value)
const loadingFolder = computed(() => files.isPlaceholderData.value)
// The folder of the rows on the page, not the one being opened: every row action builds its path from it.
const shownFolder = computed(() => list.value?.folder ?? '')
const child = (name: string) => (shownFolder.value ? `${shownFolder.value}/${name}` : name)
const notCreatedYet = computed(() => files.error.value instanceof ApiError && files.error.value.code === 'volume_not_ready')

// The open folder was deleted or is a file now: go back to the top.
watch(
  () => files.error.value,
  (e) => {
    if (e instanceof ApiError && (e.code === 'file_not_found' || e.code === 'not_a_folder') && path.value) path.value = ''
  },
)

function refresh() {
  void qc.invalidateQueries({ queryKey: ['files', props.slug] })
  void qc.invalidateQueries({ queryKey: keys.app(props.slug) })
}

const hasDatabase = computed(() => !!list.value?.items.some(isDatabase))

// A SQLite file opens in the database viewer.
function isDatabase(f: DataFile) {
  return f.type === 'file' && isDbFileName(f.name) && props.canOpenDatabase
}
const viewerTo = (f: DataFile) => ({ name: 'app-database', params: { slug: props.slug }, query: { path: child(f.name) } })

// Left out of backups: itself, or the folder shown is. Such rows are greyed out with a crossed-out icon.
function off(f: DataFile) {
  return props.backups && !!(f.excluded || list.value?.excluded)
}

function icon(f: DataFile) {
  if (f.type === 'symlink') return LinkIcon
  if (f.type === 'dir') return off(f) ? FolderX : Folder
  return off(f) ? FileX : FileIcon
}

// ---------------------------------------------------------------- upload
const fileInput = ref<HTMLInputElement | null>(null)
const uploading = ref(false)
const progress = ref(0)
const uploadName = ref('')
const busy = computed(() => uploading.value || remove.isPending.value || makeFolder.isPending.value || exclude.isPending.value)

const overwriteName = ref<string | null>(null)
let overwriteAnswer: ((yes: boolean) => void) | null = null
function askOverwrite(name: string): Promise<boolean> {
  overwriteName.value = name
  return new Promise((resolve) => (overwriteAnswer = resolve))
}
function answerOverwrite(yes: boolean) {
  overwriteName.value = null
  overwriteAnswer?.(yes)
  overwriteAnswer = null
}
const overwriteOpen = computed({
  get: () => overwriteName.value !== null,
  set: (v) => {
    if (!v) answerOverwrite(false)
  },
})

async function uploadAll(chosen: File[]) {
  if (busy.value || !chosen.length) return
  // The folder and its items as they were when the upload started: the list
  // may show another folder by the time a later file is sent.
  const folder = shownFolder.value
  const max = list.value?.upload_max_bytes
  const items = list.value?.items ?? []
  let done = 0
  uploading.value = true
  try {
    for (const file of chosen) {
      if (max !== undefined && file.size > max) {
        toastError(new Error(`${file.name} is too big. Files can be up to ${formatBytes(max)} here.`))
        continue
      }
      const existing = items.find((f) => f.name === file.name)
      if (existing?.type === 'dir') {
        toastError(new Error(`There is a folder called ${file.name} here.`))
        continue
      }
      if (existing && !owner.value) {
        toastError(new Error(`There is a file called ${file.name} here already. ${ownerOnlyTitle('replace files')}`))
        continue
      }
      let overwrite = false
      if (existing) {
        if (!(await askOverwrite(file.name))) continue
        overwrite = true
      }
      uploadName.value = file.name
      progress.value = 0
      try {
        try {
          await api.uploadDataFile(props.slug, folder, file, overwrite, (f) => (progress.value = f), undefined, vol.value)
        } catch (e) {
          // The folder has more items than the list shows: the server knows.
          if (!(e instanceof ApiError && e.code === 'file_exists' && !overwrite && owner.value && (await askOverwrite(file.name)))) throw e
          await api.uploadDataFile(props.slug, folder, file, true, (f) => (progress.value = f), undefined, vol.value)
        }
        done++
      } catch (e) {
        toastError(e)
      }
    }
  } finally {
    uploading.value = false
    uploadName.value = ''
    if (done) {
      toastOk(done === 1 ? 'File uploaded' : `${done} files uploaded`)
      refresh()
    }
  }
}

function onPick(e: Event) {
  const input = e.target as HTMLInputElement
  const chosen = Array.from(input.files ?? [])
  input.value = '' // so the same file can be picked again
  void uploadAll(chosen)
}

const dragging = ref(false)
let dragDepth = 0
const hasFiles = (e: DragEvent) => !!e.dataTransfer && Array.from(e.dataTransfer.types).includes('Files')
function onDragEnter(e: DragEvent) {
  if (!hasFiles(e)) return
  dragDepth++
  dragging.value = true
}
function onDragLeave() {
  dragDepth = Math.max(0, dragDepth - 1)
  if (!dragDepth) dragging.value = false
}
function onDrop(e: DragEvent) {
  dragDepth = 0
  dragging.value = false
  const dt = e.dataTransfer
  if (!dt) return
  const items = Array.from(dt.items ?? [])
  if (items.some((i) => i.webkitGetAsEntry?.()?.isDirectory)) {
    toastError(new Error('Folders cannot be uploaded. Drop the files in it instead.'))
    return
  }
  void uploadAll(Array.from(dt.files))
}

// ---------------------------------------------------------------- new folder
const folderOpen = ref(false)
const folderName = ref('')
// The folder shown when the dialog opened.
const folderIn = ref('')
const makeFolder = useMutation({
  mutationFn: (name: string) => api.makeFolder(props.slug, folderIn.value, name, vol.value),
  onSuccess: () => {
    folderOpen.value = false
    refresh()
  },
  onError: (e) => toastError(e),
})
function openFolderDialog() {
  folderName.value = ''
  folderIn.value = shownFolder.value
  folderOpen.value = true
}
function submitFolder() {
  const name = folderName.value.trim()
  if (name) makeFolder.mutate(name)
}

// ---------------------------------------------------------------- leave out of backups
// Inside a left-out folder everything is left out with it: only the folder itself can be backed up again.
const canToggleExclude = computed(() => props.backups && !list.value?.excluded)
const exclude = useMutation({
  mutationFn: (v: { path: string; excluded: boolean }) => api.setBackupExclude(props.slug, v.path, v.excluded, vol.value),
  onSuccess: (_, v) => {
    toastOk(v.excluded ? `Backups leave out ${v.path}` : `${v.path} is backed up again`)
    void qc.invalidateQueries({ queryKey: ['files', props.slug] })
    void qc.invalidateQueries({ queryKey: keys.backups(props.slug) })
  },
  onError: (e) => toastError(e),
})

// ---------------------------------------------------------------- delete
// The row and its path as it was clicked.
const toDelete = ref<(DataFile & { path: string }) | null>(null)
const deleteOpen = computed({
  get: () => toDelete.value !== null,
  set: (v) => {
    if (!v) toDelete.value = null
  },
})
const remove = useMutation({
  mutationFn: (f: DataFile & { path: string }) => api.deleteDataFile(props.slug, f.path, vol.value),
  onSuccess: (_, f) => {
    toastOk(f.type === 'dir' ? 'Folder deleted' : 'File deleted')
    toDelete.value = null
    refresh()
  },
  onError: (e) => {
    toDelete.value = null
    toastError(e)
  },
})
</script>

<template>
  <Card
    class="relative transition-shadow"
    :class="dragging && 'ring-2 ring-brand/50'"
    @dragenter.prevent="onDragEnter"
    @dragover.prevent
    @dragleave.prevent="onDragLeave"
    @drop.prevent="onDrop"
  >
    <CardHeader class="flex flex-row flex-wrap items-center justify-between gap-x-4 gap-y-3">
      <CardTitle>Files</CardTitle>
      <div v-if="list" class="flex flex-wrap gap-2">
        <input ref="fileInput" type="file" multiple class="hidden" @change="onPick" />
        <Button variant="outline" :disabled="busy || loadingFolder" @click="openFolderDialog"><FolderPlus /> New folder</Button>
        <Button :disabled="busy || loadingFolder" @click="fileInput?.click()">
          <Loader2 v-if="uploading" class="animate-spin" /><Upload v-else />
          {{ uploading ? `Uploading ${Math.round(progress * 100)}%` : 'Upload' }}
        </Button>
      </div>
    </CardHeader>
    <CardContent class="grid gap-3">
      <template v-if="files.isError.value && !list && !notCreatedYet">
        <QueryError :error="files.error.value" @retry="files.refetch()" />
        <div v-if="path">
          <Button variant="outline" size="sm" @click="path = ''">Back to the top folder</Button>
        </div>
      </template>
      <EmptyState
        v-else-if="notCreatedYet"
        :icon="Folder"
        title="The saved files folder is not there yet."
        description="Restart the app or deploy it again to create it."
      />
      <Skeleton v-else-if="!list" class="h-40 w-full rounded-lg" />
      <template v-else>
        <nav class="flex flex-wrap items-center gap-x-0.5 gap-y-1 text-[13px]" aria-label="Folder">
          <button
            type="button"
            class="rounded-md px-1.5 py-0.5 font-mono transition-colors hover:bg-muted hover:text-foreground disabled:hover:bg-transparent"
            :class="crumbs.length ? 'text-muted-foreground' : 'font-medium text-foreground'"
            :disabled="!crumbs.length"
            @click="path = ''"
          >
            {{ root }}
          </button>
          <template v-for="(c, i) in crumbs" :key="c.path">
            <ChevronRight class="size-3.5 text-muted-foreground/60" aria-hidden="true" />
            <button
              type="button"
              class="rounded-md px-1.5 py-0.5 font-mono transition-colors hover:bg-muted hover:text-foreground disabled:hover:bg-transparent"
              :class="i < crumbs.length - 1 ? 'text-muted-foreground' : 'font-medium text-foreground'"
              :disabled="i === crumbs.length - 1"
              @click="path = c.path"
            >
              {{ c.name }}
            </button>
          </template>
          <Loader2 v-if="loadingFolder" class="ml-1 size-3.5 animate-spin text-muted-foreground" />
        </nav>

        <EmptyState v-if="!list.items.length" :icon="Folder" title="This folder is empty." description="Upload a file or drop one here." />
        <div v-else class="overflow-hidden rounded-lg border transition-opacity" :class="loadingFolder && 'opacity-60'">
          <Table>
            <TableHeader class="bg-muted/40 dark:bg-white/[0.015]">
              <TableRow class="hover:bg-transparent">
                <TableHead>Name</TableHead>
                <TableHead class="text-right">Size</TableHead>
                <TableHead class="hidden sm:table-cell">Modified</TableHead>
                <TableHead class="w-px"><span class="sr-only">Actions</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="f in list.items" :key="f.name" :class="off(f) && 'text-muted-foreground'">
                <TableCell class="max-w-0 min-w-40 whitespace-normal">
                  <button
                    v-if="f.type === 'dir'"
                    type="button"
                    class="flex w-full items-center gap-2.5 text-left font-medium hover:underline hover:underline-offset-4"
                    :disabled="loadingFolder"
                    @click="path = child(f.name)"
                  >
                    <component :is="icon(f)" class="size-4 shrink-0" :class="off(f) ? 'text-muted-foreground/60' : 'text-muted-foreground'" :title="off(f) ? 'Left out of backups' : undefined" />
                    <span class="min-w-0 font-mono text-[13px] break-all" :class="off(f) && 'font-normal'">{{ f.name }}</span>
                    <span v-if="off(f)" class="sr-only">(left out of backups)</span>
                  </button>
                  <span v-else class="flex items-center gap-2.5">
                    <Database v-if="isDatabase(f) && !off(f)" class="size-4 shrink-0 text-primary-text" />
                    <component :is="icon(f)" v-else class="size-4 shrink-0" :class="off(f) ? 'text-muted-foreground/60' : 'text-muted-foreground'" :title="off(f) ? 'Left out of backups' : undefined" />
                    <span class="min-w-0 font-mono text-[13px] break-all">{{ f.name }}</span>
                    <span v-if="f.type === 'symlink'" class="shrink-0 text-xs text-muted-foreground">link</span>
                    <span v-else-if="f.type === 'other'" class="shrink-0 text-xs text-muted-foreground">special</span>
                    <span v-if="off(f)" class="sr-only">(left out of backups)</span>
                  </span>
                </TableCell>
                <TableCell class="text-right text-muted-foreground tabular-nums">{{ f.type === 'file' ? formatBytes(f.size) : '' }}</TableCell>
                <TableCell class="hidden text-muted-foreground sm:table-cell" :title="formatDateTime(f.modified_at)">
                  <RelativeTime :date="f.modified_at" />
                </TableCell>
                <TableCell class="text-right">
                  <div class="flex justify-end gap-1">
                    <!-- While another folder loads, the links are plain disabled buttons: nothing to click. -->
                    <template v-if="isDatabase(f)">
                      <Button v-if="loadingFolder" size="sm" variant="outline" disabled><Database /> Open</Button>
                      <Button v-else as-child size="sm" variant="outline" title="Browse this database">
                        <RouterLink :to="viewerTo(f)"><Database /> Open</RouterLink>
                      </Button>
                    </template>
                    <template v-if="f.type === 'file'">
                      <Button v-if="loadingFolder" size="icon-sm" variant="ghost" disabled aria-label="Download this file"><Download /></Button>
                      <Button v-else as-child size="icon-sm" variant="ghost" title="Download">
                        <a :href="api.dataFileDownloadUrl(slug, child(f.name), vol)" download aria-label="Download this file"><Download /></a>
                      </Button>
                    </template>
                    <Button
                      v-if="canToggleExclude"
                      size="icon-sm"
                      variant="ghost"
                      :class="f.excluded && 'text-primary-text'"
                      :disabled="busy || loadingFolder || backupBusy"
                      :title="backupBusy ? 'Wait until the backup or restore has finished' : f.excluded ? 'Back up again' : 'Leave out of backups'"
                      :aria-label="f.excluded ? `Back up ${f.name} again` : `Leave ${f.name} out of backups`"
                      @click="exclude.mutate({ path: child(f.name), excluded: !f.excluded })"
                    >
                      <ArchiveRestore v-if="f.excluded" /><ArchiveX v-else />
                    </Button>
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      :class="quietDestructive"
                      :disabled="busy || loadingFolder || !owner"
                      :title="owner ? 'Delete' : ownerOnlyTitle('delete files')"
                      aria-label="Delete"
                      @click="toDelete = { ...f, path: child(f.name) }"
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </div>

        <p v-if="backups && list.excluded" class="text-xs text-muted-foreground">Backups leave out this folder and everything in it.</p>
        <p v-if="list.truncated" class="text-xs text-muted-foreground">Showing the first {{ list.items.length }} items of this folder.</p>
        <p v-if="running && hasDatabase" class="text-xs text-muted-foreground">
          Stop the app before you replace a database file. A download while it runs can miss recent changes.
        </p>
        <p v-if="uploading" class="text-xs text-muted-foreground">Uploading {{ uploadName }}...</p>
      </template>
    </CardContent>

    <div v-if="dragging" class="pointer-events-none absolute inset-2 flex flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed border-brand/40 bg-background/85 text-sm font-medium backdrop-blur-sm">
      <span class="flex size-9 items-center justify-center rounded-full bg-brand/10 text-primary-text"><Upload class="size-4" aria-hidden="true" /></span>
      <span>Drop to upload to <span class="font-mono">{{ root }}{{ shownFolder ? '/' + shownFolder : '' }}</span></span>
    </div>
  </Card>

  <Dialog v-model:open="folderOpen">
    <DialogContent class="sm:max-w-sm">
      <form class="grid gap-4" @submit.prevent="submitFolder">
        <DialogHeader>
          <DialogTitle>New folder</DialogTitle>
          <DialogDescription>In <span class="font-mono">{{ root }}{{ folderIn ? '/' + folderIn : '' }}</span>.</DialogDescription>
        </DialogHeader>
        <Input v-model="folderName" aria-label="Folder name" placeholder="Folder name" autocomplete="off" autocapitalize="off" spellcheck="false" />
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="makeFolder.isPending.value" @click="folderOpen = false">Cancel</Button>
          <Button type="submit" :disabled="!folderName.trim() || makeFolder.isPending.value">
            {{ makeFolder.isPending.value ? 'Creating...' : 'Create' }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>

  <ConfirmDialog
    v-model:open="overwriteOpen"
    :title="`Replace ${overwriteName ?? 'this file'}?`"
    description="A file with this name already exists. The new one replaces it."
    confirm-label="Replace"
    @confirm="answerOverwrite(true)"
  />
  <ConfirmDialog
    v-model:open="deleteOpen"
    :title="`Delete ${toDelete?.name ?? ''}?`"
    :description="toDelete?.type === 'dir' ? 'The folder and everything in it are deleted. This cannot be undone.' : 'This cannot be undone.'"
    confirm-label="Delete"
    :loading="remove.isPending.value"
    @confirm="toDelete && remove.mutate(toDelete)"
  />
</template>
