import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { formatNumber, minorUnits } from '../list/format'

// The codes the server gives other than two decimals.
function server(): Record<string, number> {
  const source = readFileSync(join(import.meta.dirname, '../../../internal/currency/currency.go'), 'utf8')
  const table: Record<string, number> = {}
  for (const [, codes, digits] of source.matchAll(/case ([^\n]*):\n\t\treturn (\d)/g)) {
    for (const [, code] of (codes ?? '').matchAll(/"([A-Z]{3})"/g)) {
      table[code as string] = Number(digits)
    }
  }

  return table
}

describe('currency decimals', () => {
  it('are the same here as on the server', () => {
    expect(Object.keys(server()).length).toBeGreaterThan(20)
    expect(minorUnits).toEqual(server())
  })

  it.each(Object.entries(server()))('are shown for %s', (code, digits) => {
    const written = formatNumber('1', 'en', code)

    expect(written.match(/\d(\.(\d+))?/)?.[2]?.length ?? 0).toBe(digits)
  })
})
