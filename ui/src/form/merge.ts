import { sameValue, type Values } from './state'

export interface Merged {
  values: Values
  /** Fields that took someone else's change. */
  taken: string[]
  /** Fields both changed differently: mine are kept until the reader chooses. */
  conflicts: string[]
}

/** Puts my changes on what the record has now. Fields named together change as one. */
export function merge(base: Values, mine: Values, theirs: Values, together: readonly string[][] = []): Merged {
  const names = Object.keys({ ...base, ...mine, ...theirs })
  const grouped = new Set(together.flat())
  const groups = [...together, ...names.filter((name) => !grouped.has(name)).map((name) => [name])]
  const merged: Merged = { values: {}, taken: [], conflicts: [] }

  for (const group of groups) {
    const differ = (a: Values, b: Values) => group.filter((name) => !sameValue(a[name], b[name]))
    const byMe = differ(mine, base).length > 0
    const byThem = differ(theirs, base)
    const clash = byMe && byThem.length > 0 && differ(mine, theirs).length > 0
    for (const name of group) {
      merged.values[name] = (byMe ? mine[name] : theirs[name]) ?? null
    }
    if (clash) {
      merged.conflicts.push(...group)
    } else if (!byMe) {
      merged.taken.push(...byThem)
    }
  }

  return merged
}
