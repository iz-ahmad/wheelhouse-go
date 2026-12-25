import { describe, expect, it } from 'vitest'
import cases from '../../../internal/conditions/cases.json'
import type { components } from '../api/schema'
import { visible } from './conditions'

type Condition = components['schemas']['SpecCondition']

// The server runs the same cases.
describe('visible', () => {
  it.each(cases)('$name', (test) => {
    const when = test.when as unknown as Record<string, Condition>
    const fields = Object.entries(when).map(([name, visible_when]) => ({ name, visible_when }))

    const shown = visible(fields, test.values as Record<string, string | null>)

    for (const [name, expected] of Object.entries(test.visible)) {
      expect(shown.has(name), name).toBe(expected)
    }
  })
})
