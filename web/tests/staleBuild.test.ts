import assert from 'node:assert/strict'
import { test } from 'node:test'
import { isMissingChunk, isOtherBuild } from '../src/lib/staleBuild.ts'

test('a page file that is gone is recognised in every browser', () => {
  for (const m of [
    'Failed to fetch dynamically imported module: https://bitploy.nl/assets/LogsTab-abc.js',
    'error loading dynamically imported module: https://bitploy.nl/assets/LogsTab-abc.js',
    'Importing a module script failed.',
    'Unable to preload CSS for /assets/LogsTab-abc.css',
  ]) {
    assert.ok(isMissingChunk(new TypeError(m)), m)
  }
  assert.ok(!isMissingChunk(new Error('Cannot reach bitploy.')))
  assert.ok(!isMissingChunk(undefined))
})

test('only another build is worth loading the page again', () => {
  const page = (js: string) => `<!doctype html><script type="module" crossorigin src="${js}"></script>`
  assert.ok(isOtherBuild(page('/assets/index-new.js'), '/assets/index-old.js'))
  assert.ok(!isOtherBuild(page('/assets/index-old.js'), '/assets/index-old.js'))
  assert.ok(!isOtherBuild('<h1>Bad gateway</h1>', '/assets/index-old.js'), 'a proxy error page')
  assert.ok(!isOtherBuild(page('/assets/index-new.js'), ''), 'unknown entry')
})
