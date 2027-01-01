import { describe, expect, it } from 'vitest'
import { changed, firstPage, type ListState, narrowed, nextSort, readState, withFilter, writeState, viewQuery } from './listState'

const read = (query: string) => readState(new URLSearchParams(query))
const fresh: ListState = { page: 1, perPage: 25, sort: '', search: '', tab: '', filters: {}, cursor: '', where: '' }

describe('readState', () => {
  it('starts on the first page of 25', () => {
    expect(read('')).toEqual(fresh)
  })

  it('reads what a link carries', () => {
    expect(read('page=3&per_page=50&sort=-price&search=50%25+%26+more')).toEqual({
      page: 3,
      perPage: 50,
      sort: '-price',
      search: '50% & more',
      tab: '',
      filters: {},
      cursor: '',
      where: '',
    })
  })

  it('reads the tab and each filter’s values', () => {
    const state = read('tab=mine&filter=status:live&filter=price:10..&filter=status%3Adraft&filter=status:live')

    expect(state.tab).toBe('mine')
    expect(state.filters).toEqual({ status: ['live', 'draft'], price: ['10..'] })
  })

  it.each(['filter=', 'filter=status', 'filter=status:', 'filter=:live'])('has no filter for %s', (query) => {
    expect(read(query)).toEqual(fresh)
  })

  it('takes any name a link carries', () => {
    const { filters } = read('filter=constructor:a&filter=__proto__:b&filter=toString:c')

    expect(Object.entries(filters)).toEqual([['constructor', ['a']], ['__proto__', ['b']], ['toString', ['c']]])
  })

  it('reads no more values than a request may carry', () => {
    const query = Array.from({ length: 150 }, (_, i) => `filter=id:${i}`).join('&')

    expect(read(query).filters.id).toHaveLength(100)
  })

  it.each(['page=-1', 'page=abc', 'page=0', 'page=1.5', 'page=1e3', 'page=99999999999999999999', 'per_page=7'])(
    'takes the default for %s',
    (query) => {
      expect(read(query)).toEqual(fresh)
    },
  )

  it('cuts a search at 100 characters, not through one', () => {
    expect(read(`search=${'😀'.repeat(101)}`).search).toBe('😀'.repeat(100))
  })
})

describe('writeState', () => {
  const defaults: ListState = { ...fresh, sort: '-created_at' }

  it('writes the advanced filter last, so that it reads back', () => {
    const where = '{"all":[["name","contains","50% & a:b #1"],["stock","between","..5"]]}'
    const state: ListState = { ...fresh, page: 2, search: 'x', filters: { status: ['live'] }, where }
    const written = writeState(state, defaults)

    expect(written).toMatch(/^\?search=x&filter=status:live&page=2&where=/)
    expect(read(written)).toEqual(state)
    expect(viewQuery(state, defaults)).toContain('where=')
    expect(narrowed({ ...fresh, where })).toBe(true)
    expect(changed({ ...fresh, cursor: 'abc' }, { where }).cursor).toBe('')
  })

  it('leaves out what is the default', () => {
    expect(writeState(fresh, defaults)).toBe('')
    expect(writeState({ ...fresh, sort: '-created_at' }, defaults)).toBe('')
  })

  it('writes the default order too while searching, where no order means best match', () => {
    expect(writeState({ ...fresh, search: 'a', sort: '-created_at' }, defaults)).toBe('?search=a&sort=-created_at')
    expect(writeState({ ...fresh, search: 'a' }, defaults)).toBe('?search=a')
  })

  it('writes the rest so that it reads back', () => {
    const state: ListState = { ...fresh, page: 2, perPage: 50, sort: 'price', search: '50% & #1 %41' }

    const written = writeState(state, defaults)

    expect(written.startsWith('?')).toBe(true)
    expect(read(written)).toEqual(state)
  })

  it('keeps a tab and filter values that hold the address’s own characters', () => {
    const state: ListState = { ...fresh, tab: 'running-low', filters: { note: ['a&b=c', 'x:y', '1+1', '100%', '%3A', 'বাংলা লেখা', '#1'] } }

    expect(read(writeState(state, defaults))).toEqual(state)
  })

  it('writes filters in one order, with their colons as they are', () => {
    const one = { ...fresh, filters: { status: ['live'], category: ['2', '1'] } }
    const other = { ...fresh, filters: { category: ['2', '1'], status: ['live'] } }

    expect(writeState(one, defaults)).toBe('?filter=category:2&filter=category:1&filter=status:live')
    expect(writeState(other, defaults)).toBe(writeState(one, defaults))
  })
})

