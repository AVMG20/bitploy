import { computed, ref } from 'vue'
import type { Ref } from 'vue'
import { useElementSize } from '@vueuse/core'
import { rowPanelOpen } from '@/composables/useDbPrefs'

/** From this width the row panel fits next to the grid; below it lies over it. */
const DOCK_FROM = 860

/**
 * Whether the row panel is open. Next to the grid it stays open and is remembered;
 * over the grid it is there for one row and closes again.
 */
export function useRowPanel(body: Ref<HTMLElement | null>) {
  const { width } = useElementSize(body)
  const docked = computed(() => width.value >= DOCK_FROM)
  const over = ref(false)
  const open = computed({
    get: () => (docked.value ? rowPanelOpen.value : over.value),
    set: (on) => {
      if (docked.value) rowPanelOpen.value = on
      else over.value = on
    },
  })
  return { docked, open }
}
