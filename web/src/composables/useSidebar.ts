import { computed, ref, watch } from 'vue'
import type { ComputedRef } from 'vue'

const SHOWN_KEY = 'bitploy.sidebar'
const OPEN_KEY = 'bitploy.sidebar.open'

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}
function save(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // ignore storage errors
  }
}

function readOpen(): string[] {
  try {
    const v = JSON.parse(read(OPEN_KEY) ?? '[]') as unknown
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
  } catch {
    return []
  }
}

/** The sidebar next to the page on a wide screen: shown unless this browser hid it. */
export const sidebarShown = ref(read(SHOWN_KEY) !== 'hidden')
watch(sidebarShown, (on) => save(SHOWN_KEY, on ? 'shown' : 'hidden'))

// The projects and apps someone opened by hand, by id; they stay open in this browser.
const pinned = ref(new Set(readOpen()))
watch(pinned, (s) => save(OPEN_KEY, JSON.stringify([...s])))

/**
 * Which projects and apps of the sidebar are unfolded: the ones opened by hand,
 * and the one you are in, which folds again when you leave it. `current` holds
 * the ids of the project and app you are in.
 */
export function useSidebarTree(current: ComputedRef<string[]>) {
  const closed = ref(new Set<string>())
  watch(
    () => current.value.join(),
    () => (closed.value = new Set()),
  )
  const here = computed(() => new Set(current.value))
  const isOpen = (id: string) => pinned.value.has(id) || (here.value.has(id) && !closed.value.has(id))
  function toggle(id: string) {
    const open = isOpen(id)
    const pins = new Set(pinned.value)
    const shut = new Set(closed.value)
    if (open) {
      pins.delete(id)
      shut.add(id)
    } else {
      pins.add(id)
      shut.delete(id)
    }
    pinned.value = pins
    closed.value = shut
  }
  return { isOpen, toggle }
}
