import { cut, readState } from '../list/listState'

/** What the address of a record's page says about its tables. */
export interface TableState {
  /** The table on screen. Undefined is the first. */
  table?: string | undefined
  page: number
  /** '' is the related resource's own order. */
  sort: string
  q: string
  /** Where a resource paged by cursor starts. '' is the first page. */
  cursor: string
}

export function tableState(search: string): TableState {
  const query = new URLSearchParams(search)
  const { page, sort, cursor } = readState(query)

  return { table: query.get('table') ?? undefined, page, sort, cursor, q: cut(query.get('q') ?? '') }
}

export function tableSearch({ table, page, sort, q, cursor }: TableState): string {
  const query = new URLSearchParams()
  if (table !== undefined) query.set('table', table)
  if (page > 1) query.set('page', String(page))
  if (sort !== '') query.set('sort', sort)
  if (q !== '') query.set('q', q)
  if (cursor !== '') query.set('cursor', cursor)
  const written = query.toString()

  return written === '' ? '' : `?${written}`
}

export function pickTable<T extends { name: string }>(tables: readonly T[], name: string | undefined): T | undefined {
  return tables.find((one) => one.name === name) ?? tables[0]
}
