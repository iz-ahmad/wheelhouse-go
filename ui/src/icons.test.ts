import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { resourceIcons } from './ui/Icon'

describe('resource icons', () => {
  it('draws exactly the names a resource may use', () => {
    const allowed = readFileSync(resolve(import.meta.dirname, '../../internal/icons/names.txt'), 'utf8')
      .split('\n')
      .filter(Boolean)

    expect(Object.keys(resourceIcons).toSorted()).toEqual(allowed.toSorted())
  })
})
