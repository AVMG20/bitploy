import assert from 'node:assert/strict'
import { test } from 'node:test'
import { barSlots, durationTicks } from '../src/lib/deployChart.ts'

test('the axis of the deploy chart has round times that cover the longest one', () => {
  assert.deepEqual(durationTicks(96), [0, 30, 60, 90, 120])
  assert.deepEqual(durationTicks(4), [0, 1, 2, 3, 4])
  assert.deepEqual(durationTicks(0), [0, 1])
  for (const max of [1, 7, 61, 240, 241, 3599, 7201, 50_000]) {
    const t = durationTicks(max)
    assert.ok(t.at(-1)! >= max && t.length <= 5, `${max}: ${t.join(', ')}`)
  }
})

test('a few bars do not fill the whole width', () => {
  assert.equal(barSlots(3), 16)
  assert.equal(barSlots(40), 40)
})
