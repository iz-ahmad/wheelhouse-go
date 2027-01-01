export interface Row {
  key: string
  title: string
}

/** The keys picked by hand, with their titles, or everything the list matches. */
export type Selection = { all: false; keys: ReadonlyMap<string, string> } | { all: true; count: number }

export const mostSelected = 1000
/** The most that runs while the page waits. More than this is queued. */
export const mostInPage = 10_000

export const none: Selection = { all: false, keys: new Map() }

export const count = (s: Selection) => (s.all ? s.count : s.keys.size)

export const has = (s: Selection, key: string) => s.all || s.keys.has(key)

export function pageState(s: Selection, rows: Row[]): 'none' | 'some' | 'all' {
  const picked = rows.filter((row) => has(s, row.key)).length

  return picked === 0 ? 'none' : picked === rows.length ? 'all' : 'some'
}

// Ticks or unticks rows, taking no more than may be picked by hand.
function set(s: Selection, rows: Row[], on: boolean): Selection {
  const keys = new Map(s.all ? undefined : s.keys)
  let changed = false
  for (const { key, title } of rows) {
    if (!on) {
      changed = keys.delete(key) || changed
    } else if (!keys.has(key) && keys.size < mostSelected) {
      keys.set(key, title)
      changed = true
    }
  }

  return changed ? { all: false, keys } : s
}

/** With range, every row from last to this one gets the state this one gets. */
export function toggle(s: Selection, rows: Row[], key: string, range: boolean, last?: string): Selection {
  // Only the server knows all that match, so unticking one of them leaves the page.
  if (s.all) {
    return set(
      none,
      rows.filter((row) => row.key !== key),
      true,
    )
  }
  const at = rows.findIndex((row) => row.key === key)
  if (at < 0) {
    return s
  }
  const from = range ? rows.findIndex((row) => row.key === last) : -1
  const span = from < 0 ? rows.slice(at, at + 1) : rows.slice(Math.min(from, at), Math.max(from, at) + 1)

  return set(s, span, !s.keys.has(key))
}

export function togglePage(s: Selection, rows: Row[]): Selection {
  return s.all ? none : set(s, rows, pageState(s, rows) !== 'all')
}
