import { computed, ref, watch } from 'vue'
import type { ComputedRef } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { keys } from '@/composables/queries'
import type { ProjectList } from '@/composables/queries'
import { api } from '@/lib/api'
import { toastError } from '@/lib/notify'
import { placeId, sortByIds } from '@/lib/projects'
import type { Project } from '@/lib/types'

/**
 * Your own order of the projects, kept by the server: drag a project on Home
 * or in the sidebar, or move the focused one with Alt and an arrow key. `list` is the order to
 * show, also while a drag is on; `enabled` says whether it can change now.
 */
export function useProjectOrder(all: ComputedRef<Project[]>, enabled: ComputedRef<boolean>) {
  const qc = useQueryClient()
  // While dragging: the order the list shows, saved on drop.
  const preview = ref<string[] | null>(null)
  const list = computed(() => (preview.value ? sortByIds(all.value, preview.value) : all.value))

  /** Saves the projects in `ids` order. */
  async function saveOrder(ids: string[]) {
    if (ids.join() === all.value.map((p) => p.id).join()) return
    await qc.cancelQueries({ queryKey: keys.projects })
    qc.setQueryData<ProjectList>(keys.projects, (old) => (old ? { ...old, projects: sortByIds(old.projects, ids) } : old))
    try {
      await api.orderProjects(ids)
    } catch (e) {
      toastError(e)
    }
    void qc.invalidateQueries({ queryKey: keys.projects })
  }

  const dragId = ref<string | null>(null)
  let dropped = false
  function onDragStart(e: DragEvent, id: string) {
    if (!enabled.value) {
      e.preventDefault()
      return
    }
    dragId.value = id
    dropped = false
    preview.value = list.value.map((p) => p.id)
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move'
      e.dataTransfer.setData('text/plain', id) // Firefox starts no drag without data
    }
  }
  // The dragged project goes before the one under the pointer, or after it
  // past its middle; deciding by the middle keeps cards from flipping.
  function onDragOver(e: DragEvent, id: string, axis: 'x' | 'y') {
    if (!dragId.value || !preview.value) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const past = axis === 'x' ? e.clientX > r.left + r.width / 2 : e.clientY > r.top + r.height / 2
    preview.value = placeId(preview.value, dragId.value, id, past)
  }
  function onDrop(e: DragEvent) {
    if (!dragId.value) return
    e.preventDefault()
    dropped = true
  }
  function onDragEnd() {
    const order = preview.value
    dragId.value = null
    preview.value = null
    if (dropped && order) void saveOrder(order)
  }

  /** Alt and an arrow key move the focused project. */
  function onKey(e: KeyboardEvent, id: string) {
    if (!e.altKey || !enabled.value) return
    const step = e.key === 'ArrowUp' || e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowDown' || e.key === 'ArrowRight' ? 1 : 0
    if (!step) return
    e.preventDefault()
    const focused = e.target as HTMLElement
    const ids = list.value.map((p) => p.id)
    const i = ids.indexOf(id)
    const target = ids[i + step]
    if (i < 0 || !target) return
    // Moving the line in the page can drop its focus.
    watch(list, () => focused.focus(), { flush: 'post', once: true })
    void saveOrder(placeId(ids, id, target, step > 0))
  }

  return { list, dragId, onDragStart, onDragOver, onDrop, onDragEnd, onKey }
}
