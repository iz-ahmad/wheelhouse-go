import { describe, expect, it } from 'vitest'
import { merge } from './merge'

const base = { name: 'Saw', note: 'old', price: '10.00', price_currency: 'EUR' }
const together = [['price', 'price_currency']]

describe('merge', () => {
  it('keeps what only I changed', () => {
    expect(merge(base, { ...base, name: 'Axe' }, base)).toEqual({ values: { ...base, name: 'Axe' }, taken: [], conflicts: [] })
  })

  it('takes what only they changed, and says so', () => {
    expect(merge(base, base, { ...base, note: 'new' })).toEqual({ values: { ...base, note: 'new' }, taken: ['note'], conflicts: [] })
  })

  it('merges changes to different fields', () => {
    expect(merge(base, { ...base, name: 'Axe' }, { ...base, note: 'new' })).toEqual({
      values: { ...base, name: 'Axe', note: 'new' },
      taken: ['note'],
      conflicts: [],
    })
  })

  it('agrees when both changed a field the same way', () => {
    const both = { ...base, name: 'Axe' }

    expect(merge(base, both, both)).toEqual({ values: both, taken: [], conflicts: [] })
  })

  it('keeps mine and asks when both changed a field differently', () => {
    expect(merge(base, { ...base, name: 'Axe' }, { ...base, name: 'Adze' })).toEqual({
      values: { ...base, name: 'Axe' },
      taken: [],
      conflicts: ['name'],
    })
  })

  it('takes no value and empty text for the same', () => {
    expect(merge({ note: null }, { note: '' }, { note: 'new' })).toEqual({ values: { note: 'new' }, taken: ['note'], conflicts: [] })
    expect(merge({ note: null }, { note: 'mine' }, { note: 'theirs' }).conflicts).toEqual(['note'])
  })

  it('never joins my amount to their currency', () => {
    const merged = merge(base, { ...base, price: '12.00' }, { ...base, price_currency: 'USD' }, together)

    expect(merged.values).toEqual({ ...base, price: '12.00' })
    expect(merged.conflicts).toEqual(['price', 'price_currency'])
    expect(merged.taken).toEqual([])
  })

  it('takes their amount and currency when I changed neither', () => {
    const merged = merge(base, base, { ...base, price: '11.00', price_currency: 'USD' }, together)

    expect(merged.values).toEqual({ ...base, price: '11.00', price_currency: 'USD' })
    expect(merged.conflicts).toEqual([])
  })
})
