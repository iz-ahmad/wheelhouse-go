import { describe, expect, it } from 'vitest'
import { changedColumns, type ColumnChoice, resetColumns, shownColumn } from './columns'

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

describe('resetColumns', () => {
  it('turns every column back to the resource’s, over anything saved', () => {
    const reset = resetColumns(columns)

    expect(reset).toEqual({ email: true, added: false })
    expect(visible({ email: false, added: true, ...reset })).toEqual(['name', 'email'])
    expect(changedColumns(columns, reset)).toBe(false)
  })
})

describe('changedColumns', () => {
  it('is whether anything differs', () => {
    expect(changedColumns(columns, {})).toBe(false)
    expect(changedColumns(columns, { email: true, gone: false, name: false })).toBe(false)
    expect(changedColumns(columns, { added: true })).toBe(true)
  })
})
