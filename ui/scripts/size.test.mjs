import assert from 'node:assert/strict'
import { test } from 'node:test'
import { loaded, report } from './size.mjs'

const manifest = {
  'src/main.tsx': { file: 'main.js', dynamicImports: ['src/routes/List.tsx', 'src/routes/Form.tsx'] },
  'src/routes/List.tsx': { file: 'List.js', imports: ['src/main.tsx', '_shared.js'] },
  'src/routes/Form.tsx': { file: 'Form.js', imports: ['src/main.tsx'] },
  '_shared.js': { file: 'shared.js', imports: ['src/main.tsx'] },
}

test('takes each script the entry and the route need, once, and no other route', () => {
  assert.deepEqual(loaded(manifest, ['src/main.tsx', 'src/routes/List.tsx']), ['main.js', 'List.js', 'shared.js'])
})

test('fails when a route it measures is gone', () => {
  assert.throws(() => loaded(manifest, ['src/routes/Gone.tsx']), /Gone/)
})

test('measures each budgeted screen, and says which is over', () => {
  const entries = { list: ['a'], form: ['b'] }
  const bytes = (names) => (names[0] === 'a' ? 90 : 110)

  assert.deepEqual(report({ list: 100, form: 100 }, entries, bytes), [
    { screen: 'list', used: 90, limit: 100, over: false },
    { screen: 'form', used: 110, limit: 100, over: true },
  ])
})

test('fails when a budget has no screen to measure', () => {
  assert.throws(() => report({ picker: 100 }, {}, () => 0), /picker/)
})
