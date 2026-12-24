// Follows a log over Server-Sent Events. The browser reconnects by itself
// when the connection drops, but gives up when the answer is an HTTP error,
// like the 502 of the proxy while bitploy restarts: then this tries again.
// The EventSource and the timer can be passed in, so Node can run its test:
// tests/logStream.test.ts.

export interface LogStreamHandlers {
  /** Connected (again). The server starts with the latest lines, so forget the ones shown. */
  open: () => void
  line: (raw: string) => void
  /** The connection is gone; it is being opened again. */
  lost: () => void
  /** The server has no more lines: the build is done, or the container stopped. */
  end: () => void
  /** The server reported why the stream stopped. */
  fail: (message: string) => void
  /** It never started. */
  unavailable: () => void
}

interface Env {
  source?: (url: string) => EventSource
  later?: (fn: () => void, ms: number) => () => void
}

const FIRST_RETRY_MS = 2_000
const MAX_RETRY_MS = 30_000
const CLOSED = 2 // EventSource.CLOSED

/** Starts following; the returned function stops it. */
export function followLogStream(url: string, on: LogStreamHandlers, env: Env = {}): () => void {
  const source = env.source ?? ((u) => new EventSource(u))
  const later =
    env.later ??
    ((fn, ms) => {
      const t = setTimeout(fn, ms)
      return () => clearTimeout(t)
    })
  let es: EventSource | null = null
  let cancelRetry: (() => void) | null = null
  let opened = false
  let delay = FIRST_RETRY_MS

  function stop() {
    cancelRetry?.()
    cancelRetry = null
    es?.close()
    es = null
  }

  function connect() {
    cancelRetry = null
    const s = source(url)
    es = s
    s.onopen = () => {
      opened = true
      delay = FIRST_RETRY_MS
      on.open()
    }
    s.onmessage = (e: MessageEvent<string>) => on.line(e.data)
    s.addEventListener('end', () => {
      stop()
      on.end()
    })
    s.onerror = (e: Event) => {
      // `event: error` with a JSON body is the server's own, and it hangs up after it.
      const data = (e as MessageEvent<unknown>).data
      if (typeof data === 'string') {
        stop()
        let message = ''
        try {
          message = (JSON.parse(data) as { error?: { message?: string } }).error?.message ?? ''
        } catch {
          // no reason given
        }
        on.fail(message)
      } else if (!opened) {
        stop()
        on.unavailable()
      } else {
        if (s.readyState === CLOSED) {
          cancelRetry = later(connect, delay)
          delay = Math.min(delay * 2, MAX_RETRY_MS)
        }
        on.lost()
      }
    }
  }

  connect()
  return stop
}
