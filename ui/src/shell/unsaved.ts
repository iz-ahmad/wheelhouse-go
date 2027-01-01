// Whether a form holds changes that leaving would lose. This module is loaded
// before the router renders, so its Back listener runs before the router's.
import { useCallback, useEffect, useRef } from 'react'
import type { AroundNavHandler } from 'wouter'
import { samePath } from './path'

/** What to ask when leaving would cost something else than changes. */
export interface Why {
  title: string
  hint: string
}

interface Holder {
  keep: (() => boolean) | undefined
  why: Why | undefined
  sent: (() => boolean) | undefined
}

// One for each part that holds something: a form, a dialog over it, a run.
const holders = new Set<Holder>()
let address = ''
// Pages on screen whose query is about a part of them, not the page itself.
let parts = 0
let ask: ((leave: () => void, kept: boolean, why?: Why) => void) | undefined

export const isUnsaved = () => holders.size > 0

// What is on its way to the server can be left, though the page mustn't go.
const atRisk = () => [...holders].some((one) => !one.sent?.())

/** Lets the reader go: what was held is saved, deleted or given up. */
export const release = () => holders.clear()

/**
 * draft stores what is held, and answers whether there now is a draft. The
 * answer lets go at once, ahead of the next render. sent says whether it is
 * being saved just now.
 */
export function useUnsaved(dirty: boolean, draft?: () => boolean, why?: Why, sent?: () => boolean): () => void {
  const held = useRef<Holder>(undefined)
  const title = why?.title
  const hint = why?.hint
  useEffect(() => {
    if (!dirty) {
      return
    }
    const mine = { keep: draft, why: title === undefined || hint === undefined ? undefined : { title, hint }, sent }
    held.current = mine
    holders.add(mine)
    address = window.location.href

    return () => {
      holders.delete(mine)
    }
  }, [dirty, draft, title, hint, sent])

  return useCallback(() => {
    if (held.current) holders.delete(held.current)
  }, [])
}

const keep = () => [...holders].map((one) => one.keep?.() ?? false).includes(true)
const asks = (leave: () => void) => ask?.(leave, keep(), [...holders].find((one) => one.why)?.why)

/** Runs leave, asking first when that would lose what a form holds. */
export function leaving(leave: () => void): void {
  if (!atRisk() || !ask) {
    leave()

    return
  }
  asks(() => {
    release()
    leave()
  })
}

/** Sets who asks the reader whether to leave. */
export function onLeaving(asking: typeof ask) {
  ask = asking
}

/**
 * Says, while mounted, that the address's query only drives a part of the page,
 * such as a record's tables, so what the page holds stays through a change of it.
 */
export function useQueryOfAPart() {
  useEffect(() => {
    parts++

    return () => {
      parts--
    }
  }, [])
}

const stays = (path: string) => parts > 0 && samePath(path, window.location.pathname)

export const guardNavigation: AroundNavHandler = (navigate, to, options) => {
  const go = () => navigate(to, options)
  if (samePath(to, window.location.pathname)) {
    go()

    return
  }
  if (stays(to.replace(/[?#].*/, ''))) {
    go()
    // Where Back is answered with a question from.
    address = window.location.href

    return
  }
  leaving(go)
}

window.addEventListener('beforeunload', (event) => {
  if (isUnsaved()) {
    event.preventDefault()
  }
})

window.addEventListener(
  'popstate',
  (event) => {
    if (!atRisk() || !ask) {
      return
    }
    if (parts > 0 && samePath(new URL(address).pathname, window.location.pathname)) {
      address = window.location.href

      return
    }
    // Back has happened by now: the form's address goes back before asking.
    event.stopImmediatePropagation()
    window.history.pushState(null, '', address)
    asks(() => {
      release()
      window.history.back()
    })
  },
  true,
)
