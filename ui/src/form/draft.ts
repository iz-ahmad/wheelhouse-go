import { sameValue, type Values } from './state'

/** What was typed into a form and not saved, with what those fields held before. */
export interface Draft {
  saved: string
  base: Values
  values: Values
  /** The names of records picked for relationships. */
  labels?: Record<string, string>
}

const prefix = 'wheelhouse:draft:'
const week = 7 * 24 * 60 * 60 * 1000

// Reading localStorage itself throws where a browser blocks it.
export function browserStorage(): Storage | undefined {
  try {
    return window.localStorage
  } catch {
    return undefined
  }
}

/** The changed fields, and those that change as one with them. */
export function changes(base: Values, values: Values, together: readonly string[][]): Pick<Draft, 'base' | 'values'> {
  const changed = new Set(Object.keys(values).filter((name) => !sameValue(values[name], base[name])))
  for (const group of together) {
    if (group.some((name) => changed.has(name))) {
      group.forEach((name) => changed.add(name))
    }
  }
  const pick = (from: Values) => Object.fromEntries([...changed].map((name) => [name, from[name] ?? null]))

  return { base: pick(base), values: pick(values) }
}

export const draftKey = (path: string, user: string, resource: string, key: string | null): string =>
  prefix + JSON.stringify([path, user, resource, key])

/** A draft older than a week or unreadable is removed. */
export function readDraft(storage: Storage, key: string, now: Date): Draft | null {
  let stored: string | null
  try {
    stored = storage.getItem(key)
  } catch {
    return null
  }
  if (stored === null) {
    return null
  }
  const draft = parse(stored)
  if (!draft || !(now.getTime() - Date.parse(draft.saved) <= week)) {
    removeDraft(storage, key)

    return null
  }

  return draft
}

/** Answers false where the browser won't keep it. */
export function writeDraft(storage: Storage, key: string, draft: Draft): boolean {
  try {
    storage.setItem(key, JSON.stringify(draft))

    return true
  } catch {
    return false
  }
}

export function removeDraft(storage: Storage, key: string): void {
  try {
    storage.removeItem(key)
  } catch {
    // Nothing was kept either.
  }
}

export function pruneDrafts(storage: Storage, now: Date): void {
  let keys: (string | null)[]
  try {
    keys = Array.from({ length: storage.length }, (_, index) => storage.key(index))
  } catch {
    return
  }
  for (const key of keys) {
    if (key?.startsWith(prefix)) {
      readDraft(storage, key, now)
    }
  }
}

// Storage is the reader's own, and still not to be trusted.
function parse(stored: string): Draft | null {
  let value: unknown
  try {
    value = JSON.parse(stored)
  } catch {
    return null
  }
  const draft = value as Draft

  return isObject(value) && typeof draft.saved === 'string' && areTexts(draft.base, true) && areTexts(draft.values, true) &&
    (draft.labels === undefined || areTexts(draft.labels, false))
    ? draft
    : null
}

const isObject = (value: unknown) => typeof value === 'object' && value !== null && !Array.isArray(value)

const areTexts = (value: unknown, orNull: boolean) =>
  isObject(value) && Object.values(value as object).every((text) => typeof text === 'string' || (orNull && text === null))