describe('narrowed', () => {
  it('is true with a search or a filter, not with a tab', () => {
    expect(narrowed(fresh)).toBe(false)
    expect(narrowed({ ...fresh, tab: 'mine' })).toBe(false)
    expect(narrowed({ ...fresh, search: 'a' })).toBe(true)
    expect(narrowed({ ...fresh, filters: { status: ['live'] } })).toBe(true)
  })
})

describe('nextSort', () => {
  it.each([
    // column, the address, the resource's default, what a click asks for
    ['price', '', '-created_at', 'price'],
    ['price', 'price', '-created_at', '-price'],
    ['price', '-price', '-created_at', ''],
    ['created_at', '', '-created_at', 'created_at'],
    ['created_at', 'created_at', '-created_at', '-created_at'],
    ['name', '', 'name', '-name'],
    ['name', '-name', 'name', ''],
  ])('%s from "%s" with default %s asks for "%s"', (column, sort, fallback, want) => {
    expect(nextSort(column, sort, fallback)).toBe(want)
  })
})

describe('withFilter', () => {
  it('replaces a filter’s values, and drops a filter with none', () => {
    const filters = { status: ['live'], stock: ['1..'] }

    expect(withFilter(filters, 'status', ['draft', 'live'])).toEqual({ status: ['draft', 'live'], stock: ['1..'] })
    expect(withFilter(filters, 'status', [])).toEqual({ stock: ['1..'] })
    expect(withFilter({}, 'constructor', ['a'])).toEqual({ constructor: ['a'] })
    expect(filters).toEqual({ status: ['live'], stock: ['1..'] })
  })
})

describe('viewQuery', () => {
  const defaults = { ...firstPage, sort: '-created_at' }

  it('keeps what a view keeps, and not the page', () => {
    const state = readState(new URLSearchParams('page=3&per_page=50&sort=name&search=a&tab=live&filter=status:draft'))

    expect(viewQuery(state, defaults)).toBe('search=a&sort=name&tab=live&filter=status:draft&per_page=50')
  })

  it('writes one list one way, however it was typed', () => {
    const typed = readState(new URLSearchParams('filter=stock:1..&sort=-created_at&filter=price:..2&page=1&unknown=x'))

    expect(viewQuery(typed, defaults)).toBe('filter=price:..2&filter=stock:1..')
  })

  it('cannot lead off the list', () => {
    expect(viewQuery(readState(new URLSearchParams('?next=//example.com&../users')), defaults)).toBe('')
  })
})

describe('cursor pages', () => {
  it('reads and writes the cursor', () => {
    expect(read('cursor=eyJpZCI6M30').cursor).toBe('eyJpZCI6M30')
    expect(writeState({ ...fresh, cursor: 'eyJpZCI6M30' }, fresh)).toBe('?cursor=eyJpZCI6M30')
  })

  it('has no cursor longer than the server reads', () => {
    expect(read(`cursor=${'a'.repeat(2001)}`).cursor).toBe('')
  })

  it.each([{ sort: '-rank' }, { search: 'x' }, { tab: 'errors' }, { filters: { kind: ['error'] } }, { perPage: 50 }])(
    'drops the cursor for %o',
    (change) => {
      expect(changed({ ...fresh, cursor: 'abc' }, change)).toEqual({ ...fresh, ...change })
    },
  )

  it('keeps a cursor that the change itself brings', () => {
    expect(changed({ ...fresh, cursor: 'abc' }, { cursor: 'def' }).cursor).toBe('def')
  })

  it('is never kept in a saved view', () => {
    expect(viewQuery({ ...fresh, sort: '-rank', cursor: 'abc' }, fresh)).toBe('sort=-rank')
  })
})
