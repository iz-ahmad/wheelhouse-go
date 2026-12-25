import { describe, expect, it } from 'vitest'
import { fromInput, initialValues, toInput } from './values'

describe('a date and time', () => {
  it('shows in the reader’s zone, to the second only when there is one', () => {
    process.env.TZ = 'Asia/Dhaka'

    expect(toInput('datetime', '2026-03-04T09:30:00Z')).toBe('2026-03-04T15:30')
    expect(toInput('datetime', '2026-03-04T09:30:05.123456Z')).toBe('2026-03-04T15:30:05')
    expect(toInput('datetime', null)).toBe('')
  })

  it('is sent with the offset of that date', () => {
    process.env.TZ = 'Europe/London'

    expect(fromInput('datetime', '2026-01-04T15:30')).toBe('2026-01-04T15:30:00+00:00')
    expect(fromInput('datetime', '2026-07-04T15:30:05')).toBe('2026-07-04T15:30:05+01:00')
    expect(fromInput('datetime', '')).toBe(null)
  })
})

describe('a date', () => {
  it('shows the day of a stored date or time', () => {
    expect(toInput('date', '2026-03-04')).toBe('2026-03-04')
    expect(toInput('date', '2026-03-04T00:00:00Z')).toBe('2026-03-04')
  })
})

describe('initialValues', () => {
  it('starts from defaults, and picks the only currency', () => {
    expect(
      initialValues([
        { name: 'name', kind: 'text' },
        { name: 'stock', kind: 'number', default: '1' },
        { name: 'price', kind: 'money', currency_input: 'price_currency', currencies: [{ code: 'EUR', decimals: 2 }] },
        { name: 'cost', kind: 'money', currency_input: 'cost_currency' },
        { name: 'on', kind: 'toggle', blank: false, blank_on_new: false },
        { name: 'maybe', kind: 'toggle', blank: true, blank_on_new: false },
      ]),
    ).toEqual({
      name: null,
      stock: '1',
      price: null,
      price_currency: 'EUR',
      cost: null,
      cost_currency: null,
      on: 'false',
      maybe: null,
    })
  })
})
