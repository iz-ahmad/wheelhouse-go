/** What the address says about a list. An empty sort means the resource's own. */
export interface ListState {
  page: number
  perPage: number
  sort: string
  search: string
  /** '' is the first. */
  tab: string
  filters: FilterState
  /** Where a list paged by cursor starts. '' is the first page. */
  cursor: string
  /** The advanced filter, as JSON. '' is none. */
  where: string
}

/** Each filter's values, as they are after "name:" in the address. */
export type FilterState = Readonly<Record<string, readonly string[]>>

export const pageSizes = [10, 25, 50, 100]
export const firstPage: ListState = { page: 1, perPage: 25, sort: '', search: '', tab: '', filters: {}, cursor: '', where: '' }
export const longestSearch = 100
// The server refuses a request with more.
const mostFilterValues = 100
const longestCursor = 2000

export function readState(query: URLSearchParams): ListState {
  const page = whole(query.get('page'))
  const perPage = whole(query.get('per_page'))

  return {
    page: page ?? firstPage.page,
    perPage: perPage !== undefined && pageSizes.includes(perPage) ? perPage : firstPage.perPage,
    sort: query.get('sort') ?? '',
    search: cut(query.get('search') ?? ''),
    tab: query.get('tab') ?? '',
    filters: readFilters(query.getAll('filter')),
    cursor: readCursor(query.get('cursor')),
    // Never cut: the server refuses one it can't read whole.
    where: query.get('where') ?? '',
  }
}

/** A cursor is for one order of one set of rows, so any other change drops it. */
export function changed(state: ListState, change: Partial<ListState>): ListState {
  return { ...state, cursor: '', ...change }
}

/** A filter's values. Its name may be one every object already has. */
export function chosen(filters: FilterState, name: string): readonly string[] {
  return Object.hasOwn(filters, name) ? (filters[name] ?? []) : []
}

export function withFilter(filters: FilterState, name: string, values: readonly string[]): FilterState {
  const next = new Map(Object.entries(filters))
  if (values.length === 0) {
    next.delete(name)
  } else {
    next.set(name, values)
  }

  return Object.fromEntries(next)
}

export function narrowed(state: ListState): boolean {
  return state.search !== '' || Object.keys(state.filters).length > 0 || state.where !== ''
}

function readFilters(sent: string[]): FilterState {
  const read = new Map<string, string[]>()
  for (const each of sent.slice(0, mostFilterValues)) {
    const colon = each.indexOf(':')
    const name = each.slice(0, colon)
    const value = each.slice(colon + 1)
    if (colon > 0 && value !== '' && !read.get(name)?.includes(value)) {
      read.set(name, [...(read.get(name) ?? []), value])
    }
  }

  return Object.fromEntries(read)
}

export function writeState(state: ListState, defaults: ListState): string {
  const query = new URLSearchParams()
  if (state.search !== defaults.search) {
    query.set('search', state.search)
  }
  // While searching, no order means best match first, so the default is written.
  if (state.sort !== '' && (state.sort !== defaults.sort || state.search !== '')) {
    query.set('sort', state.sort)
  }
  if (state.tab !== defaults.tab) {
    query.set('tab', state.tab)
  }
  for (const name of Object.keys(state.filters).sort()) {
    for (const value of chosen(state.filters, name)) {
      query.append('filter', `${name}:${value}`)
    }
  }
  if (state.page !== defaults.page) {
    query.set('page', String(state.page))
  }
  if (state.perPage !== defaults.perPage) {
    query.set('per_page', String(state.perPage))
  }
  if (state.cursor !== '') {
    query.set('cursor', state.cursor)
  }
  // Last, being the longest.
  if (state.where !== '') {
    query.set('where', state.where)
  }
  // A colon is fine in a query, and reads better as it is.
  const written = query.toString().replaceAll('%3A', ':')

  return written === '' ? '' : `?${written}`
}

/** What a saved view keeps of a list, written one way. The page isn't kept. */
export function viewQuery(state: ListState, defaults: ListState): string {
  return writeState({ ...state, page: 1, cursor: '' }, defaults).slice(1)
}

/** A column's header goes ascending, descending, then back to the default. */
export function nextSort(column: string, sort: string, fallback: string): string {
  const current = sort || fallback
  if (current === column) {
    return `-${column}`
  }
  if (current === `-${column}`) {
    return fallback === current ? column : ''
  }

  return column
}

/** Counts whole characters, as the server does. */
export function cut(search: string): string {
  return Array.from(search).slice(0, longestSearch).join('')
}

function readCursor(text: string | null): string {
  return text !== null && text.length <= longestCursor ? text : ''
}

function whole(text: string | null): number | undefined {
  const value = Number(text)

  return text !== null && /^[1-9]\d*$/.test(text) && Number.isSafeInteger(value) ? value : undefined
}
