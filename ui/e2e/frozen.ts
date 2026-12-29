import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { test as base } from './fixtures'
import { environment, freePort, serve } from './server'

export const now = '2027-01-15T12:00:00Z'

// The seed dates follow the clock, so a copy of the database gets fixed ones.
function freeze(database: string, trashed: number[]) {
  const db = new DatabaseSync(database)
  db.exec(`
    UPDATE products SET
      created_at = datetime('${now}', '-' || (id * 19) || ' hours'),
      updated_at = datetime('${now}', '-' || (id * 19) || ' hours'),
      restocked_at = CASE WHEN restocked_at IS NULL THEN NULL ELSE datetime('${now}', '-' || id || ' days') END,
      available_on = CASE WHEN available_on IS NULL THEN NULL ELSE date('${now}', '+30 days') END
  `)
  for (const id of trashed) {
    db.exec(`UPDATE products SET deleted_at = datetime('${now}', '-1 day') WHERE id = ${id}`)
  }
  db.close()
}

export const test = base.extend<{ frozen: string; trashed: number[] }>({
  /** The products already in the trash. */
  trashed: [[], { option: true }],
  frozen: async ({ trashed }, use) => {
    const directory = mkdtempSync(join(tmpdir(), 'wheelhouse-frozen-'))
    const database = join(directory, 'database.sqlite')
    cpSync(process.env.E2E_TEMPLATE as string, database)
    freeze(database, trashed)
    const port = await freePort()
    const server = await serve(process.env.E2E_BINARY as string, port, environment(database, port), directory)

    await use(server.url)

    await server.stop()
    rmSync(directory, { recursive: true, force: true })
  },
})
