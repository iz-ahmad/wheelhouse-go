/** By column name: true shows one. Only what differs from the resource. */
export type ColumnChoice = Readonly<Record<string, boolean>>

interface Column {
  name: string
  hidden: boolean
}

/** The first column is the way into a record, so it is always shown. */
export function shownColumn(column: Column, index: number, chosen: ColumnChoice): boolean {
  return index === 0 || (Object.hasOwn(chosen, column.name) ? chosen[column.name]! : !column.hidden)
}

export function chooseColumn(columns: Column[], chosen: ColumnChoice, name: string, on: boolean): ColumnChoice {
  const next = columns.flatMap((column, index) => {
    const show = column.name === name ? on : shownColumn(column, index, chosen)

    return index > 0 && show === column.hidden ? [[column.name, show] as const] : []
  })

  return Object.fromEntries(next)
}

export function changedColumns(columns: Column[], chosen: ColumnChoice): boolean {
  return columns.some((column, index) => shownColumn(column, index, chosen) === column.hidden && index > 0)
}
