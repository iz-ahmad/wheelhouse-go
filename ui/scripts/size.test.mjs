import assert from 'node:assert/strict'
import { test } from 'node:test'
import { loaded } from './size.mjs'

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
