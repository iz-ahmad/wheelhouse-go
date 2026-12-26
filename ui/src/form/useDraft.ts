import { useCallback, useEffect, useRef, useState } from 'react'
import { browserStorage, changes, type Draft, readDraft, removeDraft, writeDraft } from './draft'
import { isDirty, type FormState, sameValue, type Values } from './state'

interface Options {
  /** Undefined where nothing may be kept. */
  draftKey: string | undefined
  state: FormState
  together: readonly string[][]
  labels: (values: Values) => Record<string, string>
}

const read = (key: string | undefined, current: Values): Draft | null => {
  const storage = browserStorage()
  if (!key || !storage) return null
  const draft = readDraft(storage, key, new Date())
  // What it holds may have been saved since.
  if (draft && Object.entries(draft.values).every(([name, value]) => sameValue(value, current[name]))) {
    removeDraft(storage, key)

    return null
  }

  return draft
}

/**
 * Stores what was typed a second after the last change, and offers what an
 * earlier visit left. Nothing is stored while the offer is open.
 */
export function useDraft({ draftKey, state, together, labels }: Options) {
  const [offered, setOffered] = useState(() => read(draftKey, state.base))
  const [kept, setKept] = useState<Values>()
  const wrote = useRef(false)
  const forgotten = useRef<Values>(undefined)
  const latest = useRef({ state, together, labels, offered })
  useEffect(() => {
    latest.current = { state, together, labels, offered }
  })

  /** Answers whether what the form holds is now stored. */
  const keep = useCallback(() => {
    const now = latest.current
    const storage = browserStorage()
    if (!draftKey || !storage || now.offered || !isDirty(now.state) || forgotten.current === now.state.values) {
      return false
    }
    const changed = changes(now.state.base, now.state.values, now.together)
    const stored = writeDraft(storage, draftKey, { saved: new Date().toISOString(), ...changed, labels: now.labels(changed.values) })
    wrote.current ||= stored
    if (stored) setKept(now.state.values)

    return stored
  }, [draftKey])

  const drop = useCallback(() => {
    const storage = browserStorage()
    if (draftKey && storage) removeDraft(storage, draftKey)
    wrote.current = false
  }, [draftKey])

  useEffect(() => {
    if (offered) return
    if (!isDirty(state)) {
      // Changed back: there is nothing left to keep.
      if (wrote.current) drop()

      return
    }
    const timer = setTimeout(keep, 1000)

    return () => clearTimeout(timer)
  }, [state, offered, keep, drop])

  useEffect(() => {
    window.addEventListener('pagehide', keep)

    return () => window.removeEventListener('pagehide', keep)
  }, [keep])

  return {
    offered,
    keep,
    saved: isDirty(state) && kept === state.values,
    /** The offered draft was taken up: it is the form's now. */
    taken: () => {
      wrote.current = true
      setOffered(null)
    },
    discard: () => {
      drop()
      setOffered(null)
    },
    /** What the form holds is saved. A draft not yet answered stays. */
    forget: () => {
      const now = latest.current
      forgotten.current = now.state.values
      if (now.offered && !Object.entries(now.offered.values).every(([name, value]) => sameValue(value, now.state.values[name]))) {
        return
      }
      drop()
      setOffered(null)
    },
  }
}
