import { onScopeDispose, readonly, ref, watch } from 'vue'

// One shared clock, ticking every 15 s, so relative times and uptimes stay fresh.
export const nowMs = ref(Date.now())
setInterval(() => {
  nowMs.value = Date.now()
}, 15_000)

/** A clock that ticks every second, only while `active`: for the time a build has been running. */
export function useSecondsNow(active: () => boolean) {
  const now = ref(Date.now())
  let timer: ReturnType<typeof setInterval> | undefined
  watch(
    active,
    (on) => {
      clearInterval(timer)
      if (!on) return
      now.value = Date.now()
      timer = setInterval(() => (now.value = Date.now()), 1000)
    },
    { immediate: true },
  )
  onScopeDispose(() => clearInterval(timer))
  return readonly(now)
}
