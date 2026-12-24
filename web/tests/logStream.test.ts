import assert from 'node:assert/strict'
import { test } from 'node:test'
import { followLogStream } from '../src/lib/logStream.ts'

/** An EventSource the test drives by hand. */
class FakeSource {
  onopen: (() => void) | null = null
  onmessage: ((e: { data: string }) => void) | null = null
  onerror: ((e: { data?: string }) => void) | null = null
  readyState = 0
  end: () => void = () => {}
  addEventListener(_type: string, fn: () => void) {
    this.end = fn
  }
  close() {
    this.readyState = 2
  }
}

function setup() {
  const seen: string[] = []
  const sources: FakeSource[] = []
  const timers: { fn: () => void; ms: number; off: boolean }[] = []
  const stop = followLogStream(
    '/log',
    {
      open: () => seen.push('open'),
      line: (l) => seen.push(l),
      lost: () => seen.push('lost'),
      end: () => seen.push('end'),
      fail: (m) => seen.push(`fail ${m}`),
      unavailable: () => seen.push('unavailable'),
    },
    {
      source: () => {
        const s = new FakeSource()
        sources.push(s)
        return s as unknown as EventSource
      },
      later: (fn, ms) => {
        const t = { fn, ms, off: false }
        timers.push(t)
        return () => (t.off = true)
      },
    },
  )
  return { seen, sources, timers, stop }
}

test('the stream comes back after bitploy restarted behind the proxy', () => {
  const { seen, sources, timers } = setup()
  sources[0]!.onopen!()
  sources[0]!.onmessage!({ data: 'one' })
  sources[0]!.onerror!({}) // the connection dropped: the browser reconnects by itself
  assert.equal(timers.length, 0)
  sources[0]!.readyState = 2 // the proxy answered 502: the browser gave up
  sources[0]!.onerror!({})
  timers[0]!.fn()
  sources[1]!.readyState = 2
  sources[1]!.onerror!({})
  assert.deepEqual(timers.map((t) => t.ms), [2_000, 4_000])
  timers[1]!.fn()
  sources[2]!.onopen!()
  sources[2]!.onmessage!({ data: 'two' })
  assert.deepEqual(seen, ['open', 'one', 'lost', 'lost', 'lost', 'open', 'two'])
})

test('it does not retry what ended, failed, never started or was left', () => {
  const ended = setup()
  ended.sources[0]!.onopen!()
  ended.sources[0]!.end()
  assert.deepEqual(ended.seen, ['open', 'end'])
  const failed = setup()
  failed.sources[0]!.onopen!()
  failed.sources[0]!.onerror!({ data: '{"error":{"message":"No container."}}' })
  assert.deepEqual(failed.seen, ['open', 'fail No container.'])
  const refused = setup()
  refused.sources[0]!.readyState = 2
  refused.sources[0]!.onerror!({})
  assert.deepEqual(refused.seen, ['unavailable'])
  const left = setup()
  left.sources[0]!.onopen!()
  left.sources[0]!.readyState = 2
  left.sources[0]!.onerror!({})
  left.stop()
  assert.ok(left.timers[0]!.off)
  for (const s of [ended, failed, refused]) assert.equal(s.timers.length, 0)
})
