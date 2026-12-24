// Fails when what the list screen downloads outgrows its budget.
import { readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { gzipSync } from 'node:zlib'

/** The scripts the named manifest entries need, each once. */
export function loaded(manifest, names) {
  const seen = new Set()
  const visit = (name) => {
    const chunk = manifest[name]
    if (!chunk) {
      throw new Error(`size: the build has no ${name}`)
    }
    if (!seen.has(chunk.file)) {
      seen.add(chunk.file)
      chunk.imports?.forEach(visit)
    }
  }
  names.forEach(visit)

  return [...seen]
}

function main() {
  const root = resolve(import.meta.dirname, '../..')
  const manifest = JSON.parse(readFileSync(join(root, 'dist/manifest.json'), 'utf8'))
  const { budget } = JSON.parse(readFileSync(join(root, 'ui/package.json'), 'utf8'))

  const bytes = loaded(manifest, ['src/main.tsx', 'src/routes/List.tsx']).reduce(
    (sum, file) => sum + gzipSync(readFileSync(join(root, 'dist', file)), { level: 9 }).length,
    0,
  )
  console.log(`size: the list loads ${bytes} bytes of script, gzipped; the budget is ${budget.list}.`)
  if (bytes > budget.list) {
    process.exit(1)
  }
}

if (process.argv[1] === import.meta.filename) {
  main()
}
