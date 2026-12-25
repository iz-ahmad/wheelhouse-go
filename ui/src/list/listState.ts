/** What the address says about a list. An empty sort means the resource's own. */
export interface ListState {
  page: number
  perPage: number
  sort: string
  search: string
}

export const pageSizes = [10, 25, 50, 100]
export const firstPage: ListState = { page: 1, perPage: 25, sort: '', search: '' }
export const longestSearch = 100

export function readState(query: URLSearchParams): ListState {
  const page = whole(query.get('page'))
  const perPage = whole(query.get('per_page'))

  return {
    page: page ?? firstPage.page,
    perPage: perPage !== undefined && pageSizes.includes(perPage) ? perPage : firstPage.perPage,
    sort: query.get('sort') ?? '',
    search: cut(query.get('search') ?? ''),
  }
}

export function writeState(state: ListState, defaults: ListState): string {
  const query = new URLSearchParams()
  if (state.search !== defaults.search) {
    query.set('search', state.search)
  }
  if (state.sort !== '' && state.sort !== defaults.sort) {
    query.set('sort', state.sort)
  }
  if (state.page !== defaults.page) {
    query.set('page', String(state.page))
  }
  if (state.perPage !== defaults.perPage) {
    query.set('per_page', String(state.perPage))
  }
  const written = query.toString()

  return written === '' ? '' : `?${written}`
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

function whole(text: string | null): number | undefined {
  const value = Number(text)

  return text !== null && /^[1-9]\d*$/.test(text) && Number.isSafeInteger(value) ? value : undefined
}
