// Fails when what a screen downloads outgrows its budget.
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

const screens = {
  list: ['src/main.tsx', 'src/routes/List.tsx'],
  form: ['src/main.tsx', 'src/routes/Record.tsx'],
}

/** What each budgeted screen loads, against its budget. */
export function report(budget, entries, bytes) {
  return Object.entries(budget).map(([screen, limit]) => {
    if (!entries[screen]) {
      throw new Error(`size: nothing says what the ${screen} screen loads`)
    }
    const used = bytes(entries[screen])

    return { screen, used, limit, over: used > limit }
  })
}

function main() {
  const root = resolve(import.meta.dirname, '../..')
  const manifest = JSON.parse(readFileSync(join(root, 'dist/manifest.json'), 'utf8'))
  const { budget } = JSON.parse(readFileSync(join(root, 'ui/package.json'), 'utf8'))
  const bytes = (names) =>
    loaded(manifest, names).reduce((sum, file) => sum + gzipSync(readFileSync(join(root, 'dist', file)), { level: 9 }).length, 0)

  const measured = report(budget, screens, bytes)
  for (const { screen, used, limit } of measured) {
    console.log(`size: the ${screen} loads ${used} bytes of script, gzipped; the budget is ${limit}.`)
  }
  if (measured.some((screen) => screen.over)) {
    process.exit(1)
  }
}

if (process.argv[1] === import.meta.filename) {
  main()
}
