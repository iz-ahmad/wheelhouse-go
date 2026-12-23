// Writes the compressed copies the panel serves beside each built text file.
// What they hold depends on the Node version, so CI uses .node-version.
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { extname, join } from 'node:path'
import { brotliCompressSync, constants, gzipSync } from 'node:zlib'

const assets = join(import.meta.dirname, '../../dist/assets')

for (const name of readdirSync(assets)) {
  if (!['.js', '.css', '.svg'].includes(extname(name))) {
    continue
  }

  const path = join(assets, name)
  const data = readFileSync(path)
  writeFileSync(`${path}.br`, brotliCompressSync(data, { params: { [constants.BROTLI_PARAM_QUALITY]: 11 } }))
  writeFileSync(`${path}.gz`, gzipSync(data, { level: 9 }))
}
