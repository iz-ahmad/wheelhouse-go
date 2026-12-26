import { describe, expect, it } from 'vitest'
import { changedColumns, chooseColumn, type ColumnChoice, shownColumn } from './columns'

const columns = [{ name: 'name', hidden: false }, { name: 'email', hidden: false }, { name: 'added', hidden: true }]
const visible = (chosen: ColumnChoice) => columns.filter((column, index) => shownColumn(column, index, chosen)).map((column) => column.name)

describe('shownColumn', () => {
  it('follows the resource until the reader chooses', () => {
    expect(visible({})).toEqual(['name', 'email'])
    expect(visible({ email: false, added: true })).toEqual(['name', 'added'])
  })

  it('always shows the first, which leads to a record', () => {
    expect(visible({ name: false })).toEqual(['name', 'email'])
  })
})

describe('chooseColumn', () => {
  it('keeps only what differs from the resource', () => {
    const hidden = chooseColumn(columns, {}, 'email', false)

    expect(hidden).toEqual({ email: false })
    expect(chooseColumn(columns, hidden, 'added', true)).toEqual({ email: false, added: true })
    expect(chooseColumn(columns, hidden, 'email', true)).toEqual({})
  })

  it('drops the first column and names that are gone', () => {
    expect(chooseColumn(columns, { gone: true, name: false }, 'added', true)).toEqual({ added: true })
  })
})

describe('changedColumns', () => {
  it('is whether anything differs', () => {
    expect(changedColumns(columns, {})).toBe(false)
    expect(changedColumns(columns, { email: true, gone: false, name: false })).toBe(false)
    expect(changedColumns(columns, { added: true })).toBe(true)
  })
})
