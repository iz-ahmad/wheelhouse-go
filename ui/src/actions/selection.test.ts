import { describe, expect, it } from 'vitest'
import { count, has, mostSelected, none, pageState, type Row, type Selection, toggle, togglePage } from './selection'

const rows = (...keys: number[]): Row[] => keys.map((key) => ({ key: String(key), title: `Record ${key}` }))
const span = (from: number, to: number) => rows(...Array.from({ length: to - from + 1 }, (_, i) => from + i))
const keys = (s: Selection) => (s.all ? 'all' : [...s.keys.keys()].join(' '))

describe('toggle', () => {
  const page = span(1, 5)

  it('ticks and unticks one row, keeping its title', () => {
    const one = toggle(none, page, '2', false)
    expect(keys(one)).toBe('2')
    expect(one.all ? undefined : one.keys.get('2')).toBe('Record 2')
    expect(keys(toggle(one, page, '2', false))).toBe('')
    expect(keys(none)).toBe('')
  })

  it('gives a range the state the clicked row gets', () => {
    const first = toggle(none, page, '2', false)
    const range = toggle(first, page, '4', true, '2')
    expect(keys(range)).toBe('2 3 4')
    expect(keys(toggle(range, page, '3', true, '4'))).toBe('2')
    expect(keys(toggle(first, page, '1', true, '2'))).toBe('2 1')
  })

  it('takes the one row when the last one ticked is on another page', () => {
    expect(keys(toggle(toggle(none, page, '1', false), span(6, 9), '8', true, '1'))).toBe('1 8')
  })

  it('leaves the rest of the page ticked when one is unticked out of all that match', () => {
    const all: Selection = { all: true, count: 214 }
    expect(keys(toggle(all, page, '3', false))).toBe('1 2 4 5')
    expect(has(all, '900')).toBe(true)
    expect(count(all)).toBe(214)
  })

  it(`stops at ${mostSelected}`, () => {
    const full = togglePage(none, span(1, mostSelected - 1))
    const more = toggle(full, span(2000, 2002), '2000', false)
    expect(count(more)).toBe(mostSelected)
    expect(toggle(more, span(2000, 2002), '2002', false)).toBe(more)
    expect(count(togglePage(full, span(3000, 3004)))).toBe(mostSelected)
  })
})

describe('togglePage', () => {
  it('ticks the whole page, then unticks it, leaving other pages', () => {
    const before = toggle(none, span(1, 3), '1', false)
    const whole = togglePage(toggle(before, span(4, 6), '5', false), span(4, 6))
    expect(keys(whole)).toBe('1 5 4 6')
    expect(keys(togglePage(whole, span(4, 6)))).toBe('1')
  })

  it('unticks everything when all that match were selected', () => {
    expect(keys(togglePage({ all: true, count: 214 }, span(1, 3)))).toBe('')
  })
})

describe('pageState', () => {
  it('says whether none, some or all of a page is ticked', () => {
    const one = toggle(none, span(1, 3), '2', false)
    expect(pageState(none, span(1, 3))).toBe('none')
    expect(pageState(one, span(1, 3))).toBe('some')
    expect(pageState(one, rows(2))).toBe('all')
    expect(pageState(one, span(4, 6))).toBe('none')
    expect(pageState({ all: true, count: 214 }, span(4, 6))).toBe('all')
    expect(pageState(none, [])).toBe('none')
  })
})
