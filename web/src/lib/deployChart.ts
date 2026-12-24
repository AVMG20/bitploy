// The scales of the chart on an app's Deployments page. Pure, so Node can run
// its test: tests/deployChart.test.ts.

const STEPS = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200]

/** Round times for the axis, from 0 to at least `max` seconds, five at most. */
export function durationTicks(max: number): number[] {
  const step = STEPS.find((s) => max / s <= 4) ?? Math.ceil(max / 4 / 3600) * 3600
  const n = Math.max(1, Math.ceil(max / step))
  return Array.from({ length: n + 1 }, (_, i) => i * step)
}

/** The places on the axis: a handful of deployments stay together at the start instead of being spread out. */
export function barSlots(count: number): number {
  return Math.max(count, 16)
}
