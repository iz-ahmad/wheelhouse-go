import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { forApi, type Preset, readRange, writeRange } from './filters'

const offered: Parameters<typeof forApi>[1] = [
  { name: 'status', label: 'Status', kind: 'select' },
  { name: 'price', label: 'Price', kind: 'number_range', currency: 'EUR' },
  { name: 'created_at', label: 'Created at', kind: 'date_range', moment: true },
  { name: 'released_on', label: 'Released on', kind: 'date_range' },
  { name: 'constructor', label: 'Constructor', kind: 'boolean' },
]
const now = new Date('2028-03-01T17:00:00Z')

beforeAll(() => {
  vi.stubEnv('TZ', 'America/New_York')
})
afterAll(() => {
  vi.unstubAllEnvs()
})

describe('readRange and writeRange', () => {
  it.each(['today', '7d', '30d', 'month'] as const)('keeps the preset %s', (preset) => {
    expect(readRange(preset)).toBe(preset)
    expect(writeRange(preset)).toBe(preset)
  })

  it.each([
    ['1..10', { from: '1', to: '10' }],
    ['2026-01-01..', { from: '2026-01-01', to: '' }],
    ['..5.5', { from: '', to: '5.5' }],
  ])('reads %s', (text, range) => {
    expect(readRange(text)).toEqual(range)
    expect(writeRange(range)).toBe(text)
  })

  it.each(['', '..', 'soon', '1..2..3'])('has no range in "%s"', (text) => {
    expect(readRange(text)).toBeUndefined()
  })

  it('writes nothing for two open ends', () => {
    expect(writeRange({ from: '', to: '' })).toBe('')
  })
})

describe('forApi', () => {
  const asked = (name: string, value: string, at = now) => forApi({ [name]: [value] }, offered, at)

  it('sends each value under its filter’s name', () => {
    expect(forApi({ price: ['10..'], status: ['live', 'draft'], nope: ['1'] }, offered, now)).toEqual([
      'status:live',
      'status:draft',
      'price:10..',
    ])
  })

  it.each([
    ['2026-03-08', '2026-03-08T05:00:00.000Z..2026-03-09T04:00:00.000Z', 23],
    ['2026-11-01', '2026-11-01T04:00:00.000Z..2026-11-02T05:00:00.000Z', 25],
  ])('covers the whole of %s when the clocks change', (day, range, hours) => {
    expect(asked('created_at', `${day}..${day}`)).toEqual([`created_at:${range}`])

    const [from = '', to = ''] = range.split('..')
    expect(Date.parse(to) - Date.parse(from)).toBe(hours * 3_600_000)
  })

  it('ends a range when the day after it starts', () => {
    expect(asked('created_at', '2026-01-01..2026-01-31')).toEqual([
      'created_at:2026-01-01T05:00:00.000Z..2026-02-01T05:00:00.000Z',
    ])
  })

  it.each<[Preset, string]>([
    ['today', '2028-03-01..2028-03-01'],
    ['7d', '2028-02-24..2028-03-01'],
    ['30d', '2028-02-01..2028-03-01'],
    ['month', '2028-03-01..2028-03-31'],
  ])('turns %s into days', (preset, days) => {
    expect(asked('released_on', preset)).toEqual([`released_on:${days}`])
  })

  it('counts today in the reader’s zone', () => {
    expect(asked('released_on', 'today', new Date('2028-03-02T03:00:00Z'))).toEqual(['released_on:2028-03-01..2028-03-01'])
  })

  it('gives a column of days never moments', () => {
    expect(asked('released_on', '2026-01-01..')).toEqual(['released_on:2026-01-01..'])
    expect(asked('created_at', '..2026-01-01')).toEqual(['created_at:..2026-01-02T05:00:00.000Z'])
  })

  it('leaves the end open at the last day there is', () => {
    expect(asked('created_at', '2026-01-01..9999-12-31')).toEqual(['created_at:2026-01-01T05:00:00.000Z..'])
  })

  it('reads a year before 100 as written', () => {
    expect(asked('created_at', '0099-06-01..')[0]).toMatch(/^created_at:0099-06-01T/)
  })

  it.each(['soon', '2026-02-30..', '..2026-13-01', '2026-1-1..', '2026-03-08T10:00:00Z..', '..'])(
    'asks for nothing with the range "%s"',
    (value) => {
      expect(asked('created_at', value)).toEqual([])
      expect(asked('released_on', value)).toEqual([])
    },
  )
})
