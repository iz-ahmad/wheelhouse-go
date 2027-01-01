import { describe, expect, it } from 'vitest'
import { pickTable, tableSearch, tableState } from './tableState'

const first = { page: 1, sort: '', q: '', cursor: '' }

describe('tableState', () => {
  it('starts on the first page, unsearched, in the resource’s order', () => {
    expect(tableState('')).toEqual(first)
    expect(tableSearch(first)).toBe('')
  })

  it('reads back what it writes', () => {
    const state = { table: 'products', page: 2, sort: '-name', q: 'rug & mat', cursor: '' }

    expect(tableState(tableSearch(state))).toEqual(state)
    expect(tableState('?table=products&page=2&sort=name&q=rug')).toEqual({ ...first, table: 'products', page: 2, sort: 'name', q: 'rug' })
  })

  it('keeps the place of a list paged by cursor', () => {
    expect(tableState(tableSearch({ ...first, cursor: 'abc' }))).toEqual({ ...first, cursor: 'abc' })
  })

  it.each(['0', '-1', '2.5', 'two', '', '99999999999999999999'])('reads the page %s as the first', (page) => {
    expect(tableState(`?page=${page}`).page).toBe(1)
  })

  it('cuts a search the server would refuse', () => {
    expect(tableState(`?q=${'a'.repeat(300)}`).q).toHaveLength(100)
  })
})

describe('pickTable', () => {
  const tables = [{ name: 'products' }, { name: 'suppliers' }]

  it('takes the named table, and the first for a name there is none of', () => {
    expect(pickTable(tables, 'suppliers')).toBe(tables[1])
    expect(pickTable(tables, 'gone')).toBe(tables[0])
    expect(pickTable(tables, undefined)).toBe(tables[0])
    expect(pickTable([], 'products')).toBeUndefined()
  })
})
