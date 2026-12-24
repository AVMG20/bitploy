import assert from 'node:assert/strict'
import { test } from 'node:test'
import { api, ApiError, onOtherUser } from '../src/lib/api.ts'

/** A server with one session per browser, like the real one. */
function server() {
  const s = { user: 'usr_a', csrf: 'one', saved: 0, asked: 0 }
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    const reply = (status: number, body: unknown) => new Response(JSON.stringify(body), { status })
    if (url.endsWith('/session')) {
      s.asked++
      return reply(200, { user: { id: s.user }, csrf_token: s.csrf })
    }
    if ((init.headers as Record<string, string>)['X-CSRF-Token'] !== s.csrf) {
      return reply(403, { error: { code: 'csrf_token', message: 'The CSRF token is missing or wrong.' } })
    }
    s.saved++
    return reply(200, { id: 'prj_1' })
  }) as typeof fetch
  return s
}

test('a change still works after logging in again in another tab', async () => {
  const s = server()
  await api.session()
  s.csrf = 'two'
  await api.createProject({ name: 'Shop' })
  assert.equal(s.saved, 1)
  assert.equal(s.asked, 2)
  await api.createProject({ name: 'Blog' })
  assert.equal(s.asked, 2, 'the new token is kept')
})

test('a change is not made as someone else who logged in', async () => {
  const s = server()
  await api.session()
  let told = 0
  onOtherUser(() => told++)
  Object.assign(s, { user: 'usr_b', csrf: 'three' })
  await assert.rejects(api.createProject({ name: 'Shop' }), (e) => e instanceof ApiError && e.code === 'csrf_token')
  assert.equal(s.saved, 0)
  assert.equal(told, 1)
})

test('making an account or logging in as someone else in this tab does not reload it', async () => {
  const s = server()
  const signedIn = globalThis.fetch
  globalThis.fetch = (async (url: string, init: RequestInit) =>
    /accept|login/.test(url) ? new Response('{}', { status: 201 }) : signedIn(url, init)) as typeof fetch
  onOtherUser(() => {})
  await api.session()
  let told = 0
  onOtherUser(() => told++)
  s.user = 'usr_c'
  await api.acceptInvite('code', { name: 'C', email: 'c@example.nl', password: 'x' })
  await api.session()
  s.user = 'usr_d'
  await api.login('d@example.nl', 'x')
  await api.session()
  assert.equal(told, 0)
})
