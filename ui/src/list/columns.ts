/** By column name: true shows one. A column left out is as the resource has it. */
export type ColumnChoice = Readonly<Record<string, boolean>>

interface Column {
  name: string
  hidden: boolean
}

/** The first column is the way into a record, so it is always shown. */
export function shownColumn(column: Column, index: number, chosen: ColumnChoice): boolean {
  return index === 0 || (Object.hasOwn(chosen, column.name) ? chosen[column.name]! : !column.hidden)
}

/** Every column as the resource has it. */
export function resetColumns(columns: Column[]): ColumnChoice {
  return Object.fromEntries(columns.slice(1).map((column) => [column.name, !column.hidden]))
}

export function changedColumns(columns: Column[], chosen: ColumnChoice): boolean {
  return columns.some((column, index) => shownColumn(column, index, chosen) === column.hidden && index > 0)
}
