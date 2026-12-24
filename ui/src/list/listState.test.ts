import { describe, expect, it } from 'vitest'
import { type ListState, nextSort, readState, writeState } from './listState'

const read = (query: string) => readState(new URLSearchParams(query))
const fresh: ListState = { page: 1, perPage: 25, sort: '', search: '' }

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
    })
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
  const defaults: ListState = { page: 1, perPage: 25, sort: '-created_at', search: '' }

  it('leaves out what is the default', () => {
    expect(writeState(fresh, defaults)).toBe('')
    expect(writeState({ ...fresh, sort: '-created_at' }, defaults)).toBe('')
  })

  it('writes the rest so that it reads back', () => {
    const state: ListState = { page: 2, perPage: 50, sort: 'price', search: '50% & #1 %41' }

    const written = writeState(state, defaults)

    expect(written.startsWith('?')).toBe(true)
    expect(read(written)).toEqual(state)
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
