import assert from 'node:assert/strict'
import { test } from 'node:test'
import { countCut, filterFor, filtersFromQuery, filtersToQuery, gridTime, isTimeColumn, prettyJson, rowObject, toCsv, toJson, unixTime } from '../src/lib/dbGrid.ts'
import type { DbFilter } from '../src/lib/types.ts'

test('columns that hold moments, by name', () => {
  for (const n of ['created_at', 'ts', 'last_used_at', 'expires', 'createdAt', 'cert_not_after', 'hour', 'timestamp']) assert.ok(isTimeColumn(n), n)
  for (const n of ['id', 'format', 'status', 'cats', 'size_bytes', 'flat', 'update_count', 'runtime']) assert.ok(!isTimeColumn(n), n)
})

test('a Unix time in seconds or milliseconds, and nothing else', () => {
  assert.equal(unixTime(1_797_325_888)?.toISOString(), '2026-12-15T09:11:28.000Z')
  assert.equal(unixTime(1_797_325_888_123)?.toISOString(), '2026-12-15T09:11:28.123Z')
  for (const v of [null, 0, 42, -1, 1e18, '1797325888', { int: '1797325888' }]) assert.equal(unixTime(v), null)
  assert.equal(gridTime(new Date(2026, 0, 2, 3, 4, 5)), '2026-01-02 03:04:05')
})

test('JSON in a text is laid out, other text and big numbers are left alone', () => {
  assert.equal(prettyJson('{"a":1}'), '{\n  "a": 1\n}')
  assert.equal(prettyJson('hello'), null)
  assert.equal(prettyJson('{broken'), null)
  assert.equal(prettyJson('{"id":9007199254740993}'), null)
})

test('CSV quotes what needs it and tells NULL from an empty text', () => {
  assert.equal(toCsv(['id', 'a,b'], [[1, 'say "hi"\nthere'], [{ int: '9007199254740993' }, null], [2, '']]), 'id,"a,b"\r\n1,"say ""hi""\nthere"\r\n9007199254740993,\r\n2,""\r\n')
})

test('JSON keeps types, exact integers and both columns of the same name', () => {
  assert.deepEqual(JSON.parse(toJson(['id', 'id', 'x'], [[1, 2, { int: '9007199254740993' }]])), [{ id: 1, id_2: 2, x: '9007199254740993' }])
  assert.deepEqual(rowObject(['id', 'id_2', 'id'], [1, 2, 3]), { id: 1, id_2: 2, id_3: 3 })
  assert.equal(countCut([[1, { text: 'a', size: 99_999, truncated: true }], [{ blob: 'AA==', size: 1 }, null]]), 1)
})

test('filters survive the address, and a bad address does no harm', () => {
  const filters: DbFilter[] = [
    { column: 'id', op: '=', value: 12 },
    { column: 'name', op: 'like', value: '%a%' },
    { column: 'big', op: '>', value: { int: '9007199254740993' } },
    { column: 'gone', op: 'is null' },
  ]
  const raw = filtersToQuery(filters)
  assert.deepEqual(filtersFromQuery(raw, ['id', 'name', 'big', 'gone']), filters)
  assert.deepEqual(filtersFromQuery(raw, ['name']), [filters[1]])
  assert.equal(filtersToQuery([]), undefined)
  for (const bad of [undefined, '', '{', '{}', '[1]', '[["id","; drop","1"]]', '[["id","=",{}]]', '[["id","=",null]]']) assert.deepEqual(filtersFromQuery(bad, ['id']), [])
})

test('a filter for the value of a cell', () => {
  assert.deepEqual(filterFor('a', '007'), { column: 'a', op: '=', value: '007' })
  assert.deepEqual(filterFor('a', 5, true), { column: 'a', op: '!=', value: 5 })
  assert.deepEqual(filterFor('a', null), { column: 'a', op: 'is null' })
  assert.deepEqual(filterFor('a', null, true), { column: 'a', op: 'is not null' })
  assert.equal(filterFor('a', { blob: 'AA==' }), null)
  assert.equal(filterFor('a', { text: 'x', size: 99_999, truncated: true }), null)
})
